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
		{"time alone", 100, nil, NeedsReview},
		{"left", 0, map[int]vision.Banner{80: left}, GaveUp},
		{"left, with a time shown", 100, map[int]vision.Banner{80: left}, GaveUp},
		{"back to camp after the clear", 140, map[int]vision.Banner{80: clear, 110: left}, Clear},
		{"back to camp after the failure", 140, map[int]vision.Banner{80: fail, 110: left}, Failed},
		{"failed", 0, map[int]vision.Banner{80: fail}, Failed},
	} {
		if h := going(c.panel, c.emblems); len(h) != 1 || h[0].Outcome != c.want {
			t.Errorf("%s: %+v", c.name, h)
		}
	}
}

func TestBackToTitle(t *testing.T) {
	// b is a loading screen, h the game with its gauge, . a picture without one.
	for _, c := range []struct{ name, screen, want string }{
		{"title and back into the game", "hhhhhhhhhhbbbbbbb..bb....bbbbbbbhhhhhhhh", GaveUp},
		{"title, then the game is closed", "hhhhhhhhhhbbbbbbb..bb........", GaveUp},
		{"a faint", "hhhhhhhhhhbbbbbb....hhhhhhhhhhhhhhh", Unfinished},
		{"a faint, then a short fade", "hhhhhhhhhhbbbbbb....b...hhhhhhhhhhh", Unfinished},
		{"the recording ends in the quest", "hhhhhhhhhhhhhhhhhhhhhhhhh", Unfinished},
		{"the recording ends while loading", "hhhhhhhhhhhhhhhhhbbbbbbbbb", Unfinished},
	} {
		n := 25 + len(c.screen)
		h := Assemble(samples(n, func(t int, s *Sample) {
			if t >= 20 && t < 23 {
				s.Banner = vision.QuestStart
			}
			if t >= 25 {
				s.HasHealth, s.Dark = c.screen[t-25] == 'h', c.screen[t-25] == 'b'
			}
		}), float64(n))
		if len(h) != 1 || h[0].Outcome != c.want || c.want == GaveUp && h[0].End != 35 {
			t.Errorf("%s: %+v", c.name, h)
		}
	}
}

// Back in camp, a yellow tent was taken for the clear emblem of the quest that
// the player had left by the title screen.
func TestEmblemAfterTitle(t *testing.T) {
	screen := "hhhhhhhhhhbbbbbbb..bb....bbbbbbbhhhhhhhhhhhh"
	n := 25 + len(screen)
	for _, k := range []vision.Banner{vision.QuestClear, vision.QuestFail, vision.QuestLeft} {
		h := Assemble(samples(n, func(t int, s *Sample) {
			if t >= 20 && t < 23 {
				s.Banner = vision.QuestStart
			}
			if t >= 25 {
				s.HasHealth, s.Dark = screen[t-25] == 'h', screen[t-25] == 'b'
			}
			if t >= 62 && t < 66 {
				s.Banner = k
			}
		}), float64(n))
		if len(h) != 1 || h[0].Outcome != GaveUp || h[0].End != 35 {
			t.Errorf("%v: %+v", k, h)
		}
	}
}

func TestCombatReadingCannotReplaceHunt(t *testing.T) {
	s := samples(172, func(t int, s *Sample) {
		if t >= 81 && t <= 84 {
			s.Banner = vision.QuestStart
		}
		s.HasHealth = t >= 82 && t < 168
		if t == 126 {
			s.HasHealth = false
			s.HasTime, s.Time = true, vision.TimeRead{Ms: 2501410, Conf: 0.903}
		}
	})
	h := Assemble(s, 171.15)
	if len(h) != 1 || h[0].Start != 81 || h[0].Outcome != Unfinished || h[0].Results != 0 {
		t.Fatalf("combat numbers became a result: %+v", h)
	}
	s[127].HasHealth = false
	if len(resultEvents(s)) != 1 {
		t.Error("dropped a short panel with no returning gauge")
	}
}
