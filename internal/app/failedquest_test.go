package app

import (
	"testing"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/library"
	"huntrecorder/internal/vision"
)

func TestFailedQuestFromResultTitle(t *testing.T) {
	store := testApp(t, t.TempDir(), nil).store
	sig := vision.Signature{Width: .17, Bits: make([]byte, vision.SigW*vision.SigH)}
	for i := range sig.Bits {
		sig.Bits[i] = byte(i * 73)
	}
	const name = "走出孤獨重獲自由"
	id, err := store.MatchQuest(sig, true, 10, name)
	if err != nil {
		t.Fatal(err)
	}
	h := []library.Hunt{
		{Outcome: analyze.Failed, Stars: 10, Sig: sig, Faints: 3},
		{Outcome: analyze.Failed, Stars: 9, Sig: sig},
		{Outcome: analyze.Failed, Stars: 10, Sig: sig, Quest: "manual"},
		{Outcome: analyze.Clear, Quest: "other"},
	}
	resolveAttempts(store, h)
	if h[0].Quest != id || h[0].Guessed || h[0].Outcome != analyze.Failed || h[0].Faints != 3 || h[0].ClearMs != 0 {
		t.Fatal("expected a named failure with its original result")
	}
	if h[1].Quest != "" || h[1].Guessed || h[2].Quest != "manual" || len(store.Quests()) != 1 {
		t.Fatal("unexpected guess, overwrite or new quest")
	}
	if _, err := store.MatchQuest(sig, true, 9, name); err != nil {
		t.Fatal(err)
	}
	if id, name := store.KnownQuest(sig, 0); id != "" || name != "" {
		t.Fatal("ambiguous difficulty should stay unknown")
	}
}
