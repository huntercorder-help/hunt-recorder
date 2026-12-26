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
