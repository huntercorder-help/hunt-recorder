package analyze

import (
	"context"
	"fmt"
	"math"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// look is what one picture shows.
type look struct {
	t    float64
	kind vision.Banner
	box  vision.Frame
}

const (
	lookEvery = 0.08 // seconds between pictures when looking closely
	steadyFor = 0.5  // an emblem is on screen for seconds, a chance likeness for a moment
	sameShow  = 1.0  // gaps up to this long belong to one appearance
	stillFor  = 0.4  // the frames of a failed or left quest stay in place for at least this long
	stillBy   = 0.03 // in screen heights
)

// steady lists the clear, fail and back-to-camp emblems that were really shown. A white shirt
// before golden steps, or the red flank of a monster, can look like one, but
// only for a fraction of a second. A red monster can do so for longer, but it
// moves, while the frame stays where it is.
func steady(l []look) (out []event) {
	for _, k := range []vision.Banner{vision.QuestClear, vision.QuestFail, vision.QuestLeft} {
		var e event
		n := 0
		var at look // since when it is in the same place
		still := 0.0
		flush := func() {
			seen := float64(n) * lookEvery
			if seen >= steadyFor && seen >= 0.4*(e.t1-e.t0) && (k == vision.QuestClear || still >= stillFor) {
				out = append(out, e)
			}
			n, still = 0, 0
		}
		for _, x := range l {
			if x.kind != k {
				continue
			}
			if n > 0 && x.t-e.t1 > sameShow {
				flush()
			}
			if n == 0 {
				e = event{kind: k, t0: x.t}
			}
			if n == 0 || x.t-e.t1 > 0.2 || !x.box.Near(at.box, stillBy) {
				at = x
			}
			still = math.Max(still, x.t-at.t+lookEvery)
			n++
			e.t1 = x.t
		}
		flush()
	}
	return out
}

// closer goes through a part of the recording many times a second, and hands
// over the whole small picture and the strip with the gauges.
func closer(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, from, to float64, fn func(ts float64, view, gauges *vision.RGB)) error {
	from = math.Max(0, from)
	if to-from < 0.3 {
		return nil
	}
	ow := m.Width * vision.OverviewH / m.Height / 2 * 2
	hw, hh := vision.HealthBox.StripSize()
	W, H := max(ow, hw), vision.OverviewH+hh
	W += W & 1
	graph := fmt.Sprintf("[0:v]select='isnan(prev_selected_t)+gte(t-prev_selected_t,%g)',split=2[a][b];[a]scale=%d:%d:flags=area,format=rgb24,pad=%d:%d:0:0:black[x];[b]%s,scale=%d:%d:flags=area,format=rgb24,pad=%d:%d:0:0:black[y];[x][y]vstack=inputs=2,showinfo=checksum=0[o]",
		lookEvery-0.005, ow, vision.OverviewH, W, vision.OverviewH, gaugeCrop(m).filter(), hw, hh, W, hh)
	args := []string{"-hide_banner", "-nostats", "-loglevel", "info", "-ss", sec(from), "-t", sec(to - from), "-copyts", "-i", file, "-an", "-sn",
		"-filter_complex", graph, "-map", "[o]", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"}
	return frames(ctx, t, args, W, H, func(ts float64, pix []byte) error {
		all := vision.RGB{W: W, H: H, Pix: pix}
		fn(ts, all.Sub(0, 0, ow, vision.OverviewH), all.Sub(0, vision.OverviewH, hw, hh))
		return nil
	})
}

// lookClosely finds the emblems between two times, many times a second.
func lookClosely(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, from, to float64) ([]event, error) {
	var l []look
	err := closer(ctx, t, file, m, from, to, func(ts float64, view, gauges *vision.RGB) {
		b := vision.FindBanner(view)
		if b.Kind <= vision.QuestStart {
			return
		}
		if b.Kind != vision.QuestClear {
			if _, ok := vision.ReadHealth(gauges); ok {
				return // the game hides the gauges when a quest has failed or was left
			}
		}
		l = append(l, look{ts, b.Kind, b.Box})
	})
	return steady(l), err
}

// lastEmblem is the last emblem other than the start between two times.
func lastEmblem(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, from, to float64) (vision.Banner, error) {
	ev, err := lookClosely(ctx, t, file, m, from, to)
	last := event{}
	for _, e := range ev {
		if e.t1 > last.t1 {
			last = e
		}
	}
	return last.kind, err
}

// doubt looks again at every emblem except the start of the quick pass, which
// sees one picture a second, and takes back those that were not really there.
func doubt(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, s []Sample) error {
	for i := 0; i < len(s); {
		k := s[i].Banner
		if k <= vision.QuestStart {
			i++
			continue
		}
		j := i
		for j+1 < len(s) && s[j+1].Banner == k && s[j+1].T-s[j].T < 2.5 {
			j++
		}
		ev, err := lookClosely(ctx, t, file, m, s[i].T-1.5, s[j].T+1.5)
		if err != nil {
			return err
		}
		real := false
		for _, e := range ev {
			real = real || e.kind == k
		}
		for ; i <= j; i++ {
			if !real {
				s[i].Banner = vision.NoBanner
			}
		}
	}
	return nil
}
