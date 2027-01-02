package vision

import "math"

// Banner is one of the big emblems the game shows at key moments. The words on
// them differ between regions (BEGIN QUEST / QUEST START, QUEST COMPLETE /
// QUEST CLEARED) but colour, shape and place do not, so those are what we match.
type Banner int

const (
	NoBanner Banner = iota
	QuestStart
	QuestClear
	QuestFail
	QuestLeft // back to camp: the player left the quest
)

func (b Banner) String() string {
	return [...]string{"none", "start", "clear", "fail", "left"}[b]
}

// OverviewH is the height of the small full-frame picture banners are found in.
const OverviewH = 180

type bannerSpec struct {
	kind         Banner
	hue0, hue1   float32 // degrees; hue0 > hue1 wraps through red
	minS, minV   float32
	x0, x1       float64 // from the screen centre, in screen heights
	y0, y1       float64
	minW, maxW   float64 // believable size of the coloured shape
	minH, maxH   float64
	minFill      float64 // coloured share of its bounding box
	maxFill      float64
	maxOutside   float64 // colour density outside, relative to inside
	needsWhite   bool    // near-white lettering in the middle
	minSharpness float64 // emblems have hard edges, scenery of the same hue does not
}

var bannerSpecs = []bannerSpec{
	// Teal feathers at the top centre while the hunt HUD is up.
	{QuestStart, 164, 196, 0.42, 0.40, -0.34, 0.34, 0.015, 0.46, 0.24, 0.66, 0.13, 0.42, 0.10, 0.80, 0.30, false, 0.10},
	// Gold ring, centred at first and on the left behind the hunter's pose.
	{QuestClear, 44, 64, 0.44, 0.62, -0.80, 0.55, 0.16, 0.80, 0.34, 0.80, 0.32, 0.62, 0.09, 0.62, 0.30, true, 0.10},
	// Red frame in the middle of the screen.
	{QuestFail, 330, 8, 0.40, 0.50, -0.36, 0.36, 0.20, 0.80, 0.34, 0.64, 0.32, 0.62, 0.08, 0.62, 0.30, false, 0.10},
	// Blue-violet frame of the same shape, with glowing blue lettering.
	{QuestLeft, 220, 250, 0.33, 0.48, -0.34, 0.34, 0.22, 0.78, 0.36, 0.60, 0.32, 0.52, 0.10, 0.70, 0.25, true, 0.10},
}

// BannerHit describes a match.
type BannerHit struct {
	Kind  Banner
	Score float64
	Box   Frame // where it is
}

// Frame is a rectangle in screen heights from the top left corner.
type Frame struct{ X0, Y0, X1, Y1 float64 }

// Near tells whether no side of two boxes is more than d apart.
func (a Frame) Near(b Frame, d float64) bool {
	return math.Abs(a.X0-b.X0) <= d && math.Abs(a.Y0-b.Y0) <= d && math.Abs(a.X1-b.X1) <= d && math.Abs(a.Y1-b.Y1) <= d
}

// FindBanner looks for a banner in an overview picture (height OverviewH).
func FindBanner(m *RGB) BannerHit {
	best := BannerHit{}
	for i := range bannerSpecs {
		if s, b := matchBanner(m, &bannerSpecs[i]); s > best.Score {
			best = BannerHit{bannerSpecs[i].kind, s, b}
		}
	}
	return best
}

// matchBanner tries the usual colour limits first. When the scenery itself has
// the colour of the emblem (teal water, golden sand), it tries again looking only
// for what stands out from that scenery.
func matchBanner(m *RGB, sp *bannerSpec) (float64, Frame) {
	s, crowded, b := matchAt(m, sp, 0)
	if s > 0 || crowded <= 0 {
		return s, b
	}
	s, _, b = matchAt(m, sp, crowded)
	return s, b
}

// matchAt scores an emblem. vivid is the lowest saturation times brightness that
// counts. If the colour is all over the place, crowded suggests a higher limit.
func matchAt(m *RGB, sp *bannerSpec, vivid float32) (score float64, crowded float32, box Frame) {
	H := float64(m.H)
	cx := float64(m.W) / 2
	rx0, rx1 := clampi(int(cx+sp.x0*H), 0, m.W), clampi(int(cx+sp.x1*H+0.5), 0, m.W)
	ry0, ry1 := clampi(int(sp.y0*H), 0, m.H), clampi(int(sp.y1*H+0.5), 0, m.H)
	w, h := rx1-rx0, ry1-ry0
	if w < 20 || h < 10 {
		return 0, 0, box
	}
	mask := make([]bool, w*h)
	cols := make([]int, w)
	total := 0
	var hist [64]int // how vivid the matching pixels are
	for y := 0; y < h; y++ {
		p := ((y+ry0)*m.W + rx0) * 3
		for x := 0; x < w; x, p = x+1, p+3 {
			if v := sp.match(m.Pix[p], m.Pix[p+1], m.Pix[p+2]); v > vivid {
				mask[y*w+x] = true
				cols[x]++
				total++
				hist[min(63, int(v*64))]++
			}
		}
	}
	if float64(total) < sp.minFill*sp.minW*sp.minH*H*H*0.6 {
		return 0, 0, box
	}
	if vivid == 0 && total > w*h*22/100 {
		n := 0
		for i, c := range hist {
			if n += c; n > total*60/100 {
				crowded = float32(i)/64 + 0.09
				break
			}
		}
	}
	// Slide a window as wide as the emblem to where most of the colour is. This
	// finds the clear emblem wherever it sits and ignores HUD gauges.
	win := clampi(int(sp.maxW*H), 1, w)
	sum := 0
	for x := 0; x < win; x++ {
		sum += cols[x]
	}
	bestX, bestS := 0, sum
	for x := win; x < w; x++ {
		sum += cols[x] - cols[x-win]
		if sum > bestS {
			bestS, bestX = sum, x-win+1
		}
	}
	// Bounding box that ignores the outermost 3% on each side.
	bx0, bx1 := trimRange(cols[bestX:bestX+win], 0.03)
	bx0, bx1 = bx0+bestX, bx1+bestX
	rows := make([]int, h)
	inside := 0
	for y := 0; y < h; y++ {
		for x := bx0; x < bx1; x++ {
			if mask[y*w+x] {
				rows[y]++
				inside++
			}
		}
	}
	by0, by1 := trimRange(rows, 0.03)
	bw, bh := float64(bx1-bx0)/H, float64(by1-by0)/H
	if bw < sp.minW || bw > sp.maxW*1.01 || bh < sp.minH || bh > sp.maxH*1.05 {
		return 0, crowded, box
	}
	// Quest acceptance at the counter uses a similar teal emblem about a
	// third of the way down the screen. The actual start is near 19%.
	// Check the centre so the start animation can still extend lower.
	if sp.kind == QuestStart && float64(2*ry0+by0+by1)/(2*H) > 0.28 {
		return 0, crowded, box
	}
	area := float64((bx1 - bx0) * (by1 - by0))
	fill := float64(inside) / area
	if fill < sp.minFill || fill > sp.maxFill {
		return 0, crowded, box
	}
	if out := float64(w*h) - area; out > area*0.15 {
		if d := float64(total-inside) / out; d > fill*sp.maxOutside {
			return 0, crowded, box
		}
	}
	// Left-right balance: every emblem is close to symmetrical in mass.
	left := 0
	mid := (bx0 + bx1) / 2
	for x := bx0; x < mid; x++ {
		for y := by0; y < by1; y++ {
			if mask[y*w+x] {
				left++
			}
		}
	}
	bal := float64(left) / float64(max(inside, 1))
	if bal < 0.26 || bal > 0.74 {
		return 0, crowded, box
	}
	// Edge density: share of coloured pixels right next to a different colour.
	edges, white := 0, 0
	for y := by0; y < by1; y++ {
		for x := bx0; x < bx1; x++ {
			p := ((y+ry0)*m.W + x + rx0) * 3
			if m.Pix[p] > 185 && m.Pix[p+1] > 180 && m.Pix[p+2] > 150 {
				white++
			}
			if !mask[y*w+x] || x+rx0+2 >= m.W || y+ry0+2 >= m.H {
				continue
			}
			q := p + 6
			r := p + 2*m.W*3
			if colourGap(m.Pix[p:], m.Pix[q:]) > 110 || colourGap(m.Pix[p:], m.Pix[r:]) > 110 {
				edges++
			}
		}
	}
	sharp := float64(edges) / float64(max(inside, 1))
	if sharp < sp.minSharpness {
		return 0, crowded, box
	}
	if sp.needsWhite && float64(white) < 0.02*area {
		return 0, crowded, box
	}
	box = Frame{float64(bx0+rx0) / H, float64(by0+ry0) / H, float64(bx1+rx0) / H, float64(by1+ry0) / H}
	return math.Min(1, 0.45+fill*0.9+sharp*0.4), 0, box
}

// match returns how vivid a pixel is if it has the emblem's colour, else 0.
func (sp *bannerSpec) match(r, g, b uint8) float32 {
	if float32(max(r, g, b)) < sp.minV*255 {
		return 0
	}
	h, s, v := HSV(r, g, b)
	if s < sp.minS {
		return 0
	}
	if sp.hue0 <= sp.hue1 {
		if h < sp.hue0 || h > sp.hue1 {
			return 0
		}
	} else if h < sp.hue0 && h > sp.hue1 {
		return 0
	}
	return s * v
}

func colourGap(a, b []uint8) int {
	d := 0
	for i := 0; i < 3; i++ {
		if a[i] > b[i] {
			d += int(a[i] - b[i])
		} else {
			d += int(b[i] - a[i])
		}
	}
	return d
}

// trimRange finds the span that holds all but frac of the counts at each end.
func trimRange(c []int, frac float64) (int, int) {
	t := 0
	for _, v := range c {
		t += v
	}
	cut := int(frac * float64(t))
	a, s := 0, 0
	for a < len(c) && s+c[a] <= cut {
		s += c[a]
		a++
	}
	b := len(c)
	s = 0
	for b > a && s+c[b-1] <= cut {
		s += c[b-1]
		b--
	}
	return a, b
}

func clampi(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
