package platform

import (
	"fmt"
	"strings"
)

const (
	modAlt   = 0x1
	modCtrl  = 0x2
	modShift = 0x4
)

// ParseHotkey understands text such as "Ctrl+Shift+F9". Empty means none.
func ParseHotkey(s string) (Hotkey, error) {
	var h Hotkey
	if strings.TrimSpace(s) == "" {
		return h, nil
	}
	for _, p := range strings.Split(s, "+") {
		p = strings.ToUpper(strings.TrimSpace(p))
		switch p {
		case "CTRL", "CONTROL":
			h.Mods |= modCtrl
			continue
		case "SHIFT":
			h.Mods |= modShift
			continue
		case "ALT":
			h.Mods |= modAlt
			continue
		}
		if h.Key != 0 {
			return Hotkey{}, fmt.Errorf("%q has more than one main key", s)
		}
		var n int
		switch {
		case len(p) == 1 && (p[0] >= 'A' && p[0] <= 'Z' || p[0] >= '0' && p[0] <= '9'):
			h.Key = uint32(p[0])
		case len(p) >= 2 && p[0] == 'F' && scan(p[1:], &n) && n >= 1 && n <= 24:
			h.Key = 0x70 + uint32(n-1)
		case p == "INSERT":
			h.Key = 0x2D
		case p == "DELETE":
			h.Key = 0x2E
		case p == "HOME":
			h.Key = 0x24
		case p == "END":
			h.Key = 0x23
		case p == "PAGEUP":
			h.Key = 0x21
		case p == "PAGEDOWN":
			h.Key = 0x22
		case p == "PAUSE":
			h.Key = 0x13
		default:
			return Hotkey{}, fmt.Errorf("%q is not a key this app knows", p)
		}
	}
	if h.Key == 0 {
		return Hotkey{}, fmt.Errorf("%q needs a main key such as F9", s)
	}
	if h.Mods == 0 && (h.Key < 0x70 || h.Key > 0x87) {
		return Hotkey{}, fmt.Errorf("%q would block normal typing; add Ctrl, Alt or Shift", s)
	}
	return h, nil
}

func scan(s string, n *int) bool {
	v := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		v = v*10 + int(c-'0')
	}
	*n = v
	return s != ""
}
