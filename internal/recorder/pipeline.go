// Package recorder captures the game to a video file.
package recorder

import (
	"fmt"
	"math"
	"strings"

	"huntrecorder/internal/ffmpeg"
)

// Capture methods.
const (
	CaptureWindow = "window" // Windows Graphics Capture: just the game window
	CaptureScreen = "screen" // Desktop Duplication: the whole monitor
	CaptureX11    = "x11"    // development on Linux
)

// Pipeline is one way of getting pictures from the game into a file.
type Pipeline struct {
	Capture string `json:"capture"`
	Encoder string `json:"encoder"`
	// Direct keeps frames on the graphics card from capture to encoder, which
	// is what makes recording nearly free. Otherwise they pass through memory.
	Direct bool `json:"direct"`
	// Adapter is the graphics card to use, or -1 for Windows' default.
	Adapter int `json:"adapter"`
	// Plain drops every optional encoder setting, as a last resort.
	Plain bool `json:"plain,omitempty"`
}

func (p Pipeline) String() string {
	s := p.Capture + " + " + p.Encoder
	if p.Direct {
		s += " (GPU only)"
	}
	if p.Adapter >= 0 {
		s += fmt.Sprintf(" on GPU %d", p.Adapter)
	}
	if p.Plain {
		s += " plain"
	}
	return s
}

// Adapter is a graphics card.
type Adapter struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Vendor uint32 `json:"vendor"` // PCI vendor id
}

const (
	vendorNVIDIA = 0x10DE
	vendorAMD    = 0x1002
	vendorIntel  = 0x8086
)

var encoderVendor = map[string]uint32{"h264_nvenc": vendorNVIDIA, "h264_amf": vendorAMD, "h264_qsv": vendorIntel}

// EncoderNames are the encoders worth trying, best first.
var EncoderNames = []string{"h264_nvenc", "h264_amf", "h264_qsv", "h264_mf", "libx264"}

// Label is a readable encoder name.
func Label(enc string) string {
	switch enc {
	case "h264_nvenc":
		return "NVIDIA NVENC"
	case "h264_amf":
		return "AMD AMF"
	case "h264_qsv":
		return "Intel Quick Sync"
	case "h264_mf":
		return "Windows Media Foundation"
	case "libx264":
		return "CPU (x264)"
	}
	return enc
}

// Ladder lists the pipelines to try, best first. method is auto, window or
// screen; win11 says whether window capture can hide Windows' yellow frame;
// monAdapter is the graphics card the game's monitor is plugged into.
func Ladder(t *ffmpeg.Tools, working []string, adapters []Adapter, method string, win11 bool, monAdapter int) []Pipeline {
	if t.Filters["x11grab-test"] {
		return []Pipeline{{Capture: CaptureX11, Encoder: "libx264", Adapter: -1}}
	}
	var caps []string
	if t.Filters["gfxcapture"] && method != CaptureScreen {
		caps = append(caps, CaptureWindow)
	}
	if t.Filters["ddagrab"] && method != CaptureWindow {
		// Windows 10 draws a yellow frame around a captured window, so there the
		// whole-screen method goes first unless the player chose otherwise.
		if !win11 && method != CaptureWindow {
			caps = append([]string{CaptureScreen}, caps...)
		} else {
			caps = append(caps, CaptureScreen)
		}
	}
	if len(caps) == 0 && t.Filters["ddagrab"] {
		caps = []string{CaptureScreen}
	}
	adapterFor := func(enc string) int {
		v := encoderVendor[enc]
		if v == 0 || len(adapters) < 2 {
			return -1
		}
		for _, a := range adapters {
			if a.Vendor == v {
				if a.Index == 0 {
					return -1 // already the default
				}
				return a.Index
			}
		}
		return -1
	}
	// Desktop Duplication only sees screens attached to its own card.
	screen := -1
	if monAdapter > 0 {
		screen = monAdapter
	}
	vendorOf := func(i int) uint32 {
		for _, a := range adapters {
			if a.Index == i {
				return a.Vendor
			}
		}
		return 0
	}
	var out []Pipeline
	for _, c := range caps {
		for _, e := range working {
			direct := e == "h264_nvenc" || e == "h264_amf"
			if c == CaptureWindow {
				if direct {
					out = append(out, Pipeline{Capture: c, Encoder: e, Direct: true, Adapter: adapterFor(e)})
				}
				out = append(out, Pipeline{Capture: c, Encoder: e, Adapter: -1})
				continue
			}
			if v := vendorOf(max(monAdapter, 0)); direct && (v == 0 || v == encoderVendor[e]) {
				out = append(out, Pipeline{Capture: c, Encoder: e, Direct: true, Adapter: screen})
			}
			out = append(out, Pipeline{Capture: c, Encoder: e, Adapter: screen})
		}
	}
	for _, c := range caps {
		if len(working) > 0 {
			ad := -1
			if c == CaptureScreen {
				ad = screen
			}
			out = append(out, Pipeline{Capture: c, Encoder: working[0], Adapter: ad, Plain: true})
		}
	}
	return out
}

// Target is what to capture.
type Target struct {
	Window  uint64 // window handle
	W, H    int    // size of its picture in pixels
	Monitor int    // output index for whole-screen capture
	MonW    int    // size of that monitor
	MonH    int
	Adapter int    // graphics card that monitor is attached to
	Display string // X11 display, development only
}

// Options are the player's choices.
type Options struct {
	FPS     int    // 30, 60 or 120
	Height  int    // 0 keeps the game's own resolution
	Quality string // compact, balanced or high
	Cursor  bool
}

// OutputSize picks the size of the recording: even numbers, no larger than the
// source, and no wider than H.264 hardware encoders accept.
func OutputSize(w, h, maxH int) (int, int) {
	s := 1.0
	if maxH > 0 && h > maxH {
		s = float64(maxH) / float64(h)
	}
	if float64(w)*s > 4096 {
		s = 4096 / float64(w)
	}
	even := func(v float64) int { return max(2, int(math.Round(v/2))*2) }
	ow, oh := even(float64(w)*s), even(float64(h)*s)
	if ow > w && ow > 2 {
		ow -= 2
	}
	if oh > h && oh > 2 {
		oh -= 2
	}
	return ow, oh
}

// Bitrate is the average rate aimed for, in bits per second.
func Bitrate(w, h, fps int, quality string) int {
	b := 20e6 * math.Pow(float64(w*h)/(1920*1080), 0.75) * math.Pow(float64(fps)/60, 0.7)
	switch quality {
	case "compact":
		b *= 0.55
	case "high":
		b *= 1.7
	}
	return int(b/1e5) * 1e5
}

func encoderArgs(p Pipeline, w, h int, o Options) []string {
	br := Bitrate(w, h, o.FPS, o.Quality)
	rate := func(f float64) string { return fmt.Sprint(int(float64(br) * f)) }
	q := map[string]int{"compact": 28, "balanced": 23, "high": 19}[o.Quality]
	if q == 0 {
		q = 23
	}
	a := []string{"-c:v", p.Encoder}
	if p.Plain {
		return append(a, "-b:v", rate(1), "-g", fmt.Sprint(o.FPS))
	}
	switch p.Encoder {
	case "h264_nvenc":
		a = append(a, "-preset", "p4", "-tune", "hq", "-rc", "vbr", "-cq", fmt.Sprint(q), "-b:v", "0",
			"-maxrate", rate(2), "-bufsize", rate(4), "-bf", "0", "-forced-idr", "1")
	case "h264_amf":
		a = append(a, "-usage", "transcoding", "-quality", "balanced", "-rc", "vbr_peak", "-b:v", rate(1),
			"-maxrate", rate(1.8), "-bufsize", rate(2), "-forced_idr", "1")
	case "h264_qsv":
		a = append(a, "-preset", "faster", "-global_quality", fmt.Sprint(q), "-forced_idr", "1")
	case "h264_mf":
		a = append(a, "-hw_encoding", "1", "-b:v", rate(1))
	case "libx264":
		a = append(a, "-preset", "ultrafast", "-tune", "zerolatency", "-crf", fmt.Sprint(q), "-maxrate", rate(2.5), "-bufsize", rate(4))
	}
	// One keyframe per second: makes scrubbing instant, lets clips be cut
	// without re-encoding, and lets the analyser skim an hour in under a minute.
	return append(a, "-g", fmt.Sprint(o.FPS), "-force_key_frames", "expr:gte(t,n_forced)")
}

// soundLead is added to sound times on the way in and taken off again right
// before the file is written. FFmpeg 7 and later pause any source whose output
// is 100 ms ahead of the others. Sound reaches FFmpeg a little later than the
// picture does, so without this the picture would be the one that gets paused,
// and paused screen capture loses frames. Pausing the sound costs nothing,
// because it simply waits in the connection.
//
// The lead is given by a filter, not by -itsoffset: for raw sound, FFmpeg 7 and
// later throw the times of the input away and count from zero, offset or not.
// The lead was then only ever taken off. The picture was paused ten times a
// second, which left 33 of 60 frames, and sound ended up half a second early.
const soundLead = 0.5

// The capture timestamp tracks the spacing of pictures, but starts at an
// arbitrary origin. Arrival time minus that spacing estimates the origin
// on the audio clock. Queuing can only make this estimate too late.
func pictureClock(zero float64) string {
	const warmup = 10
	// Register 0 holds the earliest estimate. Keep looking for eight seconds
	// of source time in case the entire initial batch was already queued.
	// Ignore the wall clock for the rest of the recording.
	estimate := fmt.Sprintf("time(0)-%.6f-(PTS-STARTPTS)*TB", zero)
	best := fmt.Sprintf("st(0,if(eq(N,0),%s,if(lt((PTS-STARTPTS)*TB,8),min(ld(0),%s),ld(0))))", estimate, estimate)

	// Register 1 is the offset in use. After warm-up, recover at most an
	// eighth of each frame interval until the two agree. A sudden queue
	// drain must never move a picture backwards or erase a capture gap.
	offset := fmt.Sprintf("st(1,if(lte(N,%d),ld(0),max(ld(0),ld(1)-(PTS-PREV_INPTS)*TB/8)))", warmup)
	return fmt.Sprintf("setpts='%s;%s/TB+PTS-STARTPTS',trim=start_frame=%d", best, offset, warmup)
}

// Args builds the full FFmpeg command line. zero is the wall-clock second that
// audio sample zero belongs to.
func Args(p Pipeline, t Target, o Options, filters map[string]bool, audioURL string, zero float64, out string) (args []string, w, h int) {
	srcW, srcH := t.W, t.H
	if p.Capture == CaptureScreen && t.MonW > 0 {
		srcW, srcH = t.MonW, t.MonH
	}
	w, h = OutputSize(srcW, srcH, o.Height)
	cursor := "0"
	if o.Cursor {
		cursor = "1"
	}
	args = []string{"-hide_banner", "-nostats", "-loglevel", "info", "-progress", "pipe:1", "-stats_period", "0.5", "-y"}
	if p.Capture != CaptureX11 && p.Adapter >= 0 {
		args = append(args, "-init_hw_device", fmt.Sprintf("d3d11va=cap:%d", p.Adapter), "-filter_hw_device", "cap")
	}
	args = append(args, "-probesize", "32", "-analyzeduration", "0",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "-i", audioURL)

	pts := pictureClock(zero)
	toMem := "hwdownload,format=bgra"
	nv12 := func(resize bool) string {
		s := "scale=out_color_matrix=bt709:out_range=tv"
		if resize {
			s = fmt.Sprintf("scale=%d:%d:flags=bicubic:out_color_matrix=bt709:out_range=tv", w, h)
		}
		return s + ",format=nv12"
	}
	var chain []string
	switch p.Capture {
	case CaptureWindow:
		chain = append(chain, fmt.Sprintf(
			"gfxcapture=hwnd=%d:capture_cursor=%s:capture_border=0:display_border=0:max_framerate=%d:width=%d:height=%d:resize_mode=scale_aspect:output_fmt=8bit",
			t.Window, cursor, o.FPS, w, h), pts)
		if !p.Direct {
			chain = append(chain, toMem, nv12(false))
		}
	case CaptureScreen:
		chain = append(chain, fmt.Sprintf("ddagrab=output_idx=%d:framerate=%d:draw_mouse=%s:output_fmt=8bit", t.Monitor, o.FPS, cursor), pts)
		resize := w != srcW || h != srcH
		switch {
		case p.Direct && resize && filters["scale_d3d11"]:
			chain = append(chain, fmt.Sprintf("scale_d3d11=w=%d:h=%d", w, h))
		case p.Direct && resize:
			w, h = srcW, srcH // this build cannot resize on the GPU; keep full size
		case !p.Direct:
			chain = append(chain, toMem, nv12(resize))
		}
	case CaptureX11:
		args = append(args, "-f", "x11grab", "-framerate", fmt.Sprint(o.FPS), "-draw_mouse", cursor,
			"-video_size", fmt.Sprintf("%dx%d", srcW, srcH), "-i", t.Display)
		chain = append(chain, "[1:v]"+pts, nv12(w != srcW || h != srcH))
	}
	args = append(args, "-filter_complex", strings.Join(chain, ",")+"[v]", "-map", "[v]", "-map", "0:a")
	args = append(args, encoderArgs(p, w, h, o)...)
	if !p.Direct && !p.Plain {
		args = append(args, "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv")
	}
	// Keep real capture times instead of padding to a constant rate. Matroska
	// stays readable even if the PC loses power halfway through.
	args = append(args, "-fps_mode", "vfr", "-af", fmt.Sprintf("asetpts=PTS+%g/TB", soundLead), "-c:a", "aac", "-b:a", "192k", "-bsf:a", fmt.Sprintf("setts=ts=TS-%g/TB", soundLead), "-max_muxing_queue_size", "4096",
		"-f", "matroska", out)
	return args, w, h
}
