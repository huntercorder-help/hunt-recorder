package app

import (
	"os"
	"path/filepath"
	"testing"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
	"huntrecorder/internal/recorder"
)

func TestAutoSetup(t *testing.T) {
	p := recorder.Pipeline{Capture: recorder.CaptureWindow, Encoder: "h264_nvenc", Direct: true}
	lead := func(x int) *int { return &x }
	for _, tc := range []struct {
		name                    string
		first, second           *int
		manual, verify, applied bool
	}{
		{"already aligned", lead(60), nil, false, false, false},
		{"early sound", lead(380), lead(10), false, true, true},
		{"late sound", lead(-80), lead(-60), false, true, true},
		{"no cues", nil, nil, false, false, false},
		{"missing verification", lead(170), nil, false, true, false},
		{"residual drift", lead(380), lead(90), false, true, false},
		{"outside range", lead(600), nil, false, false, false},
		{"manual sync", lead(380), nil, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp(t, t.TempDir(), nil)
			a.Data = t.TempDir()
			a.set = library.DefaultSettings(a.store.Root)
			a.set.SyncReminder = true
			a.set.ManualSoundSync = tc.manual
			calls := 0
			result := a.completeTrial(true, a.set, p, &TestResult{OK: true, SoundLeadMs: tc.first}, func(trial library.Settings) *TestResult {
				calls++
				if trial.SoundDelay(p) != *tc.first || a.set.SoundDelay(p) != 0 {
					t.Fatal("timing was not staged independently")
				}
				return &TestResult{OK: true, SoundLeadMs: tc.second}
			})
			if calls != map[bool]int{true: 1, false: 0}[tc.verify] || result.SoundCalibrated != tc.applied || result.VerificationFailed != (tc.verify && !tc.applied) {
				t.Fatalf("calls %d, result %+v", calls, result)
			}
			if tc.applied {
				saved := library.LoadSettings(a.Data, "")
				if !result.Verified || saved.SoundDelay(p) != *tc.first || saved.SyncReminder || saved.Pipeline == nil || *saved.Pipeline != p {
					t.Fatalf("saved %+v", saved)
				}
			} else if a.set.SoundDelay(p) != 0 || a.set.ManualSoundSync != tc.manual {
				t.Fatal("unexpected setting change")
			}
		})
	}
}

func TestAutoSetupAbort(t *testing.T) {
	a := testApp(t, t.TempDir(), nil)
	a.Data = t.TempDir()
	a.set = library.DefaultSettings(a.store.Root)
	a.tools = &ffmpeg.Tools{}
	a.starting = true
	if a.RunTest(true) == nil {
		t.Fatal("overlap on start")
	}
	a.starting = false
	a.game = &running{}
	if a.RunTest(true) == nil {
		t.Fatal("overlap with game")
	}
	a.game = nil
	a.setup.Busy = "testing"
	if a.RunTest(true) == nil {
		t.Fatal("concurrent test")
	}
	p := recorder.Pipeline{Capture: "window", Encoder: "libx264"}
	early, residual := 200, 5
	a.set.CalibrateSound(a.set, p, &early)
	trial := a.set
	got := a.completeTrial(true, trial, p, &TestResult{OK: true, SoundLeadMs: &early}, func(check library.Settings) *TestResult {
		if check.SoundDelay(p) != 400 {
			t.Fatal("did not apply residual")
		}
		a.set.FPS = 30
		return &TestResult{OK: true, SoundLeadMs: &residual}
	})
	if got.OK || got.SoundCalibrated || a.set.FPS != 30 || a.set.Calibration.OffsetMs != 200 {
		t.Fatal("stale settings applied")
	}
	a.set = trial
	a.Data = filepath.Join(a.Data, "file")
	if err := os.WriteFile(a.Data, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	got = a.completeTrial(true, trial, p, &TestResult{OK: true, SoundLeadMs: &early}, func(library.Settings) *TestResult { return &TestResult{OK: true, SoundLeadMs: &residual} })
	if got.OK || got.SoundCalibrated || got.Error == "" || a.set.SoundDelay(p) != 200 {
		t.Fatal("save failure must leave previous correction in place")
	}
}

func TestAutoSetupSwitchFromCalibratedCapture(t *testing.T) {
	current := recorder.Pipeline{Capture: recorder.CaptureWindow, Encoder: "h264_nvenc", Adapter: -1}
	direct := current
	direct.Direct = true
	offset, aligned, excessive := 460, 20, 550
	for _, tc := range []struct {
		name     string
		lead     *int
		warning  string
		switchOK bool
	}{
		{"missing cues", nil, "", false},
		{"outside range", &excessive, "", false},
		{"source warning", &aligned, "sound stopped", false},
		{"already aligned", &aligned, "", true},
		{"new verified correction", &offset, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp(t, t.TempDir(), nil)
			a.Data = t.TempDir()
			a.set = library.DefaultSettings(a.store.Root)
			a.set.Height = 1080
			a.set.Pipeline = &current
			if !a.set.CalibrateSound(a.set, current, &offset) || a.set.SoundDelay(direct) != 0 {
				t.Fatal("invalid starting profile")
			}
			if err := a.set.Save(a.Data); err != nil {
				t.Fatal(err)
			}
			tested := a.set
			tested.Pipeline = nil // Auto setup retries the preferred encoder first.
			res := a.completeTrial(true, tested, direct, &TestResult{OK: true, SoundLeadMs: tc.lead, Error: tc.warning}, func(staged library.Settings) *TestResult {
				if tc.lead != &offset || staged.SoundDelay(direct) != offset {
					t.Fatal("unexpected verification")
				}
				return &TestResult{OK: true, SoundLeadMs: &aligned}
			})
			if res.VerificationFailed == tc.switchOK || res.Verified != tc.switchOK {
				t.Fatalf("unexpected verification result: %+v", res)
			}
			want, delay := current, offset
			if tc.switchOK {
				want = direct
				if tc.lead == &aligned {
					delay = 0
				}
			}
			for _, s := range []library.Settings{a.set, library.LoadSettings(a.Data, "")} {
				if s.Pipeline == nil || *s.Pipeline != want || s.SoundDelay(want) != delay {
					t.Fatalf("wrong active profile: %+v", s)
				}
			}
		})
	}
}
