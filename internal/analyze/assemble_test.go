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

// going makes one quest from the start emblem at 20 s and the emblems given.
func going(panel int, emblems map[int]vision.Banner) []Hunt {
	h := Assemble(samples(420, func(t int, s *Sample) {
		if t >= 20 && t < 23 {
			s.Banner = vision.QuestStart
		}
		for at, k := range emblems {
			if t >= at && t < at+4 {
				s.Banner = k
			}
		}
		if panel > 0 && t >= panel && t < panel+10 {
			s.HasTime, s.Time = true, vision.TimeRead{Ms: 60000, Conf: 0.9}
		}
	}), 420)
	for i := range h {
		h[i].settle()
	}
	return h
}

func TestBackToCamp(t *testing.T) {
	left, clear, fail := vision.QuestLeft, vision.QuestClear, vision.QuestFail
	for _, c := range []struct {
		name    string
		panel   int
		emblems map[int]vision.Banner
		want    string
	}{
		{"left", 0, map[int]vision.Banner{80: left}, Unfinished},
		{"left, with a time shown", 100, map[int]vision.Banner{80: left}, Unfinished},
		{"back to camp after the clear", 140, map[int]vision.Banner{80: clear, 110: left}, Clear},
		{"back to camp after the failure", 140, map[int]vision.Banner{80: fail, 110: left}, Failed},
		{"failed", 0, map[int]vision.Banner{80: fail}, Failed},
	} {
		if h := going(c.panel, c.emblems); len(h) != 1 || h[0].Outcome != c.want {
			t.Errorf("%s: %+v", c.name, h)
		}
	}
}
