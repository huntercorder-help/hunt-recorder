package vision

import "sort"

// IsBlank says whether a small picture is all black or all white, as between
// two scenes. A little something in a corner, like a loading sign, is allowed.
func IsBlank(g *Gray) bool {
	if len(g.Pix) == 0 {
		return false
	}
	v := make([]float64, len(g.Pix))
	for i, x := range g.Pix {
		v[i] = float64(x)
	}
	sort.Float64s(v)
	mid := v[len(v)/2]
	if mid > 24 && mid < 232 {
		return false
	}
	same := 0
	for _, x := range v {
		if x >= mid-7 && x <= mid+7 {
			same++
		}
	}
	return same*100 >= len(v)*97
}
