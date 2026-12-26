package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"huntrecorder/internal/library"
)

// A first video that is being watched when the full one is ready must not stay.
func TestReplacedVideoInUse(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Clips")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(filepath.Join(root, "x"), 0o755)
	first, full := filepath.Join(dir, "hunt.mp4"), filepath.Join(dir, "hunt (2).mp4")
	os.WriteFile(first, []byte("a"), 0o644)
	os.WriteFile(full, []byte("ab"), 0o644)
	library.WriteJSON(filepath.Join(root, "x", "session.json"), library.Session{ID: "x", Clips: []library.Clip{{File: first, Name: "hunt", Start: 10, End: 50, Part: true}}})
	st, err := library.Open(root, nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: st, subs: map[chan string]struct{}{}}
	a.ctx, a.quit = context.WithCancel(context.Background())
	olds := partsOf(st.All()[0].Clips, 12, 60)
	if len(olds) != 1 {
		t.Fatalf("parts: %v", olds)
	}
	st.Update("x", func(x *library.Session) error {
		replaceClips(x, olds, library.Clip{File: full, Name: "hunt (2)", Start: 10, End: 60})
		return nil
	})
	c := st.All()[0].Clips
	if len(c) != 2 || !c[0].Old || c[0].Part || !covers(c[1], 11, 60) || covers(c[0], 11, 50) {
		t.Fatalf("while it is watched: %+v", c)
	}
	n := 0
	defer func() { removeFile = os.Remove }()
	removeFile = func(f string) error {
		if n++; n < 2 {
			return errors.New("in use")
		}
		return os.Remove(f)
	}
	a.sweep()
	c = st.All()[0].Clips
	b, _ := os.ReadFile(first)
	if len(c) != 1 || c[0].File != first || c[0].Name != "hunt" || c[0].Old || string(b) != "ab" {
		t.Errorf("afterwards: %+v %q", c, b)
	}
}
