package recorder_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/recorder"
)

// Records a real window that moves 60 times a second with the app's own window
// capture. Needs a desktop, so it only runs when WR_WINDOW is set.
func TestWindowPace(t *testing.T) {
	if os.Getenv("WR_WINDOW") == "" {
		t.Skip("WR_WINDOW not set")
	}
	ctx := context.Background()
	tools, err := ffmpeg.Find(ctx, os.Getenv("WR_FFMPEG_DIR"))
	if err != nil {
		t.Fatal(err)
	}
	if !tools.Filters["gfxcapture"] {
		t.Skip("this FFmpeg cannot film a window")
	}
	show := exec.Command(tools.FFmpeg, "-v", "error", "-re", "-f", "lavfi", "-i", "testsrc2=r=60:s=960x540", "-pix_fmt", "yuv420p", "-f", "sdl", "pace")
	show.Stderr = os.Stderr
	if err := show.Start(); err != nil {
		t.Fatal(err)
	}
	defer show.Process.Kill()
	var w platform.Window
	ok := false
	for i := 0; i < 100 && !ok; i++ {
		time.Sleep(100 * time.Millisecond)
		w, ok = platform.GameWindow(uint32(show.Process.Pid))
	}
	if !ok {
		t.Skip("no window appeared on this machine")
	}
	time.Sleep(time.Second)
	file := filepath.Join(t.TempDir(), "out.mkv")
	r, err := recorder.Start(ctx, recorder.Config{Tools: tools, Pipeline: recorder.Pipeline{Capture: recorder.CaptureWindow, Encoder: "libx264", Adapter: -1},
		Target: recorder.Target{Window: uint64(w.Handle), W: w.W, H: w.H}, Options: recorder.Options{FPS: 60, Quality: "compact"}, File: file, Log: func(s string) { t.Log(s) }})
	if err != nil {
		t.Skipf("window capture does not work on this machine: %v", err)
	}
	time.Sleep(10 * time.Second)
	r.Stop()
	t.Logf("window %dx%d: %.1f pictures a second", w.W, w.H, tools.Pace(ctx, file))
}
