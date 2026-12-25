package monsters

// quests ties quest names that do not mention their monster to it. Only quests
// with a single target are listed. For any other, the player can choose.
var quests = map[string]string{
	"火花四濺的狩獵":            "quematrice",
	"緋紅舞台與尖銳花刺":          "lala-barina",
	"水底的宴會":              "uth-duna",
	"赤誠之心即將爆發？":          "rompopolo",
	"殘酷的閃光":              "rey-dau",
	"沉默、狡猾、暗殺者的旋律":       "nerscylla",
	"灰白王者":               "g-rathalos",
	"冰鎖的試煉":              "jin-dahaad",
	"古都的守衛":              "g-odogaron",
	"藏於虛空的獵人":            "xu-wu",
	"孤獨之影的蒼白夢境":          "g-arkveld",
	"某日悄然降臨的黑炎":          "nu-udra",
	"豐收期的來客":             "yian-kut-ku",
	"縱橫斷崖的凍土之主":          "jin-dahaad",
	"轟天煌雷":               "rey-dau",
	"跨越森林的波浪聲":           "uth-duna",
	"黑炎再次焚燒大地":           "nu-udra",
	"夢醒時分":               "arkveld",
	"瘋狂的影之旋律":            "nerscylla",
	"美麗的玫瑰都有……":          "lala-barina",
	"桃色騷動":               "congalala",
	"沙海綿延起伏":             "balahara",
	"森林的暴徒":              "doshaguma",
	"波衣來襲":               "uth-duna",
	"君臨萬里平沙的閃光":          "rey-dau",
	"舞動的影子":              "nerscylla",
	"赫猿的咆哮":              "ajarakan",
	"匍匐而至的火海":            "nu-udra",
	"怨嘆的白色夜叉":            "g-doshaguma",
	"不滅之王應否存在":           "g-rathalos",
	"吞噬虛無的觸手":            "xu-wu",
	"蛙鳴蛙噪":               "chatacabra",
	"火焰之尾追逐戰":            "quematrice",
	"永世沉睡之花":             "lala-barina",
	"臭事傳千里":              "congalala",
	"沙底之龍焉知大海之廣":         "balahara",
	"毒彩噴發":               "rompopolo",
	"布隨風飛":               "hirabami",
	"大地眾生皆為臣民":           "rathian",
	"怪毒之亂":               "gypceros",
	"消滅煩惱的迦樓羅炎":          "ajarakan",
	"白色闢獸大激戰！":           "g-doshaguma",
	"虛王凱旋":               "g-rathalos",
	"鬼哭白嚎":               "g-odogaron",
	"對立的秩序":              "xu-wu",
	"縱使鎧甲厚如山":            "gravios",
	"普天之下皆為王土":           "rathalos",
	"重量級液膜":              "uth-duna",
	"黃塵萬丈，霸主降臨":          "rey-dau",
	"來自地獄的嘲笑":            "nu-udra",
	"獵人欲赴之地，天降綿綿霜雪":      "jin-dahaad",
	"深淵之霧暗蝕生靈":           "gore-magala",
	"生命之鏈":               "arkveld",
	"The Chains of Life": "arkveld",
	"命の鎖":                "arkveld",
}

// OfQuest returns the monster a quest is about, from its name or, failing
// that, from the list above. Text recognition may get one character wrong.
func OfQuest(title string) *Monster {
	t := []rune(plain(title))
	if len(t) == 0 {
		return nil
	}
	var near string
	for name, id := range quests {
		n := []rune(plain(name))
		if len(n) != len(t) {
			continue
		}
		miss := 0
		for i := range n {
			if n[i] != t[i] {
				miss++
			}
		}
		if miss == 0 {
			return ByID(id)
		}
		if miss == 1 && len(n) >= 4 {
			near = id
		}
	}
	if m := Find(title); m != nil {
		return m
	}
	return ByID(near)
}

// plain leaves out punctuation, which text recognition often misses.
func plain(s string) string {
	out := []rune{}
	for _, r := range Fold(s) {
		switch r {
		case '？', '?', '！', '!', '、', '，', ',', '…', '.', '。', ':', '：':
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
