package audio

import (
	"context"
	"math/rand"
	"testing"
	"time"
)

// meter counts frames and notes when the left channel rises, without keeping
// the sound itself.
type meter struct {
	frames int64
	on     bool
	at     []float64
}

func (m *meter) Write(p []byte) (int, error) {
	for i := 0; i+3 < len(p); i += 4 {
		hi := int16(uint16(p[i])|uint16(p[i+1])<<8) > 8000
		if hi && !m.on {
			m.at = append(m.at, float64(m.frames)*1000/Rate)
		}
		m.on = hi
		m.frames++
	}
	return len(p), nil
}

// run feeds packets through a timeline on a simulated clock.
func run(t *testing.T, dur time.Duration, feed func(tr *Track, now time.Duration)) *meter {
	t.Helper()
	tr := NewTrack(5 * time.Second)
	now := time.Duration(0)
	m := &meter{}
	tl := &Timeline{Tracks: []*Track{tr}, Now: func() time.Duration { return now }, Latency: 150 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // each Run call mixes what is due and returns
	for ; now <= dur; now += 10 * time.Millisecond {
		feed(tr, now)
		if err := tl.Run(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func check(t *testing.T, m *meter, n int, tol float64) {
	t.Helper()
	if len(m.at) != n {
		t.Fatalf("%d clicks, want %d", len(m.at), n)
	}
	worst := 0.0
	for i, v := range m.at {
		if d := v - float64(i+1)*1000; d > worst || -d > worst {
			worst = max(d, -d)
		}
	}
	t.Logf("%d clicks, worst offset %.2f ms", n, worst)
	if worst > tol {
		t.Errorf("sound is off by up to %.2f ms, allowed %.0f", worst, tol)
	}
}

// A device whose clock is off by ppm parts per million, delivering 10 ms
// packets with jittery stamps, playing a 5 ms click every real second.
func device(ppm float64, jitter time.Duration, silent func(time.Duration) bool) func(*Track, time.Duration) {
	rng := rand.New(rand.NewSource(1))
	rate := Rate * (1 + ppm/1e6)
	var sent int64
	return func(tr *Track, now time.Duration) {
		for float64(sent+480)/rate <= now.Seconds() {
			t0 := float64(sent) / rate
			pcm := make([]int16, 960)
			for i := 0; i < 480; i++ {
				ts := float64(sent+int64(i)) / rate
				if f := ts - float64(int(ts)); ts > 0.5 && f < 0.005 {
					pcm[i*2], pcm[i*2+1] = 20000, 20000
				} else {
					pcm[i*2], pcm[i*2+1] = 100, 100
				}
			}
			sent += 480
			at := time.Duration(t0 * 1e9)
			if silent != nil && silent(at) {
				continue // Windows sends nothing while the PC is silent
			}
			tr.Write(at+time.Duration(rng.Int63n(int64(jitter)+1)), pcm)
		}
	}
}

func TestSteady(t *testing.T) {
	check(t, run(t, 10200*time.Millisecond, device(0, time.Millisecond, nil)), 10, 3)
}

func TestDriftOverHalfAnHour(t *testing.T) {
	for _, ppm := range []float64{+150, -150} { // a poor sound card
		s := run(t, 1800*time.Second+200*time.Millisecond, device(ppm, 2*time.Millisecond, nil))
		check(t, s, 1800, 6)
	}
}

func TestSilenceKeepsPlace(t *testing.T) {
	quiet := func(at time.Duration) bool {
		s := at.Seconds()
		return (s > 1.2 && s < 1.9) || (s > 4.1 && s < 4.95)
	}
	check(t, run(t, 8200*time.Millisecond, device(40, time.Millisecond, quiet)), 8, 4)
}

func TestLengthMatchesClock(t *testing.T) {
	s := run(t, 3*time.Second, func(*Track, time.Duration) {})
	if got := time.Duration(s.frames) * time.Second / Rate; got < 2840*time.Millisecond || got > 2860*time.Millisecond {
		t.Errorf("wrote %v of silence for a 3 s recording with 150 ms latency", got)
	}
}

type syncPulse struct{}

func (syncPulse) Name() string { return "test pulse" }
func (syncPulse) Capture(_ context.Context, tr *Track, _ Clock) error {
	tr.Write(0, []int16{1, 1})
	tr.Write(time.Second, []int16{10000, 10000})
	tr.Write(2*time.Second, []int16{10000, 10000})
	return nil
}

func TestSoundOffset(t *testing.T) {
	for input, want := range map[int]int{-200: -100, -100: -100, -30: -30, 0: 0, 40: 40, 100: 100, 380: 380, 500: 500, 900: 500} {
		game, mic := NewTrack(3*time.Second), NewTrack(3*time.Second)
		for i, source := range []Source{WithOffset(syncPulse{}, input), syncPulse{}} {
			if err := source.Capture(context.Background(), []*Track{game, mic}[i], Clock{}); err != nil {
				t.Fatal(err)
			}
		}
		for _, tr := range []*Track{game, mic} {
			offset := want
			if tr == mic {
				offset = 0
			}
			m := &meter{}
			tl := Timeline{Tracks: []*Track{tr}, Now: func() time.Duration { return 3 * time.Second }, Latency: 160 * time.Millisecond}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := tl.Run(ctx, m); err != nil {
				t.Fatal(err)
			}
			if len(m.at) != 2 || m.at[0] != float64(1000+offset) || m.at[1] != float64(2000+offset) {
				t.Fatalf("offset %d, expected %d ms, got %v", input, offset, m.at)
			}
		}
	}
}
