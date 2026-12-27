// Package ocr reads short pieces of text from pictures, using the text
// recognition built into Windows, or Tesseract where that is installed.
package ocr

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/vision"
	"huntrecorder/internal/winlib"
)

// Languages the game can be set to that quest names are read in.
var Languages = []struct{ Code, Name, Windows, Tesseract string }{
	{"zh-Hant", "繁體中文", "zh-Hant", "chi_tra"},
	{"zh-Hans", "简体中文", "zh-Hans", "chi_sim"},
	{"ja", "日本語", "ja", "jpn"},
	{"en", "English", "en", "eng"},
	{"ko", "한국어", "ko", "kor"},
}

//go:embed windows.ps1
var windowsScript string

// Status says whether text can be read in a language.
type Status struct {
	Engine    string   `json:"engine"` // windows, tesseract or ""
	Ready     bool     `json:"ready"`
	Installed []string `json:"installed"` // languages Windows can read
	Message   string   `json:"message"`
}

func tesseract() string {
	if p, err := exec.LookPath("tesseract"); err == nil {
		return p
	}
	for _, e := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		for _, rel := range []string{`Tesseract-OCR\tesseract.exe`, `Programs\Tesseract-OCR\tesseract.exe`} {
			if p := filepath.Join(os.Getenv(e), rel); os.Getenv(e) != "" {
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
	}
	return ""
}

func lang(code string) (win, tess string) {
	for _, l := range Languages {
		if l.Code == code {
			return l.Windows, l.Tesseract
		}
	}
	return "en", "eng"
}

// Check finds out which engine can read the given language.
func Check(ctx context.Context, code string) Status {
	win, tess := lang(code)
	st := Status{Installed: []string{}}
	if runtime.GOOS == "windows" {
		if r, err := runWindows(ctx, win, nil); err == nil {
			st.Installed = r.Languages
			if r.Found {
				st.Engine, st.Ready = "windows", true
				return st
			}
		} else {
			st.Message = err.Error()
		}
	}
	if t := tesseract(); t != "" {
		cmd := exec.CommandContext(ctx, t, "--list-langs")
		ffmpeg.Prepare(cmd, true)
		out, _ := cmd.CombinedOutput()
		for _, l := range strings.Fields(string(out)) {
			if l == tess {
				st.Engine, st.Ready, st.Message = "tesseract", true, ""
				return st
			}
		}
	}
	if st.Message == "" {
		st.Message = "Windows has no text recognition for this language yet"
	}
	return st
}

// Prepare turns a quest-name strip into dark text on a light, plain background,
// which every engine reads best.
func Prepare(title *vision.RGB) *vision.Gray {
	ink := title.Luma().TopHat(9)
	peak := ink.Percentile(0.985)
	if peak < 20 {
		peak = 20
	}
	const pad = 24
	out := vision.NewGray(title.W+pad*2, title.H+pad*2)
	for y := 0; y < ink.H; y++ {
		for x := 0; x < ink.W; x++ {
			v := (ink.Pix[y*ink.W+x]/peak - 0.18) / 0.62
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			out.Pix[(y+pad)*out.W+x+pad] = v * 255
		}
	}
	return out
}

// Read reads one line of text from each picture file. The result has one entry
// per file; unreadable pictures give "".
func Read(ctx context.Context, code string, files []string) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	win, tess := lang(code)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(30+3*len(files))*time.Second)
	defer cancel()
	var werr error
	if runtime.GOOS == "windows" {
		r, err := runWindows(ctx, win, files)
		if err == nil && r.Found {
			for i := range r.Text {
				r.Text[i] = Tidy(r.Text[i])
			}
			return r.Text, nil
		}
		werr = err
	}
	t := tesseract()
	if t == "" {
		if werr != nil {
			return nil, werr
		}
		return nil, errors.New("no text recognition available for this language")
	}
	out := make([]string, len(files))
	for i, f := range files {
		cmd := exec.CommandContext(ctx, t, f, "-", "-l", tess, "--psm", "7")
		ffmpeg.Prepare(cmd, true)
		b, err := cmd.Output()
		if err != nil {
			continue
		}
		out[i] = Tidy(string(b))
	}
	return out, nil
}

// Save writes a prepared strip as a PNG file, trimmed to the lettering.
func Save(title *vision.RGB, path string) error {
	half := title.Resize(title.W/2, title.H/2) // spans are measured at 1080 lines
	if x0, x1, ok := vision.TitleSpan(vision.TitleInk(half)); ok {
		const margin = 14
		title = title.Sub(x0*2-margin, 0, (x1-x0)*2+2*margin, title.H)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// Ordinary colour pixels rather than greyscale: Windows' text recognition
	// only takes a few formats, and this one always works.
	g := Prepare(title).ToImage(true)
	c := image.NewNRGBA(g.Bounds())
	draw.Draw(c, c.Rect, g, g.Bounds().Min, draw.Src)
	return png.Encode(f, c)
}

// Tidy joins the pieces engines split Chinese and Japanese text into, and
// drops stray marks at the ends.
func Tidy(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	r := []rune(s)
	for i, c := range r {
		if c == ' ' && i > 0 && i+1 < len(r) && (wideRune(r[i-1]) || wideRune(r[i+1])) {
			continue
		}
		b.WriteRune(c)
	}
	return strings.Trim(b.String(), " .,:;'\"`|_-~*·。、‧°")
}

func wideRune(c rune) bool { return c >= 0x2E80 }

type winReply struct {
	Found     bool     `json:"found"`
	Languages []string `json:"languages"`
	Text      []string `json:"-"`
}

// runWindows starts Windows PowerShell, which can reach the recogniser that
// ships with Windows 10 and 11. With no files it only reports languages.
func runWindows(ctx context.Context, code string, files []string) (*winReply, error) {
	cmd := exec.CommandContext(ctx, winlib.System(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", windowsScript)
	ffmpeg.Prepare(cmd, true)
	// "|" cannot occur in a Windows file name.
	cmd.Env = append(os.Environ(), "WR_LANG="+code, "WR_FILES="+strings.Join(files, "|"))
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	tail := &ffmpeg.Tail{}
	errPipe, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("Windows PowerShell did not start: %w", err)
	}
	go tail.Scan(errPipe, nil)
	rep := &winReply{Text: make([]string, len(files))}
	got := false
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(l, "WR-INFO "); ok {
			b, err := base64.StdEncoding.DecodeString(v)
			if err == nil && json.Unmarshal(b, rep) == nil {
				got = true
			}
		}
		if v, ok := strings.CutPrefix(l, "WR-TEXT "); ok {
			var i int
			var enc string
			if n, _ := fmt.Sscanf(v, "%d %s", &i, &enc); n >= 1 && i >= 0 && i < len(files) {
				b, _ := base64.StdEncoding.DecodeString(enc)
				rep.Text[i] = string(b)
			}
		}
	}
	err = cmd.Wait()
	if !got {
		msg := tail.String()
		if msg == "" && err != nil {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("Windows text recognition did not answer: %s", msg)
	}
	return rep, nil
}
