import { langNow, locale, tr } from "./i18n";
import type { Hunt, Monster, Quest, Session, State } from "./types";

const p2 = (n: number) => String(Math.floor(n)).padStart(2, "0");

/** A clear time the way the game writes it: 08'27"05 */
export const clearText = (ms: number) => `${p2(ms / 60000)}'${p2((ms / 1000) % 60)}"${p2((ms / 10) % 100)}`;

/** A position in a recording: 1:02:03 */
export function posText(s: number, tenths = false) {
  s = Math.max(0, s);
  const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, x = Math.floor(s % 60);
  const t = tenths ? "." + Math.floor((s * 10) % 10) : "";
  return (h ? h + ":" + p2(m) : m) + ":" + p2(x) + t;
}

export function lengthText(s: number) {
  const m = Math.round(s / 60);
  if (s < 90) return Math.round(s) + " s";
  if (m < 60) return m + " min";
  return Math.floor(m / 60) + " h" + (m % 60 ? " " + (m % 60) + " min" : "");
}

/** A difference between two clear times: +8.21 s */
export function gapText(ms: number) {
  const a = Math.abs(ms) / 1000, sign = ms > 0 ? "+" : ms < 0 ? "\u2212" : "\u00b1";
  if (a >= 60) return `${sign}${Math.floor(a / 60)} min ${(a % 60).toFixed(2)} s`;
  return `${sign}${a.toFixed(2)} s`;
}

export function sizeText(b: number) {
  if (b >= 1e12) return (b / 1e12).toFixed(1) + " TB";
  if (b >= 1e10) return Math.round(b / 1e9) + " GB";
  if (b >= 1e9) return (b / 1e9).toFixed(1) + " GB";
  return Math.max(1, Math.round(b / 1e6)) + " MB";
}

export const dayText = (d: Date) => {
  const now = new Date(), a = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime(), b = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const n = Math.round((b - a) / 864e5);
  if (n === 0) return tr("Today");
  if (n === 1) return tr("Yesterday");
  return d.toLocaleDateString(locale(), { weekday: "short", day: "numeric", month: "short", ...(d.getFullYear() !== now.getFullYear() ? { year: "numeric" } : {}) });
};
/** The same inside a sentence: "today", but still "Mon 14 Dec". */
export const dayIn = (d: Date) => dayText(d).replace(/^(Today|Yesterday)$/, (t) => t.toLowerCase());
export const timeText = (d: Date) => d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

export const count = (n: number, one: string, many = one + "s") => `${n} ${n === 1 ? one : many}`;

export const WEAPONS: [string, string, string, string][] = [
  ["gs", "Great sword", "大劍", "大剣"], ["ls", "Long sword", "太刀", "太刀"], ["sns", "Sword and shield", "單手劍", "片手剣"], ["db", "Dual blades", "雙劍", "双剣"],
  ["hm", "Hammer", "大錘", "ハンマー"], ["hh", "Hunting horn", "狩獵笛", "狩猟笛"], ["la", "Lance", "長槍", "ランス"], ["gl", "Gunlance", "銃槍", "ガンランス"],
  ["sa", "Switch axe", "斬擊斧", "スラッシュアックス"], ["cb", "Charge blade", "充能斧", "チャージアックス"], ["ig", "Insect glaive", "操蟲棍", "操虫棍"],
  ["lbg", "Light bowgun", "輕弩槍", "ライトボウガン"], ["hbg", "Heavy bowgun", "重弩槍", "ヘビィボウガン"], ["bow", "Bow", "弓", "弓"],
];
/** Column of a weapon's name: English, Chinese, Japanese. */
export const weaponName = (id?: string) => WEAPONS.find((w) => w[0] === id)?.[[1, 3, 2][langNow()]] ?? "";

/** For lists: the name in the app's language and, if it differs, in the game's. */
export function weaponLabel(st: State, id: string) {
  const w = WEAPONS.find((x) => x[0] === id), l = st.settings.language, own = weaponName(id);
  const game = w ? w[l.startsWith("ja") ? 3 : l.startsWith("zh") ? 2 : 1] : "";
  return game && game !== own ? `${own} ${game}` : own;
}

export const questOf = (st: State, h: Hunt): Quest | undefined => st.quests.find((q) => q.id === h.quest);

/** A monster in the language the app is shown in. */
export const beastName = (m: Monster) => [m.en, m.ja, m.tc][langNow()] || m.en || m.tc;

/** The monster a hunt is about, or "". */
export function monsterName(st: State, h: Hunt): string {
  const id = questOf(st, h)?.monster;
  if (!id) return "";
  const m = st.monsters.find((x) => x.id === id);
  return m ? beastName(m) : id;
}

/** The monster with its strength, the way players say it: Arch-tempered Rey Dau, 歷戰王煌雷龍. */
export function beastText(st: State, h: Hunt): string {
  const m = monsterName(st, h), r = questOf(st, h)?.rank;
  if (!r) return m;
  const word = { tempered: ["Tempered", "歴戦", "歷戰"], arch: ["Arch-tempered", "歴戦王", "歷戰王"] }[r][langNow()];
  return m ? (langNow() ? word + m : `${word} ${m}`) : word;
}

/** The level of a quest: what the player entered, or what was read from the screen. */
export function starsOf(st: State, h: Hunt): number {
  const q = questOf(st, h);
  return (q?.named && q.stars) || h.stars || q?.stars || 0;
}

/** The monster, unless the quest is named after it anyway. */
export function otherMonster(st: State, h: Hunt): string {
  const m = monsterName(st, h), r = questOf(st, h)?.rank, q = questName(st, h);
  return (!m || q.includes(m)) && (!r || (r === "arch" ? /[歷歴][戰戦]王|arch.?tempered/i : /[歷歴][戰戦]|tempered/i).test(q)) ? "" : beastText(st, h);
}

/** Roughly how wide a text is, in letters as wide as they are high. */
const ems = (t: string) => [...t].reduce((n, c) => n + (c > "\u2e80" ? 1 : 0.56), 0);

/** What fits inside a block on the timeline: monster, level and clear time, or less. */
export function blockText(st: State, h: Hunt, width: number, size: number, tall = false): string[] {
  if (h.outcome !== "clear" && h.guessed) return [];
  const t = h.clearMs ? clearText(h.clearMs) : "", room = (width - 14) / size, level = starsOf(st, h), short = monsterName(st, h), full = short && beastText(st, h);
  if (h.outcome === "failed") {
    const name = questOf(st, h)?.name || h.readName;
    if (name) {
      const label = level ? `${name} ★${level}` : name;
      if (room >= ems(label)) return [label, ""];
      if (room >= ems(name)) return [name, ""];
    }
  }
  // Players shorten arch-tempered to AT.
  const at = questOf(st, h)?.rank === "arch" && !langNow() && short ? `AT ${short}` : "";
  const names = [full, at, ...(at ? [] : [short])].flatMap((m) => (m && level ? [`${m} \u2605${level}`] : [])).concat([full, at, short]).filter(Boolean);
  for (const m of names) {
    if (t && room >= ems(m) + ems(t) + 0.8) return [m, t];
    if (t && tall && room >= Math.max(ems(m), ems(t))) return [m, t];
    if (!t && room >= ems(m)) return [m, ""];
  }
  return t && room >= ems(t) ? ["", t] : [];
}

/** What to call a hunt when space is short. */
export function questName(st: State, h: Hunt) {
  const q = questOf(st, h);
  if (q?.name) return q.name;
  if (h.readName) return h.readName;
  return tr(h.quest || h.outcome === "clear" ? "Unnamed quest" : "Unknown quest");
}

/** Why a version the player asked for is not installed yet, and what to do about it. */
export const waitText = (u: State["update"]) => (u.wait === "build"
  ? `Version ${u.version} has just been published and is still being prepared. It installs by itself in a few minutes. You can close this window or keep using the app.`
  : `Version ${u.version} is ready. It installs by itself after you close the game and the app has finished its work.`);

export type Ref = { s: Session; h: Hunt };

/** Every clear of the same quest with the same weapon, oldest first. */
export function clearsLike(st: State, h: Hunt): Ref[] {
  if (!h.quest) return [];
  return allHunts(st).filter((r) => r.h.outcome === "clear" && r.h.quest === h.quest && (r.h.weapon || "") === (h.weapon || "") && !!r.h.clearMs);
}

export function allHunts(st: State): Ref[] {
  const out: Ref[] = [];
  for (const s of st.sessions) for (const h of s.hunts) out.push({ s, h });
  return out.sort((a, b) => when(a) - when(b));
}
export const when = (r: Ref) => new Date(r.s.began).getTime() + r.h.start * 1000;

/** The ids of every hunt that is a current personal best. */
export function bestIds(st: State): Set<string> {
  const best = new Map<string, Ref>();
  for (const r of allHunts(st)) {
    if (r.h.outcome !== "clear" || !r.h.quest || !r.h.clearMs) continue;
    const k = r.h.quest + "|" + (r.h.weapon || ""), b = best.get(k);
    if (!b || r.h.clearMs < b.h.clearMs!) best.set(k, r);
  }
  return new Set([...best.values()].map((r) => r.h.id));
}

/** The recorder also creates two system labels when a hunt is saved. */
export function bookmarkLabel(label: string) {
  return label === "Save this hunt" || label === "Saved as a video" ? tr(label) : label;
}
