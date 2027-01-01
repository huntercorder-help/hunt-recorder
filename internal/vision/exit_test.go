package vision

import "testing"

func TestSystemMenuLayouts(t *testing.T) {
	for _, pos := range [][3]int{{370, 144, 502}, {318, 150, 395}} {
		m := NewRGB(320, 180)
		fill := func(x, y, w, h int, r, g, b byte) {
			for j := y * m.H / 675; j < (y+h)*m.H/675; j++ {
				for i := x * m.H / 675; i < (x+w)*m.H/675; i++ {
					p := (j*m.W + i) * 3
					m.Pix[p], m.Pix[p+1], m.Pix[p+2] = r, g, b
				}
			}
		}
		check := func(want ExitMenu) {
			t.Helper()
			if got := ReadExitMenu(m); got != want {
				t.Errorf("layout %v: got %v want %v", pos, got, want)
			}
		}
		fill(420, 415, 330, 15, 90, 72, 18)
		fill(420, 455, 330, 15, 90, 72, 18)
		check(NoExitMenu)
		fill(pos[0], pos[1], 14, 14, 203, 208, 174)
		fill(168, pos[2], 54, 16, 100, 108, 43)
		check(ExitChoices)
		// Dim background underneath the dialog can resemble a third button.
		fill(420, 455, 330, 15, 56, 52, 32)
		fill(648, 405, 100, 4, 160, 170, 24)
		check(ExitNo)
		fill(648, 405, 100, 4, 45, 43, 27)
		fill(422, 405, 100, 4, 160, 170, 24)
		check(ExitYes)
	}
}
