package platform

import (
	"errors"
	"testing"
	"time"
)

func TestOpener(t *testing.T) {
	var o opener
	var window uintptr
	launches, shows := 0, 0
	t0 := time.Now()
	open := func(after time.Duration, fail error) {
		o.open(t0.Add(after), func() uintptr { return window }, func(uintptr) { shows++ }, func() error { launches++; return fail })
	}
	want := func(step string, l, s int) {
		t.Helper()
		if launches != l || shows != s {
			t.Fatalf("%s: %d launches and %d shows, want %d and %d", step, launches, shows, l, s)
		}
	}
	open(0, errors.New("no browser"))
	want("failed launch", 1, 0)
	open(1*time.Second, nil)
	open(1100*time.Millisecond, nil)
	open(2*time.Second, nil)
	want("impatient clicks", 2, 0)
	window = 7
	open(3*time.Second, nil)
	want("already open", 2, 1)
	window = 0 // closed by the player, then opened again straight away
	open(4*time.Second, nil)
	want("reopened", 3, 1)
	open(30*time.Second, nil)
	want("never appeared", 4, 1)
}
