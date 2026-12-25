package audio

import "time"

// Placer decides when a packet of one program's sound was heard. Windows'
// stamps for these are not always filled in. Without a believable one the
// packets are laid end to end, and only a real pause starts a new run.
type Placer struct {
	end time.Duration
	on  bool
}

// At returns the start of a packet that was received at now.
func (p *Placer) At(stamp time.Duration, stamped bool, now time.Duration, frames int) time.Duration {
	length := time.Duration(frames) * time.Second / Rate
	at := now - length
	if d := at - stamp; stamped && d > -50*time.Millisecond && d < 400*time.Millisecond {
		at = stamp
	} else if d := at - p.end; p.on && d > -60*time.Millisecond && d < 60*time.Millisecond {
		at = p.end
	}
	p.end, p.on = at+length, true
	return at
}
