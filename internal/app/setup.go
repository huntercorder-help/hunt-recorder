package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/recorder"
)

// Do not publish stale results after a change to the recording profile.
func sameTestSettings(a, b library.Settings) bool {
	return a.GameOnly == b.GameOnly && a.Method == b.Method && a.FPS == b.FPS && a.Height == b.Height && a.Quality == b.Quality &&
		a.Sound == b.Sound && a.SoundDevice == b.SoundDevice && a.ManualSoundSync == b.ManualSoundSync && a.SoundOffsetMs == b.SoundOffsetMs &&
		a.Mic == b.Mic && a.MicDevice == b.MicDevice && a.MicGain == b.MicGain && a.Folder == b.Folder && a.MinFreeGB == b.MinFreeGB
}

// RunTest reserves the recorder before starting hardware checks. A setup
// test and a game capture must never compete for an encoder.
func (a *App) RunTest(auto bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools == nil {
		return errors.New("FFmpeg is not set up yet")
	}
	if a.rec != nil || a.starting {
		return errors.New("a recording is already running")
	}
	if a.setup.Busy != "" || a.update.Busy {
		return errors.New("setup is busy")
	}
	if auto && !a.quietLocked() {
		return errors.New("Close the game and let processing finish before running Auto setup.")
	}
	a.setup = SetupState{Busy: "testing", Automatic: auto}
	tools, set, folder := a.tools, a.set, a.store.Root
	go func() {
		a.changed()
		res := a.test(auto, tools, set, folder)
		a.mu.Lock()
		a.setup = SetupState{Test: res}
		a.mu.Unlock()
		a.nudge()
		a.changed()
	}()
	return nil
}

func (a *App) test(auto bool, tools *ffmpeg.Tools, set library.Settings, folder string) *TestResult {
	fail := func(msg string) *TestResult {
		return &TestResult{Automatic: auto, Made: time.Now().UnixMilli(), Error: msg}
	}
	previous := set.Pipeline
	if auto {
		if err := checkSpace(folder, set.MinFreeGB); err != nil {
			return fail(err.Error())
		}
		// Give hardware encoders a fresh chance after driver or GPU changes.
		set.Pipeline = nil
	}
	mon := platform.PrimaryMonitor()
	win := platform.UIWindow()
	t := recorder.Target{Window: win.Handle, W: win.W, H: win.H, Monitor: mon.Monitor, MonW: mon.MonW, MonH: mon.MonH, Adapter: mon.MonAdapter, Display: os.Getenv("WR_DISPLAY")}
	if t.W == 0 {
		t.W, t.H = mon.W, mon.H
	}

	set.Encoders = recorder.TestEncoders(a.ctx, tools)
	pipes := ladderFor(tools, set, mon.MonAdapter)
	// Benchmark the saved path first when both NVENC routes are available.
	// Keep the ladder's normal order for other encoders and capture sources.
	if auto && previous != nil && len(pipes) > 1 && nvencPair(pipes[0], pipes[1]) && *previous == pipes[1] {
		pipes[0], pipes[1] = pipes[1], pipes[0]
	}
	a.Log.Printf("test recording: working encoders %v, trying %v", set.Encoders, pipes)
	var errs []string
	for i, p := range pipes {
		if p.Capture == recorder.CaptureWindow && t.Window == 0 {
			continue
		}
		trial := func(settings library.Settings) *TestResult {
			return a.captureTrial(tools, settings, p, t, a.TestPath())
		}
		res := trial(set)
		if !res.OK {
			errs = append(errs, res.Error)
			continue
		}
		if auto && i+1 < len(pipes) && compareWindow(set, p, pipes[i+1], res) {
			p, res = a.compareTrial(set, p, pipes[i+1], res, func(path string) *TestResult {
				return a.captureTrial(tools, set, pipes[i+1], t, path)
			})
		}
		return a.completeTrial(auto, set, p, res, trial)
	}
	if len(errs) == 0 {
		return fail("no capture method is available on this PC")
	}
	return fail(errs[0])
}

func (a *App) captureTrial(tools *ffmpeg.Tools, set library.Settings, p recorder.Pipeline, t recorder.Target, path string) *TestResult {
	res := &TestResult{Made: time.Now().UnixMilli(), Encoder: recorder.Label(p.Encoder)}
	a.mu.Lock()
	stale := !sameTestSettings(set, a.set) || a.setup.Automatic && a.game != nil
	a.mu.Unlock()
	if stale || a.ctx.Err() != nil {
		res.Error = "Setup was interrupted. Close the game and try again."
		return res
	}
	os.Remove(path)
	src, gains := sources(set, platform.UIProcess(), p)
	r, err := recorder.Start(a.ctx, recorder.Config{Tools: tools, Pipeline: p, Target: t,
		Options: recorder.Options{FPS: set.FPS, Height: set.Height, Quality: set.Quality, Cursor: true},
		Sources: src, Gains: gains, File: path, Log: a.Log.Line})
	if err != nil {
		a.Log.Printf("test: %v", err)
		res.Error = err.Error()
		return res
	}
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if l := r.Levels(); len(l) > 0 && l[0] > res.Peak {
			res.Peak = l[0]
		}
	}
	r.Stop()
	m, err := tools.Inspect(a.ctx, path)
	if err != nil || m.Duration < 2 {
		res.Error = fmt.Sprintf("%s: the file came out unreadable", p)
		return res
	}
	res.OK, res.Pipeline, res.Width, res.Height, res.FPS = true, p.String(), m.Width, m.Height, tools.Pace(a.ctx, path)
	res.Error = strings.Join(r.Warnings(), "; ")
	if set.Sound && res.Peak > 0.002 {
		res.SoundLeadMs = tools.TestSync(a.ctx, path)
		if res.SoundLeadMs != nil {
			a.Log.Printf("test recording: sound lead %d ms", *res.SoundLeadMs)
		}
	}

	return res
}

// Stage the adjustment on a copy and use the exact same pipeline to check
// it. An inconclusive second test must not overwrite a working calibration.
func (a *App) completeTrial(auto bool, tested library.Settings, p recorder.Pipeline, first *TestResult, trial func(library.Settings) *TestResult) *TestResult {
	res := first
	lead := first.SoundLeadMs
	proposal := tested
	changed := first.Error == "" && proposal.CalibrateSound(tested, p, lead)
	if auto && changed {
		a.mu.Lock()
		a.setup.Comparing = false
		a.setup.Verifying = true
		a.mu.Unlock()
		a.changed()
		res = trial(proposal)
		res.OtherPipeline, res.OtherFPS = first.OtherPipeline, first.OtherFPS
		if !res.OK || res.Error != "" || !inSync(res.SoundLeadMs) {
			res.VerificationFailed = true
			lead = nil
		}
	}
	res.Automatic = auto
	// A repeat with an audio correction must still beat the original route.
	// If verification regresses, a fresh test is safer than saving the switch.
	if auto && changed && res.OK && first.OtherFPS > 0 && first.FPS > first.OtherFPS && res.FPS < first.OtherFPS+float64(tested.FPS)*0.05 {
		res.OK = false
		res.Error = "Frame rate fell during verification. Your previous settings are unchanged."
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !sameTestSettings(tested, a.set) || a.ctx.Err() != nil || auto && a.game != nil {
		res.OK = false
		res.Error = "Setup was interrupted. Close the game and try again."
		return res
	}
	// A readable video alone is insufficient when switching pipelines
	// would deactivate a working sound correction. Auto setup clears
	// tested.Pipeline for discovery, so compare with the live profile.
	verified := auto && tested.Sound && res.OK && res.Error == "" && inSync(res.SoundLeadMs)
	if old := a.set.Pipeline; auto && tested.Sound && !verified && old != nil &&
		a.set.SoundDelay(*old) != a.set.SoundDelay(p) {
		res.VerificationFailed = true
	}
	if !res.OK || res.VerificationFailed {
		return res
	}
	updated := a.set
	updated.Pipeline, updated.Encoders = &p, tested.Encoders
	if res.Error == "" {
		res.SoundCalibrated = updated.CalibrateSound(tested, p, lead)
	}
	if err := updated.Save(a.Data); err != nil {
		res.OK, res.SoundCalibrated, res.Error = false, false, err.Error()
		return res
	}
	res.Verified = verified
	a.set, a.problem = updated, ""
	a.Log.Printf("test recording worked: %s %dx%d %.0f fps, sound peak %.3f", p, res.Width, res.Height, res.FPS, res.Peak)
	return res
}

func inSync(lead *int) bool { return lead != nil && *lead >= -60 && *lead <= 60 }
