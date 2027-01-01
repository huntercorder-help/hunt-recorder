package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCueOffset(t *testing.T) {
	for _, tc := range []struct {
		label          string
		flashes, beeps []int
		want           int
	}{
		{"aligned", []int{252, 1500, 2745}, []int{250, 1500, 2750}, 0},
		{"sound early", []int{630, 1880, 3130}, []int{250, 1500, 2750}, 380},
		{"sound late", []int{250, 1500, 2750}, []int{330, 1580, 2830}, -80},
	} {
		if got := cueOffset(tc.flashes, tc.beeps); got == nil || *got != tc.want {
			t.Errorf("%s: expected %d", tc.label, tc.want)
		}
	}
	for _, beeps := range [][]int{nil, {250, 1500}, {250, 1510, 2860}, {250, 1100, 2750}, {250, 1500, 2750, 4000}} {
		if cueOffset([]int{250, 1500, 2850}, beeps) != nil {
			t.Errorf("trusted inconsistent cues: %v", beeps)
		}
	}
}

// A real AAC and H.264 recording with the same visual marker and tone
// as the UI. Remove pictures to simulate uneven game window updates.
func TestSyncMeasurement(t *testing.T) {
	exe, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("needs FFmpeg")
	}
	tools := Tools{FFmpeg: exe}
	for _, lead := range []int{380, -120, 0} {
		t.Run(fmt.Sprint(lead), func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "test.mkv")
			picture := "color=c=0x1e2826:s=640x360:r=60:d=5.5,drawbox=x=120:y=220:w=180:h=12:color=0x28e0c0:t=fill:enable='lt(mod(t+0.5,1.25),0.10)',select='lt(mod(n,7),4)'"
			sound := fmt.Sprintf("aevalsrc='0.06*sin(2*PI*660*t)*lt(mod(t+%.3f,1.25),0.1)':s=48000:d=5.5", 0.5+float64(lead)/1000)
			cmd := tools.Command(context.Background(), true, "-v", "error", "-f", "lavfi", "-i", picture, "-f", "lavfi", "-i", sound, "-fps_mode", "vfr", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", file)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
			got := tools.TestSync(context.Background(), file)
			if got == nil {
				t.Fatal("could not find both cues")
			}
			t.Logf("sound lead: got %d ms, want about %d ms", *got, lead)
			if math.Abs(float64(*got-lead)) > 60 {
				t.Error("incorrect timing")
			}
		})
	}
}
