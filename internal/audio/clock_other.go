//go:build !windows

package audio

import "time"

var boot = time.Now()

// Ticks is a steady counter in 100 ns units.
func Ticks() int64 { return int64(time.Since(boot) / 100) }

// Stamp marks time zero of a recording.
func Stamp() Clock { return Clock{Start: time.Now(), Ticks: Ticks()} }
