package vision

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"math"
)

// digits.bin is a small neural network trained by tools/train_digits.py on
// digits drawn in many fonts, sizes and compression levels.
//
//go:embed digits.bin
var digitsBin []byte

type dense struct {
	in, out int
	w, b    []float32
}

var digitNet []dense

func init() { digitNet = loadNet(digitsBin) }

func loadNet(raw []byte) []dense {
	r := bytes.NewReader(raw)
	var n uint32
	if binary.Read(r, binary.LittleEndian, &n) != nil || n > 8 {
		return nil
	}
	var net []dense
	for i := 0; i < int(n); i++ {
		var in, out uint32
		if binary.Read(r, binary.LittleEndian, &in) != nil || binary.Read(r, binary.LittleEndian, &out) != nil {
			return nil
		}
		d := dense{in: int(in), out: int(out), w: make([]float32, in*out), b: make([]float32, out)}
		if binary.Read(r, binary.LittleEndian, d.w) != nil || binary.Read(r, binary.LittleEndian, d.b) != nil {
			return nil
		}
		net = append(net, d)
	}
	return net
}

// Classify returns the most likely digit and its probability.
func Classify(patch []float32) (int, float64) {
	if len(digitNet) == 0 {
		return 0, 0
	}
	x := patch
	for li, l := range digitNet {
		y := make([]float32, l.out)
		for o := 0; o < l.out; o++ {
			s := l.b[o]
			row := l.w[o*l.in : (o+1)*l.in]
			for i, v := range x {
				if v != 0 {
					s += v * row[i]
				}
			}
			if li < len(digitNet)-1 && s < 0 {
				s = 0
			}
			y[o] = s
		}
		x = y
	}
	best := 0
	for i, v := range x {
		if v > x[best] {
			best = i
		}
	}
	var sum float64
	for _, v := range x {
		sum += math.Exp(float64(v - x[best]))
	}
	return best, 1 / sum
}
