package app

import (
	"net/url"
	"strings"
	"testing"
)

func TestIssueURL(t *testing.T) {
	log := []string{}
	for range 300 {
		log = append(log, `2026-12-26 13:22:40.389 clip D:\Private Stuff\Clips\討伐炎王龍.mp4 (74.2 to 167.3 s) & more`)
	}
	log = append(log, `starting: ~\AppData\Local\HuntRecorder\bin\ffmpeg.exe -i "C:\My Folder\x y.mkv" `+strings.Repeat("option ", 200), "the last line")
	u := issueURL("錄影沒有開始\nsecond line "+strings.Repeat("長", 900), "Hunt Recorder 1.6.7\nWindows 11\n\n"+strings.Join(log, "\n"))
	if len(u) > issueLimit {
		t.Errorf("%d characters", len(u))
	}
	p, err := url.Parse(u)
	if err != nil || p.Host != "github.com" || !strings.HasSuffix(p.Path, "/issues/new") {
		t.Fatal(u[:80], err)
	}
	q := p.Query()
	body := q.Get("body")
	if q.Get("title") != "錄影沒有開始" {
		t.Errorf("title %q", q.Get("title"))
	}
	for _, w := range []string{"second line", "Windows 11", "the last line", "clip 討伐炎王龍.mp4", "ffmpeg.exe", "& more"} {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q", w)
		}
	}
	for _, w := range []string{"Private", "My Folder", "AppData", `D:\`} {
		if strings.Contains(body, w) {
			t.Errorf("a folder is shown: %q", w)
		}
	}
	if strings.Count(body, "~~~~") != 2 {
		t.Error("the log is not fenced")
	}
}
