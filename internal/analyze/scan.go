// Package analyze finds the hunts in a recording and reads their results.
//
// It only ever looks at the video file. It works in three steps: skim the whole
// recording once per second, look closely at the moments that matter, then piece
// the findings together into hunts.
package analyze

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
)

// Sample is what one skimmed frame shows.
type Sample struct {
	T         float64
	Banner    vision.Banner
	Time      vision.TimeRead
	HasTime   bool
	Health    float64
	HasHealth bool
	Full      bool // the gauge is folded up because health is full
	Empty     bool // the gauges are on screen, but no health is left
	Fell      bool // the message that a hunter fainted is shown
	Motion    float64
	Dark      bool // a loading screen: black but for a small sign or message
}

// see takes over what the health gauge shows.
func (s *Sample) see(g vision.Gauge, ok bool) {
	s.Health, s.HasHealth, s.Full, s.Empty = g.Level, ok && !g.Empty, g.Folded, ok && g.Empty
}

type crop struct{ x, y, w, h int }

func (c crop) filter() string { return fmt.Sprintf("crop=%d:%d:%d:%d", c.w, c.h, c.x, c.y) }

// place turns a box measured in screen heights into source pixels.
func place(m ffmpeg.Media, x0, x1, y0, y1 float64) crop {
	H := float64(m.Height)
	cx := float64(m.Width) / 2
	c := crop{x: int(math.Round(cx + x0*H)), y: int(math.Round(y0 * H))}
	c.w = int(math.Round(cx+x1*H)) - c.x
	c.h = int(math.Round(y1*H)) - c.y
	if c.x < 0 {
		c.w += c.x
		c.x = 0
	}
	if c.x+c.w > m.Width {
		c.w = m.Width - c.x
	}
	return c
}

// gaugeCrop is the part of the picture with the health and stamina gauges.
func gaugeCrop(m ffmpeg.Media) crop {
	left := -float64(m.Width) / 2 / float64(m.Height)
	b := vision.HealthBox
	return place(m, left+b.X0, left+b.X1, b.Y0, b.Y1)
}

var ptsRe = regexp.MustCompile(`Parsed_showinfo.*\bn:\s*\d+.*?pts_time:\s*([-0-9.e+]+)`)

// frames runs FFmpeg and hands each decoded picture to fn with its time.
func frames(ctx context.Context, t *ffmpeg.Tools, args []string, w, h int, fn func(ts float64, pix []byte) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := t.Command(ctx, true, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	times := make(chan float64, 4096)
	tail := &ffmpeg.Tail{}
	go func() {
		defer close(times)
		tail.Scan(stderr, func(l string) {
			if m := ptsRe.FindStringSubmatch(l); m != nil {
				v, _ := strconv.ParseFloat(m[1], 64)
				select {
				case times <- v:
				case <-ctx.Done():
				}
			}
		})
	}()
	buf := make([]byte, w*h*3)
	var ferr error
	for {
		if _, err := io.ReadFull(stdout, buf); err != nil {
			break
		}
		ts, ok := <-times
		if !ok {
			ferr = fmt.Errorf("FFmpeg gave no timestamps")
			break
		}
		if ferr = fn(ts, buf); ferr != nil {
			break
		}
	}
	if ferr != nil {
		cancel()
	}
	for range times {
	}
	err = cmd.Wait()
	if ferr != nil {
		return ferr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("FFmpeg could not read the video: %s", lastLine(tail.String()))
	}
	return nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// Skim looks at about one frame per second of the whole recording. All the
// interesting regions are packed into one small picture per frame, so only one
// decoding pass is needed.
func Skim(ctx context.Context, t *ffmpeg.Tools, file string, m ffmpeg.Media, sparseKeys bool, progress func(float64)) ([]Sample, error) {
	ow := m.Width * vision.OverviewH / m.Height / 2 * 2
	tw, th := vision.TimeBox.StripSize()
	hw, hh := vision.HealthBox.StripSize()
	W := max(ow, tw, hw)
	W += W & 1
	H := vision.OverviewH + th + hh
	tc := place(m, vision.TimeBox.X0, vision.TimeBox.X1, vision.TimeBox.Y0, vision.TimeBox.Y1)
	hc := gaugeCrop(m)
	pad := func(h int) string { return fmt.Sprintf("format=rgb24,pad=%d:%d:0:0:black", W, h) }
	pick := ""
	in := []string{"-hide_banner", "-nostats", "-loglevel", "info"}
	if sparseKeys {
		// Footage from other recorders can go many seconds between keyframes, so
		// decode everything and keep two frames per second.
		pick = "select='isnan(prev_selected_t)+gte(t-prev_selected_t,0.5)',"
	} else {
		in = append(in, "-skip_frame", "nokey")
	}
	graph := fmt.Sprintf("[0:v]%ssplit=3[a][b][c];[a]scale=%d:%d:flags=area,%s[x];[b]%s,scale=%d:%d:flags=bicubic,%s[y];[c]%s,scale=%d:%d:flags=area,%s[z];[x][y][z]vstack=inputs=3,showinfo=checksum=0[o]",
		pick, ow, vision.OverviewH, pad(vision.OverviewH), tc.filter(), tw, th, pad(th), hc.filter(), hw, hh, pad(hh))
	args := append(in, "-copyts", "-i", file, "-an", "-sn", "-filter_complex", graph, "-map", "[o]", "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")

	var out []Sample
	var prev *vision.Gray
	err := frames(ctx, t, args, W, H, func(ts float64, pix []byte) error {
		at := vision.RGB{W: W, H: H, Pix: pix}
		s := Sample{T: ts}
		view := at.Sub(0, 0, ow, vision.OverviewH)
		if b := vision.FindBanner(view); b.Kind != vision.NoBanner {
			s.Banner = b.Kind
		}
		s.Time, s.HasTime = vision.ReadTime(at.Sub(0, vision.OverviewH, tw, th).Whiteness())
		if s.Time.Conf < 0.55 {
			s.HasTime = false
		}
		if !s.HasTime {
			s.see(vision.ReadHealth(at.Sub(0, vision.OverviewH+th, hw, hh)))
		}
		if (s.HasHealth || s.Empty) && s.Banner > vision.QuestClear {
			s.Banner = vision.NoBanner // a red monster: the real ones hide the gauges
		}
		s.Dark, s.Fell = dark(view), vision.FindFell(view)
		small := view.Luma().Resize(64, 36)
		if prev != nil {
			var d float64
			for i, v := range small.Pix {
				d += math.Abs(float64(v - prev.Pix[i]))
			}
			s.Motion = d / float64(len(small.Pix))
		}
		prev = small
		out = append(out, s)
		if progress != nil && m.Duration > 0 {
			progress(math.Min(1, ts/m.Duration))
		}
		return nil
	})
	return out, err
}

// dark tells whether nearly the whole picture is black.
func dark(m *vision.RGB) bool {
	n := 0
	for i := 0; i+2 < len(m.Pix); i += 3 {
		if max(m.Pix[i], m.Pix[i+1], m.Pix[i+2]) < 28 {
			n++
		}
	}
	return n*3 >= len(m.Pix)*84/100
}

// Loudness returns how loud each second of the recording is, 0..1.
func Loudness(ctx context.Context, t *ffmpeg.Tools, file string) []float64 {
	cmd := t.Command(ctx, true, "-hide_banner", "-loglevel", "error", "-i", file, "-vn", "-sn", "-ac", "1", "-ar", "8000", "-f", "s16le", "-")
	r, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	defer cmd.Wait()
	return readLoudness(r)
}

func readLoudness(r io.Reader) []float64 {
	buf := make([]byte, 16000)
	var out []float64
	for {
		n, err := io.ReadFull(r, buf)
		if n > 1 {
			var s float64
			for i := 0; i+1 < n; i += 2 {
				v := float64(int16(binary.LittleEndian.Uint16(buf[i:]))) / 32768
				s += v * v
			}
			// A decibel scale from -50 dB to -5 dB matches how loud it feels.
			db := 10 * math.Log10(s/float64(n/2)+1e-9)
			out = append(out, math.Max(0, math.Min(1, (db+50)/45)))
		}
		if err != nil {
			return out
		}
	}
}

// Snapshot writes one frame as a JPEG file.
func Snapshot(ctx context.Context, t *ffmpeg.Tools, file string, at float64, width int, dst string) error {
	cmd := t.Command(ctx, true, "-hide_banner", "-loglevel", "error", "-y", "-ss", sec(math.Max(0, at)), "-i", file,
		"-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:-2", width), "-q:v", "4", dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("%s", lastLine(string(out)))
		}
		return err
	}
	return nil
}

func sec(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
