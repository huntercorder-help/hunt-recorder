package vision

import (
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"
)

// These tests run against real screenshots when they are available on the
// machine (set WR_REFS to the folder). They are not shipped with the source.
func ref(t *testing.T, name string) *RGB {
	dir := os.Getenv("WR_REFS")
	if dir == "" {
		t.Skip("WR_REFS not set")
	}
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return FromImage(im)
}

func overview(m *RGB) *RGB { return m.Resize(m.W*OverviewH/m.H, OverviewH) }

func cut(m *RGB, b Box, scale int) *RGB {
	H := float64(m.H)
	return Region{Img: m, Scale: H, X0: -float64(m.W) / 2 / H}.Cut(b, scale)
}

func TestRealBanners(t *testing.T) {
	for name, want := range map[string]Banner{
		"start_jp_f.png": QuestStart, "complete_en.png": QuestClear, "cleared_jp.png": QuestClear, "failed_en.png": QuestFail,
		"hud_jp_timer.png": NoBanner, "hud_en_time.png": NoBanner, "result_en_arena.png": NoBanner,
		"result_en_invest.png": NoBanner, "result_jp_uw_f.png": NoBanner,
	} {
		h := FindBanner(overview(ref(t, name)))
		t.Logf("%-22s %-6v %.2f", name, h.Kind, h.Score)
		if h.Kind != want {
			t.Errorf("%s: got %v want %v", name, h.Kind, want)
		}
	}
}

func TestRealPanels(t *testing.T) {
	for _, c := range []struct {
		name          string
		ms            int
		stars         int
		faints, party int
	}{
		{"result_en_arena.png", 368540, 4, -1, -1},
		{"result_en_invest.png", 507050, 9, 0, 2},
		{"result_jp_uw_f.png", 1530, 5, 0, 1},
	} {
		m := ref(t, c.name)
		r, ok := ReadTime(cut(m, TimeBox, StripScale).Whiteness())
		st := CountStars(cut(m, StarBox, 1080))
		f, fc, fok := ReadDigit(cut(m, FaintBox, StripScale).Whiteness())
		p, pc, pok := ReadDigit(cut(m, PartyBox, StripScale).Whiteness())
		sig, sok := SignTitle(cut(m, TitleBox, 1080))
		t.Logf("%-22s ms=%d conf=%.3f stars=%d faint=%d/%.2f/%v party=%d/%.2f/%v titleW=%.3f %v", c.name, r.Ms, r.Conf, st, f, fc, fok, p, pc, pok, sig.Width, sok)
		if !ok || r.Ms != c.ms {
			t.Errorf("%s: time %d ok=%v want %d", c.name, r.Ms, ok, c.ms)
		}
		if st != c.stars {
			t.Errorf("%s: stars %d want %d", c.name, st, c.stars)
		}
		if c.faints >= 0 && (!fok || f != c.faints || !pok || p != c.party) {
			t.Errorf("%s: faints/party wrong", c.name)
		}
		if c.faints < 0 && (fok || pok) {
			t.Errorf("%s: read faints that are not there", c.name)
		}
	}
	for _, n := range []string{"hud_jp_timer.png", "hud_en_time.png", "complete_en.png", "start_jp_f.png"} {
		if r, ok := ReadTime(cut(ref(t, n), TimeBox, StripScale).Whiteness()); ok {
			t.Errorf("%s: phantom time %d", n, r.Ms)
		}
	}
}

func TestRealHealth(t *testing.T) {
	for _, c := range []struct {
		name string
		want float64
		ok   bool
	}{
		{"hud_jp_timer.png", 0.42, true}, {"hud_en_time.png", 0.77, true},
		{"complete_en.png", 0, false}, {"result_en_arena.png", 0, false}, {"result_en_invest.png", 0, false}, {"failed_en.png", 0, false},
	} {
		m := ref(t, c.name)
		H := float64(m.H)
		b := HealthBox
		w, h := b.StripSize()
		s := m.Sub(int(b.X0*H+.5), int(b.Y0*H+.5), int((b.X1-b.X0)*H+.5), int((b.Y1-b.Y0)*H+.5)).Resize(w, h)
		g, ok := ReadHealth(s)
		v := g.Level
		ok = ok && !g.Empty
		t.Logf("%-22s level=%.3f ok=%v", c.name, v, ok)
		if ok != c.ok || (ok && (v < c.want-0.06 || v > c.want+0.06)) {
			t.Errorf("%s: got %.3f %v want %.2f %v", c.name, v, ok, c.want, c.ok)
		}
	}
}
