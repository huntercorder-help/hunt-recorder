package monsters

import "testing"

func TestFind(t *testing.T) {
	for title, want := range map[string]string{
		"歷戰鎖刃龍的調查": "arkveld", "歷戰護鎖刃龍的調查": "g-arkveld", "毒怪鳥 的 調查": "gypceros", "怪鳥的調查": "yian-kut-ku",
		"雌火龍": "rathian", "火龍的狩獵": "rathalos", "護火龍": "g-rathalos", "歷 戰 煌 雷 龍 的 調 查": "rey-dau",
		"Tempered Uth Duna Investigation": "uth-duna", "Arena: Chatacabra": "chatacabra", "チャタカブラ（歴戦の個体）の調査": "chatacabra",
		"歷戰獄焰蛸的調查": "nu-udra", "桃毛獸王": "congalala", "Guardian Arkveld": "g-arkveld", "沙海中的獵影": "", "": "", "歴戦の海竜": "lagiacrus",
		"歷戰王凍峰龍": "jin-dahaad", "巨戰龍討伐": "gogmazios",
	} {
		got := ""
		if m := Find(title); m != nil {
			got = m.ID
		}
		if got != want {
			t.Errorf("%q -> %q, want %q", title, got, want)
		}
	}
}

func TestCorrect(t *testing.T) {
	for _, c := range [][3]string{
		{"歷戰燈雷龍的調查", "zh-Hant", "歷戰煌雷龍的調查"}, {"歷戰鎖刃龍的調查", "zh-Hant", "歷戰鎖刃龍的調查"}, {"沙海中的狼影", "zh-Hant", "沙海中的狼影"},
		{"歷 戰 燈 雷 龍 的調查", "zh-Hant", "歷 戰 煌雷龍 的調查"}, {"Tempered Uth Duma", "en", "Tempered Uth Duna"}, {"歴戦の海竜", "ja", "歴戦の海竜"}, {"", "ja", ""},
		{"走出孤獨重獲皀由", "zh-Hant", "走出孤獨重獲自由"}, {"走出孤獨重獲自由", "zh-Hant", "走出孤獨重獲自由"}, {"東方鐘鳴清凍途寒意轍", "zh-Hant", "東方鐘鳴清，凍途寒意徹"}, {"殘酷的閃光", "zh-Hant", "殘酷的閃光"},
		{"調查鎖刃龍（歷戰個體）", "zh-Hant", "調查鎖刃龍（歷戰個體）"}, {"調耷黑蝕龍", "zh-Hant", "調查黑蝕龍"}, {"調查黑蝕龍", "zh-Hant", "調查黑蝕龍"}, {"調耷鎖刃龍（歴戰個體）", "zh-Hant", "調查鎖刃龍（歷戰個體）"}, {"調查千刃龍(歷載個體)等", "zh-Hant", "調查千刃龍（歷戰個體）等"},
		{"諷查獄焰蟑（歷戰侗體）", "zh-Hant", "調查獄焰鱆（歷戰個體）"}, {"討伐黑蝕龍", "zh-Hant", "討伐黑蝕龍"}, {"歷戰王凍峰龍", "zh-Hant", "歷戰王凍峰龍"}, {"調查鎖刃龍的巢穴", "zh-Hant", "調查鎖刃龍的巢穴"},
		{"Freedom from Solitvde", "en", "Freedom from Solitude"},
	} {
		if got := Correct(c[0], c[1]); got != c[2] {
			t.Errorf("%q -> %q, want %q", c[0], got, c[2])
		}
	}
}
