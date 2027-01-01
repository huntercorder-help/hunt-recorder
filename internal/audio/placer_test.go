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

func TestGamePacketBacklog(t *testing.T) {
	for _, withStamp := range []bool{false, true} {
		tr := NewTrack(2 * time.Second)
		var p Placer
		pcm := make([]int16, 480*Channels)
		// Four 10 ms packets are already in the Windows queue at wake-up.
		// Reuse the buffer exactly as capture does.
		for i := 0; i < 4; i++ {
			pcm[0] = int16(i + 1)
			p.packet(tr, 0, false, 1040*time.Millisecond, pcm)
		}
		if withStamp {
			pcm[0] = 5
			p.packet(tr, 1040*time.Millisecond, true, 1050*time.Millisecond, pcm)
		} else {
			p.flush(tr, 1040*time.Millisecond)
			pcm[0] = 5
			p.packet(tr, 0, false, 1050*time.Millisecond, pcm)
		}
		p.flush(tr, 1050*time.Millisecond)
		for i := 0; i < 5; i++ {
			if got := tr.buf[(Rate+i*480)*Channels]; got != int16(i+1) {
				t.Fatalf("stamped=%t, packet %d at wrong time, got %d", withStamp, i+1, got)
			}
		}
		if p.end != 1050*time.Millisecond {
			t.Fatal(p.end)
		}
	}
}

func TestGameStampSurvivesLateWakeup(t *testing.T) {
	tr := NewTrack(2 * time.Second)
	var p Placer
	p.packet(tr, time.Second, true, 1100*time.Millisecond, []int16{42, 42})
	p.flush(tr, 1100*time.Millisecond)
	if tr.buf[Rate*Channels] != 42 {
		t.Fatal("lost original timestamp")
	}
}
