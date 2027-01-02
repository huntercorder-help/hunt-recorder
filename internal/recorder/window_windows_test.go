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

// Records a real window that changes with every refresh of the screen, with the
// app's own window capture. Needs a desktop, so it only runs when WR_WINDOW is set.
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
	edge := filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`)
	page := filepath.Join(t.TempDir(), "moving.html")
	os.WriteFile(page, []byte(`<!doctype html><title>pace</title><body style="margin:0;background:#123"><div id=b style="width:200px;height:400px;background:#fc0"></div>
<script>let n=0;(function f(){b.style.transform="translateX("+(n++*7%700)+"px)";document.title="pace "+n;requestAnimationFrame(f)})()</script>`), 0o644)
	show := exec.Command(edge, "--app=file:///"+filepath.ToSlash(page), "--user-data-dir="+filepath.Join(os.TempDir(), "wr-pace"), "--no-first-run", "--no-default-browser-check",
		"--window-size=900,600", "--window-position=20,20", "--disable-features=CalculateNativeWinOcclusion")
	if err := show.Start(); err != nil {
		t.Skipf("no browser: %v", err)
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
	time.Sleep(5 * time.Second)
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
