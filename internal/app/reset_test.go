package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/recorder"
)

// A reset changes choices only: every file, the folders and the tested setup stay.
func TestResetSettings(t *testing.T) {
	data, folder, older := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", data)
	t.Setenv("XDG_DATA_HOME", data)
	files := map[string]string{
		filepath.Join(folder, "x", "session.json"):  "",
		filepath.Join(folder, "x", "recording.mkv"): "video",
		filepath.Join(folder, "Clips", "hunt.mp4"):  "clip",
		filepath.Join(older, "y", "recording.mkv"):  "older video",
		filepath.Join(data, "quests.json"):          "[]",
	}
	for f, s := range files {
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(s), 0o644)
	}
	library.WriteJSON(filepath.Join(folder, "x", "session.json"), library.Session{ID: "x"})
	b, _ := os.ReadFile(filepath.Join(folder, "x", "session.json"))
	files[filepath.Join(folder, "x", "session.json")] = string(b)

	st, err := library.Open(folder, []string{older}, data)
	if err != nil {
		t.Fatal(err)
	}
	before := len(st.All())
	a := &App{Data: data, Log: OpenLog(filepath.Join(data, "app.log")), store: st, wake: make(chan struct{}, 1), subs: map[chan string]struct{}{}}
	a.ctx, a.quit = context.WithCancel(context.Background())
	a.quit() // nothing may go to the network
	pipe := &recorder.Pipeline{}
	a.set = library.DefaultSettings(folder)
	a.set.Older, a.set.UILanguage, a.set.Language, a.set.Weapon, a.set.SetupDone = []string{older}, "ja", "ja", "ls", true
	a.set.Encoders, a.set.Pipeline = []string{"h264_nvenc"}, pipe
	a.set.Auto, a.set.Analyse, a.set.AutoUpdate, a.set.Notify, a.set.Popup = false, false, false, false, false
	a.set.Quality, a.set.FPS, a.set.Height, a.set.Mic, a.set.MicDevice, a.set.KeepDays = "high", 120, 1080, true, "m", 3
	a.set.HotSave, a.set.HotMark, a.set.ExtraGames, a.set.MinFreeGB = "Ctrl+Shift+F9", "Ctrl+Shift+F8", []string{"a.exe"}, 50
	platform.SetAutoStart(true)
	if err := a.ResetSettings(); err != nil {
		t.Fatal(err)
	}
	s, d := a.set, library.DefaultSettings(folder)
	if s.Quality != d.Quality || s.FPS != d.FPS || s.Height != 0 || s.Mic || s.MicDevice != "" || s.KeepDays != 0 || !s.Auto || !s.Analyse || !s.AutoUpdate || !s.Notify || !s.Popup ||
		s.HotSave != d.HotSave || s.HotMark != d.HotMark || len(s.ExtraGames) != 0 || s.MinFreeGB != d.MinFreeGB || !s.GameOnly {
		t.Errorf("not back to default: %+v", s)
	}
	if s.Folder != folder || len(s.Older) != 1 || s.Older[0] != older || s.UILanguage != "ja" || s.Language != "ja" || s.Weapon != "ls" || !s.SetupDone || s.Pipeline != pipe || len(s.Encoders) != 1 {
		t.Errorf("should have stayed: %+v", s)
	}
	if platform.AutoStart() != platform.AutoStartOff {
		t.Error("still opens with Windows")
	}
	if l := library.LoadSettings(data, "elsewhere"); l.Folder != folder || l.KeepDays != 0 || l.Quality != d.Quality || !l.SetupDone {
		t.Errorf("saved: %+v", l)
	}
	for f, want := range files {
		if b, err := os.ReadFile(f); err != nil || string(b) != want {
			t.Errorf("%s changed: %q %v", f, b, err)
		}
	}
	if len(a.store.All()) != before {
		t.Errorf("recordings listed: %d, before %d", len(a.store.All()), before)
	}
}
