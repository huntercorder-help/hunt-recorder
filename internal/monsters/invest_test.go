package monsters

import "testing"

// Names as the game's list of investigations shows them.
func TestInvestigations(t *testing.T) {
	for _, c := range [][2]string{
		{"調查凍峰龍（歷戰個體）", "凍峰龍"}, {"調查獄焰鱆（歷戰個體）", "獄焰鱆"}, {"調查煌雷龍（歷戰個體）等", "煌雷龍"},
		{"調查泡狐龍（歷戰個體）等", "泡狐龍"}, {"調查鎖刃龍（歷戰個體）", "鎖刃龍"}, {"調查千刃龍（歷戰個體）等", "千刃龍"},
		{"調查黑蝕龍", "黑蝕龍"}, {"調查護兇爪龍（歷戰個體）", "護兇爪龍"}, {"調查海龍（歷戰個體）", "海龍"}, {"調查鎖刃龍 ( 歷戰個體 )", "鎖刃龍"},
	} {
		m := Find(c[0])
		if m == nil {
			t.Errorf("%s: no monster found", c[0])
		} else if m.Tc != c[1] {
			t.Errorf("%s: %s", c[0], m.Tc)
		}
	}
}
