// winres draws the app's icons and packs them, with the version and the
// manifest, into rsrc_windows_amd64.syso, which "go build" links into the exe.
//
//	go run ./tools/winres
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"huntrecorder/internal/app"
)

func main() {
	log.SetFlags(0)
	idle, rec := ico(false), ico(true)
	check(os.WriteFile("internal/platform/icon_idle.ico", idle, 0o644))
	check(os.WriteFile("internal/platform/icon_rec.ico", rec, 0o644))
	check(os.WriteFile("rsrc_windows_amd64.syso", object(resources(rec)), 0o644))
	log.Printf("wrote icons (%d + %d bytes) and rsrc_windows_amd64.syso", len(idle), len(rec))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// ---- drawing: a stopwatch whose hub lights up while recording

var (
	ground = color.NRGBA{0x1e, 0x28, 0x26, 255}
	ink    = color.NRGBA{0xed, 0xf1, 0xea, 255}
	gold   = color.NRGBA{0xc0, 0x91, 0x1a, 255}
	red    = color.NRGBA{0xff, 0x6b, 0x57, 255}
	off    = color.NRGBA{0x54, 0x66, 0x5f, 255}
)

// at gives the colour of one point on a 64-unit square, or alpha 0 outside.
func at(x, y float64, small, on bool) color.NRGBA {
	// Small sizes get heavier strokes and a bigger hub so they stay readable.
	cy, r, w, hub, corner := 36.0, 20.0, 2.5, 8.5, 13.0
	if small {
		cy, r, w, hub, corner = 35.5, 21, 3.9, 9.5, 11
	}
	dx, dy := math.Max(math.Abs(x-32)-(32-corner), 0), math.Max(math.Abs(y-32)-(32-corner), 0)
	if math.Hypot(dx, dy) > corner {
		return color.NRGBA{}
	}
	d := math.Hypot(x-32, y-cy)
	switch {
	case d < hub:
		if on {
			return red
		}
		return off
	case math.Abs(d-r) < w:
		if a := math.Atan2(y-cy, x-32) * 180 / math.Pi; a > -90 && a < 30 {
			return gold
		}
		return ink
	case x > 27 && x < 37 && y > 5 && y < cy-r-w+1:
		return ink
	}
	if u, v := (x-49)+(y-16.5), (x-49)-(y-16.5); !small && math.Abs(u) < 5.2 && math.Abs(v) < 5.2 && d > r+w {
		return ink
	}
	return ground
}

func draw(size int, on bool) *image.NRGBA {
	const n = 8 // samples per pixel, each way
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			var r, g, b, a float64
			for i := range n * n {
				x := (float64(px) + (float64(i%n)+.5)/n) * 64 / float64(size)
				y := (float64(py) + (float64(i/n)+.5)/n) * 64 / float64(size)
				if c := at(x, y, size < 40, on); c.A > 0 {
					r, g, b, a = r+float64(c.R), g+float64(c.G), b+float64(c.B), a+1
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(a*255/(n*n) + .5)})
			}
		}
	}
	return img
}

// ---- the .ico format

func ico(on bool) []byte {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 256}
	var head, data bytes.Buffer
	binary.Write(&head, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	for _, s := range sizes {
		img := draw(s, on)
		var one bytes.Buffer
		if s == 256 {
			check(png.Encode(&one, img))
		} else {
			mask := (s + 31) / 32 * 4 * s
			binary.Write(&one, binary.LittleEndian, struct {
				Size                   uint32
				W, H                   int32
				Planes, Bits           uint16
				Comp, Image            uint32
				X, Y                   int32
				Colors, ImportantCount uint32
			}{40, int32(s), int32(2 * s), 1, 32, 0, uint32(4*s*s + mask), 0, 0, 0, 0})
			for y := s - 1; y >= 0; y-- {
				for x := range s {
					c := img.NRGBAAt(x, y)
					one.Write([]byte{c.B, c.G, c.R, c.A})
				}
			}
			one.Write(make([]byte, mask)) // the alpha channel does the masking
		}
		b := byte(s) // 256 is written as 0
		head.Write([]byte{b, b, 0, 0, 1, 0, 32, 0})
		binary.Write(&head, binary.LittleEndian, []uint32{uint32(one.Len()), uint32(6 + 16*len(sizes) + data.Len())})
		data.Write(one.Bytes())
	}
	return append(head.Bytes(), data.Bytes()...)
}

// ---- resources

type resource struct {
	kind, id uint32
	data     []byte
}

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="HuntRecorder" version="VERSION" processorArchitecture="amd64"/>
  <dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="amd64" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
  </windowsSettings></application>
</assembly>
`

func resources(icon []byte) []resource {
	var out []resource
	// The group lists the same images as the .ico, by id instead of by offset.
	n := int(binary.LittleEndian.Uint16(icon[4:]))
	group := append([]byte{}, icon[:6]...)
	for i := range n {
		e := icon[6+16*i : 22+16*i]
		size, pos := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
		out = append(out, resource{3, uint32(i + 1), icon[pos : pos+size]})
		group = append(append(group, e[:12]...), byte(i+1), 0)
	}
	return append(out, resource{14, 1, group}, resource{16, 1, version()}, resource{24, 1, []byte(strings.Replace(manifest, "VERSION", app.Version+".0", 1))})
}

// version builds a VS_VERSIONINFO block, what Explorer shows under Details.
func version() []byte {
	var v [4]uint16
	for i, p := range strings.SplitN(app.Version, ".", 4) {
		n, _ := strconv.Atoi(p)
		v[i] = uint16(n)
	}
	hi, lo := uint32(v[0])<<16|uint32(v[1]), uint32(v[2])<<16|uint32(v[3])
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, []uint32{0xFEEF04BD, 0x10000, hi, lo, hi, lo, 0x3f, 0, 0x40004, 1, 0, 0, 0})
	text := func(k, s string) []byte { return node(k, 1, wide(s), len(utf16.Encode([]rune(s)))+1) }
	table := node("040904b0", 1, nil, 0,
		text("Comments", "A fan-made tool, not affiliated with Capcom"), text("FileDescription", "Hunt Recorder"), text("FileVersion", app.Version),
		text("InternalName", "HuntRecorder"), text("OriginalFilename", "HuntRecorder.exe"), text("ProductName", "Hunt Recorder"), text("ProductVersion", app.Version))
	return node("VS_VERSION_INFO", 0, fixed.Bytes(), fixed.Len(),
		node("StringFileInfo", 1, nil, 0, table),
		node("VarFileInfo", 1, nil, 0, node("Translation", 0, []byte{0x09, 0x04, 0xb0, 0x04}, 4)))
}

func wide(s string) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, append(utf16.Encode([]rune(s)), 0))
	return b.Bytes()
}

func node(key string, kind uint16, value []byte, valueLen int, children ...[]byte) []byte {
	b := append([]byte{0, 0, byte(valueLen), byte(valueLen >> 8), byte(kind), 0}, wide(key)...)
	b = append(pad(b), value...)
	for _, c := range children {
		b = append(pad(b), c...)
	}
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

func pad(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// ---- the object file: one .rsrc section with a three-level directory
// (type, id, language) and a relocation for the address of every item

func object(res []resource) []byte {
	sort.SliceStable(res, func(i, j int) bool {
		return res[i].kind < res[j].kind || res[i].kind == res[j].kind && res[i].id < res[j].id
	})
	var kinds []uint32
	by := map[uint32][]resource{}
	for _, r := range res {
		if len(by[r.kind]) == 0 {
			kinds = append(kinds, r.kind)
		}
		by[r.kind] = append(by[r.kind], r)
	}
	le := binary.LittleEndian
	idsAt := 16 + 8*len(kinds)
	langAt := idsAt
	for _, k := range kinds {
		langAt += 16 + 8*len(by[k])
	}
	entryAt := langAt + 24*len(res)
	dataAt := entryAt + 16*len(res)
	var top, ids, langs, entries, data []byte
	table := func(n int) []byte { return []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, byte(n), 0} }
	pair := func(b []byte, id, off int) []byte {
		return le.AppendUint32(le.AppendUint32(b, uint32(id)), uint32(off))
	}
	const sub = 1 << 31
	top = table(len(kinds))
	var relocs []uint32
	i := 0
	for _, k := range kinds {
		top = pair(top, int(k), sub|(idsAt+len(ids)))
		ids = append(ids, table(len(by[k]))...)
		for _, r := range by[k] {
			ids = pair(ids, int(r.id), sub|(langAt+24*i))
			langs = pair(append(langs, table(1)...), 0x409, entryAt+16*i)
			relocs = append(relocs, uint32(entryAt+16*i))
			entries = pair(pair(entries, dataAt+len(data), len(r.data)), 0, 0)
			data = pad(append(data, r.data...))
			i++
		}
	}
	sect := bytes.Join([][]byte{top, ids, langs, entries, data}, nil)
	const headers = 20 + 40
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, le, x)
		}
	}
	relAt := headers + len(sect)
	w(uint16(0x8664), uint16(1), uint32(0), uint32(relAt+10*len(relocs)), uint32(1), uint16(0), uint16(0))
	w([8]byte{'.', 'r', 's', 'r', 'c'}, uint32(0), uint32(0), uint32(len(sect)), uint32(headers), uint32(relAt), uint32(0), uint16(len(relocs)), uint16(0), uint32(0x40000040))
	b.Write(sect)
	for _, r := range relocs {
		w(r, uint32(0), uint16(3)) // relative to the start of the image
	}
	w([8]byte{'.', 'r', 's', 'r', 'c'}, uint32(0), int16(1), uint16(0), uint8(3), uint8(0), uint32(4))
	return b.Bytes()
}
