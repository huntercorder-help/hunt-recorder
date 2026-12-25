package analyze

import (
	"testing"

	"huntrecorder/internal/vision"
)

// samples makes one sample a second and lets set fill in what is on screen.
func samples(n int, set func(t int, s *Sample)) []Sample {
	out := make([]Sample, n)
	for i := range out {
		out[i].T = float64(i)
		set(i, &out[i])
	}
	return out
}

func session(second, emblem int) []Sample {
	return samples(420, func(t int, s *Sample) {
		switch {
		case t >= 20 && t < 23, t >= second && t < second+3:
			s.Banner = vision.QuestStart
		case t >= emblem && t < emblem+4:
			s.Banner = vision.QuestClear
		case t >= emblem+20 && t < emblem+30:
			s.HasTime, s.Time = true, vision.TimeRead{Ms: 280000, Conf: 0.9}
		}
	})
}

func TestStartFitsTheClearEmblem(t *testing.T) {
	// A second banner 19 s in, but the emblem comes 280 s after the first.
	h := Assemble(session(39, 301), 420)
	if len(h) != 1 || h[0].Start != 20 {
		t.Errorf("one hunt from the first banner: %+v", h)
	}
	// Restarted after 19 s: the emblem comes 280 s after the second.
	h = Assemble(session(39, 320), 420)
	if len(h) != 2 || h[1].Start != 39 || h[0].Outcome != Unfinished {
		t.Errorf("a retry and a clear: %+v", h)
	}
}
