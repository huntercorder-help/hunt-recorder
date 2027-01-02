package library

import (
	"os"
	"path/filepath"
	"testing"

	"huntrecorder/internal/recorder"
)

func TestSoundReminderUpgrade(t *testing.T) {
	dir := t.TempDir()
	if LoadSettings(dir, "x").SyncReminder {
		t.Fatal("new install")
	}
	for _, tc := range []struct {
		label, raw string
		want       bool
	}{
		{"1.8.9", `{"setupDone":true,"sound":true,"gameOnly":true}`, true},
		{"skipped setup", `{"setupDone":false,"sound":true}`, false},
		{"existing 1.9", `{"setupDone":true,"soundOffsetMs":0}`, false},
		{"manual adjustment", `{"setupDone":true,"soundClock":1,"soundOffsetMs":380}`, false},
		{"successful previous test", `{"setupDone":true,"soundClock":1,"soundCalibration":{"OffsetMs":380}}`, false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		s := LoadSettings(dir, "x")
		if s.SyncReminder != tc.want {
			t.Errorf("%s reminder = %v", tc.label, s.SyncReminder)
		}
		if err := s.Save(dir); err != nil {
			t.Fatal(err)
		}
		if LoadSettings(dir, "x").SyncReminder != tc.want {
			t.Errorf("%s state lost on restart", tc.label)
		}
		s.SyncReminder = false
		if err := s.Save(dir); err != nil {
			t.Fatal(err)
		}
		if LoadSettings(dir, "x").SyncReminder {
			t.Errorf("%s dismissal lost on restart", tc.label)
		}
	}
}

func TestSoundReminderNeedsReliableResult(t *testing.T) {
	s := DefaultSettings("x")
	s.SetupDone, s.SyncReminder = true, true
	p := recorder.Pipeline{Capture: recorder.CaptureWindow}
	lead := 380
	changed := s
	changed.FPS = 30
	changed.CalibrateSound(s, p, &lead)
	if !changed.SyncReminder {
		t.Error("stale test accepted")
	}
	s.CalibrateSound(s, p, nil)
	if !s.SyncReminder {
		t.Error("missing cues accepted")
	}
	impossible := 540
	s.CalibrateSound(s, p, &impossible)
	if !s.SyncReminder {
		t.Error("unusable offset accepted")
	}
	for _, ms := range []int{0, 60, -60, 380, -80} {
		check := s
		check.CalibrateSound(s, p, &ms)
		if check.SyncReminder {
			t.Errorf("still prompted after %d ms", ms)
		}
		dir := t.TempDir()
		if err := check.Save(dir); err != nil {
			t.Fatal(err)
		}
		if LoadSettings(dir, "x").SyncReminder {
			t.Error("successful check lost on restart")
		}
	}
}
