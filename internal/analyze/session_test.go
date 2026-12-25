package analyze

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"huntrecorder/internal/ffmpeg"
)

// TestSession analyses a make-believe session from tools/make_test_session.py
// and compares every hunt with the known answers. Set WR_SESSION to the video.
func TestSession(t *testing.T) {
	list := os.Getenv("WR_SESSION")
	if list == "" {
		t.Skip("WR_SESSION not set")
	}
	ctx := context.Background()
	tools, err := ffmpeg.Find(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range strings.Split(list, ",") {
		raw, err := os.ReadFile(file[:strings.LastIndexByte(file, '.')] + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var truth struct {
			Hunts []struct {
				Result string  `json:"result"`
				Start  float64 `json:"start"`
				End    float64 `json:"end"`
				Ms     int     `json:"ms"`
				Stars  int     `json:"stars"`
				Faints int     `json:"faints"`
				Party  int     `json:"party"`
				Hits   int     `json:"hits"`
				Title  string  `json:"title"`
			} `json:"hunts"`
		}
		json.Unmarshal(raw, &truth)
		m, err := tools.Inspect(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		rep, err := Run(ctx, tools, file, m, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %dx%d %.0fs analysed in %.1fs, %d samples", file, m.Width, m.Height, m.Duration, time.Since(t0).Seconds(), len(rep.Samples))
		if len(rep.Hunts) != len(truth.Hunts) {
			t.Errorf("found %d hunts, want %d", len(rep.Hunts), len(truth.Hunts))
		}
		want := map[string]string{"clear": Clear, "fail": Failed, "reset": Unfinished}
		for i, h := range rep.Hunts {
			t.Logf("  %-10s start %.3f end %.2f clear %d (%.2f) ★%d faints %d party %d hits %v seen %.2f sig %v", h.Outcome, h.Start, h.End, h.ClearMs, h.Conf, h.Stars, h.Faints, h.Party, h.Hits, h.HealthSeen, h.HasSig)
			if i >= len(truth.Hunts) {
				continue
			}
			w := truth.Hunts[i]
			if h.Outcome != want[w.Result] {
				t.Errorf("hunt %d: outcome %s want %s", i, h.Outcome, w.Result)
			}
			if math.Abs(h.Start-w.Start) > 0.30 {
				t.Errorf("hunt %d: start %.3f want %.3f", i, h.Start, w.Start)
			}
			if w.Result == "clear" && (h.ClearMs != w.Ms || h.Stars != w.Stars || h.Faints != w.Faints || h.Party != w.Party) {
				t.Errorf("hunt %d: read %d ★%d x%d p%d, want %d ★%d x%d p%d", i, h.ClearMs, h.Stars, h.Faints, h.Party, w.Ms, w.Stars, w.Faints, w.Party)
			}
			if len(h.Hits) != w.Hits {
				t.Errorf("hunt %d: %d hits, want %d", i, len(h.Hits), w.Hits)
			}
		}
		for i := range rep.Hunts {
			for j := i + 1; j < len(rep.Hunts); j++ {
				a, b := rep.Hunts[i], rep.Hunts[j]
				if a.HasSig && b.HasSig && i < len(truth.Hunts) && j < len(truth.Hunts) {
					s := a.Sig.Similarity(b.Sig)
					same := truth.Hunts[i].Title == truth.Hunts[j].Title
					t.Logf("  names %d/%d similarity %.3f same=%v", i, j, s, same)
					if same != (s >= SameTitle) {
						t.Errorf("names %d and %d: similarity %.3f but same=%v", i, j, s, same)
					}
				}
			}
		}
	}
}
