package vision

// FindFell looks for the message that a hunter has fainted, in an overview
// picture (height OverviewH): a small crimson icon with a dark blue strip right
// of it, on the right half of the screen. The strip holds the words, which differ
// between languages, so they are not looked at. Messages stack up, so the height
// varies.
func FindFell(m *RGB) bool {
	H := float64(m.H)
	cx := float64(m.W) / 2
	x := func(v float64) int { return clampi(int(cx+v*H+0.5), 0, m.W) }
	i0, i1, s0, s1 := x(0.400), x(0.433), x(0.440), x(0.560)
	if i1-i0 < 3 || s1-s0 < 8 {
		return false
	}
	share := func(x0, x1, y0, y1 int, is func(r, g, b int) bool) float64 {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				p := (y*m.W + x) * 3
				if is(int(m.Pix[p]), int(m.Pix[p+1]), int(m.Pix[p+2])) {
					n++
				}
			}
		}
		return float64(n) / float64((x1-x0)*(y1-y0))
	}
	// Dark red with a touch of blue. Fire and red monsters lean towards orange.
	crimson := func(r, g, b int) bool { return r > 62 && r*10 > g*16 && b >= g+1 && r > b+32 }
	blue := func(r, g, b int) bool { return b > r+14 && b > g+4 && b > 45 }
	const tall = 4 // rows of the icon
	for y := int(0.28 * H); y+tall < int(0.78*H); y++ {
		if share(i0, i1, y, y+tall, crimson) >= 0.6 && share(s0, s1, y-1, y+tall+1, blue) >= 0.35 {
			return true
		}
	}
	return false
}
