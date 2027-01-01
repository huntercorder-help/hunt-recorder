package recorder

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// Totals are the final FFmpeg progress counters. Dropped counts losses
// reported by FFmpeg, never an estimate based on a configured frame limit.
type Totals struct {
	Frames     int64 `json:"frames"`
	Dropped    int64 `json:"dropped"`
	Duplicated int64 `json:"duplicated"`
}

// Use a short rolling window on the wall clock. The overall elapsed time
// includes startup and hides a slowdown late in a long recording.
type frameWindow struct {
	samples [11]struct {
		at     time.Time
		frames int64
	}
	next int
}

func (w *frameWindow) rate(now time.Time, n int64) float64 {
	x := &w.samples[w.next]
	x.at, x.frames = now, n
	w.next = (w.next + 1) % len(w.samples)
	first := w.samples[w.next]
	if first.at.IsZero() {
		first = w.samples[0]
	}
	dt := now.Sub(first.at)
	if dt < time.Second || n < first.frames {
		return 0
	}
	return float64(n-first.frames) / dt.Seconds()
}

func (r *Recording) readProgress(rd io.Reader) {
	sc := bufio.NewScanner(rd)
	var w frameWindow
	var sample Totals
	var haveFrame, haveDrop, haveDup bool
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if k == "progress" {
			if haveFrame {
				now := time.Now()
				if r.frames.Swap(sample.Frames) != sample.Frames {
					r.lastPic.Store(now.UnixMilli())
				}
				r.mu.Lock()
				r.recentFPS = w.rate(now, sample.Frames)
				if v == "end" && haveDrop && haveDup && sample.Frames > 0 {
					totals := sample
					r.totals = &totals
				}
				r.mu.Unlock()
			}
			haveFrame, haveDrop, haveDup = false, false, false
			continue
		}
		switch k {
		case "total_size", "frame", "drop_frames", "dup_frames":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				continue
			}
			switch k {
			case "frame":
				sample.Frames, haveFrame = n, true
			case "total_size":
				r.bytes.Store(n)
			case "drop_frames":
				sample.Dropped, haveDrop = n, true
			case "dup_frames":
				sample.Duplicated, haveDup = n, true
			}
		}
	}
	io.Copy(io.Discard, rd)
}

func (r *Recording) RecentFPS() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.recentFPS
}

func (r *Recording) Totals() *Totals {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.totals == nil {
		return nil
	}
	t := *r.totals
	return &t
}
