package analyze

import (
	"context"
	"math"
	"sort"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// Outcome of an attempt.
const (
	Clear       = "clear"
	Failed      = "failed"
	GaveUp      = "gaveup"     // back to camp or to the title screen before the quest was decided
	NeedsReview = "review"     // a time was visible, but the outcome is uncertain
	Unfinished  = "unfinished" // started again, or the recording ended
)

// Hunt is one attempt at a quest. Times are seconds into the recording.
type Hunt struct {
	Outcome     string
	Start       float64
	End         float64 // when the quest clock stopped
	Results     float64 // when the result panel appeared, 0 if none
	Done        float64 // when the result panel closed
	Stop        float64 // when the screen goes blank after the result, 0 if unknown
	ClearMs     int
	SuggestedMs int // unconfirmed result time, excluded from records
	Conf        float64
	Stars       int
	Faints      int // -1 when not seen
	Party       int // -1 when not seen
	// Exact is true when the start banner was seen, so Start is accurate to a
	// frame. Otherwise it was worked out backwards from the clear time.
	Exact  bool
	Title  *vision.RGB   // picture of the quest name
	emblem vision.Banner // the big emblem seen before the result: clear, fail or none
	Panel  *vision.RGB   // picture of the whole result, if the name was not found on it
	Sig    vision.Signature
	HasSig bool
	Hits   []Hit
	Down   []Faint // when the hunter fainted
	// HealthSeen is the share of the hunt during which the gauge was readable.
	HealthSeen float64
}

// Hit is a sudden loss of health.
type Hit struct {
	T    float64 `json:"t"`
	Loss float64 `json:"loss"` // in health points, estimated
}

// Report is the outcome of analysing one recording.
type Report struct {
	Samples []Sample
	Hunts   []Hunt
}

// Run analyses a recording.
func Run(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, progress func(stage string, f float64)) (*Report, error) {
	if progress == nil {
		progress = func(string, float64) {}
	}
	sparse := t.KeyframeGap(ctx, file) > 1.35
	s, err := Skim(ctx, t, file, m, sparse, func(f float64) { progress("Looking for hunts", f*0.85) })
	if err != nil {
		return nil, err
	}
	if err := doubt(ctx, t, file, m, s); err != nil {
		return nil, err
	}
	levelFull(s)
	calm(s)
	h := Assemble(s, m.Duration)
	if len(h) > 0 {
		last := &h[len(h)-1]
		if last.Outcome == Unfinished {
			at, err := exitAtEnd(ctx, t, file, m, last.Start)
			if err != nil {
				return nil, err
			}
			if at > 0 {
				last.Outcome, last.End, last.Done = GaveUp, at, at
			}
		}
	}
	for i := range h {
		progress("Reading results", 0.85+0.13*float64(i)/float64(len(h)))
		if err := inspect(ctx, t, file, m, &h[i]); err != nil {
			return nil, err
		}
		if h[i].Results > 0 && h[i].emblem == vision.NoBanner {
			if h[i].emblem, err = lastEmblem(ctx, t, file, m, math.Max(h[i].Start, h[i].Results-beforeResult/2), h[i].Results); err != nil {
				return nil, err
			}
		}
		h[i].settle()
		if err := findFaints(ctx, t, file, m, s, &h[i]); err != nil {
			return nil, err
		}
		markFaints(s, h[i].Down)
		h[i].Hits, h[i].HealthSeen = FindHits(s, h[i].Start, h[i].End)
		lastHits(s, &h[i])
		if err := refine(ctx, t, file, m, &h[i]); err != nil {
			return nil, err
		}
		if h[i].Outcome == Unfinished {
			continue
		}
		next := 0.0
		if i+1 < len(h) {
			next = h[i+1].Start
		}
		from, to := StopWindow(h[i].Done, h[i].End, next, m.Duration)
		if h[i].Stop, err = FirstBlank(ctx, t, file, from, to); err != nil {
			return nil, err
		}
	}
	return &Report{Samples: s, Hunts: h}, nil
}

type event struct {
	kind   vision.Banner
	t0, t1 float64
}

type result struct {
	t0, t1 float64
	ms     int
	conf   float64
}

// beforeResult is how long before the result panel its emblem can have been.
const beforeResult = 90.0

// Both clears and failures can display a time. A missing emblem or an
// unreadable star rating is not positive evidence that a hunt failed.
// Star evidence still counts when leaving camp after a completed quest.
func (h *Hunt) settle() {
	if h.Outcome != Clear || h.Results == 0 {
		return
	}
	switch {
	case h.emblem == vision.QuestFail:
		h.Outcome = Failed
	case h.emblem == vision.QuestClear || h.Stars > 0:
		return
	case h.emblem == vision.QuestLeft:
		h.Outcome = GaveUp
	default:
		h.Outcome, h.SuggestedMs = NeedsReview, h.ClearMs
	}
	h.ClearMs = 0
}

// Assemble pieces skimmed samples together into hunts.
func Assemble(s []Sample, duration float64) []Hunt {
	starts, ends := bannerEvents(s)
	results := resultEvents(s)

	var out []Hunt
	used := make([]bool, len(starts))
	prev := 0.0
	for _, r := range results {
		clear := float64(r.ms) / 1000
		// The hunt began at the last start banner that leaves room for the clear
		// time. Later banners cannot belong to it; earlier ones were retried.
		pick := -1
		for i, e := range starts {
			if used[i] || e.t0 < prev-1 || e.t0 > r.t0 {
				continue
			}
			if r.t0-e.t0 >= clear-3 {
				pick = i
			}
		}
		// If the clear emblem was seen, the clock stopped just before it. A start
		// that fits that much better is the right one.
		for _, e := range ends {
			if e.kind != vision.QuestClear || e.t0 > r.t0 || e.t0 < r.t0-120 || e.t0 < prev || pick < 0 {
				continue
			}
			off := func(i int) float64 { return math.Abs(starts[i].t0 + clear - e.t0) }
			for i, x := range starts {
				if !used[i] && x.t0 >= prev-1 && x.t0 < e.t0 && off(i) < off(pick)-6 {
					pick = i
				}
			}
			break
		}
		h := Hunt{Outcome: Clear, Results: r.t0, Done: r.t1, ClearMs: r.ms, Conf: r.conf, Faints: -1, Party: -1}
		if pick >= 0 {
			used[pick] = true
			h.Start, h.Exact = starts[pick].t0, true
			h.End = h.Start + clear
		} else {
			// No banner: the clear emblem, or failing that the panel, marks the end.
			h.End = r.t0 - 5
			for _, e := range ends {
				if e.kind == vision.QuestClear && e.t0 < r.t0 && e.t0 > r.t0-40 {
					h.End = e.t0
					break
				}
			}
			h.Start = math.Max(0, h.End-clear)
		}
		for _, e := range ends { // the last one counts
			if e.kind == vision.QuestLeft && h.emblem != vision.NoBanner {
				continue // going back to camp after the quest was decided changes nothing
			}
			if e.t0 > h.Start && e.t0 > r.t0-beforeResult && e.t0 <= r.t0+1 {
				h.emblem = e.kind
			}
		}
		out = append(out, h)
		prev = r.t1
	}
	// Whatever start banners are left were attempts without a result.
	for i, e := range starts {
		if used[i] {
			continue
		}
		limit := duration
		if i+1 < len(starts) {
			limit = starts[i+1].t0
		}
		inside := false // a banner seen again during a hunt that did finish
		for _, h := range out {
			if h.Outcome == Clear && e.t0 > h.Start && e.t0 < h.Done {
				inside = true
			}
			if h.Outcome == Clear && h.Start > e.t0 && h.Start < limit {
				limit = h.Start
			}
		}
		if inside {
			continue
		}
		h := Hunt{Outcome: Unfinished, Start: e.t0, Exact: true, End: limit, Faints: -1, Party: -1}
		for _, x := range ends {
			if x.t0 > e.t0 && x.t0 < limit {
				if _, ok := toTitle(s, e.t1, x.t0, false); ok {
					break // the player had left by then, so it belongs to something else
				}
			}
			if x.t0 > e.t0 && x.t0 < limit && x.kind == vision.QuestLeft {
				h.Outcome, h.End, h.Done = GaveUp, x.t0, x.t1
				break // whatever comes after it has nothing to do with this quest
			}
			if x.t0 > e.t0 && x.t0 < limit && x.kind == vision.QuestFail {
				h.Outcome, h.End, h.Done = Failed, x.t0, x.t1
				break
			}
			if x.t0 > e.t0 && x.t0 < limit && x.kind == vision.QuestClear {
				// Cleared, but the result screen was not recorded or not readable,
				// so the time stays unknown.
				h.Outcome, h.End, h.Done = Clear, x.t0, x.t1
				break
			}
		}
		if h.Outcome == Unfinished {
			if at, ok := toTitle(s, e.t1, limit, limit == duration); ok {
				h.Outcome, h.End, h.Done = GaveUp, at, at
			}
		}
		if h.Outcome == Unfinished {
			// The gauge disappears when the player leaves the quest.
			if v := lastHealth(s, e.t0, limit); v > e.t0 {
				h.End = math.Min(limit, v+1)
			}
		}
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// A loading screen on the way to the title screen takes at least this long.
const longLoad = 3.0

// toTitle looks for the way back to the title screen between a and b, and
// returns when the quest was left. The health gauge goes, a long loading screen
// follows, then pictures without a gauge (the title), then another long loading
// screen into the game, or the recording ends there. Starting a quest again or
// fainting takes one loading screen only.
func toTitle(s []Sample, a, b float64, last bool) (float64, bool) {
	left, black := a, -1.0
	loads, title, runs := 0, 0, false
	for _, x := range s {
		if x.T <= a || x.T >= b {
			continue
		}
		if x.HasHealth && !x.Dark {
			left, black, loads, title, runs = x.T, -1, 0, 0, false
			continue
		}
		if !x.Dark {
			black, runs = -1, false
			if loads > 0 {
				title++
			}
			continue
		}
		if black < 0 {
			black = x.T
		}
		if !runs && x.T-black >= longLoad {
			if loads > 0 && title > 0 {
				return left + 1, true
			}
			loads, runs = 1, true
		}
	}
	return left + 1, last && title >= 3
}

func lastHealth(s []Sample, a, b float64) float64 {
	v := a
	for _, x := range s {
		if x.T > a && x.T < b && x.HasHealth {
			v = x.T
		}
	}
	return v
}

func bannerEvents(s []Sample) (starts, ends []event) {
	var cur event
	flush := func() {
		switch cur.kind {
		case vision.QuestStart:
			// Two start banners cannot come within a few seconds of each other.
			if n := len(starts); n > 0 && cur.t0-starts[n-1].t1 < 5 {
				starts[n-1].t1 = cur.t1
			} else {
				starts = append(starts, cur)
			}
		case vision.QuestClear, vision.QuestFail, vision.QuestLeft:
			ends = append(ends, cur)
		}
		cur = event{}
	}
	for _, x := range s {
		if x.Banner == vision.NoBanner {
			if cur.kind != vision.NoBanner && x.T-cur.t1 > 2.5 {
				flush()
			}
			continue
		}
		if x.Banner != cur.kind {
			flush()
			cur = event{kind: x.Banner, t0: x.T}
		}
		cur.t1 = x.T
	}
	flush()
	return
}

func resultEvents(s []Sample) []result {
	var out []result
	for i := 0; i < len(s); {
		if !s[i].HasTime {
			i++
			continue
		}
		// Collect one appearance of the panel, allowing brief gaps.
		votes := map[int]float64{}
		best := map[int]float64{}
		r := result{t0: s[i].T}
		j := i
		for k := i; k < len(s) && s[k].T-s[j].T <= 3.2; k++ {
			if s[k].HasTime {
				votes[s[k].Time.Ms] += s[k].Time.Conf
				best[s[k].Time.Ms] = math.Max(best[s[k].Time.Ms], s[k].Time.Conf)
				j = k
			}
		}
		r.t1 = s[j].T
		var top float64
		for ms, v := range votes {
			if v > top {
				top, r.ms, r.conf = v, ms, best[ms]
			}
		}
		// Damage numbers can resemble a result time for one frame while the
		// health gauge stays visible on either side. A real panel hides it.
		// Keep brief genuine panels, including imports that start mid-quest.
		if i == j && i > 0 && i+1 < len(s) && s[i-1].HasHealth && s[i+1].HasHealth &&
			s[i+1].T-s[i-1].T <= 3 {
			i++
			continue
		}
		// Hiding and showing the panel again is still the same result.
		if n := len(out); n > 0 && out[n-1].ms == r.ms && r.t0-out[n-1].t1 < 60 {
			out[n-1].t1 = r.t1
		} else {
			out = append(out, r)
		}
		i = j + 1
	}
	return out
}

// GaugeHP is what a completely full gauge is worth.
const GaugeHP = 150

// FindHits lists sudden drops of the health gauge during a hunt.
func FindHits(s []Sample, a, b float64) (hits []Hit, seen float64) {
	var last *Sample
	n, have := 0, 0
	open := false // the current drop may continue into the next sample
	for i := range s {
		x := &s[i]
		if x.T < a || x.T > b {
			continue
		}
		n++
		if !x.HasHealth {
			open = false
			continue
		}
		have++
		if last != nil && x.T-last.T <= 3.5 {
			if d := last.Health - x.Health; d >= 0.035 {
				hp := math.Round(d * GaugeHP)
				if open && len(hits) > 0 {
					hits[len(hits)-1].Loss += hp
				} else {
					hits = append(hits, Hit{T: last.T, Loss: hp})
				}
				open = true
			} else {
				open = false
			}
		}
		last = x
	}
	if n > 0 {
		seen = float64(have) / float64(n)
	}
	return
}
