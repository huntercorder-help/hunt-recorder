package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/vision"
)

func open(t *testing.T) (*Store, string) {
	d := t.TempDir()
	s, err := Open(filepath.Join(d, "videos"), nil, filepath.Join(d, "data"))
	if err != nil {
		t.Fatal(err)
	}
	return s, d
}

func hunt(t *testing.T, s *Store, day int, quest string, ms int) string {
	x, err := s.New("wilds", "Monster Hunter Wilds", "recorded", time.Date(2026, 12, day, 20, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := s.MatchQuest(vision.Signature{}, false, 7, quest)
	s.Update(x.ID, func(x *Session) error {
		x.State = StateReady
		x.Hunts = []Hunt{{ID: x.ID + "-10", Outcome: analyze.Clear, Quest: q, ClearMs: ms, Start: 1, End: 1 + float64(ms)/1000, Note: "note", NamePic: "name1.png"}}
		x.Clips = []Clip{{File: "/somewhere/a.mp4"}}
		return nil
	})
	x, _ = s.Get(x.ID)
	s.SaveTimeline(x, &Timeline{T: []float64{1, 2}, Health: []float64{0.5, 0.6}})
	return x.ID
}

func TestBackup(t *testing.T) {
	a, dir := open(t)
	one, two := hunt(t, a, 1, "生命之鏈", 279440), hunt(t, a, 2, "歷戰煌雷龍的調查", 200000)
	file := filepath.Join(dir, "b.zip")
	if err := a.Backup(file, "1.5.0"); err != nil {
		t.Fatal(err)
	}
	if n, k, err := a.Restore(file); n != 0 || k != 2 || err != nil {
		t.Errorf("into itself: %d added, %d known, %v", n, k, err)
	}
	// Another computer that already knows one of the quests under its own id.
	b, _ := open(t)
	hunt(t, b, 5, "生命之鏈", 300000)
	n, k, err := b.Restore(file)
	if n != 2 || k != 0 || err != nil {
		t.Fatalf("%d added, %d known, %v", n, k, err)
	}
	x, ok := b.Get(one)
	if !ok || !x.VideoGone || len(x.Clips) != 0 || x.Hunts[0].Note != "note" || x.Hunts[0].NamePic != "" || x.Hunts[0].Quest != b.All()[0].Hunts[0].Quest {
		t.Errorf("restored: %+v", x)
	}
	if ms, ok := b.Best(x.Hunts[0].Quest, "", ""); !ok || ms != 279440 {
		t.Errorf("best %d", ms)
	}
	if tl, err := b.LoadTimeline(x); err != nil || len(tl.T) != 2 {
		t.Errorf("graphs: %v", err)
	}
	c, err := Open(b.Root, nil, b.data) // after a restart
	if err != nil || len(c.All()) != 3 || len(c.Quests()) != 2 {
		t.Errorf("after a restart: %d recordings, %d quests, %v", len(c.All()), len(c.Quests()), err)
	}
	if _, ok := c.Get(two); !ok {
		t.Error("second recording missing")
	}
	bad := filepath.Join(dir, "bad.zip")
	os.WriteFile(bad, []byte("nope"), 0o644)
	if _, _, err := b.Restore(bad); err != ErrNoBackup {
		t.Errorf("another file: %v", err)
	}
}
