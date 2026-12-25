import rows from "../../internal/i18n/strings.json";

/** The same list and the same rules as internal/i18n in the program itself. */
type Row = [string, string, string];
const HOLE = /\{#?\d\}/g;
const exact = new Map<string, Row>(), patterns: { re: RegExp; slot: string[]; row: Row; size: number }[] = [];
for (const r of rows as Row[]) {
  const slot = r[0].match(HOLE);
  if (!slot) { exact.set(r[0], r); continue; }
  const lit = r[0].split(HOLE).map((x) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  patterns.push({ slot, row: r, size: r[0].replace(HOLE, "").length, re: new RegExp("^" + lit.map((x, i) => x + (i < slot.length ? (slot[i][1] === "#" ? "([0-9.,+\u2212\u00b1]+)" : "(.+?)") : "")).join("") + "$", "s") });
}
patterns.sort((a, b) => b.size - a.size);

let lang = 0;
let cache = new Map<string, string>();
export const locale = () => ["en-GB", "ja-JP", "zh-Hant-TW"][lang];
export function setLang(code: string) {
  const n = Math.max(0, ["en", "ja", "zh-Hant"].indexOf(code));
  if (n !== lang) { lang = n; cache = new Map(); }
  document.documentElement.lang = code || "en";
}
export const langNow = () => lang;

/** Texts that are on no list, for the tests. */
export const missing = new Set<string>();

export function tr(s: string, depth = 0): string {
  if (!lang || depth > 2 || !/[A-Za-z]/.test(s)) return s;
  const known = cache.get(s);
  if (known !== undefined) return known;
  // The space around a text belongs to the layout, not to the text.
  const text = s.replace(/\s+/g, " ").trim();
  let out = exact.get(text)?.[lang];
  if (out === undefined) for (const p of patterns) {
    const m = p.re.exec(text);
    if (!m) continue;
    out = p.row[lang].replace(HOLE, (h) => { const v = m[p.slot.indexOf(h) + 1]; return h[1] === "#" ? v : tr(v, depth + 1); });
    break;
  }
  if (out === undefined) { if (!depth && /[A-Za-z]{2}/.test(text)) missing.add(text); out = s; }
  else out = s.match(/^\s*/)![0] + out + s.match(/\s*$/)![0];
  if (cache.size > 4000) cache.clear();
  cache.set(s, out);
  return out;
}
(globalThis as { hrMissing?: Set<string> }).hrMissing = missing;
