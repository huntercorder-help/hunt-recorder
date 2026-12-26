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
}

const (
	lookEvery = 0.08 // seconds between pictures when looking closely
	steadyFor = 0.5  // an emblem is on screen for seconds, a chance likeness for a moment
	sameShow  = 1.0  // gaps up to this long belong to one appearance
)

// steady lists the clear and fail emblems that were really shown. A white shirt
// before golden steps, or the red flank of a monster, can look like one, but
// only for a fraction of a second.
func steady(l []look) (out []event) {
	for _, k := range []vision.Banner{vision.QuestClear, vision.QuestFail} {
		var e event
		n := 0
		flush := func() {
			seen := float64(n) * lookEvery
			if seen >= steadyFor && seen >= 0.4*(e.t1-e.t0) {
				out = append(out, e)
			}
			n = 0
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
			n++
			e.t1 = x.t
		}
		flush()
	}
	return out
}

// lookClosely finds the emblems between two times, many times a second.
func lookClosely(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, from, to float64) ([]event, error) {
	from = math.Max(0, from)
	if to-from < 0.5 {
		return nil, nil
	}
	ow := m.Width * vision.OverviewH / m.Height / 2 * 2
	args := []string{"-hide_banner", "-nostats", "-loglevel", "info", "-ss", sec(from), "-t", sec(to - from), "-copyts", "-i", file, "-an", "-sn",
		"-vf", fmt.Sprintf("select='isnan(prev_selected_t)+gte(t-prev_selected_t,%g)',scale=%d:%d:flags=area,format=rgb24,showinfo=checksum=0", lookEvery-0.005, ow, vision.OverviewH),
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"}
	var l []look
	err := frames(ctx, t, args, ow, vision.OverviewH, func(ts float64, pix []byte) error {
		if k := vision.FindBanner(&vision.RGB{W: ow, H: vision.OverviewH, Pix: pix}).Kind; k == vision.QuestClear || k == vision.QuestFail {
			l = append(l, look{ts, k})
		}
		return nil
	})
	return steady(l), err
}

// lastEmblem is the last clear or fail emblem between two times.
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

// doubt looks again at every clear and fail emblem of the quick pass, which
// sees one picture a second, and takes back those that were not really there.
func doubt(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, s []Sample) error {
	for i := 0; i < len(s); {
		k := s[i].Banner
		if k != vision.QuestClear && k != vision.QuestFail {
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
