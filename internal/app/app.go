// Package app ties everything together: it watches for the game, runs
// recordings, queues their analysis and answers the user interface.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"huntrecorder/internal/audio"
	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/games"
	"huntrecorder/internal/i18n"
	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/recorder"
)

// Version is shown in the app and in diagnostics.
const Version = "1.9.7"

// App is the running program.
type App struct {
	Data string // settings, logs, FFmpeg
	Log  *Logger

	// Immutable once published, guarded by mu.
	challenge        *Challenge
	challengeHistory []ChallengeResult

	// Restart quits and starts exe instead, with its window if open is set.
	Restart func(exe string, open bool)

	mu       sync.Mutex
	set      library.Settings
	store    *library.Store
	tools    *ffmpeg.Tools
	toolErr  string
	game     *running
	rec      *live
	starting bool
	paused   bool   // automatic recording paused from the tray
	skipPID  uint32 // the player stopped this game's recording by hand
	fails    int
	retryAt  time.Time
	still    time.Time // since when the game shows no moving picture, for example while it loads
	stills   int       // tries in that time
	problem  string    // last recording problem, shown until the next success
	setup    SetupState
	jobs     map[string]*job
	order    []string
	wake     chan struct{}
	update   Update
	shown    time.Time    // when the window was last asked for
	looked   time.Time    // when GitHub was last asked for a new version
	wanted   bool         // the player pressed the button, so the update need not wait for the window to close
	clips    atomic.Int32 // clips being written
	keeping  sync.Mutex   // held while a hunt is saved on request
	sweeping sync.Mutex   // deleting videos that were replaced
	naming   sync.Mutex   // held while a clip is given its file name
	tidyNow  atomic.Bool  // the player just changed how long videos are kept
	subs     map[chan string]struct{}
	ocr      OCRState
	quit     context.CancelFunc
	ctx      context.Context
	version  int64
}

type running struct {
	pid    uint32
	exe    string
	match  games.Match
	win    platform.Window
	stable int
	seen   string // the state of its window, as last written to the log
	hidden bool   // minimised, so Windows gives no picture of it
}

type live struct {
	driveFree       *uint64
	stopping        bool
	sound, gameOnly bool
	id              string
	r               *recorder.Recording
	src             [4]int // see source
	manual          bool
	peak            float64
	heard           time.Time
	warned          bool
}

// SetupState reports on first-run setup.
type SetupState struct {
	Comparing bool        `json:"comparing,omitempty"`
	Automatic bool        `json:"automatic,omitempty"`
	Verifying bool        `json:"verifying,omitempty"`
	Busy      string      `json:"busy"` // downloading, checking, testing or ""
	Done      int64       `json:"done"`
	Total     int64       `json:"total"`
	Error     string      `json:"error"`
	Test      *TestResult `json:"test"`
}

// TestResult is the outcome of a short trial recording.
type TestResult struct {
	OtherPipeline      string  `json:"otherPipeline,omitempty"`
	OtherFPS           float64 `json:"otherFps,omitempty"`
	Automatic          bool    `json:"automatic,omitempty"`
	Encoder            string  `json:"encoder,omitempty"`
	Verified           bool    `json:"verified,omitempty"`
	VerificationFailed bool    `json:"verificationFailed,omitempty"`
	SoundCalibrated    bool    `json:"soundCalibrated,omitempty"`
	SoundLeadMs        *int    `json:"soundLeadMs,omitempty"`
	OK                 bool    `json:"ok"`
	Pipeline           string  `json:"pipeline"`
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	FPS                float64 `json:"fps"`
	Peak               float64 `json:"peak"`
	Error              string  `json:"error"`
	Made               int64   `json:"made"`
}

// OCRState says whether quest names can be read.
type OCRState struct {
	Checked bool   `json:"checked"`
	Engine  string `json:"engine"`
	Ready   bool   `json:"ready"`
	Message string `json:"message"`
}

// New loads settings and the library.
func New() (*App, error) {
	data := platform.DataDir()
	if err := os.MkdirAll(data, 0o755); err != nil {
		return nil, err
	}
	a := &App{Data: data, Log: OpenLog(filepath.Join(data, "app.log")), jobs: map[string]*job{}, wake: make(chan struct{}, 1), subs: map[chan string]struct{}{}}
	a.ctx, a.quit = context.WithCancel(context.Background())
	a.loadChallenge()
	def := filepath.Join(platform.VideosDir(), "Hunt Recorder")
	_, err := os.Stat(filepath.Join(data, "settings.json"))
	a.set = library.LoadSettings(data, def)
	if errors.Is(err, os.ErrNotExist) {
		if a.set.Language = platform.UILanguage(); a.set.Language == "" {
			a.set.Language = "zh-Hant"
		}
	}
	a.useLanguage()
	if a.store, err = library.Open(a.set.Folder, a.set.Older, data); err != nil {
		// The chosen drive may be unplugged. Fall back rather than not start.
		a.Log.Printf("recordings folder unavailable: %v", err)
		a.problem = err.Error()
		if a.store, err = library.Open(def, a.set.Older, data); err != nil {
			return nil, err
		}
	}
	a.Log.Printf("Hunt Recorder %s on %s", Version, platform.OSName())
	return a, nil
}

// Run does the background work until Shutdown.
func (a *App) Run() {
	a.findTools()
	go a.recover(a.store.All()) // snapshot before a new recording can start
	a.applyHotkeys()
	go a.checkOCR()
	go a.worker()
	go a.watchUpdates()
	go a.findPrevious()
	go a.dailyBackup()
	go a.sweep()
	t := time.NewTicker(1500 * time.Millisecond)
	defer t.Stop()
	for {
		a.tick()
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Shutdown finishes any recording and stops background work.
func (a *App) Shutdown() {
	a.StopRecording(false)
	a.quit()
}

func (a *App) binDir() string { return filepath.Join(a.Data, "bin") }

func (a *App) findTools() {
	t, err := ffmpeg.Find(a.ctx, a.binDir())
	a.mu.Lock()
	a.tools, a.toolErr = t, ""
	if err != nil {
		a.toolErr = err.Error()
	}
	known := len(a.set.Encoders) > 0
	a.mu.Unlock()
	if err != nil {
		a.Log.Printf("FFmpeg: %v", err)
		a.changed()
		return
	}
	if runtime.GOOS != "windows" {
		t.Filters["x11grab-test"] = true // development: record an X display instead
	}
	a.Log.Printf("FFmpeg %s at %s (window capture %v, screen capture %v)", t.Version, t.FFmpeg, t.Filters["gfxcapture"], t.Filters["ddagrab"])
	if !known {
		enc := recorder.TestEncoders(a.ctx, t)
		a.Log.Printf("working encoders: %v", enc)
		a.mu.Lock()
		a.set.Encoders = enc
		a.set.Save(a.Data)
		a.mu.Unlock()
	}
	a.changed()
}

// recover finishes sessions that were cut short by a crash or power loss.
func (a *App) recover(sessions []*library.Session) {
	for _, s := range sessions {
		a.mu.Lock()
		live := a.rec != nil && a.rec.id == s.ID
		a.mu.Unlock()
		if live {
			continue
		}
		if doubtful(s) {
			a.Log.Printf("analysing %s again with better rules", s.Dir)
			a.Enqueue(s.ID, false)
			continue
		}
		switch s.State {
		case library.StateRecording:
			if s.Source == "imported" { // the app closed just as it was added; the video is the player's own
				if s.File == "" {
					a.store.Forget(s.ID)
					clearFolder(s.Dir)
				} else {
					a.Enqueue(s.ID, false)
				}
				continue
			}
			a.Log.Printf("recovering %s", s.Dir)
			a.finish(s.ID, true, false)
		case library.StateAnalysing:
			a.Enqueue(s.ID, false)
		}
	}
}

// tick looks for the game and reacts to it starting or closing.
func (a *App) tick() {
	procs, err := platform.Processes()
	if err != nil {
		return
	}
	a.mu.Lock()
	extra := a.set.ExtraGames
	cur := a.game
	a.mu.Unlock()
	var found *platform.Process
	for i := range procs {
		if games.Candidate(procs[i].Exe, extra) && (found == nil || (cur != nil && procs[i].PID == cur.pid)) {
			found = &procs[i]
		}
	}
	if found == nil {
		if cur != nil {
			a.Log.Printf("%s closed", cur.match.Name)
			a.mu.Lock()
			a.game, a.skipPID, a.fails, a.retryAt = nil, 0, 0, time.Time{}
			a.moving()
			a.mu.Unlock()
			a.StopRecording(false)
			a.nudge()
			a.changed()
		}
		return
	}
	if cur == nil || cur.pid != found.PID {
		app, steam := platform.SteamGame(games.Known())
		cur = &running{pid: found.PID, exe: found.Exe, match: games.Identify(found.Exe, app, steam)}
		a.Log.Printf("%s started (process %d, Steam app %q)", cur.match.Name, cur.pid, cur.match.App)
		a.mu.Lock()
		a.game, a.fails, a.retryAt = cur, 0, time.Time{}
		a.moving()
		a.mu.Unlock()
		a.changed()
	}
	win, ok := platform.GameWindow(cur.pid)
	a.mu.Lock()
	if ok && !win.Minimized && win.W >= 640 && win.H >= 360 {
		if win.Handle == cur.win.Handle && win.W == cur.win.W && win.H == cur.win.H {
			cur.stable++
		} else {
			cur.stable = 0
		}
		cur.win = win
	} else {
		cur.stable = 0
	}
	flip := cur.hidden != (ok && win.Minimized)
	cur.hidden = ok && win.Minimized
	if cur.hidden {
		a.moving() // nobody can record it now, and that is no fault
	}
	l := a.rec
	ready := cur.stable >= 1 && a.set.SetupDone && a.setup.Busy == "" && a.set.Auto && !a.paused && a.skipPID != cur.pid && !a.starting && l == nil && a.tools != nil && time.Now().After(a.retryAt)
	a.mu.Unlock()
	if flip {
		a.changed()
	}
	state := fmt.Sprintf("%dx%d", win.W, win.H)
	if !ok {
		state = "not there yet"
	} else if win.Minimized {
		state = "minimised"
	}
	if state != cur.seen {
		cur.seen = state
		a.Log.Printf("game window: %s", state)
	}
	if l != nil {
		a.supervise(l, cur)
		return
	}
	if ready {
		a.startRecording(cur, false)
	}
}

// supervise checks on a recording in progress.
func (a *App) supervise(l *live, g *running) {
	select {
	case <-l.r.Done():
		a.mu.Lock()
		stopping := l.stopping || a.rec != l
		a.mu.Unlock()
		if stopping {
			return
		}
		a.Log.Printf("recording ended by itself:\n%s", l.r.Log())
		short := l.r.Elapsed() < 25*time.Second
		a.endLive(l, true, false)
		a.mu.Lock()
		if short {
			a.fails++
			a.retryAt = time.Now().Add(time.Duration(a.fails*a.fails) * 5 * time.Second)
			if a.fails >= 4 {
				a.retryAt = time.Now().Add(2 * time.Minute)
				a.problem = "Recording keeps stopping. Open Settings and run a test recording."
			}
		}
		a.mu.Unlock()
		return
	default:
	}
	if g.stable >= 2 && l.src != source(g.win, l.r.Pipeline) {
		a.Log.Printf("the picture changed to %dx%d; starting a new file", g.win.W, g.win.H)
		a.StopRecording(false)
		return
	}
	if g.win.Handle != 0 && !platform.WindowAlive(g.win.Handle) {
		a.Log.Printf("game window was replaced; starting a new file")
		a.StopRecording(false)
		return
	}
	for i, p := range l.r.Levels() {
		if i == 0 {
			a.mu.Lock()
			l.peak = p
			if p > 0.004 {
				l.heard = time.Now()
			}
			silent := l.sound && !l.warned && time.Since(l.heard) > 90*time.Second && l.r.Elapsed() > 90*time.Second
			if silent {
				l.warned = true
			}
			a.mu.Unlock()
			if silent {
				tip := "Pick the right output under Settings > Sound."
				if l.gameOnly {
					tip = "Turn off \"Record only the game\" in Settings to record all sound instead."
				}
				a.notify("No game sound is being recorded", tip)
			}
		}
	}
	a.mu.Lock()
	limit := uint64(a.set.MinFreeGB) << 30
	folder := a.store.Root
	a.mu.Unlock()
	free, spaceErr := platform.FreeSpace(folder)
	a.mu.Lock()
	l.driveFree = nil
	if spaceErr == nil {
		l.driveFree = &free
	}
	a.mu.Unlock()
	if spaceErr == nil && free < limit {
		a.Log.Printf("only %d MB free; stopping", free>>20)
		a.mu.Lock()
		a.skipPID = g.pid
		a.problem = fmt.Sprintf("Recording stopped because less than %d GB is free on the recordings drive.", a.set.MinFreeGB)
		a.mu.Unlock()
		a.StopRecording(true)
		a.notify("Recording stopped: the drive is almost full", folder)
	}
	a.changedLight()
}

// source is what a recording depends on: when it changes, for example because
// the player picks another resolution, the picture no longer fits the file.
func source(w platform.Window, p recorder.Pipeline) [4]int {
	if p.Capture == recorder.CaptureScreen {
		return [4]int{w.MonAdapter, w.Monitor, w.MonW, w.MonH}
	}
	return [4]int{0, 0, w.W, w.H}
}

// sources picks what to listen to. pid is the program being recorded. If its
// own sound cannot be had, the recording stays silent instead of quietly
// taking in voice chat.
func sources(set library.Settings, pid uint32, p recorder.Pipeline) (src []audio.Source, gains []float64) {
	if set.Sound {
		s := audio.GameSound(set.SoundDevice)
		if set.GameOnly {
			s = audio.GameOnly(pid)
		}
		src, gains = append(src, audio.WithOffset(s, set.SoundDelay(p))), append(gains, 1)
	}
	if set.Mic {
		src, gains = append(src, audio.Microphone(set.MicDevice)), append(gains, set.MicGain)
	}
	return
}

// ladder lists the capture methods to try, starting with the one that worked
// last time.
func (a *App) ladder(monAdapter int) []recorder.Pipeline {
	return ladderFor(a.tools, a.set, monAdapter)
}

func ladderFor(tools *ffmpeg.Tools, set library.Settings, monAdapter int) []recorder.Pipeline {
	method := set.Method
	if set.GameOnly {
		method = recorder.CaptureWindow
	}
	l := recorder.Ladder(tools, set.Encoders, platform.Adapters(), method, platform.IsWindows11(), monAdapter)
	if set.GameOnly { // never fall back to the whole screen
		l = slices.DeleteFunc(l, func(p recorder.Pipeline) bool { return p.Capture == recorder.CaptureScreen })
	}
	if p := set.Pipeline; p != nil {
		for i := range l {
			if l[i] == *p {
				l[0], l[i] = l[i], l[0]
				break
			}
		}
	}
	return l
}

// startRecording begins a new file for the running game.
func (a *App) startRecording(g *running, manual bool) error {
	a.mu.Lock()
	if a.starting || a.rec != nil {
		a.mu.Unlock()
		return nil
	}
	if a.tools == nil {
		a.mu.Unlock()
		return fmt.Errorf("FFmpeg is not set up yet")
	}
	if a.setup.Busy != "" {
		a.mu.Unlock()
		return errors.New("setup is busy")
	}
	a.starting = true
	set, tools, store, win := a.set, a.tools, a.store, g.win
	pipes := a.ladder(win.MonAdapter)
	// The method that worked last time is right. If it gets no picture, the
	// game's picture stands still, and trying others only takes time away from
	// watching for the moment it moves. Every now and then they get a turn.
	known := set.Pipeline != nil && len(pipes) > 0 && pipes[0] == *set.Pipeline
	if known && !manual && a.stills%6 != 5 {
		pipes = pipes[:1]
	}
	a.mu.Unlock()
	a.changed()
	defer func() {
		a.mu.Lock()
		a.starting = false
		a.mu.Unlock()
		a.changed()
	}()

	if err := checkSpace(store.Root, set.MinFreeGB); err != nil {
		a.fail(err.Error(), g)
		return err
	}
	s, err := store.New(g.match.ID, g.match.Name, "recorded", time.Now())
	if err != nil {
		a.fail("The recording folder cannot be written to: "+err.Error(), g)
		return err
	}
	target := recorder.Target{Window: win.Handle, W: win.W, H: win.H, Monitor: win.Monitor, MonW: win.MonW, MonH: win.MonH, Adapter: win.MonAdapter, Display: os.Getenv("WR_DISPLAY")}
	var last error
	quiet := len(pipes) > 0 // every method ran, but without a picture
	for _, p := range pipes {
		if a.ctx.Err() != nil {
			break
		}
		src, gains := sources(set, g.pid, p)
		r, err := recorder.Start(a.ctx, recorder.Config{Tools: tools, Pipeline: p, Target: target,
			Options: recorder.Options{FPS: set.FPS, Height: set.Height, Quality: set.Quality, Cursor: set.Cursor},
			Sources: src, Gains: gains, File: filepath.Join(s.Dir, "recording.mkv"), Log: a.Log.Line})
		if err != nil {
			a.Log.Printf("could not record with %v", err)
			last = err
			quiet = quiet && errors.Is(err, recorder.ErrNoPicture)
			if !platform.WindowAlive(win.Handle) && win.Handle != 0 {
				break // the game closed while trying
			}
			continue
		}
		a.mu.Lock()
		a.rec = &live{sound: set.Sound, gameOnly: set.GameOnly, id: s.ID, r: r, src: source(win, p), manual: manual, heard: time.Now()}
		a.problem = ""
		a.moving()
		if a.set.Pipeline == nil || *a.set.Pipeline != p {
			q := p
			a.set.Pipeline = &q
			a.set.Save(a.Data)
		}
		a.mu.Unlock()
		store.Update(s.ID, func(x *library.Session) error {
			x.Capture = &library.Capture{Limit: set.FPS, Sound: set.Sound, Mic: set.Mic}
			if set.Sound {
				x.Capture.OffsetMs = set.SoundDelay(p)
			}
			x.File, x.Began, x.Width, x.Height, x.Pipeline = "recording.mkv", r.Began, r.Width, r.Height, p.String()
			return nil
		})
		a.Log.Printf("recording %s at %dx%d with %s", g.match.Name, r.Width, r.Height, p)
		a.notify("Recording "+g.match.Name, fmt.Sprintf("%dx%d, %s", r.Width, r.Height, recorder.Label(p.Encoder)))
		return nil
	}
	a.discard(s)
	if last == nil {
		last = fmt.Errorf("no way of capturing was found")
	}
	if quiet && last != nil {
		return a.standsStill()
	}
	a.fail("Recording could not start. "+last.Error(), g)
	return last
}

// errStill says what the player can do about a picture that does not move.
var errStill = errors.New("The game shows no moving picture yet. Click into the game. Recording starts by itself as soon as it moves.")

// standsStill makes the next try follow at once, because the first hunt may
// begin any moment. The player only hears of it if it takes long.
func (a *App) standsStill() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.still.IsZero() {
		a.still = time.Now()
	}
	a.stills++
	a.retryAt = time.Now()
	if time.Since(a.still) > 2*time.Minute {
		a.problem = errStill.Error()
	}
	return errStill
}

// moving forgets about a still picture. The caller holds the lock.
func (a *App) moving() {
	a.still, a.stills = time.Time{}, 0
	if a.problem == errStill.Error() {
		a.problem = ""
	}
}

func (a *App) fail(msg string, g *running) {
	a.Log.Printf("%s", msg)
	a.mu.Lock()
	a.problem = msg
	a.fails++
	a.retryAt = time.Now().Add(time.Duration(a.fails) * 20 * time.Second)
	tell := a.fails == 3
	if a.fails >= 3 { // keep trying, but not so often that it disturbs the game
		a.retryAt = time.Now().Add(2 * time.Minute)
	}
	a.mu.Unlock()
	if tell {
		a.notify("Recording could not start", "It keeps trying. Open Hunt Recorder to see why.")
	}
}

// StartManual records on request, even if automatic recording is off.
func (a *App) StartManual() error {
	a.mu.Lock()
	g := a.game
	a.skipPID = 0
	a.mu.Unlock()
	if g == nil {
		return fmt.Errorf("the game is not running")
	}
	win, ok := platform.GameWindow(g.pid)
	if !ok || win.Minimized {
		return fmt.Errorf("the game window is not visible yet")
	}
	a.mu.Lock()
	g.win = win
	a.mu.Unlock()
	return a.startRecording(g, true)
}

// StopRecording ends the current file. byHand keeps automatic recording from
// starting again until the game is restarted.
func (a *App) StopRecording(byHand bool) {
	a.mu.Lock()
	l := a.rec
	if l != nil {
		l.stopping = true
	}
	if byHand && a.game != nil {
		a.skipPID = a.game.pid
	}
	a.mu.Unlock()
	if l == nil {
		return
	}
	l.r.Stop()
	a.endLive(l, false, byHand)
}

func (a *App) endLive(l *live, interrupted, byHand bool) {
	a.mu.Lock()
	if a.rec != l || (interrupted && l.stopping) {
		a.mu.Unlock()
		return
	}
	a.rec = nil
	a.mu.Unlock()
	warnings, totals := l.r.Warnings(), l.r.Totals()
	a.store.Update(l.id, func(x *library.Session) error {
		x.Warnings = append(x.Warnings, warnings...)
		if x.Capture != nil {
			x.Capture.Totals = totals
		}
		return nil
	})
	a.finish(l.id, interrupted, byHand || l.manual)
}

// finish reads the finished file's details and queues the analysis.
func (a *App) finish(id string, interrupted, byHand bool) {
	s, ok := a.store.Get(id)
	if !ok {
		return
	}
	if s.File == "" {
		s.File = "recording.mkv"
	}
	a.mu.Lock()
	tools := a.tools
	a.mu.Unlock()
	if tools == nil {
		return
	}
	video := s.Video()
	var m ffmpeg.Media
	var err error
	state := ""
	if !interrupted {
		m, err = tools.Inspect(a.ctx, video)
	}
	if interrupted || err != nil || m.Duration <= 0 {
		if st, e := os.Lstat(video); e == nil && st.Mode().IsRegular() && st.Size() == 0 && len(s.Marks) == 0 && len(s.Warnings) == 0 {
			a.discard(s)
			a.changed()
			return
		}
		m, state, err = recoverMedia(a.ctx, tools, s)
	}
	if err != nil {
		if a.ctx.Err() != nil {
			return
		}
		a.Log.Printf("recovery of %s failed: %v", video, err)
		a.store.Update(id, func(x *library.Session) error {
			x.File, x.State, x.Recovery = s.File, library.StateFailed, recoveryPending
			x.Error = "Recovery could not finish. Check the recording drive and retry."
			if st, e := os.Stat(video); e == nil {
				x.Size = st.Size()
			}
			return nil
		})
		a.changed()
		return
	}
	if state == "" && m.Duration < 15 && len(s.Marks) == 0 && len(s.Warnings) == 0 && !byHand {
		a.Log.Printf("dropping a very short automatic recording (%.1f s)", m.Duration)
		a.discard(s)
		a.changed()
		return
	}
	a.mu.Lock()
	look := a.set.Analyse
	a.mu.Unlock()
	a.store.Update(id, func(x *library.Session) error {
		x.File = s.File
		x.Duration, x.Width, x.Height, x.Size = m.Duration, m.Width, m.Height, m.Size
		x.State = library.StateReady
		x.Audio = audioStatus(m.HasAudio, nil)
		x.Recovery, x.Error = state, ""
		return nil
	})
	a.Log.Printf("saved %s (%.0f s, %d MB)", video, m.Duration, m.Size>>20)
	if look {
		a.Enqueue(id, false)
		return
	}
	a.saveMarked(id)
	a.notify("Recording saved", fmt.Sprintf("%s, %d min", s.GameName, int(m.Duration/60+0.5)))
	a.changed()
}

// discard removes a session folder the app itself just made and has no use for.
func (a *App) discard(s *library.Session) {
	a.store.Forget(s.ID)
	if s.Source == "recorded" && strings.EqualFold(filepath.Dir(filepath.Clean(s.Dir)), filepath.Clean(a.store.Root)) {
		clearFolder(s.Dir)
	}
}

var ownPicture = regexp.MustCompile(`^(result|name|scan)\d+\.png$`)

// clearFolder deletes for good what the app keeps in a recording's folder, and
// the folder if nothing else is in it. A file that is not the app's own stays.
func clearFolder(dir string) error {
	if dir == "" {
		return nil
	}
	for _, n := range []string{"recording.mkv", "recording.fixed.mkv", "look.mkv", "look.png", "timeline.json", "timeline.json.tmp", "session.json.tmp", "session.json"} {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	pics := filepath.Join(dir, "pictures")
	list, _ := os.ReadDir(pics)
	for _, f := range list {
		if ownPicture.MatchString(f.Name()) {
			os.Remove(filepath.Join(pics, f.Name()))
		}
	}
	os.Remove(pics)
	os.Remove(dir)
	return nil
}

// Bookmark marks the current moment.
func (a *App) Bookmark(label string) error {
	_, _, err := a.mark(library.Mark{Label: label})
	return err
}

// KeepHunt asks for the hunt being played, or the one just finished, to be
// saved as its own video.
func (a *App) KeepHunt() error {
	l, t, err := a.mark(library.Mark{Label: "Save this hunt", Save: true})
	if err != nil {
		return err
	}
	a.tell("Saving this hunt", "The video will be in Hunt Recorder shortly.")
	go a.keepNow(l, t)
	return nil
}

func (a *App) mark(m library.Mark) (*live, float64, error) {
	a.mu.Lock()
	l := a.rec
	a.mu.Unlock()
	if l == nil {
		return nil, 0, fmt.Errorf("nothing is being recorded")
	}
	m.T = l.r.Elapsed().Seconds()
	_, err := a.store.Update(l.id, func(x *library.Session) error {
		x.Marks = append(x.Marks, m)
		return nil
	})
	a.Log.Printf("bookmark at %.1f s, save %v", m.T, m.Save)
	a.changed()
	return l, m.T, err
}

// SetPaused turns automatic recording off until the app restarts.
func (a *App) SetPaused(p bool) {
	a.mu.Lock()
	a.paused = p
	a.mu.Unlock()
	a.changed()
}

// useLanguage shows the app in the chosen language, or the one of Windows.
func (a *App) useLanguage() string {
	l := a.set.UILanguage
	if l == "" {
		l = platform.UILanguage()
	}
	i18n.Set(l)
	return l
}

// Tell answers the save key where the player can see it during a game: in a
// small popup, because Windows holds back its notifications then.
func (a *App) Tell(title, text string) { a.tell(title, text) }

func (a *App) tell(title, text string) {
	a.mu.Lock()
	on := a.set.Popup
	a.mu.Unlock()
	if on {
		platform.Popup(title, text)
		return
	}
	a.notify(title, text)
}

func (a *App) notify(title, text string) {
	a.mu.Lock()
	on := a.set.Notify
	a.mu.Unlock()
	if on {
		platform.Notify(title, text)
	}
}

func (a *App) applyHotkeys() {
	a.mu.Lock()
	r, e1 := platform.ParseHotkey(a.set.HotRecord)
	m, e2 := platform.ParseHotkey(a.set.HotMark)
	k, e3 := platform.ParseHotkey(a.set.HotSave)
	a.mu.Unlock()
	if err := errors.Join(e1, e2, e3); err != nil {
		a.Log.Printf("hotkeys: %v", err)
	}
	platform.SetHotkeys(r, m, k)
}
