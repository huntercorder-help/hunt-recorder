package i18n

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	var rows [][3]string
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r[0]] {
			t.Errorf("twice: %s", r[0])
		}
		seen[r[0]] = true
		want := holes.FindAllString(r[0], -1)
		sort.Strings(want)
		for _, x := range r[1:] {
			got := holes.FindAllString(x, -1)
			sort.Strings(got)
			if x == "" || strings.Join(got, "") != strings.Join(want, "") {
				t.Errorf("does not fit: %s -> %s", r[0], x)
			}
		}
	}
}

func TestT(t *testing.T) {
	defer Set("en")
	for _, c := range [][3]string{
		{"ja", "Saving this hunt", "この狩猟を保存しています"},
		{"zh-Hant", "Recording Monster Hunter Wilds", "正在錄製 Monster Hunter Wilds"},
		{"zh-Hant", "3 clears ready to review", "3 場完成可供檢視"},
		{"ja", "Personal best, today", "自己ベスト、今日"},
		{"ja", "生命之鏈 04.39.44", "生命之鏈 04.39.44"},
		{"en", "Quit", "Quit"}, {"xx", "Quit", "Quit"},
	} {
		Set(c[0])
		if got := T(c[1]); got != c[2] {
			t.Errorf("%s %q -> %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
