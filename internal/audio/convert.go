package audio

import (
	"encoding/binary"
	"math"
)

// Format is the layout of sound as a device delivers it.
type Format struct {
	Rate     int
	Channels int
	Bits     int
	Float    bool
}

// Converter turns device sound into 48 kHz 16-bit stereo. It is only needed
// when Windows refuses to do the conversion itself.
type Converter struct {
	F    Format
	pos  float64 // read position between the previous and current frame
	l, r float64 // previous frame
	have bool
}

// Convert processes one packet.
func (c *Converter) Convert(in []byte) []int16 {
	size := c.F.Channels * c.F.Bits / 8
	if size == 0 {
		return nil
	}
	step := float64(c.F.Rate) / Rate
	var out []int16
	for ; len(in) >= size; in = in[size:] {
		l, r := c.frame(in)
		if !c.have {
			c.l, c.r, c.have = l, r, true
		}
		for c.pos < 1 {
			out = append(out, pcm16(c.l+(l-c.l)*c.pos), pcm16(c.r+(r-c.r)*c.pos))
			c.pos += step
		}
		c.pos--
		c.l, c.r = l, r
	}
	return out
}

func (c *Converter) frame(b []byte) (l, r float64) {
	at := func(ch int) float64 {
		if ch >= c.F.Channels {
			return 0
		}
		p := b[ch*c.F.Bits/8:]
		switch {
		case c.F.Float && c.F.Bits == 32:
			return float64(math.Float32frombits(binary.LittleEndian.Uint32(p)))
		case c.F.Bits == 16:
			return float64(int16(binary.LittleEndian.Uint16(p))) / 32768
		case c.F.Bits == 24:
			return float64(int32(uint32(p[0])<<8|uint32(p[1])<<16|uint32(p[2])<<24)) / 2147483648
		case c.F.Bits == 32:
			return float64(int32(binary.LittleEndian.Uint32(p))) / 2147483648
		}
		return 0
	}
	switch {
	case c.F.Channels == 1:
		l = at(0)
		return l, l
	case c.F.Channels >= 6: // front, centre, (skip the subwoofer), surrounds
		mid := at(2) * 0.707
		l, r = at(0)+mid+at(4)*0.707, at(1)+mid+at(5)*0.707
		if c.F.Channels >= 8 {
			l, r = l+at(6)*0.707, r+at(7)*0.707
		}
		return l * 0.7, r * 0.7
	}
	return at(0), at(1)
}

func pcm16(v float64) int16 {
	v *= 32767
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// Device is a sound device the player can choose.
type Device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}
