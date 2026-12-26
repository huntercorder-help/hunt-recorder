package platform

import (
	"sync"
	"time"
)

// opener makes sure there is only one app window. A window takes a moment to
// appear, so a second request in that time must not start another one.
type opener struct {
	mu       sync.Mutex
	launched time.Time
}

const openingTime = 10 * time.Second

// open brings the window to the front if there is one and launches it if not.
func (o *opener) open(now time.Time, find func() uintptr, show func(uintptr), launch func() error) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if h := find(); h != 0 {
		o.launched = time.Time{}
		show(h)
		return nil
	}
	if !o.launched.IsZero() && now.Sub(o.launched) < openingTime {
		return nil // it is on its way
	}
	err := launch()
	if err == nil {
		o.launched = now
	}
	return err
}

// again starts the window a second time if it does not appear.
func (o *opener) again(find func() uintptr, launch func()) {
	for i := 0; i < 14; i++ {
		time.Sleep(openingTime / 20)
		if find() != 0 {
			return
		}
	}
	launch()
}
