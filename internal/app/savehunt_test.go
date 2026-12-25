package app

import (
	"testing"

	"huntrecorder/internal/library"
)

func TestHuntAt(t *testing.T) {
	h := []library.Hunt{{Start: 100, End: 400, Done: 420}, {Start: 450, End: 700}, {Start: 3000, End: 3300}}
	for _, c := range []struct {
		t    float64
		want int
	}{
		{50, -1},   // before any hunt
		{200, 0},   // while playing
		{430, 0},   // on the way back
		{455, 0},   // the next one has only just begun
		{470, 1},   // well into the next one
		{710, 1},   // just after it
		{1400, -1}, // long after it
		{3005, 2},  // nothing recent before this one
		{9000, -1},
	} {
		if got := huntAt(h, c.t); got != c.want {
			t.Errorf("at %.0f s: hunt %d, want %d", c.t, got, c.want)
		}
	}
	if huntAt(nil, 10) != -1 {
		t.Error("no hunts")
	}
}
