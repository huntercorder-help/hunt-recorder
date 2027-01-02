package recorder

import (
	"context"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"huntrecorder/internal/audio"
)

// FFmpeg 7 and later pause whatever runs ahead. Screen capture holds only two
// pictures, so every pause loses the rest. This uses the real command line with
// a picture source that stamps when it was allowed to run, and the real sound
// feed. WR_FFMPEG names the FFmpeg to try; only 7 and later can fail here.
func TestPictureIsNotPaused(t *testing.T) {
	exe := os.Getenv("WR_FFMPEG")
	if exe == "" {
		exe = "ffmpeg"
	}
	exe, err := exec.LookPath(exe)
	if err != nil {
		t.Skip("needs FFmpeg")
	}
	probe, err := exec.LookPath(filepath.Join(filepath.Dir(exe), "ffprobe"))
	if err != nil {
		if probe, err = exec.LookPath("ffprobe"); err != nil {
			t.Skip("needs ffprobe")
		}
	}
	v, _ := exec.Command(exe, "-version").Output()
	t.Logf("%.60s", v)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := audio.Stamp()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		(&audio.Timeline{Now: clock.Since, Latency: 160 * time.Millisecond}).Run(ctx, conn)
	}()
	file := filepath.Join(t.TempDir(), "out.mkv")
	args, _, _ := Args(Pipeline{Capture: CaptureWindow, Encoder: "mpeg4", Direct: true, Plain: true, Adapter: -1}, Target{Window: 1, W: 320, H: 180},
		Options{FPS: 60, Quality: "balanced"}, nil, "tcp://"+ln.Addr().String(), clock.Unix(), file)
	source := "color=s=320x180:r=60,realtime,setpts=(time(0)-" + strconv.FormatFloat(clock.Unix(), 'f', 6, 64) + ")/TB"
	for i, a := range args {
		if strings.HasPrefix(a, "gfxcapture=") {
			_, rest, _ := strings.Cut(a, ",")
			args[i] = source + "," + rest
		}
	}
	cmd := exec.Command(exe, args...)
	stdin, _ := cmd.StdinPipe()
	var said strings.Builder
	cmd.Stderr = &said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(7 * time.Second)
	stopped := clock.Since().Seconds()
	io.WriteString(stdin, "q\n")
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v\n%s", err, said.String())
	}
	ended := clock.Since().Seconds()
	times := func(stream string) (x []float64) {
		out, err := exec.Command(probe, "-v", "error", "-select_streams", stream, "-show_entries", "packet=pts_time", "-of", "csv=p=0", file).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Fields(string(out)) {
			if f, err := strconv.ParseFloat(strings.Trim(l, ","), 64); err == nil {
				x = append(x, f)
			}
		}
		return x
	}
	video, sound := times("v"), times("a")
	if len(video) < 60 || len(sound) < 60 {
		t.Fatalf("%d pictures, %d sound packets\n%s", len(video), len(sound), said.String())
	}
	holes, n := 0, 0
	for i := 1; i < len(video); i++ {
		if video[i] < video[0]+2 {
			continue
		}
		n++
		if video[i]-video[i-1] > 0.045 {
			holes++
		}
	}
	t.Logf("%d pictures, %d pauses, sound starts at %.3f, picture at %.3f", n, holes, sound[0], video[0])
	if holes > 5 {
		t.Errorf("the picture was paused %d times in %d pictures", holes, n)
	}
	// If the lead is only taken off, the whole file moves to make room for it
	// and the picture ends up half a second behind the sound. FFmpeg may take a
	// moment to stop, but no picture can be from after it has.
	if last := video[len(video)-1]; last < stopped-0.25 || last > ended+0.05 || math.Abs(sound[0]) > 0.05 {
		t.Errorf("recorded until between %.3f and %.3f, but the last picture is at %.3f and sound starts at %.3f", stopped, ended, last, sound[0])
	}
}
