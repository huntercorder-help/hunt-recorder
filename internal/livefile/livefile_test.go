package livefile

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func cluster(ms uint32, body []byte) []byte {
	in := append([]byte{0xBF, 0x84, 1, 2, 3, 4, 0xE7, 0x84}, binary.BigEndian.AppendUint32(nil, ms)...)
	in = append(in, body...)
	b := append([]byte{}, clusterID...)
	b = binary.BigEndian.AppendUint32(b, 0x10000000|uint32(len(in)))
	return append(b, in...)
}

func TestTail(t *testing.T) {
	file := []byte("header bytes")
	body := append(bytes.Repeat([]byte{7}, 3000), clusterID...) // the mark also occurs inside pictures
	body = append(body, bytes.Repeat([]byte{9}, 3000)...)
	for s := uint32(0); s < 600; s++ {
		file = append(file, cluster(s*1000, body)...)
	}
	whole := int64(len(file))
	file = append(file, cluster(600000, body)[:2000]...) // still being written
	f := bytes.NewReader(file)

	p, err := Tail(f, int64(len(file)), 1<<40)
	if err != nil || p.Start() != 0 || p.End() != 599 {
		t.Fatalf("whole file: %v %+v", err, p)
	}
	p, err = Tail(f, int64(len(file)), 100*6100)
	if err != nil || p.Start() < 495 || p.Start() > 505 || p.End() != 599 {
		t.Fatalf("last part: %v from %v to %v", err, p.Start(), p.End())
	}
	r, at := p.Reader(520.4, 530)
	b, _ := io.ReadAll(r)
	if at != 520 || !bytes.HasPrefix(b, []byte("header bytes")) || bytes.Count(b, []byte{0xBF, 0x84, 1, 2, 3, 4}) != 10 {
		t.Errorf("reader from %v with %d clusters", at, bytes.Count(b, []byte{0xBF, 0x84, 1, 2, 3, 4}))
	}
	if r, at := p.Reader(0, 1e9); at != p.Start() || r == nil {
		t.Error("everything")
	}
	if _, err := Tail(bytes.NewReader(file[:whole/600/2]), whole/600/2, 1000); err == nil {
		t.Error("half a cluster accepted")
	}
	if _, err := Tail(bytes.NewReader([]byte("abc")), 3, 10); err == nil {
		t.Error("empty file accepted")
	}
}
