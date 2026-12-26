package analyze

import (
	"cmp"
	"context"
	"math"
	"slices"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// Faint is a moment at which the hunter ran out of health.
type Faint struct {
	T    float64 `json:"t"`
	From float64 `json:"from"` // where to start watching to see how it came about
}

const (
	noHealth  = 0.08 // a reading up to this is as good as none: the tick itself has a width
	watchMost = 20.0 // seconds before a faint that are worth watching
	watchLess = 8.0
)

// reading is what the gauges show at one moment of a close look.
type reading struct {
	t     float64
	level float64 // 0 when nothing is left, -1 without gauges
}

// levelFull gives a folded gauge, which means full, the length it had when it
// was last open. The longest gauge belongs to a hunter who has eaten well.
func levelFull(s []Sample) {
	for i := 0; i < len(s); {
		if !s[i].Full {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j].Full {
			j++
		}
		most := 0.0
		for k := i - 1; k >= 0 && s[i].T-s[k].T <= 5; k-- {
			if s[k].HasHealth {
				most = math.Max(most, s[k].Health)
			}
		}
		if most < 0.5 {
			for k := j; k < len(s) && s[k].T-s[j-1].T <= 3; k++ {
				if s[k].HasHealth && !s[k].Full {
					most = math.Max(most, s[k].Health)
				}
			}
		}
		if most < 0.5 {
			most = 1
		}
		for ; i < j; i++ {
			s[i].Health = most
		}
	}
}

// calm removes readings that cannot be. On low health the gauge flashes in a red
// that looks like lost health, and sparks as wide as the longest gauge run across
// it. Both last for a moment. Health that is really gone stays gone until the
// gauges leave the screen.
func calm(s []Sample) {
	gauge := func(i int) bool { return s[i].HasHealth || s[i].Empty }
	for i := 0; i < len(s); {
		if !gauge(i) {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && gauge(j) && s[j].T-s[j-1].T < 2.4 {
			j++
		}
		calmOne(s[i:j])
		i = j
	}
}

func calmOne(s []Sample) {
	const moment = 2.2
	set := func(x *Sample, v float64) { x.HasHealth, x.Empty, x.Health = true, false, v }
	low := func(x Sample) bool { return x.Empty || x.Health <= noHealth }
	for i := 1; i < len(s); i++ { // sparks
		if s[i].Full || s[i].Health < 0.93 || s[i].Health < s[i-1].Health+0.2 {
			continue
		}
		j := i
		for j < len(s) && s[j].Health >= 0.93 && !s[j].Full {
			j++
		}
		if j < len(s) && s[j].T-s[i].T <= moment && s[j].Health <= s[i-1].Health+0.12 {
			for ; i < j; i++ {
				set(&s[i], s[i-1].Health)
			}
		}
	}
	for i := 0; i < len(s); i++ {
		if !low(s[i]) {
			continue
		}
		j := i
		for j < len(s) && low(s[j]) {
			j++
		}
		if j == len(s) {
			return
		}
		if s[j].T-s[i].T >= moment {
			for k := j; k < len(s); k++ { // scenery shining through the empty gauge
				if !low(s[k]) && s[len(s)-1].T-s[k].T < moment {
					s[k].HasHealth, s[k].Empty, s[k].Health = false, true, 0
				}
			}
		} else {
			v := s[j].Health
			if i > 0 {
				v = math.Min(v, s[i-1].Health)
			}
			for k := i; k < j; k++ {
				set(&s[k], v)
			}
		}
		i = j
	}
}

// goneAt finds the moment at which health ran out for good, and for how long the
// empty gauge was shown until the game took it off the screen. Somebody who just
// survives gets health back while the gauges are still there.
func goneAt(r []reading) (at, long float64, ok bool) {
	var g []reading
	for _, x := range r {
		if x.level >= 0 {
			g = append(g, x)
		}
	}
	for i := 1; i < len(g); i++ {
		if g[i].level > noHealth || g[i-1].level <= noHealth {
			continue
		}
		n, first := 0, 0 // empty ones until the end, and among the first six
		for k, x := range g[i:] {
			if x.level <= noHealth {
				n++
				if k < 6 {
					first++
				}
			}
		}
		rest := len(g) - i
		if n >= 2 && n*10 >= rest*7 && first*10 >= min(rest, 6)*7 {
			at := g[i].t
			for _, x := range g[i:] { // a red flash just before the end
				if x.level > noHealth && x.t < g[i].t+0.6 {
					at = x.t + lookEvery
				}
			}
			return at, g[len(g)-1].t - at, true
		}
	}
	return 0, 0, false
}

// told lists when the message about a faint appeared.
func told(s []Sample, from, to float64) (at []float64) {
	last := -10.0
	for _, x := range s {
		if !x.Fell || x.T < from || x.T > to {
			continue
		}
		if x.T-last > 4 {
			at = append(at, x.T)
		}
		last = x.T
	}
	return
}

// addTold adds the faints that only the message tells about, because the gauges
// went off the screen at once. While somebody else in the party faints, the
// player's own gauge stays and has health in it.
func addTold(s []Sample, h *Hunt, at []float64) {
	for _, m := range at {
		known, other, t := false, false, m-0.5
		for _, f := range h.Down {
			known = known || f.T > m-7 && f.T < m+3
		}
		for _, x := range s {
			if x.HasHealth && x.T < m && x.T > m-3 {
				t = math.Min(x.T+0.3, m)
			}
			other = other || x.HasHealth && x.Health > noHealth && x.T >= m && x.T < m+3.5
		}
		if !known && !other {
			h.Down = append(h.Down, Faint{T: t, From: watchFrom(s, h.Start, t)})
		}
	}
	slices.SortFunc(h.Down, func(a, b Faint) int { return cmp.Compare(a.T, b.T) })
}

// findFaints looks closely at every moment of a hunt at which the gauges went
// away, and at the messages of the game.
func findFaints(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, s []Sample, h *Hunt) error {
	until := math.Max(h.End, h.Done) + 1
	if h.Outcome == Clear {
		until = h.End + 1
	}
	messages := told(s, h.Start, until+3)
	last := -1 // the last picture with gauges
	for i := range s {
		x := &s[i]
		if !(x.HasHealth || x.Empty) || x.T < h.Start || x.T > until {
			continue
		}
		last = i
		next := m.Duration
		if i+1 < len(s) {
			next = s[i+1].T
		}
		// Is this the last picture with gauges for a while?
		gone, black := true, false
		for j := i + 1; j < len(s) && s[j].T < x.T+3.4; j++ {
			gone = gone && (s[j].T >= x.T+2.4 || !(s[j].HasHealth || s[j].Empty))
			black = black || s[j].Dark
		}
		if !gone || x.Full {
			continue
		}
		from := x.T - 1.5
		for j := i; j >= 0 && x.T-s[j].T < 12 && (s[j].Empty || s[j].HasHealth && s[j].Health <= noHealth); j-- {
			from = s[j].T - 1.5
		}
		var r []reading
		if err := closer(ctx, t, file, m, from, next+0.2, func(ts float64, _, gauges *vision.RGB) {
			g, ok := vision.ReadHealth(gauges)
			v := reading{ts, -1}
			if ok {
				v.level = g.Level
			}
			r = append(r, v)
		}); err != nil {
			return err
		}
		// The screen goes black on the way back to the camp. Without that, the
		// gauge may just have been flashing when a menu covered it.
		if at, long, ok := goneAt(r); ok && (black || long > 1 || slices.ContainsFunc(messages, func(m float64) bool { return m > at-1 && m < at+4 })) {
			h.Down = append(h.Down, Faint{T: at, From: watchFrom(s, h.Start, at)})
		}
	}
	addTold(s, h, messages)
	// The faint that ends a quest takes the gauges off the screen at once, with
	// whatever health was on them. If the message was not seen either, only little
	// health speaks for a faint: time may have run out, or a friend fainted.
	if n := len(h.Down); h.Outcome == Failed && last >= 0 && s[last].HasHealth && !s[last].Full && h.End-s[last].T < 8 &&
		len(messages) == 0 && h.Faints != n && s[last].Health < 0.5 && (n == 0 || s[last].T-h.Down[n-1].T > 8) {
		at := s[last].T + 0.3
		h.Down = append(h.Down, Faint{T: at, From: watchFrom(s, h.Start, at)})
	}
	return nil
}

// watchFrom is a moment before the trouble began: before the last time that
// health was as good as full, within reason.
func watchFrom(s []Sample, start, at float64) float64 {
	full := 0.0
	for _, x := range s {
		if x.HasHealth && x.T >= start && x.T < at && x.T > at-120 {
			full = math.Max(full, x.Health)
		}
	}
	from := at - watchMost
	for _, x := range s {
		if x.HasHealth && x.T < at && x.Health >= full*0.9 && x.T-2 > from {
			from = x.T - 2
		}
	}
	return math.Max(start, math.Min(from, at-watchLess))
}

// markFaints lets the health line reach the bottom at every faint and stay there
// until the gauges leave the screen.
func markFaints(s []Sample, down []Faint) {
	for _, f := range down {
		for i := range s {
			x := &s[i]
			if x.T < f.T {
				continue
			}
			if !x.HasHealth && !x.Empty && x.T > f.T+1.5 || x.T > f.T+8 || x.HasHealth && x.Health > 0.4 {
				break
			}
			if x.HasHealth || x.Empty {
				x.HasHealth, x.Empty, x.Health = true, false, 0
			}
		}
	}
}

// lastHits makes sure that the blow that ended it is among the hits. The quick
// pass sees one picture a second and may miss the empty gauge.
func lastHits(s []Sample, h *Hunt) {
	for _, f := range h.Down {
		known := false
		for i := len(h.Hits) - 1; i >= 0 && !known; i-- {
			if known = math.Abs(h.Hits[i].T-f.T) <= 2.6; known {
				h.Hits[i].T = f.T
			}
		}
		left := 0.0
		for _, x := range s {
			if x.HasHealth && x.T < f.T && x.T > f.T-5 {
				left = x.Health
			}
		}
		if known || left*GaugeHP < 1 {
			continue
		}
		i := 0
		for i < len(h.Hits) && h.Hits[i].T < f.T {
			i++
		}
		h.Hits = append(h.Hits[:i:i], append([]Hit{{T: f.T, Loss: math.Round(left * GaugeHP)}}, h.Hits[i:]...)...)
	}
}
