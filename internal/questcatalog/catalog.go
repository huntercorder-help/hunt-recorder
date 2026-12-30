// Package questcatalog matches offline challenge selections to recorded quest titles.
package questcatalog

import (
	_ "embed"
	"encoding/json"
	"strings"
	"unicode"

	"huntrecorder/internal/monsters"
)

//go:embed quests.json
var data []byte

type entry struct {
	ID    string
	Names [3]string
	Stars int
}

var entries = func() map[string]entry {
	var rows []entry
	if err := json.Unmarshal(data, &rows); err != nil {
		panic(err)
	}
	entries := make(map[string]entry, len(rows))
	for _, row := range rows {
		entries[row.ID] = row
	}
	return entries
}()

func titleKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, monsters.Fold(s))
}

// Matcher returns nil for a recorder-local quest ID or the all-quests selection.
func Matcher(id string) func(string, int) bool {
	if title, custom := strings.CutPrefix(id, "title:"); custom {
		key := titleKey(title)
		return func(name string, _ int) bool { return key != "" && titleKey(name) == key }
	}
	row, ok := entries[id]
	if !ok {
		return nil
	}
	names := map[string]bool{}
	for _, name := range row.Names {
		names[titleKey(name)] = true
	}
	return func(name string, stars int) bool {
		return (stars == 0 || row.Stars == stars) && names[titleKey(name)]
	}
}
