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
		faints int
		want   string
	}{
		{"clear emblem", vision.QuestClear, 0, 0, Clear},
		{"fail emblem", vision.QuestFail, 8, 3, Failed},
		{"only stars", vision.NoBanner, 8, 1, Clear},
		{"a time and three faints", vision.NoBanner, 0, 3, NeedsReview},
		{"nothing but a time", vision.NoBanner, 0, -1, NeedsReview},
		{"a time and one faint", vision.NoBanner, 0, 1, NeedsReview},
		{"back to camp", vision.QuestLeft, 0, 1, GaveUp},
		{"back to camp, stars", vision.QuestLeft, 8, 0, Clear},
	} {
		h := Hunt{Outcome: Clear, Results: 100, ClearMs: 5000, Stars: c.stars, emblem: c.emblem, Faints: c.faints}
		h.settle()
		if (c.want == NeedsReview && h.SuggestedMs != 5000) || (c.want != NeedsReview && h.SuggestedMs != 0) {
			t.Errorf("%s: unexpected suggestion %d", c.name, h.SuggestedMs)
		}
		if h.Outcome != c.want || (h.ClearMs == 0) != (c.want != Clear) {
			t.Errorf("%s: %s %d", c.name, h.Outcome, h.ClearMs)
		}
	}
	h := Hunt{Outcome: Clear} // the emblem alone, without a result panel
	if h.settle(); h.Outcome != Clear {
		t.Error("emblem without a panel")
	}
}
