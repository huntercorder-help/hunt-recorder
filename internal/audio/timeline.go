// Package audio lines captured sound up with the video clock.
//
// Windows hands over sound in packets stamped with the time they were played.
// Nothing arrives while the PC is silent, and a sound card's clock drifts from
// the system clock by a few seconds per day. The Timeline turns that into one
// unbroken stream in which sample n was always heard at start + n/Rate.
package audio

import (
	"context"
	"io"
	"sync"
	"time"
)

const (
	Rate     = 48000
	Channels = 2
)

// Track is one source (game sound or microphone) placed on the shared clock.
type Track struct {
	mu           sync.Mutex
	buf          []int16 // ring of interleaved stereo
	size         int64   // frames in the ring
	read         int64   // frames before this have been consumed
	next         int64   // where the next packet is expected to begin
	Gain         float64
	peak         float64
	offsetFrames int64 // applied only when writing into the ring
}

// NewTrack makes a track that can hold the given span of sound.
func NewTrack(span time.Duration) *Track {
	n := int64(span.Seconds() * Rate)
	return &Track{buf: make([]int16, n*Channels), size: n, next: -1, Gain: 1}
}

const (
	jumpTol  = Rate * 40 / 1000 // further off than this is a real gap
	driftTol = Rate * 3 / 1000  // nudge once the clocks differ by more than this
)

// Write places a packet that began at the given time since the start of the
// recording. pcm is interleaved stereo.
func (t *Track) Write(at time.Duration, pcm []int16) {
	n := int64(len(pcm) / Channels)
	if n == 0 {
		return
	}
	want := int64(at) * Rate / int64(time.Second)
	t.mu.Lock()
	defer t.mu.Unlock()
	pos := t.next
	switch off := want - pos; {
	case pos < 0 || off > jumpTol || off < -jumpTol:
		pos = want
	case off > driftTol:
		pos++ // sound card runs slow: leave a one-sample hole
		t.put(pos-1, pcm[0], pcm[1])
	case off < -driftTol:
		pos-- // sound card runs fast: overlap by one sample
	}
	for i := int64(0); i < n; i++ {
		l, r := pcm[i*2], pcm[i*2+1]
		t.put(pos+i, l, r)
		if a := abs(l); a > t.peak {
			t.peak = a
		}
	}
	t.next = pos + n
}

func abs(v int16) float64 {
	if v < 0 {
		return -float64(v) / 32768
	}
	return float64(v) / 32768
}

func (t *Track) put(frame int64, l, r int16) {
	frame += t.offsetFrames
	if frame < t.read || frame >= t.read+t.size {
		return // too late to be heard, or absurdly early
	}
	k := (frame % t.size) * Channels
	t.buf[k], t.buf[k+1] = l, r
}

// mixInto adds the next n frames to acc and clears them for reuse.
func (t *Track) mixInto(acc []int32, n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := 0; i < n; i++ {
		k := ((t.read + int64(i)) % t.size) * Channels
		if t.buf[k]|t.buf[k+1] != 0 {
			acc[i*2] += int32(float64(t.buf[k]) * t.Gain)
			acc[i*2+1] += int32(float64(t.buf[k+1]) * t.Gain)
			t.buf[k], t.buf[k+1] = 0, 0
		}
	}
	t.read += int64(n)
}

// Peak returns the loudest sample since the last call, 0..1.
func (t *Track) Peak() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.peak
	t.peak = 0
	return p
}

// Timeline mixes tracks and writes a steady 16-bit stereo stream.
type Timeline struct {
	Tracks []*Track
	// Now returns the time since the recording started.
	Now func() time.Duration
	// Latency is how long to wait for late packets before mixing.
	Latency time.Duration

	done int64 // frames written so far
}

// Run writes samples to w until ctx ends or w fails.
func (tl *Timeline) Run(ctx context.Context, w io.Writer) error {
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	const chunk = Rate / 10
	acc := make([]int32, chunk*Channels)
	out := make([]byte, chunk*Channels*2)
	for {
		target := int64(tl.Now()-tl.Latency) * Rate / int64(time.Second)
		for tl.done < target {
			n := int(min(target-tl.done, chunk))
			for i := range acc[:n*Channels] {
				acc[i] = 0
			}
			for _, t := range tl.Tracks {
				t.mixInto(acc, n)
			}
			for i, v := range acc[:n*Channels] {
				if v > 32767 {
					v = 32767
				} else if v < -32768 {
					v = -32768
				}
				out[i*2], out[i*2+1] = byte(v), byte(v>>8)
			}
			if _, err := w.Write(out[:n*Channels*2]); err != nil {
				return err
			}
			tl.done += int64(n)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Source captures sound into a track until ctx ends.
type Source interface {
	// Capture blocks. clock converts a source timestamp to recording time.
	Capture(ctx context.Context, t *Track, clock Clock) error
	Name() string
}

// WithOffset shifts only this source. Keep native timestamps intact for
// drift correction. Even at -100 ms the 160 ms mixer leaves 60 ms for delivery.
func WithOffset(s Source, ms int) Source {
	if ms == 0 {
		return s
	}
	return shiftedSource{s, int64(max(-100, min(100, ms))) * Rate / 1000}
}

type shiftedSource struct {
	Source
	frames int64
}

func (s shiftedSource) Capture(ctx context.Context, t *Track, clock Clock) error {
	t.offsetFrames = s.frames
	return s.Source.Capture(ctx, t, clock)
}

// Clock is the shared time base of a recording.
type Clock struct {
	// Start is the wall-clock moment of recording time zero.
	Start time.Time
	// Ticks is the system performance counter at Start, in 100 ns units.
	Ticks int64
}

// At converts a performance counter reading to recording time.
func (c Clock) At(ticks int64) time.Duration {
	return time.Duration(ticks-c.Ticks) * 100
}

// Since is the recording time right now.
func (c Clock) Since() time.Duration { return c.At(Ticks()) }

// Unix is the start of the recording in seconds since 1970.
func (c Clock) Unix() float64 { return float64(c.Start.UnixNano()) / 1e9 }
