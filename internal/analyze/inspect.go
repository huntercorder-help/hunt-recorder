package analyze

import (
	"context"
	"fmt"
	"math"
	"slices"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// The part of the screen that holds everything on the result panel.
const (
	panX0, panX1 = -0.32, 0.72
	panY0, panY1 = 0.100, 0.460
)

// inspect looks closely at the start and the result of one hunt.
func inspect(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, h *Hunt) error {
	if h.Exact {
		at, ok, err := onset(ctx, t, file, m, h.Start)
		if err != nil {
			return err
		}
		if ok {
			if h.Outcome == Clear {
				h.End += at - h.Start
			}
			h.Start = at
		}
	}
	if h.Outcome == Clear {
		return readPanel(ctx, t, file, m, h)
	}
	return nil
}

// onset finds the very first frame of the start banner, which is when the quest
// clock starts. Comparing two runs only works if both starts are exact.
func onset(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, near float64) (float64, bool, error) {
	from := math.Max(0, near-1.6)
	ow := m.Width * vision.OverviewH / m.Height / 2 * 2
	args := []string{"-hide_banner", "-nostats", "-loglevel", "info", "-ss", sec(from), "-t", "2.2", "-copyts", "-i", file, "-an", "-sn",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=area,format=rgb24,showinfo=checksum=0", ow, vision.OverviewH),
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"}
	first, found := 0.0, false
	run := 0
	err := frames(ctx, t, args, ow, vision.OverviewH, func(ts float64, pix []byte) error {
		if run >= 3 {
			return nil
		}
		if vision.FindBanner(&vision.RGB{W: ow, H: vision.OverviewH, Pix: pix}).Kind == vision.QuestStart {
			if run == 0 {
				first = ts
			}
			run++
			found = run >= 3 // a single odd frame does not count
		} else {
			run = 0
		}
		return nil
	})
	return first, found, err
}

// lastEmblem looks closely, several times a second, for the last clear or fail
// emblem between two times. A single odd picture does not count.
func lastEmblem(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, from, to float64) (vision.Banner, error) {
	if to-from < 0.5 {
		return vision.NoBanner, nil
	}
	ow := m.Width * vision.OverviewH / m.Height / 2 * 2
	args := []string{"-hide_banner", "-nostats", "-loglevel", "info", "-ss", sec(from), "-t", sec(to - from), "-copyts", "-i", file, "-an", "-sn",
		"-vf", fmt.Sprintf("select='isnan(prev_selected_t)+gte(t-prev_selected_t,0.24)',scale=%d:%d:flags=area,format=rgb24,showinfo=checksum=0", ow, vision.OverviewH),
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"}
	last, before := vision.NoBanner, vision.NoBanner
	err := frames(ctx, t, args, ow, vision.OverviewH, func(ts float64, pix []byte) error {
		k := vision.FindBanner(&vision.RGB{W: ow, H: vision.OverviewH, Pix: pix}).Kind
		if k == before && (k == vision.QuestClear || k == vision.QuestFail) {
			last = k
		}
		before = k
		return nil
	})
	return last, err
}

// readPanel rereads the result panel at full quality over several frames and
// takes the majority for every value.
func readPanel(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, h *Hunt) error {
	c := place(m, panX0, panX1, panY0, panY1)
	scale := math.Min(2160, math.Max(1080, float64(m.Height)))
	w, ht := int(float64(c.w)/float64(m.Height)*scale/2)*2, int(float64(c.h)/float64(m.Height)*scale/2)*2
	from := math.Max(0, h.Results-1.6)
	dur := math.Min(14, h.Done-from+1.8)
	args := []string{"-hide_banner", "-nostats", "-loglevel", "info", "-ss", sec(from), "-t", sec(dur), "-copyts", "-i", file, "-an", "-sn",
		"-vf", fmt.Sprintf("select='isnan(prev_selected_t)+gte(t-prev_selected_t,0.16)',%s,scale=%d:%d:flags=bicubic,format=rgb24,showinfo=checksum=0", c.filter(), w, ht),
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"}
	times, stars, faints, party := tally{}, tally{}, tally{}, tally{}
	first, last := -1.0, 0.0
	bestTitle, conf := -1.0, 0.0
	err := frames(ctx, t, args, w, ht, func(ts float64, pix []byte) error {
		r := vision.Region{Img: &vision.RGB{W: w, H: ht, Pix: pix}, Scale: float64(ht) / (float64(c.h) / float64(m.Height)), X0: panX0, Y0: panY0}
		tr, ok := vision.ReadTime(r.Cut(vision.TimeBox, vision.StripScale).Whiteness())
		if !ok || tr.Conf < 0.5 {
			return nil
		}
		times.add(tr.Ms, tr.Conf)
		if first < 0 {
			first = ts
		}
		last = ts
		if n := vision.CountStars(r.Cut(vision.StarBox, 1080)); n > 0 {
			stars.add(n, 1)
		}
		f, fc, fok := vision.ReadDigit(r.Cut(vision.FaintBox, vision.StripScale).Whiteness())
		p, pc, pok := vision.ReadDigit(r.Cut(vision.PartyBox, vision.StripScale).Whiteness())
		if fok && pok && fc > 0.8 && pc > 0.8 && p >= 1 && p <= 4 { // both or neither: only one page shows them
			faints.add(f, fc)
			party.add(p, pc)
		}
		// Keep the crispest picture of the quest name.
		title := r.Cut(vision.TitleBox, 1080)
		if q := float64(vision.TitleInk(title).Percentile(0.985)); q > bestTitle {
			if sig, ok := vision.SignTitle(title); ok {
				h.Panel = nil
				bestTitle, h.Sig, h.HasSig, h.Title = q, sig, true, r.Cut(vision.TitleBox, 2160)
			}
		}
		if h.Title == nil && conf < tr.Conf {
			conf, h.Panel = tr.Conf, &vision.RGB{W: w, H: ht, Pix: slices.Clone(pix)}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if ms, conf, ok := times.top(); ok {
		if ms != h.ClearMs {
			h.End += float64(ms-h.ClearMs) / 1000
			h.ClearMs = ms
		}
		h.Conf = conf
		h.Results, h.Done = first, math.Max(h.Done, last)
	}
	if n, _, ok := stars.top(); ok {
		h.Stars = n
	}
	if n, _, ok := faints.top(); ok {
		h.Faints = n
	}
	if n, _, ok := party.top(); ok {
		h.Party = n
	}
	return nil
}

// tally is a weighted vote.
type tally map[int]float64

func (t tally) add(v int, w float64) { t[v] += w }

func (t tally) top() (v int, share float64, ok bool) {
	var best, sum float64
	for k, w := range t {
		sum += w
		if w > best {
			v, best = k, w
		}
	}
	if sum == 0 {
		return 0, 0, false
	}
	return v, best / sum, true
}

// SameTitle is how alike two quest-name fingerprints must be to count as the
// same quest.
const SameTitle = 0.72
