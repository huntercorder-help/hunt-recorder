package analyze

import (
	"math"
	"testing"
)

func at12(from float64, l ...float64) (r []reading) {
	for i, v := range l {
		r = append(r, reading{from + float64(i)*lookEvery, v})
	}
	return
}

// Readings of real hits, checked by eye against the picture of the gauge.
func TestDropIn(t *testing.T) {
	r := at12(92, .75, .75, .74, .74, .75, .75, .38, .28, .28, .28, .27, .28, .48, 1, .82, .42, .41, .56, .28, .37, .44)
	at, loss, ok := dropIn(r) // sparks follow the hit
	if hp := math.Round(loss * GaugeHP); !ok || hp < 69 || hp > 72 || math.Abs(at-92.48) > 0.05 {
		t.Errorf("%v at %v %v", hp, at, ok)
	}
	r = at12(29, .68, .68, .68, .69, .69, .69, .21, .21, .21, -1, -1, -1, -1, -1, .2, .2, .2, .21)
	if _, loss, ok = dropIn(r); !ok || math.Abs(loss*GaugeHP-71) > 2 { // red flashes follow
		t.Errorf("%v %v", loss*GaugeHP, ok)
	}
	if _, loss, ok = dropIn(at12(0, .5, .5, .5, .5, .5, .5, .5, .5, .5, .5)); ok {
		t.Errorf("a hit out of nothing: %v", loss)
	}
}

func TestLastOf(t *testing.T) {
	// Sparks made this look like 69 health. It was 32.
	r := at12(35, .27, .32, .20, .21, .21, .36, .21, .23, .23, -1, -1, -1, -1, -1, -1, .18, -1, -1, -1, -1, -1, 0)
	at, left, ok := lastOf(r, 30, 36.7)
	if hp := math.Round(left * GaugeHP); !ok || hp < 30 || hp > 34 || at < 36.2 || at > 36.6 {
		t.Errorf("%v at %v %v", hp, at, ok)
	}
}
