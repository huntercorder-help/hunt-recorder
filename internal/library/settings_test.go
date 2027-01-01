package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateSource(t *testing.T) {
	d := t.TempDir()
	for in, want := range map[string]string{
		`{"updateRepo":""}`:                      UpdateSource, // from an older version
		`{"updateRepo":"","autoUpdate":true}`:    "",           // cleared by the player
		`{"updateRepo":"a/b","autoUpdate":true}`: "a/b",
		`{"updateRepo":"kkwok0915-a11y/mhwilds-video-record-tool","autoUpdate":true}`: UpdateSource, // the project has moved
	} {
		os.WriteFile(filepath.Join(d, "settings.json"), []byte(in), 0o600)
		if s := LoadSettings(d, "x"); s.UpdateRepo != want || !s.AutoUpdate {
			t.Errorf("%s -> %q %v", in, s.UpdateRepo, s.AutoUpdate)
		}
	}
}

func TestSoundOffsetSettings(t *testing.T) {
	dir := t.TempDir()
	if s := LoadSettings(dir, "x"); s.SoundOffsetMs != 0 {
		t.Fatal(s.SoundOffsetMs)
	}
	for input, want := range map[int]int{-30: -30, 0: 0, 40: 40, -500: -100, 130: 130, 388: 380, 520: 500, 23: 20} {
		s := DefaultSettings("x")
		s.SoundOffsetMs = input
		if err := s.Save(dir); err != nil {
			t.Fatal(err)
		}
		if got := LoadSettings(dir, "x").SoundOffsetMs; got != want {
			t.Errorf("input %d: got %d, want %d", input, got, want)
		}
	}
}
