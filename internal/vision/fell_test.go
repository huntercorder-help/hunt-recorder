package vision

import "testing"

func TestFindFell(t *testing.T) {
	// The colours are those of a real message, the picture is drawn here.
	draw := func(icon, strip [3]uint8) *RGB {
		m := &RGB{W: 320, H: 180, Pix: make([]byte, 320*180*3)}
		fill := func(x0, y0, x1, y1 int, c [3]uint8) {
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					copy(m.Pix[(y*m.W+x)*3:], c[:])
				}
			}
		}
		fill(0, 0, 320, 180, [3]uint8{70, 66, 60})
		fill(232, 90, 238, 95, icon)
		fill(239, 89, 300, 96, strip)
		return m
	}
	crimson, blue := [3]uint8{109, 39, 47}, [3]uint8{54, 79, 110}
	if !FindFell(draw(crimson, blue)) {
		t.Error("message not found")
	}
	if FindFell(draw([3]uint8{120, 120, 120}, blue)) {
		t.Error("another message taken for it")
	}
	if FindFell(draw([3]uint8{180, 60, 30}, blue)) || FindFell(draw(crimson, [3]uint8{160, 70, 40})) {
		t.Error("fire taken for it")
	}
}
