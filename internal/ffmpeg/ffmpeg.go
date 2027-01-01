// Package ffmpeg finds, installs and drives the FFmpeg command line tool, which
// does the actual capturing, encoding and decoding.
package ffmpeg

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Tools holds the paths of a working FFmpeg installation.
type Tools struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
	Version string `json:"version"`
	// Capabilities found by asking the tool itself.
	Encoders map[string]bool `json:"-"`
	Filters  map[string]bool `json:"-"`
}

// Prepare tweaks a command before it starts: no console window, and a lower
// priority for background work. The platform package fills it in.
var Prepare = func(cmd *exec.Cmd, background bool) {}

// Command builds an FFmpeg command.
func (t *Tools) Command(ctx context.Context, background bool, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, t.FFmpeg, args...)
	Prepare(cmd, background)
	return cmd
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

// Find looks in the app's own folder first, then next to the program, then on
// the PATH.
func Find(ctx context.Context, binDir string) (*Tools, error) {
	var dirs []string
	if binDir != "" {
		dirs = append(dirs, binDir)
	}
	if self, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(self))
	}
	var tried error
	for _, d := range dirs {
		f, p := filepath.Join(d, exeName("ffmpeg")), filepath.Join(d, exeName("ffprobe"))
		if fileExists(f) && fileExists(p) {
			t, err := Probe(ctx, f, p)
			if err == nil && runtime.GOOS == "windows" && !t.Filters["gfxcapture"] && !t.Filters["ddagrab"] {
				err = fmt.Errorf("FFmpeg %s in %s is too old to record games", t.Version, d)
			}
			if err == nil {
				return t, nil
			}
			tried = err
		}
	}
	f, err1 := exec.LookPath("ffmpeg")
	p, err2 := exec.LookPath("ffprobe")
	if err1 == nil && err2 == nil {
		t, err := Probe(ctx, f, p)
		// One that happens to be on this PC is only used if it is recent enough
		// to capture a single window. Otherwise the app gets its own.
		if err == nil && (runtime.GOOS != "windows" || t.Filters["gfxcapture"]) {
			return t, nil
		}
		if err != nil {
			tried = err
		}
	}
	if tried != nil {
		return nil, tried
	}
	return nil, errors.New("FFmpeg is not installed yet")
}

func fileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

// Probe checks that the tools run and lists what they can do.
func Probe(ctx context.Context, ff, probe string) (*Tools, error) {
	t := &Tools{FFmpeg: ff, FFprobe: probe, Encoders: map[string]bool{}, Filters: map[string]bool{}}
	run := func(args ...string) (string, error) {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := t.Command(c, false, args...)
		out, err := cmd.Output()
		return string(out), err
	}
	v, err := run("-hide_banner", "-version")
	if err != nil {
		return nil, fmt.Errorf("FFmpeg at %s does not start: %w", ff, err)
	}
	if f := strings.Fields(v); len(f) > 2 {
		t.Version = f[2]
		if n := regexp.MustCompile(`^n?(\d+(\.\d+)+)`).FindStringSubmatch(f[2]); n != nil {
			t.Version = n[1]
		}
	}
	enc, _ := run("-hide_banner", "-encoders")
	for _, l := range strings.Split(enc, "\n") {
		if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(f[0], "V") {
			t.Encoders[f[1]] = true
		}
	}
	fl, _ := run("-hide_banner", "-filters")
	for _, l := range strings.Split(fl, "\n") {
		if f := strings.Fields(l); len(f) > 2 && strings.Contains(f[2], "->") {
			t.Filters[f[1]] = true
		}
	}
	return t, nil
}

// stallTime is how long a download may stand still before it is given up.
var stallTime = 45 * time.Second

// Web fetches files over an encrypted connection and does not follow a server
// that sends it on to one that is not.
var Web = &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
		return errors.New("the server led to an address without encryption")
	}
	return nil
}}

// DownloadURL is the Windows build linked from ffmpeg.org's download page.
var DownloadURL = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

// Install downloads FFmpeg, checks it against the published SHA-256 and unpacks
// the two programs the app needs into binDir.
func Install(ctx context.Context, binDir string, progress func(done, total int64)) error {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	want, err := fetchSum(ctx, DownloadURL+".sha256")
	if err != nil {
		return fmt.Errorf("The download site could not be reached. Check the internet connection and try again. (%w)", err)
	}
	tmp, err := os.CreateTemp(binDir, "ffmpeg-*.zip.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(stallTime, cancel)
	defer stalled.Stop()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, DownloadURL, nil)
	req.Header.Set("User-Agent", "HuntRecorder/1.0")
	res, err := Web.Do(req)
	if err != nil {
		return fmt.Errorf("The download did not start. Try again in a few minutes. (%w)", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("The download did not start. Try again in a few minutes. (%s)", res.Status)
	}
	h := sha256.New()
	pr := &progressReader{r: res.Body, total: res.ContentLength, fn: progress, alive: func() { stalled.Reset(stallTime) }}
	n, err := io.Copy(io.MultiWriter(tmp, h), pr)
	if err != nil && ctx.Err() != nil {
		return errors.New("The download stopped. Check the internet connection and try again")
	}
	if err != nil {
		return fmt.Errorf("The download was interrupted. Try again. (%w)", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return errors.New("The downloaded file does not match its published checksum, so it was discarded. Try again in a few minutes")
	}
	zr, err := zip.NewReader(tmp, n)
	if err != nil {
		return err
	}
	need := map[string]bool{"ffmpeg.exe": true, "ffprobe.exe": true}
	for _, f := range zr.File {
		base := strings.ToLower(filepath.Base(filepath.FromSlash(f.Name)))
		if !need[base] || f.FileInfo().IsDir() {
			continue
		}
		if err := unzipOne(f, filepath.Join(binDir, base)); err != nil {
			return err
		}
		delete(need, base)
	}
	if len(need) > 0 {
		return errors.New("the download did not contain ffmpeg.exe and ffprobe.exe")
	}
	return nil
}

func unzipOne(f *zip.File, dst string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(dst + ".new")
	if err != nil {
		return err
	}
	if _, err = io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	os.Remove(dst)
	return os.Rename(dst+".new", dst)
}

var sumRe = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

func fetchSum(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, stallTime)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "HuntRecorder/1.0")
	res, err := Web.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the server answered %s", res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 4096))
	if err != nil {
		return "", err
	}
	s := sumRe.FindString(string(b))
	if s == "" {
		return "", errors.New("no checksum in the reply")
	}
	return s, nil
}

type progressReader struct {
	r           io.Reader
	done, total int64
	last        time.Time
	fn          func(done, total int64)
	alive       func() // called whenever data arrives
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if n > 0 && p.alive != nil {
		p.alive()
	}
	if p.fn != nil && (time.Since(p.last) > 150*time.Millisecond || err != nil) {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return n, err
}

// Media describes a video file.
type Media struct {
	Width, Height int
	FPS           float64
	Duration      float64
	Size          int64
	Codec         string
	HasAudio      bool
}

// Inspect reads a video file's properties.
func (t *Tools) Inspect(ctx context.Context, path string) (Media, error) {
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, t.FFprobe, "-v", "error", "-show_entries",
		"stream=codec_type,codec_name,width,height,avg_frame_rate,duration:format=duration,size", "-of", "json", path)
	Prepare(cmd, false)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return Media{}, fmt.Errorf("cannot read %s: %s", filepath.Base(path), firstLine(errb.String()))
	}
	var j struct {
		Streams []struct {
			Type string `json:"codec_type"`
			Name string `json:"codec_name"`
			W    int    `json:"width"`
			H    int    `json:"height"`
			Rate string `json:"avg_frame_rate"`
			Dur  string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Dur  string `json:"duration"`
			Size string `json:"size"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		return Media{}, err
	}
	m := Media{}
	m.Duration, _ = strconv.ParseFloat(j.Format.Dur, 64)
	m.Size, _ = strconv.ParseInt(j.Format.Size, 10, 64)
	for _, s := range j.Streams {
		if s.Type == "audio" {
			m.HasAudio = true
		}
		if s.Type == "video" && m.Width == 0 && s.Name != "mjpeg" && s.Name != "png" {
			m.Width, m.Height, m.Codec = s.W, s.H, s.Name
			m.FPS = ratio(s.Rate)
			if m.Duration == 0 {
				m.Duration, _ = strconv.ParseFloat(s.Dur, 64)
			}
		}
	}
	if m.Width == 0 || m.Height == 0 {
		return m, fmt.Errorf("%s has no video in it", filepath.Base(path))
	}
	return m, nil
}

func ratio(s string) float64 {
	a, b, ok := strings.Cut(s, "/")
	x, _ := strconv.ParseFloat(a, 64)
	if !ok {
		return x
	}
	y, _ := strconv.ParseFloat(b, 64)
	if y == 0 {
		return 0
	}
	return x / y
}

// KeyframeGap measures how far a moving picture can get from its last
// keyframe. A loading pause immediately followed by a keyframe has no
// pictures to recover by decoding the whole file.
func (t *Tools) KeyframeGap(ctx context.Context, path string) float64 {
	var scan keySpacing
	t.packets(ctx, path, scan.observe)
	return scan.gap
}

type keySpacing struct {
	key, latest, gap float64
	started          bool
}

func (s *keySpacing) observe(pts float64, key bool) {
	if s.started && pts > s.latest {
		// Still count gaps containing interframes, including a long final
		// group with no following keyframe.
		if !key || pts-s.latest < 0.25 {
			s.gap = max(s.gap, pts-s.key)
		}
	}
	if !s.started || key {
		s.key, s.started = pts, true
	}
	s.latest = max(s.latest, pts)
}

// Pace is the number of pictures per second near the start of a file.
func (t *Tools) Pace(ctx context.Context, path string) float64 {
	n, lo, hi := 0, math.Inf(1), math.Inf(-1)
	t.packets(ctx, path, func(p float64, _ bool) { n, lo, hi = n+1, min(lo, p), max(hi, p) })
	if n < 2 || hi <= lo {
		return 0
	}
	return float64(n-1) / (hi - lo)
}

// packets visits the pictures in the first 40 seconds of a file.
func (t *Tools) packets(ctx context.Context, path string, fn func(pts float64, key bool)) {
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, t.FFprobe, "-v", "error", "-select_streams", "v:0", "-read_intervals", "%+40",
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path)
	Prepare(cmd, true)
	out, err := cmd.Output()
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Split(strings.TrimSpace(l), ",")
		if len(f) < 2 {
			continue
		}
		p, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			continue
		}
		fn(p, strings.HasPrefix(f[1], "K"))
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// Tail keeps the last lines a tool printed, for error messages and the log.
type Tail struct {
	lines []string
	max   int
}

// Scan reads r to the end, passing each line to fn as well.
func (t *Tail) Scan(r io.Reader, fn func(string)) {
	if t.max == 0 {
		t.max = 40
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	sc.Split(scanAnyLine)
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), " \r")
		if l == "" {
			continue
		}
		t.lines = append(t.lines, l)
		if len(t.lines) > t.max {
			t.lines = t.lines[1:]
		}
		if fn != nil {
			fn(l)
		}
	}
	io.Copy(io.Discard, r)
}

func (t *Tail) String() string { return strings.Join(t.lines, "\n") }

func scanAnyLine(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
