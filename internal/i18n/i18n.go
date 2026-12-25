// Package i18n turns the app's English texts into the language the player
// chose. The window uses the same list, see ui/src/i18n.ts.
package i18n

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed strings.json
var raw []byte

// Languages the app can be shown in.
var Languages = [][2]string{{"en", "English"}, {"ja", "日本語"}, {"zh-Hant", "繁體中文"}}

type pattern struct {
	re   *regexp.Regexp
	slot []string // which placeholder each group stands for
	row  [3]string
	size int
}

var table = sync.OnceValue(func() (t struct {
	exact    map[string][3]string
	patterns []pattern
}) {
	var rows [][3]string
	if err := json.Unmarshal(raw, &rows); err != nil {
		panic(err)
	}
	t.exact = map[string][3]string{}
	for _, r := range rows {
		if !holes.MatchString(r[0]) {
			t.exact[r[0]] = r
			continue
		}
		p := pattern{row: r, slot: holes.FindAllString(r[0], -1), size: len(holes.ReplaceAllString(r[0], ""))}
		src, at := "^", 0
		for _, m := range holes.FindAllStringIndex(r[0], -1) {
			src += regexp.QuoteMeta(r[0][at:m[0]])
			if r[0][m[0]+1] == '#' {
				src += `([0-9.,+\x{2212}\x{00b1}]+)`
			} else {
				src += `(.+?)`
			}
			at = m[1]
		}
		p.re = regexp.MustCompile("(?s)" + src + regexp.QuoteMeta(r[0][at:]) + "$")
		t.patterns = append(t.patterns, p)
	}
	sort.SliceStable(t.patterns, func(i, j int) bool { return t.patterns[i].size > t.patterns[j].size })
	return
})

var holes = regexp.MustCompile(`\{#?\d\}`)

var current atomic.Int32 // column of the list: 0 English, 1 Japanese, 2 Chinese

// Set chooses the language.
func Set(code string) {
	for i, l := range Languages {
		if l[0] == code {
			current.Store(int32(i))
			return
		}
	}
	current.Store(0)
}

// T gives a text in the chosen language. What is not on the list stays as it is.
func T(s string) string { return in(s, int(current.Load()), 0) }

func in(s string, lang, depth int) string {
	if lang == 0 || depth > 2 {
		return s
	}
	if r, ok := table().exact[s]; ok {
		return r[lang]
	}
	for _, p := range table().patterns {
		m := p.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		out := p.row[lang]
		for i, slot := range p.slot {
			v := m[i+1]
			if slot[1] != '#' {
				v = in(v, lang, depth+1)
			}
			out = strings.ReplaceAll(out, slot, v)
		}
		return out
	}
	return s
}
