package monsters

import "strings"

// How strong the monster of a quest is. "" means an ordinary one.
const (
	Tempered = "tempered"
	Arch     = "arch"
)

// archQuests lists the quests against an arch-tempered monster. Their names do
// not say so. One against several monsters has no single one to show.
var archQuests = map[string]string{
	"沉默的閃光":        "rey-dau",
	"閃爍風暴呼嘯肆虐":     "rey-dau",
	"睥睨沙之古城者":      "rey-dau",
	"漣漪滌古都，眠者愛不息":  "uth-duna",
	"叢雨濡濕震怒鳴啼":     "uth-duna",
	"死亡之河看守者奉告":    "uth-duna",
	"昏暗的漁火啊，遭受詛咒吧": "nu-udra",
	"焚燒墮落黑岸地獄":     "nu-udra",
	"黑色搖籃中的吾兒":     "nu-udra",
	"猶大環的心臟":       "jin-dahaad",
	"寒氣刺骨安眠之鄉":     "jin-dahaad",
	"東方鐘鳴清，凍途寒意徹":  "jin-dahaad",
	"走出孤獨重獲自由":     "arkveld",
	"解除束縛的鎖刃龍":     "arkveld",
	"英雄之證":         "",

	"無言の閃耀":         "rey-dau",
	"吹き荒べ、閃煌の嵐":     "rey-dau",
	"楼蘭の睥睨者":        "rey-dau",
	"漣の古き都に眠れば愛し":   "uth-duna",
	"啼き濡れろ、怒りの叢雨":   "uth-duna",
	"トゥオネラの番人より告ぐ":  "uth-duna",
	"闇き漁火よ、呪われてあれ":  "nu-udra",
	"焼け落ちろ、黒岸の奈利":   "nu-udra",
	"黒き揺り篭の吾子":      "nu-udra",
	"ジュデッカの心臓":      "jin-dahaad",
	"凍え知れ、安寧の睡郷":    "jin-dahaad",
	"東方の鐘冴ゆ道は凍えけり":  "jin-dahaad",
	"孤独から出でし君という自由": "arkveld",
	"生き誇れ、野生の仔":     "arkveld",
	"解鎖のアルシュベルド":    "arkveld",
	"英雄の証":          "",

	"A Silent Flash":               "rey-dau",
	"Ruler of the Desert Kingdom":  "rey-dau",
	"Summons from the Land Beyond": "uth-duna",
	"Scion of the Dark Cradle":     "nu-udra",
	"Heart of Judecca":             "jin-dahaad",
	"Frozen Knells of the East":    "jin-dahaad",
	"Freedom from Solitude":        "arkveld",
	"Proof of a Hero":              "",
}

// RankOf tells from a quest's name how strong its monster is.
func RankOf(title string) string {
	if _, ok := lookUp(archQuests, title); ok {
		return Arch
	}
	t := Fold(title)
	switch {
	case strings.Contains(t, "歷戰王"), strings.Contains(t, "archtempered"):
		return Arch
	case strings.Contains(t, "歷戰"), strings.Contains(t, "tempered"):
		return Tempered
	}
	return ""
}
