package audio

import (
	"testing"
	"time"
)

func TestPlacer(t *testing.T) {
	const ms = time.Millisecond
	var p Placer
	jitter := []time.Duration{0, 9, 2, 14, 1, 6}
	first := p.At(0, false, 1000*ms, 480)
	for i := 1; i < 600; i++ { // late by a varying amount, but heard without gaps
		got := p.At(0, false, time.Duration(1000+10*i)*ms+jitter[i%6]*ms, 480)
		if want := first + time.Duration(i)*10*ms; got != want {
			t.Fatalf("packet %d at %v, want %v", i, got, want)
		}
	}
	if got := p.At(0, false, 9000*ms, 480); got != 8990*ms {
		t.Errorf("after a pause: %v", got)
	}
	if got := p.At(9005*ms, true, 9030*ms, 480); got != 9005*ms {
		t.Errorf("good stamp ignored: %v", got)
	}
	if got := p.At(77*time.Hour, true, 9032*ms, 480); got != 9015*ms {
		t.Errorf("absurd stamp used: %v", got)
	}
}
