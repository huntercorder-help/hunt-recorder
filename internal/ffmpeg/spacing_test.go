package ffmpeg

import "testing"

func TestKeyframeSpacing(t *testing.T) {
	var scan keySpacing
	scan.observe(36.200, true)
	scan.observe(36.867, false)
	scan.observe(38.500, true)
	scan.observe(38.517, true)
	scan.observe(39.233, true)
	if scan.gap > 1.35 {
		t.Fatal("loading pause should not trigger a full decode")
	}
	scan.observe(40.233, false)
	scan.observe(40.7, false)
	if scan.gap <= 1.35 {
		t.Fatal("missed long group without closing keyframe")
	}
	scan = keySpacing{}
	for i := 0; i <= 150; i++ {
		scan.observe(float64(i)/60, i%150 == 0)
	}
	if scan.gap != 2.5 {
		t.Errorf("sparse keyframes: %v", scan.gap)
	}
}
