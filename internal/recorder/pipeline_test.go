package recorder

import (
	"strings"
	"testing"

	"huntrecorder/internal/ffmpeg"
)

func tools(f ...string) *ffmpeg.Tools {
	t := &ffmpeg.Tools{Filters: map[string]bool{}, Encoders: map[string]bool{}}
	for _, x := range f {
		t.Filters[x] = true
	}
	return t
}

func TestLadder(t *testing.T) {
	both := tools("gfxcapture", "ddagrab")
	laptop := []Adapter{{0, "Intel", vendorIntel}, {1, "RTX", vendorNVIDIA}}
	l := Ladder(both, []string{"h264_nvenc", "libx264"}, laptop, "auto", true, 0)
	if l[0] != (Pipeline{CaptureWindow, "h264_nvenc", true, 1, false}) {
		t.Errorf("laptop should capture straight onto the NVIDIA card: %v", l[0])
	}
	for _, p := range l {
		if p.Capture == CaptureScreen && p.Direct {
			t.Errorf("screen capture cannot feed another card directly: %v", p)
		}
	}
	// The monitor is plugged into the NVIDIA card while Intel comes first.
	found := false
	for _, p := range Ladder(both, []string{"h264_nvenc"}, laptop, "screen", true, 1) {
		found = found || p == Pipeline{CaptureScreen, "h264_nvenc", true, 1, false}
	}
	if !found {
		t.Error("screen capture should use the card the monitor is attached to")
	}
	desk := []Adapter{{0, "RTX", vendorNVIDIA}}
	if l := Ladder(both, []string{"h264_nvenc"}, desk, "auto", false, 0); l[0].Capture != CaptureScreen || !l[0].Direct {
		t.Errorf("Windows 10 should avoid the yellow frame: %v", l)
	}
	if l := Ladder(both, []string{"h264_nvenc"}, desk, "window", false, 0); l[0].Capture != CaptureWindow {
		t.Errorf("explicit choice ignored: %v", l)
	}
	if l := Ladder(tools("ddagrab"), []string{"h264_amf"}, desk, "window", true, 0); len(l) == 0 || l[0].Capture != CaptureScreen {
		t.Errorf("older FFmpeg must still record: %v", l)
	}
}

func TestOutputSize(t *testing.T) {
	for _, c := range [][5]int{{2560, 1440, 0, 2560, 1440}, {2560, 1440, 1080, 1920, 1080}, {5120, 1440, 0, 4096, 1152},
		{1921, 1081, 0, 1920, 1080}, {3440, 1440, 1080, 2580, 1080}, {1280, 720, 1080, 1280, 720}} {
		if w, h := OutputSize(c[0], c[1], c[2]); w != c[3] || h != c[4] {
			t.Errorf("%v -> %dx%d", c, w, h)
		}
	}
}

func TestArgs(t *testing.T) {
	a, w, h := Args(Pipeline{CaptureWindow, "h264_nvenc", true, -1, false}, Target{Window: 198212, W: 2560, H: 1440},
		Options{FPS: 60, Quality: "balanced"}, nil, "tcp://127.0.0.1:5000", 1766600000.25, "out.mkv")
	s := strings.Join(a, " ")
	for _, want := range []string{"gfxcapture=hwnd=198212:", "display_border=0", "max_framerate=60", "width=2560:height=1440", "h264_nvenc",
		"time(0)-1766600000.250000", "expr:gte(t,n_forced)", "-map 0:a"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "-itsoffset") || !strings.Contains(s, "-af asetpts=PTS+0.5/TB") || !strings.Contains(s, "setts=ts=TS-0.5/TB") {
		t.Errorf("FFmpeg ignores -itsoffset for raw sound, and the lead must be taken off again:\n%s", s)
	}
	if strings.Contains(s, "thread_queue_size") {
		t.Error("FFmpeg 9 refuses thread_queue_size for inputs")
	}
	if strings.Contains(s, "hwdownload") || w != 2560 || h != 1440 {
		t.Errorf("GPU path should not touch memory: %s", s)
	}
	a, w, h = Args(Pipeline{CaptureScreen, "h264_qsv", false, -1, false}, Target{W: 1920, H: 1080, Monitor: 1, MonW: 3840, MonH: 2160},
		Options{FPS: 60, Height: 1440, Quality: "high"}, nil, "tcp://x", 1, "out.mkv")
	s = strings.Join(a, " ")
	if !strings.Contains(s, "ddagrab=output_idx=1") || !strings.Contains(s, "hwdownload,format=bgra,scale=2560:1440") || w != 2560 || h != 1440 {
		t.Errorf("screen path wrong: %dx%d %s", w, h, s)
	}
}
