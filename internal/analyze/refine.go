package analyze

import (
	"context"
	"math"
	"slices"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// mostLooks limits the close looks for one hunt.
const mostLooks = 80

// quiet is the health between two times. Sparks and scenery can only make the
// gauge look longer and red flashes hide it, so it is a low value among those
// that show any health.
func quiet(r []reading, from, to float64) (float64, bool) {
	var l []float64
	for _, x := range r {
		if x.t >= from && x.t < to && x.level > noHealth {
			l = append(l, x.level)
		}
	}
	if len(l) < 2 {
		return 0, false
	}
	slices.Sort(l)
	return l[len(l)/4], true
}

// dropIn finds the biggest sudden loss of health in a close look: when it began
// and how much was lost.
func dropIn(r []reading) (at, loss float64, ok bool) {
	before, after := 0.0, 0.0
	for _, x := range r {
		b, ok1 := quiet(r, x.t-0.7, x.t)
		a, ok2 := quiet(r, x.t+0.12, x.t+0.9)
		if ok1 && ok2 && b-a > loss+0.005 {
			at, loss, before, after, ok = x.t, b-a, b, a, true
		}
	}
	if !ok {
		return
	}
	for _, x := range r {
		if x.level > noHealth && x.level <= (before+after)/2 && x.t > at-0.3 {
			return x.t, loss, true
		}
	}
	return at, loss, true
}

// lastOf measures the blow that ended it: how much health was left, and when it
// was seen for the last time.
func lastOf(r []reading, since, until float64) (at, left float64, ok bool) {
	for _, x := range r {
		if x.t <= until && x.level > noHealth {
			at, ok = x.t, true
		}
	}
	if !ok {
		return
	}
	left, ok = quiet(r, math.Max(since, at-1.9), at+0.01)
	// Red flashes may hide the gauge in between, so it ended somewhere from then
	// until it was seen to be empty.
	return (at + until) / 2, left, ok
}

// refine measures every hit again in a close look. The quick pass sees only one
// picture a second.
func refine(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, h *Hunt) error {
	fell := func(at float64) int {
		return slices.IndexFunc(h.Down, func(f Faint) bool { return f.T == at })
	}
	out := h.Hits[:0:0]
	for i, x := range h.Hits {
		if i >= mostLooks {
			out = append(out, h.Hits[i:]...)
			break
		}
		k, to := fell(x.T), x.T+2.4
		from := x.T - 1
		if k >= 0 {
			from, to = x.T-3, x.T+0.3
		}
		var r []reading
		if err := closer(ctx, t, file, m, from, to, func(ts float64, _, gauges *vision.RGB) {
			g, ok := vision.ReadHealth(gauges)
			v := reading{ts, -1}
			if ok {
				v.level = g.Level
			}
			r = append(r, v)
		}); err != nil {
			return err
		}
		if k >= 0 {
			since := h.Start
			if n := len(out); n > 0 {
				since = out[n-1].T + 0.2
			}
			if at, left, ok := lastOf(r, since, x.T); ok {
				x = Hit{T: at, Loss: math.Round(left * GaugeHP)}
				h.Down[k].T = at
			}
		} else if at, loss, ok := dropIn(r); ok {
			if loss*GaugeHP < 3 {
				continue // health that only seemed to be more a moment before
			}
			x = Hit{T: at, Loss: math.Round(loss * GaugeHP)}
			if n := len(out); n > 0 && at-out[n-1].T < 0.35 && fell(out[n-1].T) < 0 {
				continue // the same one again
			}
		}
		out = append(out, x)
	}
	h.Hits = out
	return nil
}
