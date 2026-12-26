// Package livefile reads parts of a recording that is still being written.
//
// A Matroska file gets its index only at the very end, so until then FFmpeg
// would have to read everything from the start to reach the last minutes. The
// file is a chain of clusters though, each with its own time and, here, each
// beginning with a full picture. Finding the chain near the end is enough.
package livefile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// Cluster is about a second of the recording.
type Cluster struct {
	Off, Size int64
	T         float64 // seconds since the recording began
}

// Part is a stretch of whole clusters at the end of a recording.
type Part struct {
	f        io.ReaderAt
	header   []byte
	Clusters []Cluster
}

var clusterID = []byte{0x1F, 0x43, 0xB6, 0x75}

var errShort = errors.New("there is not enough of the recording yet")

// Tail finds the clusters of about the last bytes of a file of the given size.
// A cluster that is still being written is left out.
func Tail(f io.ReaderAt, size, last int64) (*Part, error) {
	head := make([]byte, min(size, 1<<20))
	if _, err := f.ReadAt(head, 0); err != nil && err != io.EOF {
		return nil, err
	}
	i := bytes.Index(head, clusterID)
	if i < 0 {
		return nil, errShort
	}
	p := &Part{f: f, header: head[:i:i]}
	at := int64(i)
	if size-last > at {
		var err error
		if at, err = find(f, size-last, size); err != nil {
			return nil, err
		}
	}
	for {
		c, ok := read(f, at, size)
		if !ok {
			break
		}
		p.Clusters = append(p.Clusters, c)
		at += c.Size
	}
	if len(p.Clusters) == 0 {
		return nil, errShort
	}
	return p, nil
}

// find looks for the first cluster after from. The four bytes can also turn up
// inside a picture, so what follows has to make sense too.
func find(f io.ReaderAt, from, size int64) (int64, error) {
	buf := make([]byte, 1<<20)
	for at := from; at < size; at += int64(len(buf) - 3) {
		n, err := f.ReadAt(buf, at)
		if err != nil && err != io.EOF {
			return 0, err
		}
		for k := 0; ; {
			i := bytes.Index(buf[k:n], clusterID)
			if i < 0 {
				break
			}
			k += i
			if c, ok := read(f, at+int64(k), size); ok {
				if _, ok := read(f, c.Off+c.Size, size); ok || c.Off+c.Size == size {
					return c.Off, nil
				}
			}
			k++
		}
	}
	return 0, errShort
}

// read takes the cluster at off, if a complete one is there.
func read(f io.ReaderAt, off, size int64) (Cluster, bool) {
	b := make([]byte, 40)
	if n, _ := f.ReadAt(b, off); n < len(b) || !bytes.HasPrefix(b, clusterID) {
		return Cluster{}, false
	}
	v, n := number(b[4:])
	if n == 0 || v < 0 {
		return Cluster{}, false
	}
	c := Cluster{Off: off, Size: 4 + int64(n) + v}
	if c.Off+c.Size > size {
		return Cluster{}, false
	}
	k := 4 + n
	if b[k] == 0xBF && b[k+1] == 0x84 { // a checksum may come first
		k += 6
	}
	if b[k] != 0xE7 {
		return Cluster{}, false
	}
	w := int(b[k+1] & 0x7F)
	if b[k+1]&0x80 == 0 || w > 8 {
		return Cluster{}, false
	}
	var t [8]byte
	copy(t[8-w:], b[k+2:k+2+w])
	c.T = float64(binary.BigEndian.Uint64(t[:])) / 1000
	return c, true
}

// number reads an element size: its value and how many bytes it takes. The
// value is -1 when the size is not known yet.
func number(b []byte) (int64, int) {
	n := 1
	for m := byte(0x80); m != 0 && b[0]&m == 0; m >>= 1 {
		n++
	}
	if n > 8 {
		return 0, 0
	}
	v, all := int64(b[0])&(0xFF>>n), int64(0xFF>>n)
	for _, x := range b[1:n] {
		v, all = v<<8|int64(x), all<<8|0xFF
	}
	if v == all {
		return -1, n
	}
	return v, n
}

// Start and End are the times the part covers. End is the start of its last
// cluster, because how long that one lasts is not written anywhere.
func (p *Part) Start() float64 { return p.Clusters[0].T }
func (p *Part) End() float64   { return p.Clusters[len(p.Clusters)-1].T }

// Reader gives a playable video that holds everything between two times,
// beginning at most a second early. It also returns the time it begins at.
func (p *Part) Reader(from, to float64) (io.Reader, float64) {
	a, b := 0, len(p.Clusters)
	for i, c := range p.Clusters {
		if c.T <= from {
			a = i
		}
		if c.T >= to && i < b {
			b = i
		}
	}
	b = max(b, a+1)
	first, last := p.Clusters[a], p.Clusters[b-1]
	return io.MultiReader(bytes.NewReader(p.header), io.NewSectionReader(p.f, first.Off, last.Off+last.Size-first.Off)), first.T
}

// Pictures gives a small video of only the full pictures between two times, one
// from each cluster. Very little of the file has to be read for that, so it is
// quick and does not disturb a game that runs from the same drive.
func (p *Part) Pictures(from, to float64) (io.Reader, float64) {
	out, first := append([]byte{}, p.header...), -1.0
	for _, c := range p.Clusters {
		if c.T < from || c.T > to {
			continue
		}
		b := picture(p.f, c)
		if b == nil {
			continue
		}
		if first < 0 {
			first = c.T
		}
		body := append([]byte{0xE7, 0x88}, binary.BigEndian.AppendUint64(nil, uint64(c.T*1000+0.5))...)
		body = append(body, b...)
		out = append(out, clusterID...)
		out = binary.BigEndian.AppendUint64(out, 1<<56|uint64(len(body)))
		out = append(out, body...)
	}
	return bytes.NewReader(out), max(0, first)
}

// picture returns the block with the first full picture of a cluster.
func picture(f io.ReaderAt, c Cluster) []byte {
	b := make([]byte, 40)
	at, end := c.Off+4, c.Off+c.Size
	if n, _ := f.ReadAt(b, at); n < 9 {
		return nil
	}
	_, n := number(b)
	for at += int64(n); at < end; {
		n, _ := f.ReadAt(b, at)
		if n < 12 {
			return nil
		}
		v, k := number(b[1:]) // everything directly inside a cluster has a one-byte name
		if k == 0 || v < 0 || at+1+int64(k)+v > end {
			return nil
		}
		size := 1 + int64(k) + v
		inner := b[1+k:]
		// Track 1 is the picture. The last flag byte says that it is a full one.
		if b[0] == 0xA3 && len(inner) > 3 && inner[0] == 0x81 && inner[3]&0x80 != 0 {
			block := make([]byte, size)
			if _, err := f.ReadAt(block, at); err != nil && err != io.EOF {
				return nil
			}
			return block
		}
		at += size
	}
	return nil
}
