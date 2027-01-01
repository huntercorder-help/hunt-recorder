package recorder

import (
	"strings"
	"testing"
	"time"
)

func TestProgressCounters(t *testing.T) {
	var r Recording
	const partial = "frame=30\ndrop_frames=1\ndup_frames=2\nprogress=continue\n"
	for _, tail := range []string{"", "frame=31\nprogress=end\n", "frame=31\ndrop_frames=N/A\ndup_frames=0\nprogress=end\n", "frame=31\ndrop_frames=1\ndup_frames=-1\nprogress=end\n"} {
		r.readProgress(strings.NewReader(partial + tail))
		if r.Totals() != nil {
			t.Fatalf("partial progress gave totals for %q", tail)
		}
	}
	r.readProgress(strings.NewReader(partial + "frame= 62\ntotal_size=1024\ndrop_frames=0\ndup_frames=3\nprogress=end\n"))
	counts := r.Totals()
	if counts == nil || *counts != (Totals{62, 0, 3}) {
		t.Fatalf("bad final counts %+v", counts)
	}
	counts.Frames = 0
	if frames, size, _ := r.Stats(); frames != 62 || size != 1024 || r.Totals().Frames != 62 {
		t.Fatal("incorrect live statistics or shared totals")
	}
}

func TestRecentRateRecoversFromStall(t *testing.T) {
	var w frameWindow
	start := time.Unix(100, 0)
	var rate float64
	for i := 0; i <= 30; i++ {
		frames := min(i, 10)*30 + max(0, i-20)*15
		rate = w.rate(start.Add(time.Duration(i)*500*time.Millisecond), int64(frames))
		if (i == 10 && rate != 60) || (i == 20 && rate != 0) || (i == 30 && rate != 30) {
			t.Fatalf("sample %d: %f", i, rate)
		}
	}
}
