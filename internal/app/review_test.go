package app

import (
	"testing"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/library"
)

func TestReviewAfterRescan(t *testing.T) {
	old := []library.Hunt{
		{Start: 2, Outcome: analyze.GaveUp, Edited: true, Note: "first", Faints: -1},
		{Start: 9, Results: 180, Outcome: analyze.Clear, ClearMs: 123450, Edited: true, Quest: "q", Weapon: "ls", Note: "confirmed"},
		{Start: 200, Outcome: analyze.Unfinished, Edited: true, Quest: "fixed name"},
		{Start: 400, Outcome: analyze.Failed, Manual: true},
	}
	fresh := []library.Hunt{
		{Start: 9, Exact: true, Results: 180, Outcome: analyze.NeedsReview, SuggestedMs: 123440},
		{Start: 201, Outcome: analyze.GaveUp},
	}
	got := mergeHunts(old, fresh, nil)
	if len(got) != 4 || got[0].Note != "first" || got[3].Start != 400 {
		t.Fatalf("lost or duplicated edits %+v", got)
	}
	h := got[1]
	if h.Outcome != analyze.Clear || h.ClearMs != 123450 || h.SuggestedMs != 0 || h.Note != "confirmed" || h.Quest != "q" || h.Weapon != "ls" || h.End != 132.45 {
		t.Fatalf("correction lost %+v", h)
	}
	if got[2].Outcome != analyze.GaveUp || got[2].Quest != "fixed name" {
		t.Fatal("name edit should not block a more certain result")
	}
}

func TestReviewNoAutomaticRewrite(t *testing.T) {
	s := &library.Session{State: library.StateReady, Analysed: true, Rules: 7, Hunts: []library.Hunt{{Outcome: analyze.Failed}}}
	if doubtful(s) {
		t.Fatal("should not rewrite previously saved failures on upgrade")
	}
	s.Rules = 6
	s.Hunts[0].Outcome = analyze.Unfinished
	if !doubtful(s) {
		t.Fatal("existing title exit recovery should still run")
	}
}

func TestDismissedAndNearbyHunts(t *testing.T) {
	s := library.Session{Hunts: []library.Hunt{
		{ID: "a", Start: 2, Outcome: analyze.NeedsReview},
		{ID: "b", Start: 100, Outcome: analyze.GaveUp, Edited: true},
	}}
	if !s.RemoveHunts("a") || s.RemoveHunts("a") {
		t.Fatal("expected one dismissal")
	}
	got := mergeHunts(s.Hunts, []library.Hunt{
		{ID: "a", Start: 2, Outcome: analyze.NeedsReview},
		{ID: "c", Start: 95, Outcome: analyze.Unfinished},
		{ID: "b", Start: 100, Outcome: analyze.NeedsReview},
	}, s.Dismissed)
	if len(got) != 2 || got[0].Outcome != analyze.Unfinished || got[1].Outcome != analyze.GaveUp {
		t.Fatalf("dismissal or correction lost after reanalysis: %+v", got)
	}
}
