package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"huntrecorder/internal/platform"
)

// Update is what is known about newer versions. The app only tells the player
// and opens the page: it does not replace itself, because an unsigned program
// that downloads and swaps programs is what malware looks like.
type Update struct {
	Checked bool   `json:"checked"`
	Version string `json:"version"` // newer version, or ""
	URL     string `json:"url"`
	Error   string `json:"error"`
}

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
	repo := a.set.UpdateRepo
	a.mu.Unlock()
	u := Update{}
	if repo != "" {
		u = lookUp(a.ctx, repo)
		if u.Error != "" {
			a.Log.Printf("update check: %s", u.Error)
		}
	}
	a.mu.Lock()
	fresh := u.Version != "" && u.Version != a.update.Version
	a.update = u
	a.mu.Unlock()
	if fresh {
		a.notify("Hunt Recorder "+u.Version+" is available", "Open the app to download it.")
	}
	a.changed()
}

func lookUp(ctx context.Context, repo string) Update {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI+repo+"/releases/latest", nil)
	req.Header.Set("User-Agent", "HuntRecorder/"+Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Update{Error: "GitHub could not be reached."}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return Update{Error: "No public release was found there."}
	}
	if res.StatusCode != http.StatusOK {
		return Update{Error: fmt.Sprintf("GitHub answered %s.", res.Status)}
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&r) != nil || r.Tag == "" {
		return Update{Error: "GitHub's answer could not be read."}
	}
	u := Update{Checked: true}
	if newer(r.Tag, Version) {
		// The address is put together here, never taken from the answer.
		u.Version, u.URL = strings.TrimPrefix(r.Tag, "v"), "https://github.com/"+repo+"/releases/latest"
	}
	return u
}

// OpenUpdate shows the download page in the browser.
func (a *App) OpenUpdate() error {
	a.mu.Lock()
	url := a.update.URL
	a.mu.Unlock()
	if url == "" {
		return errors.New("there is no newer version")
	}
	return platform.OpenLink(url)
}

func (a *App) watchUpdates() {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		a.CheckUpdate()
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}
