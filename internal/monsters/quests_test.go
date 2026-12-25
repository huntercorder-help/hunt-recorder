package monsters

import "testing"

func TestOfQuest(t *testing.T) {
	seen := map[string]string{}
	for name, id := range quests {
		if ByID(id) == nil {
			t.Errorf("%s: no monster %q", name, id)
		}
		if o, ok := seen[plain(name)]; ok {
			t.Errorf("%s and %s look the same", name, o)
		}
		seen[plain(name)] = name
		if m := OfQuest(name); m == nil || m.ID != id {
			t.Errorf("%s: got %v, want %s", name, m, id)
		}
	}
	for title, want := range map[string]string{
		"生命之鏈": "arkveld", "生命之 鏈": "arkveld", "生命之鍊": "arkveld", "歷戰鎖刃龍的調查": "arkveld", "歷戰護鎖刃龍的調查": "g-arkveld",
		"赤誠之心即將爆發": "rompopolo", "沙海中的獵影": "", "": "", "狩獵": "",
	} {
		got := ""
		if m := OfQuest(title); m != nil {
			got = m.ID
		}
		if got != want {
			t.Errorf("%q -> %q, want %q", title, got, want)
		}
	}
}
