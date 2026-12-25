// Package vision holds the small amount of image processing the analyser needs.
// It is pure Go with no dependencies so it can be tested on any machine.
package vision

import (
	"bytes"
	"image"
	"image/png"
	"math"
)

// RGB is a tightly packed 8-bit RGB picture.
type RGB struct {
	W, H int
	Pix  []uint8 // len = W*H*3
}

// NewRGB allocates a black picture.
func NewRGB(w, h int) *RGB { return &RGB{W: w, H: h, Pix: make([]uint8, w*h*3)} }

// Sub copies a rectangle out of the picture. Parts outside are left black.
func (m *RGB) Sub(x, y, w, h int) *RGB {
	out := NewRGB(w, h)
	for j := 0; j < h; j++ {
		sy := y + j
		if sy < 0 || sy >= m.H {
			continue
		}
		x0, x1 := x, x+w
		if x0 < 0 {
			x0 = 0
		}
		if x1 > m.W {
			x1 = m.W
		}
		if x1 <= x0 {
			continue
		}
		copy(out.Pix[(j*w+(x0-x))*3:], m.Pix[(sy*m.W+x0)*3:(sy*m.W+x1)*3])
	}
	return out
}

// FromImage converts any image.Image.
func FromImage(im image.Image) *RGB {
	b := im.Bounds()
	out := NewRGB(b.Dx(), b.Dy())
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := im.At(x, y).RGBA()
			out.Pix[i], out.Pix[i+1], out.Pix[i+2] = uint8(r>>8), uint8(g>>8), uint8(bl>>8)
			i += 3
		}
	}
	return out
}

// ToImage converts to a standard library image, for writing PNG or JPEG files.
func (m *RGB) ToImage() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, m.W, m.H))
	for i, j := 0, 0; i < len(m.Pix); i, j = i+3, j+4 {
		out.Pix[j], out.Pix[j+1], out.Pix[j+2], out.Pix[j+3] = m.Pix[i], m.Pix[i+1], m.Pix[i+2], 255
	}
	return out
}

// Gray is a single-channel float picture.
type Gray struct {
	W, H int
	Pix  []float32
}

// NewGray allocates a zeroed picture.
func NewGray(w, h int) *Gray { return &Gray{W: w, H: h, Pix: make([]float32, w*h)} }

// At returns the value at x,y clamped to the border.
func (g *Gray) At(x, y int) float32 {
	if x < 0 {
		x = 0
	} else if x >= g.W {
		x = g.W - 1
	}
	if y < 0 {
		y = 0
	} else if y >= g.H {
		y = g.H - 1
	}
	return g.Pix[y*g.W+x]
}

// ToImage converts to an 8-bit grey image, optionally inverted.
func (g *Gray) ToImage(invert bool) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, g.W, g.H))
	for i, v := range g.Pix {
		if invert {
			v = 255 - v
		}
		out.Pix[i] = clamp8(v)
	}
	return out
}

func clamp8(v float32) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// Whiteness keeps the smallest of the three channels. White text stays bright
// while coloured scenery behind a translucent panel goes dark.
func (m *RGB) Whiteness() *Gray {
	g := NewGray(m.W, m.H)
	for i, j := 0, 0; j < len(g.Pix); i, j = i+3, j+1 {
		v := m.Pix[i]
		if m.Pix[i+1] < v {
			v = m.Pix[i+1]
		}
		if m.Pix[i+2] < v {
			v = m.Pix[i+2]
		}
		g.Pix[j] = float32(v)
	}
	return g
}

// Luma converts to perceived brightness.
func (m *RGB) Luma() *Gray {
	g := NewGray(m.W, m.H)
	for i, j := 0, 0; j < len(g.Pix); i, j = i+3, j+1 {
		g.Pix[j] = 0.2126*float32(m.Pix[i]) + 0.7152*float32(m.Pix[i+1]) + 0.0722*float32(m.Pix[i+2])
	}
	return g
}

// Resize scales with bilinear sampling when enlarging and area averaging when
// shrinking, which keeps thin text strokes intact in both directions.
func (g *Gray) Resize(w, h int) *Gray {
	return g.resizeX(w).resizeY(h)
}

func (g *Gray) resizeX(w int) *Gray {
	if w == g.W {
		return g
	}
	out := NewGray(w, g.H)
	idx, wt, off := resampleWeights(g.W, w)
	for y := 0; y < g.H; y++ {
		src := g.Pix[y*g.W : (y+1)*g.W]
		dst := out.Pix[y*w : (y+1)*w]
		for x := 0; x < w; x++ {
			var s float32
			for k := off[x]; k < off[x+1]; k++ {
				s += src[idx[k]] * wt[k]
			}
			dst[x] = s
		}
	}
	return out
}

func (g *Gray) resizeY(h int) *Gray {
	if h == g.H {
		return g
	}
	out := NewGray(g.W, h)
	idx, wt, off := resampleWeights(g.H, h)
	for y := 0; y < h; y++ {
		dst := out.Pix[y*g.W : (y+1)*g.W]
		for k := off[y]; k < off[y+1]; k++ {
			src := g.Pix[idx[k]*g.W : (idx[k]+1)*g.W]
			w := wt[k]
			for x := range dst {
				dst[x] += src[x] * w
			}
		}
	}
	return out
}

func resampleWeights(src, dst int) (idx []int, wt []float32, off []int) {
	off = make([]int, dst+1)
	ratio := float64(src) / float64(dst)
	support := 1.0
	if ratio > 1 {
		support = ratio
	}
	for i := 0; i < dst; i++ {
		c := (float64(i)+0.5)*ratio - 0.5
		lo := int(math.Ceil(c - support))
		hi := int(math.Floor(c + support))
		var sum float64
		start := len(idx)
		for j := lo; j <= hi; j++ {
			w := 1 - math.Abs(float64(j)-c)/support
			if w <= 0 {
				continue
			}
			jj := j
			if jj < 0 {
				jj = 0
			} else if jj >= src {
				jj = src - 1
			}
			idx = append(idx, jj)
			wt = append(wt, float32(w))
			sum += w
		}
		for k := start; k < len(wt); k++ {
			wt[k] = float32(float64(wt[k]) / sum)
		}
		off[i+1] = len(idx)
	}
	return
}

// minMaxFilter runs a sliding minimum (or maximum) along both axes.
func (g *Gray) minMaxFilter(r int, max bool) *Gray {
	better := func(a, b float32) bool {
		if max {
			return a >= b
		}
		return a <= b
	}
	line := func(src, dst []float32, stride, n int) {
		dq := make([]int, 0, n)
		for i := 0; i < n+r; i++ {
			if i < n {
				v := src[i*stride]
				for len(dq) > 0 && better(v, src[dq[len(dq)-1]*stride]) {
					dq = dq[:len(dq)-1]
				}
				dq = append(dq, i)
			}
			if o := i - r; o >= 0 {
				for dq[0] < o-r {
					dq = dq[1:]
				}
				dst[o*stride] = src[dq[0]*stride]
			}
		}
	}
	tmp, out := NewGray(g.W, g.H), NewGray(g.W, g.H)
	for y := 0; y < g.H; y++ {
		line(g.Pix[y*g.W:], tmp.Pix[y*g.W:], 1, g.W)
	}
	for x := 0; x < g.W; x++ {
		line(tmp.Pix[x:], out.Pix[x:], g.W, g.H)
	}
	return out
}

// TopHat keeps only bright details thinner than 2r+1 pixels, such as text
// strokes, and removes whatever scenery shows through behind them.
func (g *Gray) TopHat(r int) *Gray {
	open := g.minMaxFilter(r, false).minMaxFilter(r, true)
	out := NewGray(g.W, g.H)
	for i := range out.Pix {
		d := g.Pix[i] - open.Pix[i]
		if d < 0 {
			d = 0
		}
		out.Pix[i] = d
	}
	return out
}

// Percentile returns the p-th percentile (0..1) of the picture.
func (g *Gray) Percentile(p float64) float32 {
	var hist [1024]int
	for _, v := range g.Pix {
		k := int(v * 4)
		if k < 0 {
			k = 0
		} else if k > 1023 {
			k = 1023
		}
		hist[k]++
	}
	want := int(p * float64(len(g.Pix)))
	n := 0
	for k, c := range hist {
		n += c
		if n > want {
			return float32(k) / 4
		}
	}
	return 255
}

// HSV returns hue in degrees and saturation and value in 0..1.
func HSV(r, g, b uint8) (h, s, v float32) {
	R, G, B := float32(r), float32(g), float32(b)
	mx, mn := R, R
	if G > mx {
		mx = G
	}
	if B > mx {
		mx = B
	}
	if G < mn {
		mn = G
	}
	if B < mn {
		mn = B
	}
	v = mx / 255
	d := mx - mn
	if mx == 0 || d == 0 {
		return 0, 0, v
	}
	s = d / mx
	switch mx {
	case R:
		h = 60 * (G - B) / d
	case G:
		h = 60*(B-R)/d + 120
	default:
		h = 60*(R-G)/d + 240
	}
	if h < 0 {
		h += 360
	}
	return
}

// Resize scales a colour picture.
func (m *RGB) Resize(w, h int) *RGB {
	if w == m.W && h == m.H {
		return m
	}
	out := NewRGB(w, h)
	for c := 0; c < 3; c++ {
		g := NewGray(m.W, m.H)
		for i := range g.Pix {
			g.Pix[i] = float32(m.Pix[i*3+c])
		}
		r := g.Resize(w, h)
		for i, v := range r.Pix {
			out.Pix[i*3+c] = clamp8(v)
		}
	}
	return out
}

// Region is a crop of the screen that remembers where it came from, so boxes
// given in screen heights can be cut out of it at any scale.
type Region struct {
	Img    *RGB
	Scale  float64 // screen height the crop was scaled to
	X0, Y0 float64 // top left corner; X from the screen centre
}

// Cut takes a box out of the region and scales it to a virtual screen height.
func (r Region) Cut(b Box, scale int) *RGB {
	x0, x1 := int((b.X0-r.X0)*r.Scale+0.5), int((b.X1-r.X0)*r.Scale+0.5)
	y0, y1 := int((b.Y0-r.Y0)*r.Scale+0.5), int((b.Y1-r.Y0)*r.Scale+0.5)
	return r.Img.Sub(x0, y0, x1-x0, y1-y0).Resize(int((b.X1-b.X0)*float64(scale)+0.5), int((b.Y1-b.Y0)*float64(scale)+0.5))
}

// ToPNG encodes the picture as a PNG file.
func (m *RGB) ToPNG() ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, m.ToImage())
	return b.Bytes(), err
}
