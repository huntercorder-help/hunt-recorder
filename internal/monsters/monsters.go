// Package monsters lists the large monsters so that a quest name read off the
// screen can be tied to one.
package monsters

import "strings"

// Monster has a name per game language.
type Monster struct {
	ID string `json:"id"`
	En string `json:"en"`
	Tc string `json:"tc"` // Traditional Chinese
	Ja string `json:"ja"`
}

// List holds every large monster known at the time of writing. Names that are
// missing are left empty; new monsters still work, they just are not tagged.
var List = []Monster{
	{"chatacabra", "Chatacabra", "纏蛙", "チャタカブラ"},
	{"quematrice", "Quematrice", "炎尾龍", "ケマトリス"},
	{"lala-barina", "Lala Barina", "刺花蜘蛛", "ラバラ・バリナ"},
	{"congalala", "Congalala", "桃毛獸王", "ババコンガ"},
	{"balahara", "Balahara", "沙海龍", "バーラハーラ"},
	{"doshaguma", "Doshaguma", "闢獸", "ドシャグマ"},
	{"uth-duna", "Uth Duna", "波衣龍", "ウズ・トゥナ"},
	{"rompopolo", "Rompopolo", "沼噴龍", "ププロポル"},
	{"rey-dau", "Rey Dau", "煌雷龍", "レ・ダウ"},
	{"nerscylla", "Nerscylla", "影蜘蛛", "ネルスキュラ"},
	{"hirabami", "Hirabami", "風鋏龍", "ヒラバミ"},
	{"ajarakan", "Ajarakan", "赫猿獸", "アジャラカン"},
	{"nu-udra", "Nu Udra", "獄焰鱆", "ヌ・エグドラ"},
	{"g-doshaguma", "Guardian Doshaguma", "護闢獸", "護竜ドシャグマ"},
	{"g-rathalos", "Guardian Rathalos", "護火龍", "護竜リオレウス"},
	{"jin-dahaad", "Jin Dahaad", "凍峰龍", "ジン・ダハド"},
	{"g-odogaron", "Guardian Ebony Odogaron", "護兇爪龍", "護竜オドガロン亜種"},
	{"xu-wu", "Xu Wu", "暗器鱆", "シーウー"},
	{"g-arkveld", "Guardian Arkveld", "護鎖刃龍", "護竜アルシュベルド"},
	{"g-anjanath", "Guardian Fulgur Anjanath", "護雷顎龍", "護竜アンジャナフ亜種"},
	{"zoh-shia", "Zoh Shia", "白熾龍", "ゾ・シア"},
	{"yian-kut-ku", "Yian Kut-Ku", "怪鳥", "イャンクック"},
	{"gypceros", "Gypceros", "毒怪鳥", "ゲリョス"},
	{"rathian", "Rathian", "雌火龍", "リオレイア"},
	{"rathalos", "Rathalos", "火龍", "リオレウス"},
	{"gravios", "Gravios", "鎧龍", "グラビモス"},
	{"blangonga", "Blangonga", "雪獅子王", "ドドブランゴ"},
	{"gore-magala", "Gore Magala", "黑蝕龍", "ゴア・マガラ"},
	{"arkveld", "Arkveld", "鎖刃龍", "アルシュベルド"},
	{"mizutsune", "Mizutsune", "泡狐龍", "タマミツネ"},
	{"lagiacrus", "Lagiacrus", "海龍", "ラギアクルス"},
	{"seregios", "Seregios", "千刃龍", "セルレギオス"},
	{"omega", "Omega Planetes", "遊星歐米茄", "オメガ・プラネテス"},
	{"gogmazios", "Gogmazios", "巨戟龍", "ゴグマジオス"},
	{"teostra", "Teostra", "炎王龍", "テオ・テスカトル"},
	{"araketa", "Araketa", "", ""},
}

// Find returns the monster named in a quest title, or nil. Longer names win, so
// 護鎖刃龍 is not mistaken for 鎖刃龍, nor 毒怪鳥 for 怪鳥.
func Find(title string) *Monster {
	t := Fold(title)
	if t == "" {
		return nil
	}
	var best *Monster
	bestLen, bestMiss := 0, 1
	for i := range List {
		m := &List[i]
		for _, n := range []string{m.Tc, m.En, m.Ja} {
			f := []rune(Fold(n))
			if len(f) < 2 {
				continue
			}
			_, miss := bestIn([]rune(t), f)
			// Text recognition may get one character of a longer name wrong.
			if miss > 1 || (miss == 1 && len(f) < 3) {
				continue
			}
			if miss < bestMiss || (miss == bestMiss && len(f) > bestLen) || best == nil {
				best, bestLen, bestMiss = m, len(f), miss
			}
		}
	}
	return best
}

// ByID looks a monster up.
func ByID(id string) *Monster {
	for i := range List {
		if List[i].ID == id {
			return &List[i]
		}
	}
	return nil
}

// Correct puts the proper spelling of a monster's name into a title in which
// text recognition got one of its characters wrong.
func Correct(title, language string) string {
	if n := Respell(title); n != "" {
		return n
	}
	m := Find(title)
	if m == nil {
		return title
	}
	name := map[string]string{"zh-Hant": m.Tc, "ja": m.Ja, "en": m.En}[language]
	full := []rune(title)
	var fold []rune
	var from []int // where each folded character came from
	for i, r := range full {
		for _, f := range Fold(string(r)) {
			fold, from = append(fold, f), append(from, i)
		}
	}
	f := []rune(Fold(name))
	if len(f) < 3 {
		return title
	}
	at, miss := bestIn(fold, f)
	if miss != 1 {
		return title
	}
	return string(full[:from[at]]) + name + string(full[from[at+len(f)-1]+1:])
}

// bestIn finds where in hay the needle fits with the fewest wrong characters.
func bestIn(hay, needle []rune) (at, wrong int) {
	best := len(needle)
	end := len(needle) - 1
	for i := 0; i+len(needle) <= len(hay); i++ {
		// The last character says what kind of creature it is (龍, 獸, 鳥 ...), so
		// it has to be right even when another one was misread.
		if hay[i+end] != needle[end] {
			continue
		}
		miss := 0
		for j, r := range needle {
			if hay[i+j] != r {
				if miss++; miss >= best {
					break
				}
			}
		}
		if miss < best {
			at, best = i, miss
		}
	}
	return at, best
}

// same groups characters that text recognition mixes up or that differ only
// between Chinese character sets.
var same = strings.NewReplacer(
	"龙", "龍", "竜", "龍", "獣", "獸", "兽", "獸", "鎖", "鎖", "锁", "鎖", "獄", "獄", "狱", "獄",
	"鳥", "鳥", "鸟", "鳥", "護", "護", "护", "護", "纏", "纏", "缠", "纏", "歴", "歷", "曆", "歷", "历", "歷",
	"戦", "戰", "战", "戰", "鳯", "鳳", "黒", "黑", "猟", "獵", "猎", "獵", "蛸", "鱆", "蟑", "鱆", "獐", "鱆",
	"・", "", "·", "", "‧", "", " ", "", "　", "", "-", "", "’", "", "'", "", "(", "（", ")", "）",
)

// Fold removes spacing and small differences so names can be compared.
func Fold(s string) string { return strings.ToLower(same.Replace(strings.TrimSpace(s))) }
