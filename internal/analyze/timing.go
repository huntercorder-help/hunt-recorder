package analyze

import (
	"bufio"
	"context"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"huntrecorder/internal/ffmpeg"
)

// Timing describes the saved video. Gaps count intervals of at least 250 ms,
// including loading screens. They are not a measure of lost game frames.
type Timing struct {
	Frames    int     `json:"frames"`
	FPS       float64 `json:"fps"`
	HuntFPS   float64 `json:"huntFps,omitempty"`
	Gaps      int     `json:"gaps"`
	HuntGaps  int     `json:"huntGaps"`
	LongestMs int     `json:"longestMs"`
	LongestAt float64 `json:"longestAt"`
	P95Ms     int     `json:"p95Ms"`
}

// Listen reads the waveform and video timestamps in a single pass. Stream
// copy sends packet descriptions to the second pipe without decoding video.
// Drain both pipes concurrently so a long recording cannot block the worker.
func Listen(ctx context.Context, t *ffmpeg.Tools, file string, hasAudio bool, hunts []Hunt) ([]float64, *Timing) {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-i", file}
	if hasAudio {
		args = append(args, "-vn", "-sn", "-ac", "1", "-ar", "8000", "-f", "s16le", "pipe:1")
	}
	args = append(args, "-map", "0:v:0", "-c:v", "copy", "-f", "framecrc", "pipe:2")
	cmd := t.Command(ctx, true, args...)
	audio, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil
	}
	packets, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil
	}
	if err = cmd.Start(); err != nil {
		return nil, nil
	}
	done := make(chan *Timing, 1)
	go func() { done <- readTiming(packets, hunts) }()
	loud := readLoudness(audio)
	timing := <-done
	if err := cmd.Wait(); err != nil {
		// Keep waveform support for builds without the framecrc muxer.
		if ctx.Err() == nil && hasAudio && len(loud) == 0 {
			loud = Loudness(ctx, t, file)
		}
		return loud, nil
	}
	return loud, timing
}

// A small ordered buffer restores presentation order for B-frames. Refuse
// ambiguous timestamps instead of reporting partial statistics. Keep memory
// bounded regardless of session length.
func readTiming(r io.Reader, hunts []Hunt) *Timing {
	defer io.Copy(io.Discard, r)
	var tb, first, last, longest float64
	var hist [251]int
	var out Timing
	var huntIndex, inside int
	var huntTime float64
	emit := func(at float64) bool {
		if out.Frames == 0 {
			first = at
		} else {
			if at <= last {
				return false
			}
			d := at - last
			ms := int(math.Round(1000 * d))
			hist[min(ms, 250)]++
			if d > longest {
				longest = d
				out.LongestAt = last
				out.LongestMs = ms
			}
			for huntIndex < len(hunts) && hunts[huntIndex].End <= last {
				huntIndex++
			}
			if d >= 0.25-1e-8 {
				out.Gaps++
				// Include a gap straddling the start or end of a hunt.
				if huntIndex < len(hunts) && at > hunts[huntIndex].Start {
					out.HuntGaps++
				}
			}
			if huntIndex < len(hunts) && last >= hunts[huntIndex].Start && at <= hunts[huntIndex].End {
				inside++
				huntTime += d
			}
		}
		last = at
		out.Frames++
		return true
	}
	pending := make([]float64, 0, 33)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if rate, ok := strings.CutPrefix(line, "#tb 0: "); ok {
			num, den, ok := strings.Cut(strings.TrimSpace(rate), "/")
			n, e := strconv.ParseInt(num, 10, 32)
			d, f := strconv.ParseInt(den, 10, 32)
			if !ok || e != nil || f != nil || n <= 0 || d <= 0 {
				return nil
			}
			tb = float64(n) / float64(d)
			continue
		}
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if tb == 0 || !strings.HasPrefix(line, "0,") {
			return nil
		}
		_, row, ok := strings.Cut(line[2:], ",")
		raw, _, comma := strings.Cut(row, ",")
		pts, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if !ok || !comma || e != nil {
			return nil
		}
		at := float64(pts) * tb
		if math.Abs(at) > 1e9 {
			return nil
		}
		i, _ := slices.BinarySearch(pending, at)
		pending = slices.Insert(pending, i, at)
		if len(pending) > 32 {
			if !emit(pending[0]) {
				return nil
			}
			pending = slices.Delete(pending, 0, 1)
		}
	}
	if sc.Err() != nil {
		return nil
	}
	for _, at := range pending {
		if !emit(at) {
			return nil
		}
	}
	if out.Frames < 2 || last-first < 1 {
		return nil
	}
	out.FPS = float64(out.Frames-1) / (last - first)
	if huntTime >= 5 {
		out.HuntFPS = float64(inside) / huntTime
	}
	remaining := int(math.Ceil(0.95 * float64(out.Frames-1)))
	for ms, n := range hist {
		remaining -= n
		if remaining <= 0 {
			out.P95Ms = ms
			break
		}
	}
	return &out
}
