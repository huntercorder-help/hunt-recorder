package games

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIdentify(t *testing.T) {
	steam, other := filepath.Join(t.TempDir(), "Steam"), filepath.Join(t.TempDir(), "SteamLibrary")
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\""+steam+"\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\""+other+"\"\n\t}\n}\n")
	manifest := func(root, app, name string) {
		write(t, filepath.Join(root, "steamapps", "appmanifest_"+app+".acf"), "\"AppState\"\n{\n\t\"appid\"\t\t\""+app+"\"\n\t\"name\"\t\t\""+name+"\"\n\t\"UserConfig\"\n\t{\n\t\t\"name\"\t\t\"nope\"\n\t}\n}\n")
	}
	manifest(other, "9999999", "Monster Hunter Wilds: Ascendance Beta test 2")
	manifest(steam, "570", "Dota 2")
	for _, c := range []struct{ exe, app, steam, id, name string }{
		{"MonsterHunterWilds.exe", "2246340", steam, "wilds", "Monster Hunter Wilds"},
		{"MonsterHunterWilds.exe", "3065170", "", "ascendance-beta", "Ascendance Beta"},
		{"MonsterHunterWilds.exe", "4379380", "", "wilds-demo", "Wilds Prologue Demo"},
		{"MonsterHunterWilds.exe", "9999999", steam, "ascendance-beta", "Monster Hunter Wilds: Ascendance Beta test 2"},
		{"MonsterHunterWilds.exe", "570", steam, "wilds", "Monster Hunter Wilds"}, // another game is open too
		{"MonsterHunterWilds.exe", "", "", "wilds", "Monster Hunter Wilds"},
		{"MonsterHunterWildsBeta.exe", "", "", "ascendance-beta", "Ascendance Beta"},
		{"Other.exe", "2246340", steam, "custom", "Other"},
	} {
		if m := Identify(c.exe, c.app, c.steam); m.ID != c.id || m.Name != c.name {
			t.Errorf("%s with app %q: got %+v", c.exe, c.app, m)
		}
	}
}

func TestCandidate(t *testing.T) {
	for exe, want := range map[string]bool{
		"MonsterHunterWilds.exe": true, "monsterhunterwilds.exe": true, "MonsterHunterWildsBeta.exe": true,
		"MonsterHunterWildsBenchmark.exe": false, "MonsterHunterWildsCrashReport.exe": false,
		"steam.exe": false, "MonsterHunterWorld.exe": false, "MyGame.exe": true,
	} {
		if got := Candidate(exe, []string{" mygame.EXE "}); got != want {
			t.Errorf("%s: %v", exe, got)
		}
	}
}
