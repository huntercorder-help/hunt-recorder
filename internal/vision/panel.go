package vision

import (
	"math"
	"sort"
)

// CountStars counts the difficulty stars above the quest name. The strip is cut
// with StarBox at 1080 lines. Any saturated colour counts, since the shade
// changes with rank.
func CountStars(m *RGB) int {
	w, h := m.W, m.H
	cols := make([]int, w)
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			p := (y*w + x) * 3
			_, s, v := HSV(m.Pix[p], m.Pix[p+1], m.Pix[p+2])
			if s > 0.52 && v > 0.66 {
				cols[x]++
			}
		}
	}
	type run struct{ a, b int }
	var runs []run
	a := -1
	for x := 0; x <= w; x++ {
		on := x < w && cols[x] >= 3
		if on && a < 0 {
			a = x
		}
		if !on && a >= 0 {
			if x-a >= 6 && x-a <= 24 {
				runs = append(runs, run{a, x})
			}
			a = -1
		}
	}
	if len(runs) == 0 || len(runs) > 12 {
		return 0
	}
	// Stars are evenly spaced and centred; anything else is scenery.
	if len(runs) > 1 {
		pitch := float64(runs[len(runs)-1].a-runs[0].a) / float64(len(runs)-1)
		if pitch < 14 || pitch > 28 {
			return 0
		}
		for i := range runs {
			want := float64(runs[0].a) + pitch*float64(i)
			if math.Abs(float64(runs[i].a)-want) > 5 {
				return 0
			}
		}
	}
	mid := float64(runs[0].a+runs[len(runs)-1].b) / 2
	if math.Abs(mid-float64(w)/2) > 9 {
		return 0
	}
	return len(runs)
}

// Signature is a small fingerprint of a quest name. Two results with the same
// name have nearly equal fingerprints, in any language, without reading it.
type Signature struct {
	Width float64 `json:"w"` // width of the text in screen heights
	Bits  []byte  `json:"b"` // SigW*SigH ink levels, 0..255
}

const (
	SigW = 192
	SigH = 18
)

// TitleInk isolates the lettering in a strip cut with TitleBox at 1080 lines.
func TitleInk(m *RGB) *Gray { return m.Luma().TopHat(4) }

// TitleSpan finds where the text starts and ends horizontally.
func TitleSpan(ink *Gray) (x0, x1 int, ok bool) {
	peak := ink.Percentile(0.985)
	if peak < 28 {
		return 0, 0, false
	}
	thr := peak * 0.45
	cols := make([]int, ink.W)
	for x := 0; x < ink.W; x++ {
		for y := 2; y < ink.H-2; y++ {
			if ink.Pix[y*ink.W+x] > thr {
				cols[x]++
			}
		}
	}
	// The name is centred. Grow outwards from the middle and stop at a gap much
	// wider than a space.
	const gap = 37 // 0.034 screen heights at 1080 lines
	mid := ink.W / 2
	seed := -1
	for d := 0; d < gap; d++ {
		if mid+d < ink.W && cols[mid+d] >= 2 {
			seed = mid + d
			break
		}
		if mid-d >= 0 && cols[mid-d] >= 2 {
			seed = mid - d
			break
		}
	}
	if seed < 0 {
		return 0, 0, false
	}
	x0, x1 = seed, seed
	for x, miss := seed, 0; x >= 0 && miss < gap; x-- {
		if cols[x] >= 2 {
			x0, miss = x, 0
		} else {
			miss++
		}
	}
	for x, miss := seed, 0; x < ink.W && miss < gap; x++ {
		if cols[x] >= 2 {
			x1, miss = x, 0
		} else {
			miss++
		}
	}
	if x1-x0 < 32 {
		return 0, 0, false
	}
	return x0, x1 + 1, true
}

// SignTitle fingerprints the quest name.
func SignTitle(m *RGB) (Signature, bool) {
	ink := TitleInk(m)
	x0, x1, ok := TitleSpan(ink)
	if !ok {
		return Signature{}, false
	}
	const top, bottom = 4, 4 // rows above and below the lettering
	sub := NewGray(x1-x0, ink.H-top-bottom)
	for y := 0; y < sub.H; y++ {
		copy(sub.Pix[y*sub.W:(y+1)*sub.W], ink.Pix[(y+top)*ink.W+x0:(y+top)*ink.W+x1])
	}
	s := sub.Resize(SigW, SigH)
	peak := s.Percentile(0.96)
	if peak <= 0 {
		return Signature{}, false
	}
	bits := make([]byte, SigW*SigH)
	for i, v := range s.Pix {
		bits[i] = clamp8(v / peak * 235)
	}
	return Signature{Width: float64(x1-x0) / 1080, Bits: bits}, true
}

// Similarity compares two fingerprints: near 1 is the same name. Quest names
// often differ by just a character or two, so the names are compared in windows
// about one character wide and the worst-matching windows decide.
func (a Signature) Similarity(b Signature) float64 {
	if len(a.Bits) != SigW*SigH || len(b.Bits) != SigW*SigH || a.Width <= 0 || b.Width <= 0 {
		return 0
	}
	if r := a.Width / b.Width; r < 0.96 || r > 1.042 {
		return 0
	}
	const win, step = 20, 6
	var score []float64
	for x := 0; x+win <= SigW; x += step {
		best := -1.0
		for dy := -1; dy <= 1; dy++ {
			for dx := -4; dx <= 4; dx++ {
				if c := ncc(a.Bits, b.Bits, x, win, dx, dy); c > best {
					best = c
				}
			}
		}
		score = append(score, best)
	}
	sort.Float64s(score)
	n := 3
	sum := 0.0
	for _, v := range score[:n] {
		sum += v
	}
	return math.Max(0, sum/float64(n))
}

// ncc correlates one window of a with the same window of b shifted by dx, dy.
func ncc(a, b []byte, x0, win, dx, dy int) float64 {
	var n, sa, sb, saa, sbb, sab float64
	for y := 0; y < SigH; y++ {
		yy := y + dy
		if yy < 0 || yy >= SigH {
			continue
		}
		for x := x0; x < x0+win; x++ {
			xx := x + dx
			if xx < 0 || xx >= SigW {
				continue
			}
			u, v := float64(a[y*SigW+x]), float64(b[yy*SigW+xx])
			n++
			sa += u
			sb += v
			saa += u * u
			sbb += v * v
			sab += u * v
		}
	}
	if n < 40 {
		return -1
	}
	va, vb := saa-sa*sa/n, sbb-sb*sb/n
	const flat = 260 // variance of an empty window, such as a space between words
	if va < flat*n && vb < flat*n {
		return 1
	}
	if va <= 0 || vb <= 0 {
		return 0
	}
	return (sab - sa*sb/n) / math.Sqrt(va*vb)
}
