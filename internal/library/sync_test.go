package library

import (
	"huntrecorder/internal/recorder"
	"testing"
)

func TestAutomaticSoundSync(t *testing.T) {
	dir := t.TempDir()
	p := recorder.Pipeline{Capture: recorder.CaptureWindow, Encoder: "h264_nvenc", Direct: true}
	s := DefaultSettings("folder")
	before := s
	early := 380
	if s.SoundDelay(p) != 0 || !s.CalibrateSound(s, p, &early) || s.SoundDelay(p) != 380 {
		t.Fatal("expected measured delay")
	}
	if s.CalibrateSound(before, p, &early) {
		t.Fatal("applied stale measurement")
	}
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	s = LoadSettings(dir, "folder")
	if s.CalibrateSound(s, p, nil) {
		t.Fatal("missing cues")
	}
	for _, lead := range []int{0, 50, -60, 200, -500} {
		if s.CalibrateSound(s, p, &lead) || s.SoundDelay(p) != 380 {
			t.Fatalf("unusable lead %d changed calibration", lead)
		}
	}
	late := -80
	if !s.CalibrateSound(s, p, &late) || s.SoundDelay(p) != 300 {
		t.Fatal("expected residual adjustment")
	}
	if s.SoundDelay(recorder.Pipeline{}) != 0 {
		t.Fatal("fallback pipeline inherited calibration")
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.GameOnly = false }, func(s *Settings) { s.SoundDevice = "other" },
		func(s *Settings) { s.FPS = 30 }, func(s *Settings) { s.ManualSoundSync = true },
	} {
		other := s
		change(&other)
		if other.SoundDelay(p) != 0 || other.CalibrateSound(s, p, &early) {
			t.Fatal("profile change ignored")
		}
	}
	s.ManualSoundSync = true
	if s.CalibrateSound(s, p, &early) || s.SoundDelay(p) != 0 {
		t.Fatal("manual zero was not respected")
	}
	s.ManualSoundSync = false
	s.SoundOffsetMs = 110
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	s = LoadSettings(dir, "folder")
	if !s.ManualSoundSync || s.SoundDelay(p) != 110 || s.CalibrateSound(s, p, &early) {
		t.Fatal("overrode existing manual adjustment")
	}
}
