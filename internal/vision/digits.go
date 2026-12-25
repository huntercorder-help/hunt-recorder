package vision

import (
	"math"
	"sort"
)

// The clear time on the result panel always sits at the same place relative to
// the centre of the screen, whatever the language or aspect ratio. All
// positions are in units of the screen height.
type Box struct{ X0, X1, Y0, Y1 float64 } // X is measured from the screen centre

var (
	// TimeBox surrounds a clear time such as 08'27"05.
	TimeBox = Box{0.010, 0.118, 0.2425, 0.2755}
	// FaintBox surrounds the number of faints on the reward money line.
	FaintBox = Box{0.4635, 0.4875, 0.4030, 0.4350}
	// PartyBox surrounds the party size on the same line.
	PartyBox = Box{0.6440, 0.6690, 0.4030, 0.4350}
	// TitleBox surrounds the quest name.
	TitleBox = Box{-0.300, 0.300, 0.1410, 0.1770}
	// StarBox surrounds the row of difficulty stars above the name.
	StarBox = Box{-0.150, 0.150, 0.1180, 0.1425}
)

// StripScale is the virtual screen height that digit strips are scaled to.
const StripScale = 2160

// Digits on the panel are about 0.0152 screen heights tall.
const digitHeight = 0.0152 * StripScale

// PatchW and PatchH are the size of the picture handed to the classifier.
const (
	PatchW = 16
	PatchH = 24
)

// StripSize gives the pixel size of a box at StripScale.
func (b Box) StripSize() (w, h int) {
	return int((b.X1-b.X0)*StripScale + 0.5), int((b.Y1-b.Y0)*StripScale + 0.5)
}

// Glyph is one digit-sized shape found in a strip.
type Glyph struct {
	X0, Y0, X1, Y1 int // half-open
	Patch          []float32
}

type blob struct {
	x0, y0, x1, y1, n int
	label             int32
}

// FindGlyphs isolates digit-sized shapes from left to right. The strip must
// already be at StripScale.
func FindGlyphs(strip *Gray) []Glyph {
	hat := strip.TopHat(8)
	peak := hat.Percentile(0.985)
	if peak < 45 { // nothing with real contrast here
		return nil
	}
	thr := peak * 0.42
	w, h := hat.W, hat.H
	lab := make([]int32, w*h)
	var blobs []blob
	stack := make([]int, 0, 512)
	for i, v := range hat.Pix {
		if v < thr || lab[i] != 0 {
			continue
		}
		id := int32(len(blobs) + 1)
		b := blob{x0: w, y0: h, label: id}
		stack = append(stack[:0], i)
		lab[i] = id
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := p%w, p/w
			b.n++
			b.x0, b.y0 = min(b.x0, x), min(b.y0, y)
			b.x1, b.y1 = max(b.x1, x+1), max(b.y1, y+1)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					q := ny*w + nx
					if lab[q] == 0 && hat.Pix[q] >= thr {
						lab[q] = id
						stack = append(stack, q)
					}
				}
			}
		}
		blobs = append(blobs, b)
	}
	// Keep shapes about as tall as a digit. Quote marks and noise are shorter.
	var tall []blob
	for _, b := range blobs {
		bh := float64(b.y1 - b.y0)
		if bh >= digitHeight*0.70 && bh <= digitHeight*1.45 && b.n >= 30 {
			tall = append(tall, b)
		}
	}
	sort.Slice(tall, func(i, j int) bool { return tall[i].x0 < tall[j].x0 })
	// Two digits that touch come out as one wide shape; cut it at the thinnest column.
	digitW := digitHeight * 0.76
	var cut []blob
	for _, b := range tall {
		bw := float64(b.x1 - b.x0)
		n := int(math.Round(bw / (digitW + 2)))
		if bw < digitW*1.45 || n < 2 {
			cut = append(cut, b)
			continue
		}
		prev := b.x0
		for k := 1; k <= n; k++ {
			end := b.x1
			if k < n {
				guess := b.x0 + int(bw*float64(k)/float64(n))
				best, bestSum := guess, float32(math.MaxFloat32)
				for x := guess - 5; x <= guess+5; x++ {
					if x <= prev+4 || x >= b.x1-4 {
						continue
					}
					var s float32
					for y := b.y0; y < b.y1; y++ {
						s += hat.Pix[y*w+x]
					}
					if s < bestSum {
						best, bestSum = x, s
					}
				}
				end = best
			}
			cut = append(cut, blob{x0: prev, x1: end, y0: b.y0, y1: b.y1, n: b.n / n})
			prev = end
		}
	}
	out := make([]Glyph, 0, len(cut))
	for _, b := range cut {
		out = append(out, Glyph{X0: b.x0, Y0: b.y0, X1: b.x1, Y1: b.y1, Patch: patch(hat, b, peak)})
	}
	return out
}

// patch scales a shape to a fixed height, keeps its proportions and centres it.
func patch(hat *Gray, b blob, peak float32) []float32 {
	bw, bh := b.x1-b.x0, b.y1-b.y0
	sub := NewGray(bw, bh)
	for y := 0; y < bh; y++ {
		copy(sub.Pix[y*bw:(y+1)*bw], hat.Pix[(b.y0+y)*hat.W+b.x0:(b.y0+y)*hat.W+b.x1])
	}
	tw := int(math.Round(float64(bw) * PatchH / float64(bh)))
	if tw < 1 {
		tw = 1
	}
	if tw > PatchW {
		tw = PatchW
	}
	s := sub.Resize(tw, PatchH)
	out := make([]float32, PatchW*PatchH)
	ox := (PatchW - tw) / 2
	for y := 0; y < PatchH; y++ {
		for x := 0; x < tw; x++ {
			v := s.Pix[y*tw+x] / peak
			if v > 1 {
				v = 1
			}
			out[y*PatchW+ox+x] = v
		}
	}
	return out
}

// TimeRead is a clear time read from one frame.
type TimeRead struct {
	Ms   int     // clear time in milliseconds
	Conf float64 // 0..1, the weakest digit
}

// ReadTime reads mm'ss"cc from a strip cut with TimeBox.
func ReadTime(strip *Gray) (TimeRead, bool) {
	g := FindGlyphs(strip)
	if len(g) < 6 {
		return TimeRead{}, false
	}
	// Extra shapes can appear at either end, so try every run of six.
	best, ok := TimeRead{}, false
	for i := 0; i+6 <= len(g); i++ {
		if r, good := readSix(g[i : i+6]); good && r.Conf > best.Conf {
			best, ok = r, true
		}
	}
	return best, ok
}

func readSix(g []Glyph) (TimeRead, bool) {
	// All six share a baseline and a height.
	hs := make([]float64, 6)
	for i, x := range g {
		hs[i] = float64(x.Y1 - x.Y0)
	}
	s := append([]float64(nil), hs...)
	sort.Float64s(s)
	med := (s[2] + s[3]) / 2
	y := (float64(g[2].Y0+g[2].Y1) + float64(g[3].Y0+g[3].Y1)) / 4
	c := make([]float64, 6)
	for i, x := range g {
		if math.Abs(hs[i]-med) > med*0.18 || math.Abs(float64(x.Y0+x.Y1)/2-y) > med*0.16 {
			return TimeRead{}, false
		}
		c[i] = float64(x.X0+x.X1) / 2
	}
	// Digits come in pairs; the ' and " marks make the gaps between pairs wider.
	in := []float64{c[1] - c[0], c[3] - c[2], c[5] - c[4]}
	out := []float64{c[2] - c[1], c[4] - c[3]}
	for _, d := range in {
		if d < med*0.45 || d > med*1.15 {
			return TimeRead{}, false
		}
	}
	for _, d := range out {
		if d < med*0.85 || d > med*2.2 {
			return TimeRead{}, false
		}
	}
	if out[0]+out[1] < (in[0]+in[1]+in[2])*2/3*1.12 {
		return TimeRead{}, false
	}
	var d [6]int
	conf := 1.0
	for i, x := range g {
		k, p := Classify(x.Patch)
		d[i] = k
		if p < conf {
			conf = p
		}
	}
	mm, ss, cc := d[0]*10+d[1], d[2]*10+d[3], d[4]*10+d[5]
	if mm > 60 || ss > 59 {
		return TimeRead{}, false
	}
	return TimeRead{Ms: (mm*60+ss)*1000 + cc*10, Conf: conf}, true
}

// ReadDigit reads a single digit from a strip cut with FaintBox or PartyBox.
func ReadDigit(strip *Gray) (int, float64, bool) {
	g := FindGlyphs(strip)
	mid := float64(strip.W) / 2
	best, bd := -1, math.MaxFloat64
	for i, x := range g {
		if float64(x.X1-x.X0) > digitHeight*0.95 {
			continue
		}
		if d := math.Abs(float64(x.X0+x.X1)/2 - mid); d < bd {
			best, bd = i, d
		}
	}
	if best < 0 || bd > float64(strip.W)*0.3 {
		return 0, 0, false
	}
	k, p := Classify(g[best].Patch)
	return k, p, true
}
