package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"huntrecorder/internal/library"
)

func TestChallengeOrderAndFilters(t *testing.T) {
	now := time.Now()
	c := Challenge{ChallengeGoal: ChallengeGoal{Kind: "time", Quest: "q", Weapon: "ls", Solo: true, TimeMs: 360000, Target: 2, Limit: 4}, Started: now, Resets: []time.Time{now.Add(5 * time.Second)}}
	h := library.Hunt{ID: "win", Quest: "q", Weapon: "ls", Party: 1, Outcome: "clear", Start: 14, ClearMs: 359990}
	session := &library.Session{ID: "s", Source: "recorded", Began: now.Add(-10 * time.Second), Hunts: []library.Hunt{h}}
	add := func(id string, start float64, edit func(*library.Hunt)) {
		x := h
		x.ID = id
		x.Start = start
		edit(&x)
		session.Hunts = append(session.Hunts, x)
	}
	add("old", 2, func(*library.Hunt) {})
	add("equal", 13, func(x *library.Hunt) { x.ClearMs = 360000 })
	add("unknownParty", 11, func(x *library.Hunt) { x.Party = -1 })
	add("different", 12, func(x *library.Hunt) { x.Quest = "other" })
	add("otherWeapon", 12, func(x *library.Hunt) { x.Weapon = "gs" })
	add("review", 12, func(x *library.Hunt) { x.Outcome = "review"; x.SuggestedMs = 300000 })
	add("unfinished", 12, func(x *library.Hunt) { x.Outcome = "unfinished" })
	add("loss", 16, func(x *library.Hunt) { x.Outcome = "failed" })
	add("outsideWindow", 17, func(*library.Hunt) {})
	imported := *session
	imported.Source = "imported"
	for pass := 0; pass < 2; pass++ {
		view := c.view([]*library.Session{&imported, session}, nil)
		if len(view.Attempts) != 4 || view.Successes != 1 {
			t.Fatalf("wrong totals: %+v", view)
		}
		for i, id := range []string{"equal", "win", "", "loss"} {
			if a := view.Attempts[i]; a.Hunt != id || (i == 2 && a.Outcome != "reset") {
				t.Fatalf("attempt %d: %+v", i, a)
			}
		}
	}
	c.Kind = "faintless"
	c.Limit = 10
	c.Solo = false
	session.Hunts = []library.Hunt{{Outcome: "clear", Quest: "q", Weapon: "ls", Start: 11, Faints: -1}, {Outcome: "clear", Quest: "q", Weapon: "ls", Start: 12, Faints: 0}, {Outcome: "gaveup", Quest: "q", Weapon: "ls", Start: 13, Faints: 0}}
	v := c.view([]*library.Session{session}, nil)
	if v.Successes != 1 || len(v.Attempts) != 4 || !v.Attempts[1].Met {
		t.Fatal(v)
	}
}

func TestChallengeRestartAndConcurrentChanges(t *testing.T) {
	data := t.TempDir()
	store, err := library.Open(t.TempDir(), nil, data)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Data: data, store: store, Log: &Logger{}}
	g := ChallengeGoal{Kind: "time", TimeMs: 360000, Target: 1, Limit: 1}
	if err := a.StartChallenge(ChallengeGoal{}); err == nil {
		t.Fatal("invalid goal accepted")
	}
	if err := a.StartChallenge(g); err != nil {
		t.Fatal(err)
	}
	if err := a.StartChallenge(g); err == nil {
		t.Fatal("existing challenge replaced")
	}
	start := a.challenge.Started
	if err := a.ChangeChallenge("reset", start, 0); err != nil {
		t.Fatal(err)
	}
	if err := a.ChangeChallenge("reset", start, 0); err == nil {
		t.Fatal("stale reset accepted")
	}
	b := &App{Data: data, store: store, Log: &Logger{}}
	b.loadChallenge()
	v := b.challenge.view(store.All(), store.Quests())
	if v == nil || len(v.Attempts) != 1 || v.Revision != 1 || v.Successes != 0 {
		t.Fatal(v)
	}
	if err := b.ChangeChallenge("reset", start, 1); err == nil {
		t.Fatal("full challenge accepted a reset")
	}
	if err := b.ChangeChallenge("undo", start, 1); err != nil {
		t.Fatal(err)
	}
	if len(b.challenge.view(store.All(), store.Quests()).Attempts) != 0 {
		t.Fatal("undo did not restore attempt")
	}
	if err := b.ChangeChallenge("end", start, 2); err != nil {
		t.Fatal(err)
	}
	if b.challenge.view(store.All(), store.Quests()) != nil {
		t.Fatal("ended challenge remained")
	}
	if err := b.StartChallenge(g); err != nil {
		t.Fatal(err)
	}
	if err := b.ChangeChallenge("end", start, 0); err == nil {
		t.Fatal("stale window ended replacement challenge")
	}
	// A failed disk write must leave the in-memory version unchanged.
	if err := os.Mkdir(filepath.Join(b.Data, "challenge.json.tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := b.ChangeChallenge("reset", b.challenge.Started, 0); err == nil || b.challenge.Revision != 0 {
		t.Fatal("unsaved reset changed progress")
	}
}

func TestCatalogChallengeCountsFirstHuntsAcrossLanguages(t *testing.T) {
	c := Challenge{ChallengeGoal: ChallengeGoal{Kind: "faintless", Quest: "MISSION_600100", Target: 1, Limit: 10}}
	quests := []library.Quest{
		{ID: "en", Name: "A Silent Flash", Stars: 8}, {ID: "ja", Name: "無言の閃耀"},
		{ID: "zh", Name: "沉默的閃光", Stars: 8}, {ID: "other", Name: "A Merciless Glare"},
		{ID: "differentLevel", Name: "A Silent Flash", Stars: 9}, {ID: "unknown"},
	}
	s := &library.Session{Source: "recorded", Began: time.Now()}
	for _, q := range quests {
		s.Hunts = append(s.Hunts, library.Hunt{Quest: q.ID, Outcome: "clear", Faints: 0})
	}
	sessions := []*library.Session{s}
	if got := c.view(sessions, nil).Successes; got != 0 {
		t.Fatal(got)
	}
	if got := c.view(sessions, quests).Successes; got != 3 {
		t.Fatal(got)
	}
	c.Quest = "title:A SILENT FLASH!"
	if got := c.view(sessions, quests).Successes; got != 2 {
		t.Fatal(got)
	}
	c.Quest = "ja"
	if got := c.view(sessions, quests).Successes; got != 1 {
		t.Fatal(got)
	}
}

func TestChallengeResetCoveredOnlyByMatchingHunt(t *testing.T) {
	now := time.Now()
	c := Challenge{ChallengeGoal: ChallengeGoal{Kind: "faintless", Quest: "q", Target: 1, Limit: 3}, Started: now, Resets: []time.Time{now.Add(5 * time.Second), now.Add(20 * time.Second)}}
	s := &library.Session{Source: "recorded", Began: now, Hunts: []library.Hunt{
		{Quest: "q", Outcome: "gaveup", Start: 2, End: 6},
		{Quest: "other", Outcome: "failed", Start: 18, End: 25},
		{Quest: "q", Outcome: "clear", Start: 26, End: 45},
	}}
	v := c.view([]*library.Session{s}, nil)
	if len(v.Attempts) != 3 || v.Successes != 1 || v.Attempts[0].Outcome != "gaveup" || !v.Attempts[1].At.Equal(c.Resets[1]) {
		t.Fatal(v)
	}
	s.Hunts[0].Outcome = "unfinished"
	if first := c.view([]*library.Session{s}, nil).Attempts[0]; first.Outcome != "reset" || !first.At.Equal(c.Resets[0]) {
		t.Fatal(first)
	}
}

func TestChallengeArchiveMigrationAndAtomicEnd(t *testing.T) {
	data := t.TempDir()
	store, err := library.Open(t.TempDir(), nil, data)
	if err != nil {
		t.Fatal(err)
	}
	load := func() *App {
		a := &App{Data: data, store: store, Log: &Logger{}}
		a.loadChallenge()
		return a
	}
	now := time.Now().UTC().Add(-time.Hour)
	g := ChallengeGoal{Kind: "time", TimeMs: 360000, Quest: "q", Weapon: "ls", Solo: true, Target: 1, Limit: 2}
	path := filepath.Join(data, "challenge.json")
	if err := library.WriteJSON(path, &Challenge{ChallengeGoal: g, Started: now, Resets: []time.Time{now}}); err != nil {
		t.Fatal(err)
	}
	s, err := store.New("wilds", "Wilds", "recorded", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Update(s.ID, func(x *library.Session) error {
		x.State = library.StateReady
		x.Hunts = []library.Hunt{{Quest: "q", Weapon: "ls", Party: 1, Outcome: "clear", ClearMs: 359990}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a := load()
	if a.challenge == nil || a.challenge.ChallengeGoal != g {
		t.Fatal("old challenge missing")
	}
	if err := os.Mkdir(path+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.ChangeChallenge("end", now, 0); err == nil || a.challenge == nil || len(a.challengeHistory) != 0 {
		t.Fatal("failed save was applied")
	}
	if err := os.Remove(path + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := a.ChangeChallenge("end", now, 0); err != nil {
		t.Fatal(err)
	}
	store.Forget(s.ID)
	b := load()
	if b.challenge != nil || len(b.challengeHistory) != 1 {
		t.Fatal(b.challengeHistory)
	}
	r := b.challengeHistory[0]
	if r.Attempts != 2 || r.Successes != 1 || r.Manual != 1 || r.ChallengeGoal != g || !r.Started.Equal(now) || r.Ended.Before(now) {
		t.Fatal(r)
	}
	if err := b.StartChallenge(r.ChallengeGoal); err != nil {
		t.Fatal(err)
	}
	c := load()
	if len(c.challengeHistory) != 1 || c.challenge == nil || len(c.challenge.Resets) != 0 || !c.challenge.Started.After(now) {
		t.Fatal("retry did not start fresh")
	}
	if err := c.ChangeChallenge("end", c.challenge.Started, 0); err != nil {
		t.Fatal(err)
	}
	if h := load().challengeHistory; len(h) != 2 || h[0].Attempts != 0 || h[1] != r {
		t.Fatal(h)
	}
}

func TestStreakUsesLongestRunWithinAttemptLimit(t *testing.T) {
	now := time.Now()
	c := Challenge{ChallengeGoal: ChallengeGoal{Kind: "streak", Target: 3, Limit: 7}, Started: now, Resets: []time.Time{now.Add(15 * time.Second)}}
	s := &library.Session{Source: "recorded", Began: now}
	for i, outcome := range []string{"clear", "clear", "clear", "gaveup", "clear", "clear", "clear"} {
		s.Hunts = append(s.Hunts, library.Hunt{Start: float64(i * 10), Outcome: outcome, Faints: -1})
	}
	check := func(want int) {
		t.Helper()
		if !c.ChallengeGoal.valid() {
			t.Fatal(c)
		}
		if v := c.view([]*library.Session{s}, nil); v.Successes != want {
			t.Fatalf("got %d want %d, %+v", v.Successes, want, v.Attempts)
		}
	}
	check(2)
	c.Limit = 8
	check(3)
	c.Kind = "clear"
	check(6)
	c.Kind = "streak"
	s.Hunts = append(s.Hunts, library.Hunt{Start: 70, Outcome: "failed"})
	c.Limit = 9
	check(3)
}
