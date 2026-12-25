package vision

import "sort"

// Health gauge geometry, in screen heights from the left edge of the 16:9 area.
// The gauge is a thin green wave that ends in a bright tick at current health.
const (
	hpX0 = 0.060
	hpX1 = 0.540
	hpY0 = 0.030
	hpY1 = 0.080
	// HealthScale: the health strip is cut at this virtual screen height.
	HealthScale = 720
)

// HealthBox is the strip to cut, measured from the left edge of the HUD.
type EdgeBox struct{ X0, X1, Y0, Y1 float64 }

var HealthBox = EdgeBox{hpX0, hpX1, hpY0, hpY1}

// StripSize gives the pixel size of the box at HealthScale.
func (b EdgeBox) StripSize() (w, h int) {
	return int((b.X1-b.X0)*HealthScale + 0.5), int((b.Y1-b.Y0)*HealthScale + 0.5)
}

// ReadHealth measures how far the green gauge reaches, as a share of the
// longest gauge the game can draw. ok is false when no gauge is on screen.
func ReadHealth(m *RGB) (level float64, ok bool) {
	// How much greener than the rest of its column is the greenest pixel? Taking
	// the column's own middle value as zero removes tinted scenery.
	green := make([]bool, m.W)
	rowOf := make([]int, m.W)
	lift := make([]int, m.W)
	col := make([]int, m.H)
	srt := make([]int, m.H)
	for x := 0; x < m.W; x++ {
		best := -1 << 30
		for y := 0; y < m.H; y++ {
			p := (y*m.W + x) * 3
			r, g, b := int(m.Pix[p]), int(m.Pix[p+1]), int(m.Pix[p+2])
			col[y] = g - max(r, b)
			if col[y] > best && g >= 90 {
				best, rowOf[x] = col[y], y
			}
		}
		copy(srt, col)
		sort.Ints(srt)
		if best >= 18 {
			lift[x] = best - srt[len(srt)/2]
		}
	}
	// The colour is vivid in a clean recording and weak in a compressed one, so
	// the threshold follows the first part of the gauge.
	head := append([]int(nil), lift[10:min(110, m.W)]...)
	sort.Ints(head)
	ref := head[len(head)*85/100]
	if ref < 34 {
		return 0, false
	}
	thr := clampi(ref*33/100, 20, 56)
	for x := range green {
		green[x] = lift[x] >= thr
	}
	// Longest stretch of green columns, allowing the small gaps where the two
	// strands of the wave cross or a spark covers them.
	const maxGap = 7
	bestA, bestB := 0, -1
	a, last := -1, -1
	for x := 0; x <= m.W; x++ {
		if x < m.W && green[x] {
			if a < 0 {
				a = x
			}
			last = x
			continue
		}
		if a >= 0 && (x == m.W || x-last > maxGap) {
			if last-a > bestB-bestA {
				bestA, bestB = a, last
			}
			a = -1
		}
	}
	n := bestB - bestA + 1
	if n < 10 {
		return 0, false
	}
	// It must begin where the gauge begins...
	start := float64(bestA)/HealthScale + hpX0
	if start < 0.068 || start > 0.130 {
		return 0, false
	}
	// ...be mostly solid, and stay on one line.
	cnt, y0, y1 := 0, m.H, 0
	var ysum int
	for x := bestA; x <= bestB; x++ {
		if green[x] {
			cnt++
			ysum += rowOf[x]
			y0, y1 = min(y0, rowOf[x]), max(y1, rowOf[x])
		}
	}
	if float64(cnt) < 0.62*float64(n) {
		return 0, false
	}
	if float64(y1-y0) > 0.040*HealthScale {
		return 0, false
	}
	const full = 0.436 // length of the longest possible gauge
	level = float64(n) / HealthScale / full
	if level > 1 {
		level = 1
	}
	return level, true
}
