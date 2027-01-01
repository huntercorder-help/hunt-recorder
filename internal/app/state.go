package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/audio"
	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
	"huntrecorder/internal/monsters"
	"huntrecorder/internal/ocr"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/recorder"
)

// Status is the quickly changing part of what the interface shows.
type Status struct {
	Mode     string  `json:"mode"` // recording, starting, hidden, game, waiting, paused, setup
	Game     string  `json:"game"`
	Session  string  `json:"session"`
	Elapsed  float64 `json:"elapsed"`
	FPS      float64 `json:"fps"`
	NoFrames bool    `json:"noFrames,omitempty"`
	Bytes    int64   `json:"bytes"`
	Level    float64 `json:"level"`
	Marks    int     `json:"marks"`
	Problem  string  `json:"problem"`
	Paused   bool    `json:"paused"`
	Skipped  bool    `json:"skipped"` // this game session was stopped by hand
	Jobs     []Job   `json:"jobs"`
	Pipeline string  `json:"pipeline"`

	PromptSync bool       `json:"promptSync,omitempty"`
	Setup      SetupState `json:"setup"`
}

// Job is the public view of a queued analysis.
type Job struct {
	ID     string  `json:"id"`
	Stage  string  `json:"stage"`
	Frac   float64 `json:"frac"`
	Active bool    `json:"active"`
}

// State is everything the interface needs.
type State struct {
	ChallengeHistory []ChallengeResult       `json:"challengeHistory,omitempty"`
	Challenge        *ChallengeView          `json:"challenge"`
	Version          string                  `json:"version"`
	Status           Status                  `json:"status"`
	Settings         library.Settings        `json:"settings"`
	Sessions         []*library.Session      `json:"sessions"`
	Quests           []QuestView             `json:"quests"`
	Tools            ToolsView               `json:"tools"`
	OCR              OCRState                `json:"ocr"`
	FreeBytes        uint64                  `json:"freeBytes"`
	Folder           string                  `json:"folder"`
	Monsters         []monsters.Monster      `json:"monsters"`
	AutoStart        platform.AutoStartState `json:"autoStart"`
	Languages        [][2]string             `json:"languages"`
	Lang             string                  `json:"lang"` // what the app is shown in
	Encoders         []string                `json:"encoderLabels"`
	Update           Update                  `json:"update"`
}

// QuestView is a quest without its fingerprints.
type QuestView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Monster string `json:"monster"`
	Rank    string `json:"rank"`
	Stars   int    `json:"stars"`
	Named   bool   `json:"named"`
}

// ToolsView describes the FFmpeg installation.
type ToolsView struct {
	Ready   bool   `json:"ready"`
	Version string `json:"version"`
	Window  bool   `json:"window"` // can capture just the game window
	Error   string `json:"error"`
}

// Status returns the live status.
func (a *App) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := Status{PromptSync: a.promptSyncLocked(), Mode: "waiting", Problem: a.problem, Paused: a.paused, Jobs: []Job{}, Setup: a.setup}
	if a.game != nil {
		s.Game, s.Mode = a.game.match.Name, "game"
		s.Skipped = a.skipPID == a.game.pid
	}
	if a.paused || !a.set.Auto {
		if s.Mode == "waiting" {
			s.Mode = "paused"
		}
	}
	if a.tools == nil {
		s.Mode = "setup"
	}
	if a.starting || a.game != nil && !a.still.IsZero() && a.set.Auto && !a.paused && !s.Skipped {
		s.Mode = "starting"
	}
	if s.Mode == "game" && a.game.hidden && a.set.Auto && !a.paused && !s.Skipped {
		s.Mode = "hidden"
	}
	if l := a.rec; l != nil {
		s.Mode, s.Session, s.Pipeline = "recording", l.id, l.r.Pipeline.String()
		s.Elapsed = l.r.Elapsed().Seconds()
		_, b, stalled := l.r.Stats()
		s.Bytes, s.NoFrames = b, stalled >= 3*time.Second
		if !s.NoFrames {
			s.FPS = l.r.RecentFPS()
		}
		s.Level = l.peak
		if x, ok := a.store.Get(l.id); ok {
			s.Marks = len(x.Marks)
		}
	}
	for _, id := range a.order {
		j := a.jobs[id]
		s.Jobs = append(s.Jobs, Job{ID: id, Stage: j.Stage, Frac: j.Frac, Active: j.active})
	}
	return s
}

// State returns everything.
func (a *App) State() State {
	st := State{Version: Version, Status: a.Status(), Sessions: a.store.All(), Monsters: monsters.List, Quests: []QuestView{}, Folder: a.store.Root, AutoStart: platform.AutoStart()}
	for _, s := range st.Sessions {
		for i := range s.Hunts {
			s.Hunts[i].Sig.Bits = nil // only the app itself needs these
		}
	}
	quests := a.store.Quests()
	for _, q := range quests {
		m := q.Monster
		if x := monsters.OfQuest(q.Name); m == "" && x != nil {
			m = x.ID // named before this quest was known
		}
		rank := q.Rank
		if rank == "" {
			rank = monsters.RankOf(q.Name)
		} else if rank == "normal" {
			rank = ""
		}
		st.Quests = append(st.Quests, QuestView{q.ID, q.Name, m, rank, q.Stars, q.Named})
	}
	for _, l := range ocr.Languages {
		st.Languages = append(st.Languages, [2]string{l.Code, l.Name})
	}
	st.FreeBytes, _ = platform.FreeSpace(a.store.Root)
	a.mu.Lock()
	st.ChallengeHistory = a.challengeHistory
	st.Challenge = a.challenge.view(st.Sessions, quests)
	st.Update = a.updateLocked()
	st.Lang = a.useLanguage()
	defer a.mu.Unlock()
	st.Settings, st.OCR = a.set, a.ocr
	st.Tools.Error = a.toolErr
	if a.tools != nil {
		st.Tools = ToolsView{Ready: true, Version: a.tools.Version, Window: a.tools.Filters["gfxcapture"]}
	}
	st.Encoders = []string{}
	for _, e := range a.set.Encoders {
		st.Encoders = append(st.Encoders, recorder.Label(e))
	}
	return st
}

// Subscribe delivers "state" when anything changed and "status" for small
// updates.
func (a *App) Subscribe() (chan string, func()) {
	c := make(chan string, 8)
	a.mu.Lock()
	a.subs[c] = struct{}{}
	a.mu.Unlock()
	return c, func() {
		a.mu.Lock()
		delete(a.subs, c)
		a.mu.Unlock()
	}
}

func (a *App) broadcast(msg string) {
	a.mu.Lock()
	for c := range a.subs {
		select {
		case c <- msg:
		default:
		}
	}
	a.mu.Unlock()
}

// Changed tells open windows to refresh.
func (a *App) Changed() { a.changed() }

func (a *App) changed() {
	a.broadcast("state")
	a.updateTray()
}

func (a *App) changedLight() {
	a.broadcast("status")
	a.updateTray()
}

func (a *App) updateTray() {
	s := a.Status()
	t := platform.TrayState{Paused: s.Paused || s.Mode == "paused"}
	switch s.Mode {
	case "recording":
		t.Recording = true
		t.Tip = fmt.Sprintf("Recording %s, %s", s.Game, (time.Duration(s.Elapsed) * time.Second).String())
	case "starting":
		t.Tip = "Starting to record"
	case "hidden":
		t.Tip = s.Game + " is minimised. Recording starts when you go back to it."
	case "game":
		t.Tip = s.Game + " is running, not recording"
	case "paused":
		t.Tip = "Hunt Recorder: automatic recording is off"
	case "setup":
		t.Tip = "Hunt Recorder needs a short setup"
	default:
		t.Tip = "Hunt Recorder: waiting for the game"
	}
	platform.SetTray(t)
}

// UpdateSettings replaces the settings after checking them.
func (a *App) UpdateSettings(n library.Settings) error {
	return a.updateSettings(n, false)
}

func (a *App) updateSettings(n library.Settings, reset bool) error {
	if _, err := platform.ParseHotkey(n.HotRecord); err != nil {
		return err
	}
	if _, err := platform.ParseHotkey(n.HotMark); err != nil {
		return err
	}
	if _, err := platform.ParseHotkey(n.HotSave); err != nil {
		return err
	}
	same := func(x, y string) bool { return x != "" && strings.EqualFold(x, y) }
	if same(n.HotRecord, n.HotMark) || same(n.HotRecord, n.HotSave) || same(n.HotMark, n.HotSave) {
		return errors.New("each hotkey must be different")
	}
	if n.MinFreeGB < 2 {
		n.MinFreeGB = 2
	}
	repo, err := CleanRepo(n.UpdateRepo)
	if err != nil {
		return err
	}
	n.UpdateRepo = repo
	if n.KeepDays < 0 {
		n.KeepDays = 0
	}
	n.NormalizeSoundOffset()
	if n.MicGain <= 0 || n.MicGain > 4 {
		n.MicGain = 1
	}
	a.mu.Lock()
	old := a.set
	n.Encoders, n.Older, n.SkipVersion = old.Encoders, old.Older, old.SkipVersion
	n.Pipeline = old.Pipeline
	if n.Method != old.Method || n.GameOnly != old.GameOnly {
		n.Pipeline = nil
	}
	a.mu.Unlock()
	if n.Folder != old.Folder {
		if a.Status().Mode == "recording" {
			return errors.New("stop the recording before changing the folder")
		}
		older := []string{old.Folder}
		for _, f := range old.Older {
			if f != n.Folder && f != old.Folder {
				older = append(older, f)
			}
		}
		st, err := library.Open(n.Folder, older, a.Data)
		if err != nil {
			return err
		}
		n.Older = older
		a.mu.Lock()
		a.store = st
		a.mu.Unlock()
	}
	a.mu.Lock()
	// Keep the calibration owned by the recorder, even on a stale UI update.
	if !reset {
		n.Calibration = a.set.Calibration
		// A stale settings form must not bring back a completed or dismissed reminder.
		n.SyncReminder = a.set.SyncReminder && n.SyncReminder
	}
	a.set = n
	a.useLanguage()
	err = a.set.Save(a.Data)
	a.mu.Unlock()
	a.applyHotkeys()
	if n.Language != old.Language {
		go a.checkOCR()
	}
	if n.UpdateRepo != old.UpdateRepo || n.TestVersions != old.TestVersions {
		go a.CheckUpdate()
	}
	if n.KeepDays != old.KeepDays {
		a.tidyNow.Store(true)
		a.nudge()
	}
	a.changed()
	return err
}

// ResetSettings puts the choices in Settings back to how a new copy has them.
// Where the recordings are, both languages, the usual weapon and the finished
// setup are not choices to undo. Nothing is deleted.
func (a *App) ResetSettings() error {
	a.mu.Lock()
	old := a.set
	a.mu.Unlock()
	n := library.DefaultSettings(old.Folder)
	n.UILanguage, n.Language, n.Weapon, n.SetupDone = old.UILanguage, old.Language, old.Weapon, old.SetupDone
	if err := a.updateSettings(n, true); err != nil {
		return err
	}
	a.Log.Printf("settings reset")
	// Windows' list is left alone unless the app is really on it.
	if platform.AutoStart() == platform.AutoStartOff {
		return nil
	}
	return platform.SetAutoStart(false)
}

func (a *App) checkOCR() {
	a.mu.Lock()
	lang := a.set.Language
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	s := ocr.Check(ctx, lang)
	a.Log.Printf("quest name reading for %s: engine %q ready %v installed %v %s", lang, s.Engine, s.Ready, s.Installed, s.Message)
	a.mu.Lock()
	a.ocr = OCRState{Checked: true, Engine: s.Engine, Ready: s.Ready, Message: s.Message}
	a.mu.Unlock()
	a.changed()
}

// RecheckOCR looks again after the player installed a language.
func (a *App) RecheckOCR() { go a.checkOCR() }

func (a *App) busy(what string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.setup.Busy != "" {
		return false
	}
	a.setup = SetupState{Busy: what, Test: a.setup.Test}
	return true
}

// InstallTools downloads FFmpeg in the background.
func (a *App) InstallTools() {
	if !a.busy("downloading") {
		return
	}
	go func() {
		a.changed()
		err := ffmpeg.Install(a.ctx, a.binDir(), func(d, t int64) {
			a.mu.Lock()
			a.setup.Done, a.setup.Total = d, t
			a.mu.Unlock()
			a.broadcast("status")
		})
		a.mu.Lock()
		a.setup.Busy = "checking"
		a.set.Encoders, a.set.Pipeline = nil, nil
		a.mu.Unlock()
		a.changed()
		if err == nil {
			a.findTools()
			a.mu.Lock()
			if a.tools == nil {
				err = errors.New(a.toolErr)
			}
			a.mu.Unlock()
			a.recover() // recordings that could not be finished without FFmpeg
		}
		a.mu.Lock()
		a.setup.Busy = ""
		if err != nil {
			a.setup.Error = err.Error()
			a.Log.Printf("FFmpeg setup failed: %v", err)
		}
		a.mu.Unlock()
		a.nudge()
		a.changed()
	}()
}

// TestPath is where the trial recording is kept.
func (a *App) TestPath() string { return filepath.Join(a.Data, "test.mkv") }

// RunTest makes a five-second recording of the screen, exactly the way a game
// would be recorded, so problems show up before a hunt.
func (a *App) RunTest() error {
	a.mu.Lock()
	tools, rec := a.tools, a.rec
	a.mu.Unlock()
	if tools == nil {
		return errors.New("FFmpeg is not set up yet")
	}
	if rec != nil {
		return errors.New("a recording is already running")
	}
	if !a.busy("testing") {
		return errors.New("setup is busy")
	}
	go func() {
		a.changed()
		res := a.test()
		a.mu.Lock()
		a.setup = SetupState{Test: res}
		a.mu.Unlock()
		a.changed()
	}()
	return nil
}

func (a *App) test() *TestResult {
	res := &TestResult{Made: time.Now().UnixMilli()}
	mon := platform.PrimaryMonitor()
	win := platform.UIWindow()
	t := recorder.Target{Window: win.Handle, W: win.W, H: win.H, Monitor: mon.Monitor, MonW: mon.MonW, MonH: mon.MonH, Adapter: mon.MonAdapter, Display: os.Getenv("WR_DISPLAY")}
	if t.W == 0 {
		t.W, t.H = mon.W, mon.H
	}
	a.mu.Lock()
	a.set.Encoders = nil
	tools, set := a.tools, a.set
	a.mu.Unlock()
	enc := recorder.TestEncoders(a.ctx, tools)
	a.mu.Lock()
	a.set.Encoders = enc
	pipes := a.ladder(mon.MonAdapter)
	a.mu.Unlock()
	a.Log.Printf("test recording: working encoders %v, trying %v", enc, pipes)
	var errs []string
	for _, p := range pipes {
		if p.Capture == recorder.CaptureWindow && t.Window == 0 {
			continue
		}
		os.Remove(a.TestPath())
		src, gains := sources(set, platform.UIProcess(), p)
		r, err := recorder.Start(a.ctx, recorder.Config{Tools: tools, Pipeline: p, Target: t,
			Options: recorder.Options{FPS: set.FPS, Height: set.Height, Quality: set.Quality, Cursor: true},
			Sources: src, Gains: gains, File: a.TestPath(), Log: a.Log.Line})
		if err != nil {
			a.Log.Printf("test: %v", err)
			errs = append(errs, err.Error())
			continue
		}
		for i := 0; i < 50; i++ {
			time.Sleep(100 * time.Millisecond)
			if l := r.Levels(); len(l) > 0 && l[0] > res.Peak {
				res.Peak = l[0]
			}
		}
		r.Stop()
		m, err := tools.Inspect(a.ctx, a.TestPath())
		if err != nil || m.Duration < 2 {
			errs = append(errs, fmt.Sprintf("%s: the file came out unreadable", p))
			continue
		}
		res.OK, res.Pipeline, res.Width, res.Height, res.FPS = true, p.String(), m.Width, m.Height, tools.Pace(a.ctx, a.TestPath())
		res.Error = strings.Join(r.Warnings(), "; ")
		if set.Sound && res.Peak > 0.002 {
			res.SoundLeadMs = tools.TestSync(a.ctx, a.TestPath())
			if res.SoundLeadMs != nil {
				a.Log.Printf("test recording: sound lead %d ms", *res.SoundLeadMs)
			}
		}
		a.mu.Lock()
		q := p
		a.set.Pipeline, a.problem = &q, ""
		prev, pending := a.set.Calibration, a.set.SyncReminder
		if res.Error == "" {
			res.SoundCalibrated = a.set.CalibrateSound(set, p, res.SoundLeadMs)
		}
		if err := a.set.Save(a.Data); err != nil {
			a.set.Calibration, a.set.SyncReminder, res.SoundCalibrated = prev, pending, false
			res.Error = err.Error()
		}
		a.mu.Unlock()
		a.Log.Printf("test recording worked: %s %dx%d %.0f fps, sound peak %.3f", p, m.Width, m.Height, res.FPS, res.Peak)
		return res
	}
	if len(errs) == 0 {
		errs = []string{"no capture method is available on this PC"}
	}
	res.Error = errs[0]
	return res
}

// SoundDevices lists what can be recorded.
func (a *App) SoundDevices() (out, in []audio.Device) {
	return audio.Devices(false), audio.Devices(true)
}

// UpdateHunt applies corrections to one hunt.
func (a *App) UpdateHunt(sid, hid string, fn func(*library.Hunt) error) error {
	_, err := a.store.Update(sid, func(x *library.Session) error {
		for i := range x.Hunts {
			if x.Hunts[i].ID == hid {
				return fn(&x.Hunts[i])
			}
		}
		return library.ErrNotFound
	})
	a.changed()
	return err
}

// Store gives the server access to the library.
func (a *App) Store() *library.Store { return a.store }

// AddHunt records a hunt the analyser missed.
func (a *App) AddHunt(sid string, start, end float64, clearMs int, quest string) error {
	_, err := a.store.Update(sid, func(x *library.Session) error {
		if start < 0 || end <= start || end > x.Duration+1 {
			return errors.New("the start and end do not fit the recording")
		}
		h := library.Hunt{ID: fmt.Sprintf("%s-m%d", sid, time.Now().UnixMilli()), Outcome: analyze.Clear, Start: start, End: end, ClearMs: clearMs, Quest: quest,
			Exact: true, Faints: -1, Party: -1, Hits: []analyze.Hit{}, Manual: true, Weapon: a.set.Weapon}
		if clearMs <= 0 {
			h.ClearMs = int((end - start) * 1000)
		}
		x.Hunts = append(x.Hunts, h)
		sort.Slice(x.Hunts, func(i, j int) bool { return x.Hunts[i].Start < x.Hunts[j].Start })
		return nil
	})
	a.changed()
	return err
}

// Diagnostics is a report the player can copy when something goes wrong. The
// Windows user name is taken out of paths.
func (a *App) Diagnostics() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Hunt Recorder %s\n%s\n", Version, platform.OSName())
	for _, g := range platform.Adapters() {
		fmt.Fprintf(&b, "GPU %d: %s (%04X)\n", g.Index, g.Name, g.Vendor)
	}
	a.mu.Lock()
	if a.tools != nil {
		fmt.Fprintf(&b, "FFmpeg %s, window capture %v, screen capture %v\n", a.tools.Version, a.tools.Filters["gfxcapture"], a.tools.Filters["ddagrab"])
	} else {
		fmt.Fprintf(&b, "FFmpeg: %s\n", a.toolErr)
	}
	s := a.set
	fmt.Fprintf(&b, "Encoders: %v\nPipeline: %v\nQuality %s, %d fps, height %d, method %s, sound %v, mic %v\nText: %s, engine %q ready %v %s\n",
		s.Encoders, s.Pipeline, s.Quality, s.FPS, s.Height, s.Method, s.Sound, s.Mic, s.Language, a.ocr.Engine, a.ocr.Ready, a.ocr.Message)
	if a.setup.Test != nil {
		test, _ := json.Marshal(a.setup.Test)
		fmt.Fprintf(&b, "Last test: %s\n", test)
	}
	if a.problem != "" {
		fmt.Fprintf(&b, "Problem: %s\n", a.problem)
	}
	a.mu.Unlock()
	b.WriteString("\n" + a.Log.Recent(120) + "\n")
	out := b.String()
	if home, err := os.UserHomeDir(); err == nil && len(home) > 3 {
		out = strings.ReplaceAll(out, home, "~")
		out = strings.ReplaceAll(out, strings.ReplaceAll(home, `\`, `\\`), "~")
	}
	return out
}
