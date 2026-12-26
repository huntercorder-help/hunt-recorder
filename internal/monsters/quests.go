package monsters

import "strings"

// quests ties quest names that do not mention their monster to it. Only quests
// with a single target are listed. For any other, the player can choose.
var quests = map[string]string{
	"火花四濺的狩獵":                           "quematrice",
	"緋紅舞台與尖銳花刺":                         "lala-barina",
	"水底的宴會":                             "uth-duna",
	"赤誠之心即將爆發？":                         "rompopolo",
	"殘酷的閃光":                             "rey-dau",
	"沉默、狡猾、暗殺者的旋律":                      "nerscylla",
	"灰白王者":                              "g-rathalos",
	"冰鎖的試煉":                             "jin-dahaad",
	"古都的守衛":                             "g-odogaron",
	"藏於虛空的獵人":                           "xu-wu",
	"孤獨之影的蒼白夢境":                         "g-arkveld",
	"某日悄然降臨的黑炎":                         "nu-udra",
	"豐收期的來客":                            "yian-kut-ku",
	"縱橫斷崖的凍土之主":                         "jin-dahaad",
	"轟天煌雷":                              "rey-dau",
	"跨越森林的波浪聲":                          "uth-duna",
	"黑炎再次焚燒大地":                          "nu-udra",
	"夢醒時分":                              "arkveld",
	"瘋狂的影之旋律":                           "nerscylla",
	"美麗的玫瑰都有……":                         "lala-barina",
	"桃色騷動":                              "congalala",
	"沙海綿延起伏":                            "balahara",
	"森林的暴徒":                             "doshaguma",
	"波衣來襲":                              "uth-duna",
	"君臨萬里平沙的閃光":                         "rey-dau",
	"舞動的影子":                             "nerscylla",
	"赫猿的咆哮":                             "ajarakan",
	"匍匐而至的火海":                           "nu-udra",
	"怨嘆的白色夜叉":                           "g-doshaguma",
	"不滅之王應否存在":                          "g-rathalos",
	"吞噬虛無的觸手":                           "xu-wu",
	"蛙鳴蛙噪":                              "chatacabra",
	"火焰之尾追逐戰":                           "quematrice",
	"永世沉睡之花":                            "lala-barina",
	"臭事傳千里":                             "congalala",
	"沙底之龍焉知大海之廣":                        "balahara",
	"毒彩噴發":                              "rompopolo",
	"布隨風飛":                              "hirabami",
	"大地眾生皆為臣民":                          "rathian",
	"怪毒之亂":                              "gypceros",
	"消滅煩惱的迦樓羅炎":                         "ajarakan",
	"白色闢獸大激戰！":                          "g-doshaguma",
	"虛王凱旋":                              "g-rathalos",
	"鬼哭白嚎":                              "g-odogaron",
	"對立的秩序":                             "xu-wu",
	"縱使鎧甲厚如山":                           "gravios",
	"普天之下皆為王土":                          "rathalos",
	"重量級液膜":                             "uth-duna",
	"黃塵萬丈，霸主降臨":                         "rey-dau",
	"來自地獄的嘲笑":                           "nu-udra",
	"獵人欲赴之地，天降綿綿霜雪":                     "jin-dahaad",
	"深淵之霧暗蝕生靈":                          "gore-magala",
	"生命之鏈":                              "arkveld",
	"火花散る狩猟":                            "quematrice",
	"赤い舞台と花の刺":                          "lala-barina",
	"水底の宴":                              "uth-duna",
	"熱き心は爆発寸前？":                         "rompopolo",
	"慈悲無き閃光":                            "rey-dau",
	"沈黙、狡猾、暗殺者の調べ":                      "nerscylla",
	"不穏の開闢":                             "g-doshaguma",
	"白き王者":                              "g-rathalos",
	"氷鎖の試練":                             "jin-dahaad",
	"古都の番人":                             "g-odogaron",
	"狩人は虚空に潜む":                          "xu-wu",
	"孤独な影の白い夢":                          "g-arkveld",
	"黒炎はある日静かに訪れる":                      "nu-udra",
	"豊穣に集う者たち":                          "yian-kut-ku",
	"断崖断絶を往くは凍土の主":                      "jin-dahaad",
	"轟くは煌雷":                             "rey-dau",
	"波音は森を越えて":                          "uth-duna",
	"黒炎は再び地を焦がす":                        "nu-udra",
	"夢から覚めて":                            "arkveld",
	"狂おしきは影の調べ":                         "nerscylla",
	"綺麗な花には…":                           "lala-barina",
	"桃色騒動":                              "congalala",
	"砂海のうねり":                            "balahara",
	"森の、無法者":                            "doshaguma",
	"襲い来る波衣":                            "uth-duna",
	"平沙万里を統べる閃":                         "rey-dau",
	"影は踊る":                              "nerscylla",
	"ひらりひらりと飛来して":                       "hirabami",
	"赫猿の咆哮":                             "ajarakan",
	"這いずる焔":                             "nu-udra",
	"嘆きの白夜叉":                            "g-doshaguma",
	"滅せぬ王のあるべきか":                        "g-rathalos",
	"虚ろ喰らう腕":                            "xu-wu",
	"追って追われて炎の尾":                        "quematrice",
	"永遠の眠りを誘う花よ":                        "lala-barina",
	"屁を放って尻を振る":                         "congalala",
	"砂の竜、大海を知らず":                        "balahara",
	"噴き出す毒彩":                            "rompopolo",
	"影蜘蛛の狩り場":                           "nerscylla",
	"一反風靡":                              "hirabami",
	"あまねく大地女王を擁し":                       "rathian",
	"怪毒ぞめき":                             "gypceros",
	"闢獣の狩猟":                             "doshaguma",
	"煩悶滅す迦楼羅炎":                          "ajarakan",
	"白き闢獣大立廻り！":                         "g-doshaguma",
	"虚王の凱旋":                             "g-rathalos",
	"鬼哭白啾":                              "g-odogaron",
	"相反する秩序":                            "xu-wu",
	"斯く山高く鎧えども":                         "gravios",
	"雪獅子遊山":                             "blangonga",
	"あまねく天は王者の下に":                       "rathalos",
	"そのヴェール、重量級につき":                     "uth-duna",
	"黄塵万丈、主来たりなば":                       "rey-dau",
	"奈落の嗤笑":                             "nu-udra",
	"狩人の渡りせむ地に霜降らば":                     "jin-dahaad",
	"深淵の霧、昏く生を蝕む":                       "gore-magala",
	"Hot on Their Tails":                "quematrice",
	"A Stage of Rose and Thorn":         "lala-barina",
	"A Feast in the Deep":               "uth-duna",
	"A Fuse Ignited":                    "rompopolo",
	"A Merciless Glare":                 "rey-dau",
	"The Quiet, Cunning Assassin":       "nerscylla",
	"Fight or Flight":                   "hirabami",
	"An Ominous Encounter":              "g-doshaguma",
	"The Ashen King":                    "g-rathalos",
	"The Rimechain Trial":               "jin-dahaad",
	"Watcher of the Ancient Capital":    "g-odogaron",
	"A Hunter in the Void":              "xu-wu",
	"The Pale Dream of a Lone Shadow":   "g-arkveld",
	"The Black Flame Quietly Manifests": "nu-udra",
	"Pinnacle of the Pack":              "doshaguma",
	"Lured by Abundance":                "yian-kut-ku",
	"Frozen Lord on the Precipice":      "jin-dahaad",
	"Tide Overtaking Timber":            "uth-duna",
	"Scorching the Earth Once More":     "nu-udra",
	"Awaking From a Dream":              "arkveld",
	"Investigating the Frenzied Shadow": "nerscylla",
	"Fire Starter":                      "quematrice",
	"Every Rose...":                     "lala-barina",
	"Tussle in Pink":                    "congalala",
	"Sand Sea Surges":                   "balahara",
	"Forest Outlaw":                     "doshaguma",
	"Veiled by the Tide":                "uth-duna",
	"Oilwell Basin Blast":               "rompopolo",
	"Sultan of the Sand":                "rey-dau",
	"Dance of Shadows":                  "nerscylla",
	"Fleet Flight":                      "hirabami",
	"Scorching Simian":                  "ajarakan",
	"Creeping Flames":                   "nu-udra",
	"Pallid Beast's Lament":             "g-doshaguma",
	"His Eternal Reign":                 "g-rathalos",
	"Red Eyes in the Night":             "g-odogaron",
	"Consumer of Void":                  "xu-wu",
	"A Futile Fight":                    "chatacabra",
	"The Pursued and the Pursuer":       "quematrice",
	"Flower of Eternal Rest":            "lala-barina",
	"Flippant Flatulence":               "congalala",
	"The Desert Knows Not the Sea":      "balahara",
	"Profusion of Poison":               "rompopolo",
	"Fleeting Victory":                  "hirabami",
	"All Hail the Queen":                "rathian",
	"Mysterious Poison":                 "gypceros",
	"Annihilating Anguish":              "ajarakan",
	"The King's Triumphant Return":      "g-rathalos",
	"White Wails":                       "g-odogaron",
	"Opposition":                        "xu-wu",
	"Armor Like a Mountain":             "gravios",
	"King of the Skies":                 "rathalos",
	"One Thick Veil!":                   "uth-duna",
	"When the Dust Settles...":          "rey-dau",
	"Sinister Sneer":                    "nu-udra",
	"When Frost Falls":                  "jin-dahaad",
	"Misty Depths":                      "gore-magala",
	"The Chains of Life":                "arkveld",
	"命の鎖":                               "arkveld",
}

// OfQuest returns the monster a quest is about, from its name or, failing
// that, from the lists of quests.
func OfQuest(title string) *Monster {
	if id, ok := lookUp(archQuests, title); ok {
		return ByID(id)
	}
	if id, ok := exact(quests, title); ok {
		return ByID(id)
	}
	if m := Find(title); m != nil {
		return m
	}
	id, _ := lookUp(quests, title)
	return ByID(id)
}

func exact(list map[string]string, title string) (string, bool) {
	t := plain(title)
	for name, id := range list {
		if t != "" && plain(name) == t {
			return id, true
		}
	}
	return "", false
}

// lookUp finds a quest in a list. Text recognition may get one character wrong.
func lookUp(list map[string]string, title string) (string, bool) {
	if id, ok := exact(list, title); ok {
		return id, true
	}
	t := []rune(plain(title))
	for name, id := range list {
		n := []rune(plain(name))
		if len(n) != len(t) || len(n) < 4 {
			continue
		}
		miss := 0
		for i := range n {
			if n[i] != t[i] {
				miss++
			}
		}
		if miss == 1 {
			return id, true
		}
	}
	return "", false
}

// Official gives the proper name of a known quest for a title in which text
// recognition got exactly one character wrong, and "" for any other title.
func Official(title string) string {
	t, found := []rune(plain(title)), ""
	if len(t) < 5 {
		return ""
	}
	for _, list := range []map[string]string{quests, archQuests} {
		for name := range list {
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
			if miss == 0 || miss == 1 && found != "" && plain(found) != plain(name) {
				return "" // right as it is, or it could be either of two
			}
			if miss == 1 {
				found = name
			}
		}
	}
	return found
}

// Respell corrects what text recognition commonly gets wrong in a quest name.
// It returns "" if there is nothing to correct.
func Respell(title string) string {
	if n := Official(title); n != "" {
		return n
	}
	return investigation(title)
}

// investigation corrects the name of an investigation in Traditional Chinese.
// Those are made of parts: 調查鎖刃龍（歷戰個體）等.
func investigation(title string) string {
	r := []rune(strings.ReplaceAll(title, " ", ""))
	m := Find(title)
	if m == nil || len(r) < 4 || r[0] != '調' && r[1] != '查' {
		return ""
	}
	name := []rune(m.Tc)
	if len(name) < 2 || len(r) < 2+len(name) {
		return ""
	}
	if at, miss := bestIn([]rune(Fold(string(r[2:]))), []rune(Fold(m.Tc))); at != 0 || miss > 1 {
		return "" // the monster has to come right after it
	}
	rest, out := string(r[2+len(name):]), "調查"+m.Tc
	hits := 0
	for _, c := range "歷戰個體" {
		if strings.ContainsRune(Fold(rest), c) {
			hits++
		}
	}
	switch {
	case hits >= 2:
		out += "（歷戰個體）"
		if strings.HasSuffix(rest, "等") {
			out += "等"
		}
	case rest == "等":
		out += rest
	case rest != "":
		return "" // something else follows, so leave it alone
	}
	if out == title {
		return ""
	}
	return out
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
