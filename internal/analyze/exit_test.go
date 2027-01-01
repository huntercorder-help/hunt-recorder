package analyze

import (
	"huntrecorder/internal/vision"
	"testing"
)

func TestExitSequenceAtEnd(t *testing.T) {
	for _, tc := range []struct {
		name, frames string
		want         bool
	}{
		{"quit sequence then capture stops", "ccc.yy", true},
		{"short fade after yes", "ccyybb", true},
		{"title with brief game view then loading", "cccc.yy.......bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", true},
		{"brief game view alone", "ccyy.......", false},
		{"resume then later loading", "ccyy............bbbbbbbbbbbbbbbbbbbbbbbbbb", false},
		{"cancel before fade", "ccyyn.......bbbbbbbbbbbbbbbbbbbbbb", false},
		{"loading ends in combat", "ccyy......bbbbbbbbbbbbbbbbbbbbbbbbbbbb....", false},
		{"pause on no then select yes", "ccnnnnnnnnyy", true},
		{"cancel quit", "ccc........", false},
		{"choose no", "ccyyn", false},
		{"return to combat", "ccyyb..", false},
		{"return to choices", "ccyycc", false},
		{"only highlights quit without confirming", "cccc", false},
		{"unrelated confirmation", "......yy", false},
		{"later unrelated dialog", "cc.......yy", false},
		{"recording stops in gameplay", "........", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e exitSequence
			for i, frame := range tc.frames {
				menu := vision.NoExitMenu
				switch frame {
				case 'c':
					menu = vision.ExitChoices
				case 'n':
					menu = vision.ExitNo
				case 'y':
					menu = vision.ExitYes
				}
				e.observe(30+float64(i)/10, menu, frame == 'b')
			}
			end := 30 + float64(len(tc.frames))/10
			if got := e.atEnd(end) > 0; got != tc.want {
				t.Errorf("marked gave up: %v", got)
			}
			if e.atEnd(end+5) != 0 {
				t.Fatal("missing final footage")
			}
		})
	}
}
