// Package games recognises the games worth recording from the name of a running
// program and from what Steam says is running. The game itself is not touched.
package games

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Match says which game a program belongs to.
type Match struct {
	ID   string // stable id: wilds, ascendance-beta, wilds-demo, custom
	Name string // what to show
	App  string // Steam app id when known
}

// Steam apps. The Ascendance beta runs under the same MonsterHunterWilds.exe
// name as the full game, so the program name alone cannot tell them apart.
var apps = map[string]Match{
	"2246340": {ID: "wilds", Name: "Monster Hunter Wilds"},
	"3065170": {ID: "ascendance-beta", Name: "Ascendance Beta"},
	"4379380": {ID: "wilds-demo", Name: "Wilds Prologue Demo"},
}

// Known lists the Steam ids above.
func Known() (ids []string) {
	for id := range apps {
		ids = append(ids, id)
	}
	return
}

var (
	exeRe  = regexp.MustCompile(`(?i)^monsterhunterwilds[^\\/]*\.exe$`)
	skipRe = regexp.MustCompile(`(?i)(crash|report|benchmark|setup|install|launcher)`)
)

// Candidate is a cheap first check on the file name alone.
func Candidate(exe string, extra []string) bool {
	if exeRe.MatchString(exe) && !skipRe.MatchString(exe) {
		return true
	}
	for _, e := range extra {
		if e = strings.TrimSpace(e); e != "" && strings.EqualFold(exe, e) {
			return true
		}
	}
	return false
}

// Identify names the game that a candidate program belongs to. app is the id of
// the game Steam says is running, and steam is the folder Steam is installed
// in; either may be empty.
func Identify(exe, app, steam string) Match {
	if !strings.HasPrefix(strings.ToLower(exe), "monsterhunterwilds") {
		return Match{ID: "custom", Name: strings.TrimSuffix(exe, filepath.Ext(exe))}
	}
	if m, ok := apps[app]; ok {
		m.App = app
		return m
	}
	// A later beta test may have a new id. Its name in Steam's install records
	// says what it is; any other game that happens to be running does not count.
	if name := appName(steam, app); strings.Contains(strings.ToLower(name), "monster hunter wilds") {
		m := guess(name)
		m.App, m.Name = app, name
		return m
	}
	return guess(exe)
}

func guess(name string) Match {
	s := strings.ToLower(name)
	switch {
	case strings.Contains(s, "beta") || strings.Contains(s, "ascendance"):
		return Match{ID: "ascendance-beta", Name: "Ascendance Beta"}
	case strings.Contains(s, "demo"):
		return Match{ID: "wilds-demo", Name: "Wilds Prologue Demo"}
	}
	return Match{ID: "wilds", Name: "Monster Hunter Wilds"}
}

var kvRe = regexp.MustCompile(`(?m)^\s*"([^"]+)"\s+"([^"]*)"`)

// appName looks up what Steam calls an app in Steam's own install records.
func appName(steam, app string) string {
	if steam == "" || app == "" {
		return ""
	}
	dirs := []string{steam}
	if b, err := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range kvRe.FindAllStringSubmatch(string(b), -1) {
			if strings.EqualFold(m[1], "path") {
				dirs = append(dirs, strings.ReplaceAll(m[2], `\\`, `\`))
			}
		}
	}
	for _, d := range dirs {
		b, err := os.ReadFile(filepath.Join(d, "steamapps", "appmanifest_"+app+".acf"))
		if err != nil {
			continue
		}
		for _, m := range kvRe.FindAllStringSubmatch(string(b), -1) {
			if strings.EqualFold(m[1], "name") {
				return m[2]
			}
		}
	}
	return ""
}
