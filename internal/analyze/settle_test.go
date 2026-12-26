package analyze

import (
	"testing"

	"huntrecorder/internal/vision"
)

func TestSettle(t *testing.T) {
	for _, c := range []struct {
		name   string
		emblem vision.Banner
		stars  int
		want   string
	}{
		{"clear emblem", vision.QuestClear, 0, Clear},
		{"fail emblem", vision.QuestFail, 8, Failed},
		{"only stars", vision.NoBanner, 8, Clear},
		{"nothing but a time", vision.NoBanner, 0, Failed},
	} {
		h := Hunt{Outcome: Clear, Results: 100, ClearMs: 5000, Stars: c.stars, emblem: c.emblem}
		h.settle()
		if h.Outcome != c.want || (h.ClearMs == 0) != (c.want == Failed) {
			t.Errorf("%s: %s %d", c.name, h.Outcome, h.ClearMs)
		}
	}
	h := Hunt{Outcome: Clear} // the emblem alone, without a result panel
	if h.settle(); h.Outcome != Clear {
		t.Error("emblem without a panel")
	}
}
