package vision

import "sort"

// Geometry of the gauges at the top left, in screen heights from the left edge
// of the 16:9 area. Health is a thin green wave that starts right of a small
// icon and ends in a bright tick at current health. Stamina is the yellow line
// below it. A gauge that has been full for a while folds up: then only the icon
// is left, in the gauge's colour, with a short line on either side.
const (
	hpX0 = 0.024
	hpX1 = 0.580
	hpY0 = 0.030
	hpY1 = 0.104
	// HealthScale: the health strip is cut at this virtual screen height.
	HealthScale = 720

	hpStart = 0.077 // the gauge starts right of here; the icon ends left of it
	hpBand  = 0.080 // health is above, stamina below
	// HealthLongest is the length of the gauge with the most health a hunter
	// was seen with.
	HealthLongest = 0.484
)

// HealthBox is the strip to cut, measured from the left edge of the HUD.
type EdgeBox struct{ X0, X1, Y0, Y1 float64 }

var HealthBox = EdgeBox{hpX0, hpX1, hpY0, hpY1}

// StripSize gives the pixel size of the box at HealthScale.
func (b EdgeBox) StripSize() (w, h int) {
	return int((b.X1-b.X0)*HealthScale + 0.5), int((b.Y1-b.Y0)*HealthScale + 0.5)
}

// Gauge is what the health gauge shows.
type Gauge struct {
	Level  float64 // how far it reaches, as a share of HealthLongest
	Folded bool    // folded up, which means full, however much that is
	Empty  bool    // the stamina gauge is there, but nothing of the health gauge
}

func hpCol(x float64) int { return int((x-hpX0)*HealthScale + 0.5) }

// lifts tells for every column how much stronger the colour of the strongest
// pixel is than that of the column's middle, and in which row it is. Taking the
// column's own middle value as zero removes tinted scenery.
func lifts(m *RGB, y0, y1 int, tint func(r, g, b int) int, bright int) (lift, row []int) {
	lift, row = make([]int, m.W), make([]int, m.W)
	col := make([]int, y1-y0)
	for x := 0; x < m.W; x++ {
		best := -1 << 30
		for y := y0; y < y1; y++ {
			p := (y*m.W + x) * 3
			r, g, b := int(m.Pix[p]), int(m.Pix[p+1]), int(m.Pix[p+2])
			v := tint(r, g, b)
			col[y-y0] = v
			if v > best && max(r, g) >= bright {
				best, row[x] = v, y
			}
		}
		if best >= 18 {
			sort.Ints(col)
			lift[x] = best - col[len(col)*3/10]
		}
	}
	return
}

// folded looks for the icon with its two short lines, on the row of the gauge.
// The line on the left is only there when the gauge is folded up, so with little
// else to see (short) it decides alone.
func folded(lift, row []int, line int, short bool) bool {
	part := func(a, b float64, any bool) float64 {
		n, k := 0, 0
		for x := hpCol(a); x < hpCol(b); x++ {
			n++
			if lift[x] >= 26 && (any || row[x] >= line-3 && row[x] <= line+3) {
				k++
			}
		}
		return float64(k) / float64(n)
	}
	left, icon := part(0.032, 0.047, false), part(0.055, 0.074, true)
	if short {
		return left >= 0.5 && icon >= 0.5
	}
	return left >= 0.65 && icon >= 0.65 && part(0.080, 0.095, false) >= 0.65 && part(0.112, 0.150, false) < 0.5
}

// wave is the tint of the health line. It is green, but blinks yellow and orange
// while a hunter is losing health, and turns orange when little is left. Health
// that was just lost shows as a pink and dull red bar behind it, which must not
// count, nor should most scenery: both have more blue in them.
func wave(r, g, b int) int {
	limit := max(r, g) / 2 // yellow
	if g*4 < r*3 {
		limit = r / 4 // orange
	} else if g > r+r/8 {
		limit = g * 3 / 4 // green
	}
	if b > limit {
		return 0
	}
	return max(0, g-b)
}

func gold(r, g, b int) int { return min(r, g*5/4) - b - max(0, g-r) }

// ReadHealth reads the health gauge. ok is false when none is on screen.
func ReadHealth(m *RGB) (g Gauge, ok bool) {
	const split = 36 // (hpBand-hpY0) * HealthScale
	green, rowOf := lifts(m, 0, split, func(r, g, b int) int { return g - max(r, b) }, 90)
	const rowHealth, rowStamina = 22, 43
	if folded(green, rowOf, rowHealth, false) {
		return Gauge{Level: 1, Folded: true}, true
	}
	line, rowL := lifts(m, 8, split, wave, 90) // the signs of effects reach down to row 7
	n := run(line, rowL, hpCol(hpStart))
	yellow, rowY := lifts(m, split, m.H, gold, 120)
	stamina := folded(yellow, rowY, rowStamina, false) || run(yellow, rowY, hpCol(0.13)) > 72 ||
		run(yellow, rowY, hpCol(0.22)) > 72 || run(yellow, rowY, hpCol(0.30)) > 72 // it starts dim
	if n < 40 && folded(green, rowOf, rowHealth, true) {
		return Gauge{Level: 1, Folded: true}, true
	}
	switch {
	case n >= 14 || n > 0 && stamina:
		return Gauge{Level: min(1, float64(n)/HealthScale/HealthLongest)}, true
	case stamina:
		return Gauge{Empty: true}, true
	}
	return Gauge{}, false
}

// run measures the gauge line that begins near column from, or returns 0.
func run(lift, row []int, from int) int {
	w := len(lift)
	// The colour is vivid in a clean recording and weak in a compressed one, so
	// the threshold follows the first part of the gauge.
	head := append([]int(nil), lift[from:min(from+100, w)]...)
	sort.Ints(head)
	ref := head[len(head)*85/100]
	short := ref < 34 // little health left: only the first columns are coloured
	if short {
		head = append([]int(nil), lift[from:from+16]...)
		sort.Ints(head)
		if ref = head[len(head)/2]; ref < 60 {
			return 0
		}
	}
	thr := clampi(ref*33/100, 20, 56)
	// Longest stretch of coloured columns, allowing the small gaps where the two
	// strands of the wave cross or a spark covers them.
	const maxGap = 7
	bestA, bestB := 0, -1
	a, last := -1, -1
	for x := from; x <= w; x++ {
		if x < w && lift[x] >= thr {
			if a < 0 {
				a = x
			}
			last = x
			continue
		}
		if a >= 0 && (x == w || x-last > maxGap) {
			if last-a > bestB-bestA {
				bestA, bestB = a, last
			}
			a = -1
		}
	}
	n := bestB - bestA + 1
	if n < 8 {
		return 0
	}
	// It must begin where the gauge begins...
	if float64(bestA-from) > 0.053*HealthScale {
		return 0
	}
	// ...be mostly solid, and stay on one line.
	cnt, y0, y1 := 0, 1<<30, 0
	for x := bestA; x <= bestB; x++ {
		if lift[x] >= thr {
			cnt++
			y0, y1 = min(y0, row[x]), max(y1, row[x])
		}
	}
	if float64(cnt) < 0.62*float64(n) || float64(y1-y0) > 0.046*HealthScale {
		return 0
	}
	return n
}
