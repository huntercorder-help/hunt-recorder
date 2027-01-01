package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
)

// Update is what is known about newer versions.
//
// New versions come from the releases of one GitHub project, which only its
// owner can publish. If the project is private, the download goes through
// GitHub's own program (gh), so that this app never sees or keeps a password
// or key.
type Update struct {
	Checked bool   `json:"checked"`
	Version string `json:"version"` // newer version, or ""
	URL     string `json:"url"`
	Error   string `json:"error"`
	Need    string `json:"need"`    // what the player has to do first: "tool", "login" or ""
	Busy    bool   `json:"busy"`    // being downloaded or installed
	Looking bool   `json:"looking"` // the player pressed the button and the answer is not there yet
	Wait    string `json:"wait"`    // why a version the player asked for is not installed yet: "build", "busy" or ""
	Failed  string `json:"failed"`  // why this version could not be installed
	Test    bool   `json:"test"`    // published for trying out first
	Back    string `json:"back"`    // the version before this one, if it can be returned to

	file int64 // id of the download, 0 while GitHub is still building it
	size int64
	hash string
}

const (
	packageName = "HuntRecorder.zip"
	maxPackage  = 200 << 20
)

var (
	repoRe     = regexp.MustCompile(`^(?:https?://)?(?:www\.)?(?:github\.com/)?([A-Za-z0-9-]+/[A-Za-z0-9_-][A-Za-z0-9._-]*?)(?:\.git|/.*)?$`)
	releaseAPI = "https://api.github.com/repos/"
)

// CleanRepo turns an address or "owner/name" into "owner/name".
func CleanRepo(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	m := repoRe.FindStringSubmatch(s)
	if m == nil {
		return "", errors.New("write the update source like name/hunt-recorder")
	}
	return m[1], nil
}

func newer(a, b string) bool {
	num := func(s string) (v [3]int) {
		for i, p := range strings.SplitN(strings.TrimPrefix(strings.TrimSpace(s), "v"), ".", 3) {
			v[i], _ = strconv.Atoi(p)
		}
		return
	}
	x, y := num(a), num(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// CheckUpdate asks GitHub for the latest release.
func (a *App) CheckUpdate() {
	a.mu.Lock()
	repo, auto, tests, skip, busy := a.set.UpdateRepo, a.set.AutoUpdate, a.set.TestVersions, a.set.SkipVersion, a.update.Busy
	a.mu.Unlock()
	if busy {
		return
	}
	a.mu.Lock()
	a.looked = time.Now()
	a.mu.Unlock()
	u := Update{}
	if repo != "" {
		u = lookUp(a.ctx, repo, tests)
		if u.Error != "" {
			a.Log.Printf("update check: %s", u.Error)
		}
	}
	a.mu.Lock()
	if a.update.Busy {
		a.mu.Unlock()
		return
	}
	fresh := u.Version != "" && u.Version != a.update.Version
	if !fresh {
		u.Failed = a.update.Failed
	}
	u.Back, u.Looking = a.update.Back, a.update.Looking
	a.update = u
	a.mu.Unlock()
	if fresh && !auto && u.Version != skip {
		a.notify("Hunt Recorder "+u.Version+" is available", "Open the app to install it.")
	}
	a.changed()
}

var (
	errNotFound = errors.New("not found")
	errNoTool   = errors.New("GitHub's program is not installed")
	errLogin    = errors.New("GitHub's program is not signed in")
)

// fetch reads an address of GitHub's API, first as anybody could and, if the
// project is hidden from the public, through GitHub's own program.
func fetch(ctx context.Context, p, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI+p, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "HuntRecorder/"+Version)
	req.Header.Set("Accept", accept)
	res, err := ffmpeg.Web.Do(req)
	if err != nil {
		return nil, errors.New("GitHub could not be reached.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return readAll(res.Body, limit)
	case http.StatusNotFound:
		return fetchPrivate(ctx, p, accept, limit)
	case http.StatusForbidden, http.StatusTooManyRequests: // too many anonymous requests from this address
		if findTool() != "" {
			return fetchPrivate(ctx, p, accept, limit)
		}
	}
	return nil, fmt.Errorf("GitHub answered %s.", res.Status)
}

func readAll(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("GitHub's answer is too large.")
	}
	return b, err
}

// findTool looks for GitHub's program. Windows only tells programs about a new
// one after they restart, so its usual folders are tried as well.
var findTool = func() string {
	if p, err := exec.LookPath("gh"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		for _, p := range []string{
			filepath.Join(os.Getenv("ProgramFiles"), "GitHub CLI", "gh.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", "gh.exe"),
		} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() && filepath.IsAbs(p) {
				return p
			}
		}
	}
	return ""
}

func fetchPrivate(ctx context.Context, p, accept string, limit int64) ([]byte, error) {
	gh := findTool()
	if gh == "" {
		return nil, errNoTool
	}
	cmd := exec.CommandContext(ctx, gh, "api", "--hostname", "github.com", "-H", "Accept: "+accept, "repos/"+p)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_DEBUG=")
	ffmpeg.Prepare(cmd, true)
	var msg bytes.Buffer
	cmd.Stderr = &msg
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("GitHub's program could not be started: %v", err)
	}
	b, readErr := readAll(out, limit)
	if readErr != nil {
		cmd.Process.Kill()
	}
	err = cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if err != nil {
		var x *exec.ExitError
		m := msg.String()
		switch {
		case errors.As(err, &x) && x.ExitCode() == 4, strings.Contains(m, "gh auth login"), strings.Contains(m, "HTTP 401"):
			return nil, errLogin
		case strings.Contains(m, "HTTP 404"):
			return nil, errNotFound
		}
		return nil, errors.New("GitHub could not be reached.")
	}
	return b, nil
}

type release struct {
	Tag    string `json:"tag_name"`
	Draft  bool
	Pre    bool `json:"prerelease"`
	Assets []struct {
		ID     int64
		Name   string
		Size   int64
		State  string
		Digest string
	}
}

// lookUp finds the newest release. Only with tests does it count the ones that
// were published for trying out.
func lookUp(ctx context.Context, repo string, tests bool) Update {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	where := "/releases/latest"
	if tests {
		where = "/releases?per_page=30"
	}
	b, err := fetch(ctx, repo+where, "application/vnd.github+json", 8<<20)
	switch {
	case errors.Is(err, errNoTool):
		return Update{Need: "tool", Error: "The project is private or has no release. For a private one, set up GitHub's own program once."}
	case errors.Is(err, errLogin):
		return Update{Need: "login", Error: "GitHub's program is installed but not signed in yet."}
	case errors.Is(err, errNotFound):
		return Update{Error: "No release was found there with the GitHub account that is signed in."}
	case err != nil:
		return Update{Error: err.Error()}
	}
	var r release
	if tests {
		var all []release
		if json.Unmarshal(b, &all) != nil {
			return Update{Error: "GitHub's answer could not be read."}
		}
		for _, x := range all {
			if !x.Draft && (r.Tag == "" || newer(x.Tag, r.Tag)) {
				r = x
			}
		}
	} else if json.Unmarshal(b, &r) != nil {
		r.Tag = ""
	}
	if r.Tag == "" {
		return Update{Error: "GitHub's answer could not be read."}
	}
	u := Update{Checked: true}
	if newer(r.Tag, Version) {
		// The address is put together here, never taken from the answer.
		u.Version, u.Test, u.URL = strings.TrimPrefix(r.Tag, "v"), r.Pre, "https://github.com/"+repo+"/releases"
		for _, f := range r.Assets {
			if h, ok := strings.CutPrefix(f.Digest, "sha256:"); ok && f.Name == packageName && f.State == "uploaded" {
				u.file, u.size, u.hash = f.ID, f.Size, h
			}
		}
	}
	return u
}

// quietLocked says whether the app could restart without interrupting
// anything. a.mu must be held.
func (a *App) quietLocked() bool {
	return a.game == nil && a.rec == nil && !a.starting && a.setup.Busy == "" && len(a.order) == 0 && a.clips.Load() == 0
}

// updateLocked is the update as the window shows it. a.mu must be held.
func (a *App) updateLocked() Update {
	u := a.update
	if u.Wait = ""; a.wanted && u.Version != "" && !u.Busy && !u.Looking {
		if u.file == 0 {
			u.Wait = "build"
		} else if !a.quietLocked() {
			u.Wait = "busy"
		}
	}
	return u
}

// UpdateNow is the button: look for a newer version and install it without any
// further question. If that is not possible yet, it happens as soon as it is.
func (a *App) UpdateNow() {
	a.mu.Lock()
	if a.update.Busy || a.update.Looking {
		a.mu.Unlock()
		return
	}
	a.update.Looking = true
	a.mu.Unlock()
	a.changed()
	a.CheckUpdate()
	a.mu.Lock()
	a.update.Looking = false
	u := a.update
	a.wanted = a.set.AutoUpdate && u.Version != "" && u.Version != a.set.SkipVersion
	if a.wanted {
		a.update.Failed = ""
	}
	now := a.wanted && u.file != 0 && a.quietLocked()
	a.mu.Unlock()
	a.changed()
	if now {
		go a.InstallUpdate()
	}
}

// lookAgain is how often to look for a version that GitHub is still building
// while the player waits for it.
const lookAgain = 90 * time.Second

// watchUpdates looks for new versions at the start and every few hours, and
// installs them once nobody would notice the restart: right after the start,
// or while the window is closed. One the player asked for does not wait for that.
func (a *App) watchUpdates() {
	began := time.Now()
	next, delay := began, time.Duration(0)
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		a.mu.Lock()
		waiting := a.wanted && a.update.file == 0 && time.Since(a.looked) > lookAgain
		a.mu.Unlock()
		if waiting || !time.Now().Before(next) {
			a.CheckUpdate()
			a.mu.Lock()
			u := a.update
			a.mu.Unlock()
			delay = 6 * time.Hour
			if u.Version != "" && u.file == 0 || u.Need != "" {
				delay = 5 * time.Minute // being built, or the player is setting it up
			}
			next = time.Now().Add(delay)
		}
		a.mu.Lock()
		u := a.update
		ok := a.set.AutoUpdate && u.Version != "" && u.Version != a.set.SkipVersion && u.file != 0 && u.Failed == "" && !u.Busy && a.quietLocked() &&
			(a.wanted || len(a.subs) == 0 && time.Since(a.shown) > 20*time.Second || len(a.subs) > 0 && time.Since(began) < 40*time.Second)
		a.mu.Unlock()
		if ok {
			a.InstallUpdate()
		}
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// InstallUpdate downloads the new version, puts it in place and restarts. The
// current version stays if anything is wrong with the new one.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	stale := a.update.Version != "" && a.update.file == 0 && !a.update.Busy
	a.mu.Unlock()
	if stale {
		a.CheckUpdate() // GitHub may have finished building it since the last look
	}
	a.mu.Lock()
	u, repo := a.update, a.set.UpdateRepo
	switch {
	case u.Version == "":
		a.mu.Unlock()
		return errors.New("there is no newer version")
	case u.Busy:
		a.mu.Unlock()
		return nil
	case u.file == 0:
		a.mu.Unlock()
		return fmt.Errorf("GitHub is still preparing version %s. Try again in a few minutes.", u.Version)
	case !a.quietLocked():
		a.mu.Unlock()
		return errors.New("close the game and let the current work finish first")
	}
	a.update.Busy, a.update.Failed = true, ""
	a.mu.Unlock()
	a.changed()
	a.Log.Printf("installing version %s", u.Version)
	err := a.install(repo, u)
	if err != nil {
		a.Log.Printf("installing version %s failed: %v", u.Version, err)
	}
	a.mu.Lock()
	a.update.Busy = false
	if err != nil && !errors.Is(err, errNotNow) {
		a.wanted = false
		a.update.Failed = err.Error()
	}
	a.mu.Unlock()
	a.changed()
	return err
}

var errNotNow = errors.New("the game was started, so the update waits")

func (a *App) install(repo string, u Update) error {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Minute)
	defer cancel()
	b, err := fetch(ctx, fmt.Sprintf("%s/releases/assets/%d", repo, u.file), "application/octet-stream", maxPackage)
	if err != nil {
		return err
	}
	files, err := unpack(b, u.size, u.hash)
	if err != nil {
		return err
	}
	fresh, err := stage(ctx, exe, u.Version, files)
	if err != nil {
		return err
	}
	a.mu.Lock()
	quiet := a.quietLocked() && a.Restart != nil
	if quiet {
		a.starting = true // from here on no recording may begin in this copy
		err = swap(exe, fresh)
		a.starting = err == nil
	}
	open := len(a.subs) > 0
	a.mu.Unlock()
	if !quiet {
		os.Remove(fresh)
		return errNotNow
	}
	if err != nil {
		return err
	}
	a.keepPrevious()
	a.Restart(exe, open)
	return nil
}

// unpack checks a downloaded package and takes out the files the app needs.
func unpack(b []byte, size int64, hash string) (map[string][]byte, error) {
	sum := sha256.Sum256(b)
	if int64(len(b)) != size || hex.EncodeToString(sum[:]) != strings.ToLower(hash) {
		return nil, errors.New("The download was damaged. It will not be used.")
	}
	z, err := zip.NewReader(bytes.NewReader(b), size)
	if err != nil {
		return nil, errors.New("The download is not a Hunt Recorder package.")
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		name := path.Base(f.Name)
		if name != programFile && name != "LICENSES.txt" && name != "LICENSE.txt" && name != "Read me.txt" || strings.Count(f.Name, "/") > 1 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		files[name], err = readAll(r, maxPackage)
		r.Close()
		if err != nil {
			return nil, err
		}
	}
	if len(files[programFile]) == 0 || len(files["LICENSES.txt"]) == 0 {
		return nil, errors.New("The download is not a Hunt Recorder package.")
	}
	return files, nil
}

const programFile = "HuntRecorder.exe"

// stage writes the new program next to the current one and lets it say its
// version, which shows that it is whole and that Windows lets it run.
func stage(ctx context.Context, exe, version string, files map[string][]byte) (string, error) {
	dir := filepath.Dir(exe)
	fresh := strings.TrimSuffix(exe, ".exe") + ".new.exe"
	if err := os.WriteFile(fresh, files[programFile], 0o755); err != nil {
		os.Remove(fresh)
		return "", fmt.Errorf("The app's folder cannot be changed: %v", err)
	}
	got, err := askVersion(ctx, fresh)
	if err != nil {
		os.Remove(fresh)
		return "", fmt.Errorf("Windows would not run the new version, so this one stays: %v", err)
	}
	if got != version {
		os.Remove(fresh)
		return "", fmt.Errorf("The package holds version %q instead of %s, so this one stays.", got, version)
	}
	for _, n := range []string{"LICENSES.txt", "LICENSE.txt", "Read me.txt"} {
		if len(files[n]) > 0 {
			if err := os.WriteFile(filepath.Join(dir, n), files[n], 0o644); err != nil {
				os.Remove(fresh)
				return "", err
			}
		}
	}
	return fresh, nil
}

// askVersion lets a program say which version it is.
func askVersion(ctx context.Context, exe string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	ffmpeg.Prepare(cmd, false)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func oldName(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".old.exe" }

// swap puts the new program in place. Windows allows a running program to be
// renamed but not overwritten.
func swap(exe, fresh string) error {
	old := oldName(exe)
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(fresh)
		return fmt.Errorf("The app could not be replaced: %v", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		back := os.Rename(old, exe)
		os.Remove(fresh)
		return errors.Join(fmt.Errorf("The app could not be replaced: %v", err), back)
	}
	return nil
}

// Showing notes that the window is about to open. It takes a moment to connect,
// and an update in that time would leave it behind with nobody to talk to.
func (a *App) Showing() {
	a.mu.Lock()
	a.shown = time.Now()
	due := time.Since(a.looked) > 10*time.Minute
	a.mu.Unlock()
	if due {
		go a.CheckUpdate() // so nobody has to press a button or wait for the next look
	}
}

// promptSyncLocked gates both the in-app banner and the upgrade notification.
func (a *App) promptSyncLocked() bool {
	s := a.set
	return s.SyncReminder && s.SetupDone && s.Sound && !s.ManualSoundSync && s.SoundOffsetMs == 0 &&
		s.Calibration == nil && a.tools != nil && a.quietLocked() && !a.update.Busy && !a.wanted
}

// Updated runs in a new version after it has taken over.
func (a *App) Updated() {
	a.Log.Printf("updated to version %s", Version)
	time.Sleep(3 * time.Second) // until the icon next to the clock is there
	a.mu.Lock()
	prompt := a.promptSyncLocked() && (a.update.Back == "" || newer("1.9.0", a.update.Back))
	a.mu.Unlock()
	message := "You now have version " + Version + "."
	if prompt {
		message = "Open Hunt Recorder and run the five-second sound test before your next hunt."
	}
	a.notify("Hunt Recorder was updated", message)
}

// previous says which version the program next to this one is.
type previous struct{ Version string }

func (a *App) previousFile() string { return filepath.Join(a.Data, "previous.json") }

// keepPrevious notes that this version is the one to go back to.
func (a *App) keepPrevious() {
	if err := library.WriteJSON(a.previousFile(), previous{Version}); err != nil {
		a.Log.Printf("previous version: %v", err)
	}
}

// findPrevious looks whether there is a version to go back to.
func (a *App) findPrevious() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	old := oldName(exe)
	if _, err := os.Stat(old); err != nil {
		return
	}
	var p previous
	if b, err := os.ReadFile(a.previousFile()); err != nil || json.Unmarshal(b, &p) != nil || p.Version == "" {
		// Left by a version that did not write it down. Every version that can
		// update itself answers this question.
		if p.Version, err = askVersion(a.ctx, old); err != nil {
			a.Log.Printf("previous version: %v", err)
			return
		}
		library.WriteJSON(a.previousFile(), p)
	}
	if p.Version == Version {
		return
	}
	a.mu.Lock()
	a.update.Back = p.Version
	a.mu.Unlock()
	a.changed()
}

// GoBack returns to the version before this one and stays there until there is
// something newer than this one.
func (a *App) GoBack() error {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	to, busy, quiet := a.update.Back, a.update.Busy, a.quietLocked()
	a.mu.Unlock()
	if to == "" {
		return errors.New("there is no earlier version to go back to")
	}
	if busy || !quiet {
		return errors.New("close the game and let the current work finish first")
	}
	b, err := os.ReadFile(oldName(exe))
	if err != nil {
		return err
	}
	fresh, err := stage(a.ctx, exe, to, map[string][]byte{programFile: b})
	if err != nil {
		return err
	}
	a.mu.Lock()
	if !a.quietLocked() || a.Restart == nil {
		a.mu.Unlock()
		os.Remove(fresh)
		return errNotNow
	}
	set := a.set
	a.set.SkipVersion = Version
	if newer("1.5.0", to) {
		a.set.AutoUpdate = false // it would not know what to skip and come straight back
	}
	err = a.set.Save(a.Data)
	if err == nil {
		a.starting = true
		if err = swap(exe, fresh); err != nil {
			a.starting, a.set = false, set
			a.set.Save(a.Data)
		}
	}
	open := len(a.subs) > 0
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.Log.Printf("going back to version %s", to)
	a.keepPrevious()
	a.Restart(exe, open)
	return nil
}
