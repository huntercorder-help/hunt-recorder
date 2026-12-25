package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestConvert(t *testing.T) {
	for _, f := range []Format{{44100, 2, 32, true}, {48000, 8, 32, true}, {96000, 2, 24, false}, {48000, 1, 16, false}} {
		c := Converter{F: f}
		var out []int16
		n := 0
		for p := 0; p < 100; p++ { // one second in 10 ms packets
			var b []byte
			for i := 0; i < f.Rate/100; i++ {
				v := 0.5 * math.Sin(2*math.Pi*440*float64(n)/float64(f.Rate))
				n++
				for ch := 0; ch < f.Channels; ch++ {
					x := v
					if ch > 1 {
						x = 0
					}
					switch {
					case f.Float:
						b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(x)))
					case f.Bits == 24:
						k := uint32(int32(x * 8388607))
						b = append(b, byte(k), byte(k>>8), byte(k>>16))
					default:
						b = binary.LittleEndian.AppendUint16(b, uint16(int16(x*32767)))
					}
				}
			}
			out = append(out, c.Convert(b)...)
		}
		frames := len(out) / 2
		if frames < 47990 || frames > 48010 {
			t.Errorf("%+v: %d frames for one second", f, frames)
		}
		cross, peak := 0, 0.0
		for i := 1; i < frames; i++ {
			if out[i*2-2] < 0 && out[i*2] >= 0 {
				cross++
			}
			peak = math.Max(peak, math.Abs(float64(out[i*2])))
		}
		if cross < 438 || cross > 441 {
			t.Errorf("%+v: pitch changed, %d cycles", f, cross)
		}
		if peak < 10000 || peak > 17000 {
			t.Errorf("%+v: level changed, peak %.0f", f, peak)
		}
	}
}
