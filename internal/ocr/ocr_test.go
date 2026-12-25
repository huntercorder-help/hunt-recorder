package ocr

import (
	"context"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"

	"huntrecorder/internal/monsters"
	"huntrecorder/internal/vision"
)

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		" 歷 戰 鎖 刃 龍 的 調 查\n": "歷戰鎖刃龍的調查", "Tempered  Uth Duna Investigation.": "Tempered Uth Duna Investigation",
		"「 沙 海 中 的 獵 影": "「沙海中的獵影", "| Arena: Chatacabra _": "Arena: Chatacabra",
	} {
		if got := Tidy(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
}

// Reads quest names from real screenshots with Tesseract when both are around.
func TestReadReal(t *testing.T) {
	dir := os.Getenv("WR_REFS")
	if dir == "" || tesseract() == "" {
		t.Skip("needs WR_REFS and tesseract")
	}
	for _, c := range []struct{ file, lang, monster string }{
		{"result_en_arena.png", "en", "chatacabra"}, {"result_en_invest.png", "en", "uth-duna"}, {"result_jp_uw_f.png", "ja", "chatacabra"}, {"title_tc.png", "zh-Hant", "arkveld"},
	} {
		f, err := os.Open(filepath.Join(dir, c.file))
		if err != nil {
			t.Log(err)
			continue
		}
		im, _, _ := image.Decode(f)
		f.Close()
		m := vision.FromImage(im)
		H := float64(m.H)
		r := vision.Region{Img: m, Scale: H, X0: -float64(m.W) / 2 / H}
		p := filepath.Join(t.TempDir(), "t.png")
		Save(r.Cut(vision.TitleBox, 2160), p)
		out, err := Read(context.Background(), c.lang, []string{p})
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		if x := monsters.Find(out[0]); x != nil {
			id = x.ID
		}
		t.Logf("%-22s %q -> %s", c.file, out[0], id)
		if id != c.monster {
			t.Errorf("%s: monster %q want %q", c.file, id, c.monster)
		}
	}
}
