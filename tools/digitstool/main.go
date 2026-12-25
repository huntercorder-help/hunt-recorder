// digitstool turns strip pictures into digit patches for training, using the
// very same code the app uses, so training and real use cannot drift apart.
//
//	digitstool extract <dir> <out.bin>   every strip in dir (sorted by name)
//	digitstool read <strip.png>...       print what the app would read
package main

import (
	"encoding/binary"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"

	"huntrecorder/internal/vision"
)

func load(p string) *vision.RGB {
	f, err := os.Open(p)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		panic(err)
	}
	return vision.FromImage(im)
}

func main() {
	switch os.Args[1] {
	case "extract":
		files, _ := filepath.Glob(filepath.Join(os.Args[2], "*.png"))
		sort.Strings(files)
		out, _ := os.Create(os.Args[3])
		defer out.Close()
		for _, f := range files {
			g := vision.FindGlyphs(load(f).Whiteness())
			binary.Write(out, binary.LittleEndian, uint32(len(g)))
			for _, x := range g {
				binary.Write(out, binary.LittleEndian, x.Patch)
			}
		}
	case "read":
		for _, f := range os.Args[2:] {
			s := load(f).Whiteness()
			t, ok := vision.ReadTime(s)
			fmt.Printf("%s glyphs=%d time=%02d'%02d\"%02d conf=%.3f ok=%v\n", filepath.Base(f), len(vision.FindGlyphs(s)),
				t.Ms/60000, t.Ms/1000%60, t.Ms/10%100, t.Conf, ok)
		}
	}
}
