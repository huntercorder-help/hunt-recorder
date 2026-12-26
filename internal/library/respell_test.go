package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRespell(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	const wrong, right = "走出孤獨重獲皀由", "走出孤獨重獲自由"
	WriteJSON(filepath.Join(data, "quests.json"), []Quest{{ID: "a", Name: wrong, Stars: 10}, {ID: "b", Name: "走出孤獨重獲我由", Named: true}, {ID: "c", Name: wrong, Named: true, Stars: 9}})
	os.MkdirAll(filepath.Join(root, "x"), 0o755)
	WriteJSON(filepath.Join(root, "x", "session.json"), Session{ID: "x", Hunts: []Hunt{{ID: "h", ReadName: wrong, Quest: "a"}}})
	for range 2 { // and it stays that way
		s, err := Open(root, nil, data)
		if err != nil {
			t.Fatal(err)
		}
		q, x := s.Quests(), s.All()
		if q[0].Name != right || q[1].Name != "走出孤獨重獲我由" || len(x) != 1 || q[2].Name != right && x[0].Hunts[0].ReadName != right {
			t.Errorf("%+v %+v", q, x)
		}
	}
}
