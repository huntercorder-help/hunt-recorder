package analyze

import (
	"testing"

	"huntrecorder/internal/vision"
)

// The numbers come from a real faint: 74% health, a hit, 39%, and 2 s later the end.
func TestGoneAt(t *testing.T) {
	track := func(l ...float64) (r []reading) {
		for i, v := range l {
			r = append(r, reading{70 + float64(i)*lookEvery, v})
		}
		return
	}
	if at, _, ok := goneAt(track(.74, .63, .37, .37, .37, .26, .05, 0, 0, 0, 0, -1, -1)); !ok || at < 70.45 || at > 70.5 {
		t.Errorf("faint: %v %v", at, ok)
	}
	if _, _, ok := goneAt(track(.37, .36, .26, .05, .05, -1, -1)); !ok {
		t.Error("a faint that fades out at once is missed")
	}
	for name, l := range map[string][]float64{
		"saved at the last moment":  {.37, .05, .05, .05, .05, .12, .2, .3, -1, -1},
		"a menu over the gauges":    {.37, .37, .37, .37, -1, -1, -1, -1},
		"never had any health":      {0, 0, 0, 0, 0, -1},
		"one unreadable picture":    {.9, .9, .9, 0, -1, -1},
		"the gauge folds up (full)": {1, 1, 1, 1, 1},
	} {
		if at, _, ok := goneAt(track(l...)); ok {
			t.Errorf("%s: faint at %v", name, at)
		}
	}
}

func TestFullIsAsLongAsBefore(t *testing.T) {
	// A hunter with 100 health has a gauge two thirds as long as one with 150.
	s := samples(30, func(t int, s *Sample) {
		s.HasHealth, s.Health = true, 0.66
		if t >= 10 && t < 20 {
			s.Health, s.Full = 1, true
		}
	})
	levelFull(s)
	if hits, _ := FindHits(s, 0, 30); len(hits) != 0 || s[15].Health != 0.66 {
		t.Errorf("%v %+v", s[15].Health, hits)
	}
}

func TestLastHitAndWhereToWatch(t *testing.T) {
	s := samples(100, func(t int, s *Sample) {
		s.HasHealth, s.Health = t < 73, 1
		if t >= 60 {
			s.Health = 0.8
		}
		if t >= 71 {
			s.Health = 0.38
		}
	})
	h := Hunt{Start: 3, End: 74, Down: []Faint{{T: 73.4, From: watchFrom(s, 3, 73.4)}}}
	h.Hits, _ = FindHits(s, 3, 74)
	lastHits(s, &h)
	if n := len(h.Hits); n != 3 || h.Hits[2].T != 73.4 || h.Hits[2].Loss != 57 {
		t.Errorf("%+v", h.Hits)
	}
	if f := h.Down[0].From; f != 57 {
		t.Errorf("watch from %v", f)
	}
}

func TestRedMonster(t *testing.T) {
	// A red monster in the middle of the screen, always somewhere else.
	var l []look
	for i := 0; i < 40; i++ {
		x := 0.05 * float64(i%7)
		l = append(l, look{10 + float64(i)*lookEvery, vision.QuestFail, vision.Frame{X0: 0.6 + x, Y0: 0.3, X1: 1.1 + x, Y1: 0.7}})
	}
	if e := steady(l); len(e) != 0 {
		t.Errorf("%+v", e)
	}
	for i := range l {
		l[i].box = vision.Frame{X0: 0.6, Y0: 0.3, X1: 1.1, Y1: 0.7}
	}
	if e := steady(l); len(e) != 1 {
		t.Errorf("a frame that stays: %+v", e)
	}
}

// One reading a second from a quest that failed after three faints. The gauge
// flashes red at 30 and 33 s, sparks run across it at 73 s, and fire shines
// through the empty gauge at 77 s.
func TestCalm(t *testing.T) {
	read := []float64{.69, .69, .05, .21, .26, .05, .24, .28, -1, 0, 0, 0, -1, -1, -1, .56, .32, 1, 0, .05, .05, .16, -1, -1, -1, .75, 1, .32, .32}
	want := []float64{.69, .69, .21, .21, .26, .24, .24, .28, -1, 0, 0, 0, -1, -1, -1, .56, .32, .32, 0, .05, .05, 0, -1, -1, -1, .75, .75, .32, .32}
	s := samples(len(read), func(t int, s *Sample) {
		s.HasHealth, s.Empty, s.Health = read[t] > 0, read[t] == 0, max(0, read[t])
	})
	calm(s)
	for i, x := range s {
		v := x.Health
		if !x.HasHealth && !x.Empty {
			v = -1
		}
		if v != want[i] {
			t.Errorf("%d: %v, want %v", i, v, want[i])
		}
	}
}

func TestTold(t *testing.T) {
	// The message shows at 30 s for a friend, at 60 s for the player, whose gauge
	// is gone at once.
	s := samples(100, func(t int, s *Sample) {
		s.HasHealth, s.Health = t < 60 || t > 75, 0.9
		s.Fell = t >= 30 && t < 34 || t >= 60 && t < 64
	})
	h := Hunt{Start: 3, End: 90}
	at := told(s, 3, 93)
	addTold(s, &h, at)
	if len(at) != 2 || len(h.Down) != 1 || h.Down[0].T < 59 || h.Down[0].T > 60 {
		t.Errorf("%v %+v", at, h.Down)
	}
	if addTold(s, &h, at); len(h.Down) != 1 {
		t.Error("the same faint twice")
	}
}
