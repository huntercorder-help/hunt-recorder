package vision

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

// TestNames checks that quest names are told apart. Set WR_NAMES to a folder of
// title strips named <quest>_<variant>.png.
func TestNames(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("WR_NAMES"), "*_*.png"))
	if os.Getenv("WR_NAMES") == "" || len(files) == 0 {
		t.Skip("WR_NAMES not set")
	}
	type item struct {
		name string
		sig  Signature
	}
	var all []item
	for _, f := range files {
		r, _ := os.Open(f)
		im, _, err := image.Decode(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		s, ok := SignTitle(FromImage(im))
		if !ok {
			t.Errorf("%s: no text found", f)
			continue
		}
		all = append(all, item{filepath.Base(f)[:2], s})
	}
	lowSame, highDiff := 1.0, 0.0
	same, diff := 0, 0
	missed, mixed := 0, 0
	for i := range all {
		for j := i + 1; j < len(all); j++ {
			s := all[i].sig.Similarity(all[j].sig)
			if all[i].name == all[j].name {
				same++
				lowSame = min(lowSame, s)
				if s < 0.72 {
					missed++
				}
			} else {
				diff++
				if s > highDiff {
					highDiff = s
					t.Logf("closest different names so far: %s %s %.3f", all[i].name, all[j].name, s)
				}
				if s >= 0.72 {
					mixed++
				}
			}
		}
	}
	t.Logf("same name: %d pairs, lowest %.3f, missed %d; different names: %d pairs, highest %.3f, confused %d", same, lowSame, missed, diff, highDiff, mixed)
	if mixed > 0 || missed > same/50 {
		t.Error("names are not separated well enough")
	}
}
