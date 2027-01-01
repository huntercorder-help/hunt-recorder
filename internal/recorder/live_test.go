//go:build !windows

package recorder

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"huntrecorder/internal/audio"
	"huntrecorder/internal/ffmpeg"
)

// TestSync records a screen that flashes in time with a beep and measures how
// far apart they end up. Needs WR_DISPLAY pointing at such a screen. A browser
// shows its own flash two or three frames late, which the limit allows for.
func TestSync(t *testing.T) {
	disp := os.Getenv("WR_DISPLAY")
	if disp == "" {
		t.Skip("WR_DISPLAY not set")
	}
	ctx := context.Background()
	tools, err := ffmpeg.Find(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "sync.mkv")
	r, err := Start(ctx, Config{Tools: tools, Pipeline: Pipeline{Capture: CaptureX11, Encoder: "libx264", Adapter: -1},
		Target: Target{W: 1280, H: 720, Display: disp}, Options: Options{FPS: 60, Quality: "balanced"},
		Sources: []audio.Source{audio.GameSound("")}, File: file, Log: func(s string) { t.Log(s) }})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(13 * time.Second)
	n, b, _ := r.Stats()
	r.Stop()
	t.Logf("frames %d, %.1f MB, stopped at %.2fs, warnings %v", n, float64(b)/1e6, r.Elapsed().Seconds(), r.Warnings())
	m, err := tools.Inspect(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v keyframe gap %.2f", m, tools.KeyframeGap(ctx, file))

	// Brightness per frame.
	out, err := exec.Command("ffprobe", "-v", "error", "-f", "lavfi", "-i", "movie="+file+",signalstats", "-show_entries",
		"frame=pts_time:frame_tags=lavfi.signalstats.YAVG", "-of", "csv=p=0").Output()
	if err != nil {
		t.Fatal(err)
	}
	var flash []float64
	on := false
	for _, l := range strings.Fields(string(out)) {
		f := strings.Split(l, ",")
		ts, _ := strconv.ParseFloat(f[0], 64)
		y, _ := strconv.ParseFloat(f[1], 64)
		if y > 120 && !on {
			flash = append(flash, ts)
		}
		on = y > 120
	}
	raw, _ := exec.Command("ffmpeg", "-v", "error", "-i", file, "-vn", "-ac", "1", "-ar", "48000", "-af", "aresample=first_pts=0", "-f", "s16le", "-").Output()
	var beep []float64
	quiet := 0
	for i := 0; i+1 < len(raw); i += 2 {
		if v := math.Abs(float64(int16(binary.LittleEndian.Uint16(raw[i:])))); v > 5000 {
			if quiet > 24000 {
				beep = append(beep, float64(i/2)/48000)
			}
			quiet = 0
		} else {
			quiet++
		}
	}
	t.Logf("flashes %.3f", flash)
	t.Logf("beeps   %.3f", beep)
	if len(flash) < 5 || len(beep) < 5 {
		t.Fatal("not enough flashes or beeps")
	}
	for _, f := range flash {
		best := math.Inf(1)
		for _, b := range beep {
			if d := f - b; math.Abs(d) < math.Abs(best) {
				best = d
			}
		}
		if math.Abs(best) > 0.055 {
			t.Errorf("flash at %.3f is %.0f ms from its beep", f, best*1000)
		} else {
			t.Logf("flash %.3f: picture is %+.0f ms from sound", f, best*1000)
		}
	}
}

// Feed a deterministic capture clock through the real FFmpeg filter. The
// eleventh picture arrives 80 ms late. There is also a 150 ms stall mid-run.
// Neither should make every subsequent picture late relative to sound.
func TestPictureClock(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("needs ffprobe")
	}
	clock := strings.ReplaceAll(pictureClock(1000), "time(0)", "(1000.25+T+if(eq(N,10),0.080,0))")
	filter := "color=s=16x16:r=10:d=2,settb=1/1000,setpts='PTS+if(gte(N,14),150,0)'," + clock
	out, err := exec.Command("ffprobe", "-v", "error", "-f", "lavfi", "-i", filter, "-show_entries", "frame=pts_time", "-of", "csv=p=0").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	times := strings.Fields(string(out))
	if len(times) != 10 {
		t.Fatalf("unexpected frames: %s", out)
	}
	for i, v := range times {
		got, err := strconv.ParseFloat(v, 64)
		want := 1.25 + float64(i)/10
		if i >= 4 {
			want += 0.15
		}
		if err != nil || math.Abs(got-want) > 0.0011 {
			t.Fatalf("frame %d: got %s, want %.3f", i, v, want)
		}
	}
}
