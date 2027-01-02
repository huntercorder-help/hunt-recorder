package vision

import "testing"

func TestQuestAcceptanceIsNotQuestStart(t *testing.T) {
	// Keep the teal shape identical. Only its height on the screen changes.
	for _, tc := range []struct {
		name    string
		centerY int
		want    Banner
	}{
		{"quest starts in field", 34, QuestStart},
		{"quest accepted at counter", 60, NoBanner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewRGB(320, OverviewH)
			for y := tc.centerY - 18; y < tc.centerY+18; y++ {
				for x := 130; x < 190; x++ {
					if x%6 < 3 {
						i := (y*m.W + x) * 3
						m.Pix[i], m.Pix[i+1], m.Pix[i+2] = 60, 214, 208
					}
				}
			}
			if got := FindBanner(m).Kind; got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
