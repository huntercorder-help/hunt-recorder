package analyze

import (
	"testing"

	"huntrecorder/internal/vision"
)

func shown(k vision.Banner, from, to float64) (l []look) {
	for t := from; t < to; t += lookEvery {
		l = append(l, look{t: t, kind: k})
	}
	return l
}

func TestSteady(t *testing.T) {
	// Lengths measured in a real recording of a hunt that was left: red scales
	// for up to 0.1 s, several times, and a shirt before golden steps for 0.2 s.
	var l []look
	for _, at := range []float64{8.52, 8.73, 10.58, 10.75, 10.88, 11.55, 13.7} {
		l = append(l, shown(vision.QuestFail, at, at+0.08)...)
	}
	l = append(l, shown(vision.QuestClear, 47.72, 47.92)...)
	if e := steady(l); len(e) != 0 {
		t.Errorf("chance likenesses: %+v", e)
	}
	l = append(l, shown(vision.QuestFail, 60, 62.5)...)
	l = append(l, shown(vision.QuestClear, 100, 101)...)
	l = append(l, shown(vision.QuestClear, 101.6, 103)...) // moves behind the hunter's pose
	e := steady(l)
	if len(e) != 2 || e[0].kind != vision.QuestClear || e[0].t1 < 102.8 || e[1].kind != vision.QuestFail {
		t.Errorf("real ones: %+v", e)
	}
}
