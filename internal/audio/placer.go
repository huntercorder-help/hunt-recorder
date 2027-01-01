package audio

import "time"

// Placer decides when a packet of one program's sound was heard. Windows'
// stamps for these are not always filled in. Without a believable one the
// packets are laid end to end, and only a real pause starts a new run.
type Placer struct {
	end     time.Duration
	on      bool
	pending []int16
}

// A late wake-up can deliver several packets in one read loop. They
// already played by the time we wake up. Dating just the first one from
// receipt time would shift the entire run of unstamped sound into the future.
func (p *Placer) packet(t *Track, stamp time.Duration, stamped bool, now time.Duration, pcm []int16) {
	length := time.Duration(len(pcm)/Channels) * time.Second / Rate
	if !usableStamp(now-length-stamp, stamped) {
		p.pending = append(p.pending, pcm...)
		return
	}
	// The next valid stamp gives the end of any preceding unclocked audio.
	p.flush(t, stamp)
	t.Write(p.At(stamp, true, now, len(pcm)/Channels), pcm)
}

func (p *Placer) flush(t *Track, end time.Duration) {
	if len(p.pending) == 0 {
		return
	}
	at := p.At(0, false, end, len(p.pending)/Channels)
	t.Write(at, p.pending)
	p.pending = p.pending[:0]
}

func usableStamp(age time.Duration, stamped bool) bool {
	return stamped && age > -50*time.Millisecond && age < 400*time.Millisecond
}

// At returns the start of a packet that was received at now.
func (p *Placer) At(stamp time.Duration, stamped bool, now time.Duration, frames int) time.Duration {
	length := time.Duration(frames) * time.Second / Rate
	at := now - length
	if usableStamp(at-stamp, stamped) {
		at = stamp
	} else if d := at - p.end; p.on && d > -60*time.Millisecond && d < 60*time.Millisecond {
		at = p.end
	}
	p.end, p.on = at+length, true
	return at
}
