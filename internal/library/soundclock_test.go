package library

import (
	"os"
	"path/filepath"
	"testing"
)

// Corrections made while sound was recorded half a second early must go, once.
func TestOldSoundCorrections(t *testing.T) {
	for _, c := range []struct {
		label, json string
		offset      int
		manual, ask bool
	}{
		{"measured by the test", `{"setupDone":true,"soundOffsetMs":0,"soundCalibration":{"OffsetMs":460}}`, 0, false, true},
		{"set by hand", `{"setupDone":true,"soundOffsetMs":480,"manualSoundSync":true}`, 0, false, true},
		{"earlier by hand", `{"setupDone":true,"soundOffsetMs":-50,"manualSoundSync":true}`, -50, true, false},
		{"none", `{"setupDone":true,"soundOffsetMs":0}`, 0, false, false},
		{"made after the fix", `{"setupDone":true,"soundClock":1,"soundOffsetMs":120,"manualSoundSync":true}`, 120, true, false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(c.json), 0o644); err != nil {
			t.Fatal(err)
		}
		s := LoadSettings(dir, "x")
		if s.SoundOffsetMs != c.offset || s.ManualSoundSync != c.manual || s.SyncReminder != c.ask || s.Calibration != nil {
			t.Errorf("%s: %+v", c.label, s)
		}
		// What is set from now on stays.
		s.SoundOffsetMs, s.ManualSoundSync, s.SyncReminder = 200, true, false
		if err := s.Save(dir); err != nil {
			t.Fatal(err)
		}
		if s = LoadSettings(dir, "x"); s.SoundOffsetMs != 200 || !s.ManualSoundSync || s.SyncReminder {
			t.Errorf("%s: a new correction was lost", c.label)
		}
	}
}
