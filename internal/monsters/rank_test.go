package monsters

import "testing"

func TestRank(t *testing.T) {
	for _, c := range [][3]string{
		{"調查鎖刃龍（歷戰個體）", Tempered, "arkveld"}, {"歷戰鎖刃龍的調查", Tempered, "arkveld"}, {"調查黑蝕龍", "", "gore-magala"},
		{"沉默的閃光", Arch, "rey-dau"}, {"殘酷的閃光", "", "rey-dau"}, {"東方鐘鳴清 凍途寒意徹", Arch, "jin-dahaad"}, {"睥睨沙之古城者", Arch, "rey-dau"},
		{"歷戰王凍峰龍", Arch, "jin-dahaad"}, {"歴戦王レ・ダウの狩猟", Arch, "rey-dau"}, {"解除束縛的鎖刃龍", Arch, "arkveld"}, {"生命之鏈", "", "arkveld"},
		{"Freedom from Solitude", Arch, "arkveld"}, {"Arch-Tempered Rey Dau", Arch, "rey-dau"}, {"Tempered Gravios", Tempered, "gravios"}, {"英雄之證", Arch, ""}, {"", "", ""},
	} {
		id := ""
		if m := OfQuest(c[0]); m != nil {
			id = m.ID
		}
		if r := RankOf(c[0]); r != c[1] || id != c[2] {
			t.Errorf("%q: %q %q, want %q %q", c[0], r, id, c[1], c[2])
		}
	}
}
