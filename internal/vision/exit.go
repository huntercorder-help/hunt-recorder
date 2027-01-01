package vision

// ExitMenu describes the system menu while End Game is selected. The labels
// change with the game language, but the selection bar and button layout do not.
type ExitMenu int

const (
	NoExitMenu  ExitMenu = iota
	ExitChoices          // save and quit, quit without saving, cancel
	ExitNo               // the right button in the confirmation dialog is highlighted
	ExitYes              // the left button in the subsequent yes/no dialog is highlighted
)

func ReadExitMenu(m *RGB) ExitMenu {
	// Positions in a 1200x675 reference layout. The menu stays at the left
	// edge; the dialogs are centered. Average patches away from the labels.
	scale := func(x int) int { return x * m.H / 675 }
	center := (m.W - scale(1200)) / 2
	patch := func(x, y, w, h, offset int) (r, g, b int) {
		x0, y0 := offset+scale(x), scale(y)
		x1, y1 := offset+scale(x+w), scale(y+h)
		if x0 < 0 || y0 < 0 || x1 > m.W || y1 > m.H || x1 <= x0 || y1 <= y0 {
			return
		}
		for yy := y0; yy < y1; yy++ {
			for xx := x0; xx < x1; xx++ {
				i := (yy*m.W + xx) * 3
				r += int(m.Pix[i])
				g += int(m.Pix[i+1])
				b += int(m.Pix[i+2])
			}
		}
		n := (x1 - x0) * (y1 - y0)
		return r / n, g / n, b / n
	}
	// The active system tab glows and the last row (End Game) is selected.
	// Wilds also uses a shorter system menu with the same central dialog.
	system := func(tabX, tabY, rowY int) bool {
		r, g, b := patch(tabX, tabY, 14, 14, 0)
		if g < 115 || g-b < 30 || r < 100 {
			return false
		}
		r, g, b = patch(168, rowY, 54, 16, 0)
		return g >= 65 && g-b >= 21 && r-b >= 22
	}
	if !system(370, 144, 502) && !system(318, 150, 395) {
		return NoExitMenu
	}

	// All three choices have long, gold buttons. The bottom one disappears
	// when the player opens the two-button confirmation dialog.
	gold := func(x, y int) bool {
		r, g, b := patch(x, y, 60, 10, center)
		return r > 45 && g > 38 && r-b > 20 && g-b > 14
	}

	// Check the outline first. The dim gold background below a pair
	// of buttons can still meet the colour threshold for the third row.
	// Yes has a lime outline, No a neutral outline. Try each edge row
	// separately as downscaling mixes the thin outline with its background.
	edge := func(x, y int) int {
		strongest := 0
		for dy := -3; dy <= 3; dy++ {
			_, g, b := patch(x, y+dy, 100, 4, center)
			strongest = max(strongest, g-b)
		}
		return strongest
	}
	left, right := edge(422, 405), edge(648, 405)
	if gold(430, 417) && gold(638, 417) {
		switch {
		case left > 45 && left > right+20:
			return ExitYes
		case right > 45 && right > left+20:
			return ExitNo
		}
	}
	if gold(445, 457) && gold(663, 457) && gold(665, 417) {
		return ExitChoices
	}
	return NoExitMenu
}
