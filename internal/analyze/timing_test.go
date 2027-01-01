package analyze

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"huntrecorder/internal/ffmpeg"
)

func TestTimingInPresentationOrder(t *testing.T) {
	var b strings.Builder
	b.WriteString("#tb 0: 1/1000\n#codec_id 0: h264\n")
	// One loading gap followed by two 5-second hunts at 20 fps.
	for i := 0; i <= 202; i++ {
		pts := i * 50
		if i > 0 {
			pts += 1550
		}
		if i == 2 {
			pts += 50
		}
		if i == 3 {
			pts -= 50
		}
		fmt.Fprintf(&b, "0, %d, %d, 50, 200, 0x0\n", i*50, pts)
	}
	v := readTiming(strings.NewReader(b.String()), []Hunt{{Start: 1.6, End: 6.6}, {Start: 6.65, End: 11.65}})
	if v == nil || v.Frames != 203 || v.Gaps != 1 || v.HuntGaps != 0 || v.LongestMs != 1600 || v.LongestAt != 0 || v.P95Ms != 50 || math.Abs(v.HuntFPS-20) > 1e-5 || math.Abs(v.FPS-202/11.65) > 1e-5 {
		t.Fatalf("bad timing %+v", v)
	}
}

func TestTimingRejectsAmbiguousInput(t *testing.T) {
	const valid = "#tb 0: 1/1000\n0,0,0,16,1,0\n0,1,1000,16,1,0\n"
	for _, s := range []string{"", strings.Replace(valid, "1/1000", "1/0", 1), valid + "0,2,1000,16,1,0\n", valid + "0,2,N/A,16,1,0\n", valid + "decode error\n"} {
		if got := readTiming(strings.NewReader(s), nil); got != nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestListenNoAudio(t *testing.T) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("requires ffmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "no-audio.mkv")
	if out, err := exec.CommandContext(ctx, bin, "-v", "error", "-f", "lavfi", "-i", "color=s=32x32:r=25:d=2", "-c:v", "mpeg4", "-bf", "2", path).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	loud, stat := Listen(ctx, &ffmpeg.Tools{FFmpeg: bin}, path, false, nil)
	if len(loud) != 0 || stat == nil || stat.Frames != 50 || math.Abs(stat.FPS-25) > 0.01 || stat.Gaps != 0 || stat.HuntFPS != 0 {
		t.Fatalf("unexpected video-only result %+v", stat)
	}
}

func TestGapsOverlappingHunts(t *testing.T) {
	const data = "#tb 0: 1/1000\n0,0,0,16,1,0\n0,1,750,16,1,0\n0,2,1000,16,1,0\n0,3,1250,16,1,0\n0,4,1500,16,1,0\n"
	report := readTiming(strings.NewReader(data), []Hunt{{Start: .95, End: 1.05}})
	if report == nil || report.HuntGaps != 2 || report.Gaps != 4 {
		t.Fatalf("unexpected gaps %+v", report)
	}
}
