//go:build !windows

package audio

import (
	"context"
	"math"
	"time"
)

// beeper is a pretend sound card for tests: a short beep at every even
// wall-clock second, delivered in 10 ms packets like the real thing.
type beeper struct{}

func GameSound(string) Source  { return beeper{} }
func GameOnly(uint32) Source   { return beeper{} }
func Microphone(string) Source { return beeper{} }
func Devices(input bool) []Device {
	return []Device{{ID: "a", Name: "Headphones (Test Device)", Default: true}, {ID: "b", Name: "Speakers (Wireless Controller)"}}
}

func (beeper) Name() string { return "test sound" }

func (beeper) Capture(ctx context.Context, t *Track, c Clock) error {
	const n = Rate / 100
	base := c.Start.UnixNano()
	next := int64(0)
	for ctx.Err() == nil {
		for next+n < int64(c.Since())*Rate/int64(time.Second) {
			pcm := make([]int16, n*Channels)
			for i := int64(0); i < n; i++ {
				ns := base + (next+i)*int64(time.Second)/Rate
				if ns%int64(2*time.Second) < int64(80*time.Millisecond) {
					v := int16(14000 * math.Sin(2*math.Pi*1000*float64(ns%int64(time.Second))/1e9))
					pcm[i*2], pcm[i*2+1] = v, v
				}
			}
			t.Write(time.Duration(next)*time.Second/Rate, pcm)
			next += n
		}
		time.Sleep(8 * time.Millisecond)
	}
	return nil
}
