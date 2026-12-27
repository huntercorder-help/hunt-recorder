package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"huntrecorder/internal/library"
)

func put(t *testing.T, f string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("something"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func there(f string) bool { _, err := os.Stat(f); return err == nil }

func testApp(t *testing.T, root string, older []string) *App {
	t.Helper()
	t.Setenv("WR_HOME", t.TempDir())
	st, err := library.Open(root, older, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: st, subs: map[chan string]struct{}{}, jobs: map[string]*job{}}
	a.Log = OpenLog(filepath.Join(t.TempDir(), "app.log"))
	a.ctx, a.quit = context.WithCancel(context.Background())
	t.Cleanup(a.quit)
	return a
}

// The notes in a recording's folder may come from somebody else. Whatever they
// say, the app must not delete or change a file that is not its own.
func TestForeignNotes(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	video, clip, old, part := put(t, filepath.Join(other, "family.mkv")), put(t, filepath.Join(other, "a.mp4")), put(t, filepath.Join(other, "b.mp4")), put(t, filepath.Join(other, "c.mp4"))
	up, _ := filepath.Rel(filepath.Join(root, "x"), video)
	began := time.Now().AddDate(0, 0, -90)
	hunts := []library.Hunt{{ID: "h1", Outcome: "failed"}}
	for id, f := range map[string]string{"x": up, "y": video} {
		put(t, filepath.Join(root, id, "recording.mkv"))
		library.WriteJSON(filepath.Join(root, id, "session.json"), library.Session{ID: id, Source: "recorded", State: library.StateReady, File: f, Began: began, Hunts: hunts,
			Clips: []library.Clip{{File: clip, Name: "a"}, {File: old, Name: "b", Old: true}, {File: part, Name: "c", Part: true, Start: 1, End: 9}, {File: filepath.Join(root, "Clips", "..", "..", filepath.Base(other), "a.mp4")}}})
	}
	a := testApp(t, root, nil)
	for _, id := range []string{"x", "y"} {
		s, _ := a.store.Get(id)
		if s.Video() != filepath.Join(root, id, "recording.mkv") {
			t.Errorf("%s: the video is taken to be %s", id, s.Video())
		}
		if err := a.DropVideo(id, false, true); err != nil {
			t.Error(err)
		}
		if there(filepath.Join(root, id, "recording.mkv")) {
			t.Error("its own video was not deleted")
		}
	}
	a.sweep()
	a.DeleteClip(clip)
	a.DeleteClip(part)
	if _, err := a.writeClip("c", []library.Clip{{File: part, Part: true}}, func(o string) error { return os.WriteFile(o, []byte("new"), 0o644) }); err != nil {
		t.Error(err)
	}
	for _, f := range []string{video, clip, old, part} {
		if !there(f) {
			t.Errorf("%s was deleted", filepath.Base(f))
		}
	}
}

// Clips made before the folder was changed, or before it was moved, still work.
func TestClipFolders(t *testing.T) {
	root, before := t.TempDir(), t.TempDir()
	mine, earlier, moved := put(t, filepath.Join(root, "Clips", "1.mp4")), put(t, filepath.Join(before, "Clips", "2.mp4")), put(t, filepath.Join(root, "Clips", "3.mp4"))
	put(t, filepath.Join(root, "x", "recording.mkv"))
	library.WriteJSON(filepath.Join(root, "x", "session.json"), library.Session{ID: "x", Source: "recorded", State: library.StateReady, File: "recording.mkv",
		Clips: []library.Clip{{File: mine}, {File: earlier}, {File: `D:\Old place\Clips\3.mp4`}}})
	a := testApp(t, root, []string{before})
	s, _ := a.store.Get("x")
	if len(s.Clips) != 3 || s.Clips[2].File != moved {
		t.Fatalf("clips: %+v", s.Clips)
	}
	for _, f := range []string{mine, earlier, moved} {
		if err := a.DeleteClip(f); err != nil || there(f) {
			t.Errorf("%s was not deleted: %v", f, err)
		}
	}
}

// Deleting for good takes what the app made and nothing else in the folder.
func TestClearFolder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "x")
	for _, n := range []string{"recording.mkv", "session.json", "timeline.json", "pictures/name1.png", "pictures/result2.png", "pictures/scan3.png"} {
		put(t, filepath.Join(dir, n))
	}
	if err := clearFolder(dir); err != nil || there(dir) {
		t.Errorf("the folder is still there: %v", err)
	}
	a := testApp(t, root, nil)
	letter, photo := put(t, filepath.Join(dir, "letter.txt")), put(t, filepath.Join(dir, "pictures", "holiday.png"))
	put(t, filepath.Join(dir, "recording.mkv"))
	a.discard(&library.Session{ID: "x", Source: "recorded", Dir: dir})
	if !there(letter) || !there(photo) || there(filepath.Join(dir, "recording.mkv")) {
		t.Error("the wrong files were deleted")
	}
	far := put(t, filepath.Join(t.TempDir(), "x", "recording.mkv"))
	a.discard(&library.Session{ID: "y", Source: "recorded", Dir: filepath.Dir(far)})
	a.discard(&library.Session{ID: "z", Source: "recorded", Dir: root})
	if !there(far) || !there(root) {
		t.Error("a folder elsewhere was cleared")
	}
}

// A video the player added is never rewritten, even if the app closed just then.
func TestImportedStays(t *testing.T) {
	root := t.TempDir()
	video := put(t, filepath.Join(t.TempDir(), "mine.mp4"))
	for id, f := range map[string]string{"x": video, "y": ""} {
		os.MkdirAll(filepath.Join(root, id), 0o755)
		library.WriteJSON(filepath.Join(root, id, "session.json"), library.Session{ID: id, Source: "imported", State: library.StateRecording, File: f, Hunts: []library.Hunt{}})
	}
	a := testApp(t, root, nil)
	a.recover()
	s, ok := a.store.Get("x")
	if b, _ := os.ReadFile(video); string(b) != "something" || !ok || s.State != library.StateAnalysing {
		t.Errorf("the video or its entry changed: %q %+v", b, s)
	}
	if _, ok := a.store.Get("y"); ok || there(filepath.Join(root, "y")) {
		t.Error("an entry without a video stayed")
	}
}
