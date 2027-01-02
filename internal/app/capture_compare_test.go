package app

import (
	"os"
	"testing"

	"huntrecorder/internal/library"
	"huntrecorder/internal/recorder"
)

func TestAutoSetupWindowPolicy(t *testing.T) {
	s := library.DefaultSettings("")
	direct := recorder.Pipeline{Capture: recorder.CaptureWindow, Encoder: "h264_nvenc", Adapter: -1, Direct: true}
	mem := direct
	mem.Direct = false
	r := &TestResult{OK: true, FPS: 59}
	if !compareWindow(s, mem, direct, r) || compareWindow(s, direct, mem, r) {
		t.Fatal("should retry the saved fallback and skip a healthy direct path")
	}
	r.FPS = 33
	if !compareWindow(s, direct, mem, r) {
		t.Fatal("slow direct path should be compared")
	}
	for _, other := range []recorder.Pipeline{
		{Capture: "screen", Encoder: mem.Encoder},
		{Capture: "window", Encoder: mem.Encoder, Plain: true},
		{Capture: "window", Encoder: "libx264"},
		direct,
	} {
		if compareWindow(s, direct, other, r) {
			t.Fatalf("unsafe comparison %v", other)
		}
	}
}

func TestAutoSetupWindowComparison(t *testing.T) {
	aligned, correction, invalid := 5, 230, 600
	for _, tc := range []struct {
		name                   string
		rate                   float64
		lead                   *int
		useDirect, savedDirect bool
	}{
		{"strong improvement", 59, &aligned, true, true},
		{"jitter only", 34, &aligned, false, false},
		{"slower", 25, &aligned, false, false},
		{"missing sound", 60, nil, false, false},
		{"out of range", 60, &invalid, false, false},
		{"new calibration", 58, &correction, true, true},
		{"regressed during verification", 58, &correction, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp(t, t.TempDir(), nil)
			a.Data = t.TempDir()
			mem := recorder.Pipeline{Capture: "window", Encoder: "h264_nvenc", Adapter: -1}
			direct := mem
			direct.Direct = true
			a.set = library.DefaultSettings(a.store.Root)
			a.set.Pipeline = &mem
			offset := 460
			a.set.CalibrateSound(a.set, mem, &offset)
			if err := os.WriteFile(a.TestPath(), []byte("saved"), 0600); err != nil {
				t.Fatal(err)
			}
			first := &TestResult{OK: true, Pipeline: mem.String(), Width: 1920, Height: 1080, FPS: 33, SoundLeadMs: &aligned}
			p, res := a.compareTrial(a.set, mem, direct, first, func(path string) *TestResult {
				if err := os.WriteFile(path, []byte("direct"), 0600); err != nil {
					t.Fatal(err)
				}
				return &TestResult{OK: true, Pipeline: direct.String(), Width: 1920, Height: 1080, FPS: tc.rate, SoundLeadMs: tc.lead}
			})
			preview, err := os.ReadFile(a.TestPath())
			if err != nil || p.Direct != tc.useDirect || res.OtherFPS == 0 || res.Pipeline != p.String() || string(preview) != map[bool]string{true: "direct", false: "saved"}[tc.useDirect] {
				t.Fatalf("preview %q %+v %v", preview, res, err)
			}
			final := a.completeTrial(true, a.set, p, res, func(s library.Settings) *TestResult {
				if !p.Direct || s.SoundDelay(p) != correction {
					t.Fatal("incorrect recalibration")
				}
				rate := tc.rate
				if !tc.savedDirect {
					rate = 31
				}
				return &TestResult{OK: true, Pipeline: p.String(), FPS: rate, SoundLeadMs: &aligned}
			})
			if a.set.Pipeline.Direct != tc.savedDirect || final.OtherFPS == 0 || !tc.savedDirect && a.set.SoundDelay(mem) != offset {
				t.Fatalf("wrong capture profile %+v, %+v", final, a.set)
			}
			files, err := os.ReadDir(a.Data)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				if f.IsDir() {
					t.Fatalf("leaked %s", f.Name())
				}
			}
		})
	}
}
