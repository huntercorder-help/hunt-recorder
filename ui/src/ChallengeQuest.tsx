import { useMemo, useState } from "react";
import catalog from "../../internal/questcatalog/quests.json";
import { langNow, locale, tr } from "./i18n";
import type { State } from "./types";

const byId = new Map(catalog.map(q => [q.id, q]));
const normalize = (s: string) => s.normalize("NFKC").toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ").trim();
const customPrefix = "title:";

export function challengeQuestName(st: State, id: string): string {
  if (!id) return tr("All quests");
  if (id.startsWith(customPrefix)) return id.slice(customPrefix.length);
  return byId.get(id)?.names[langNow()] || st.quests.find(q => q.id === id)?.name || tr("Unnamed quest");
}

export function ChallengeQuest({ st, value, onChange }: {
  st: State; value: string | null; onChange: (id: string | null) => void;
}) {
  const [query, setQuery] = useState("");
  const lang = langNow();
  const sorted = useMemo(() => {
    const byName = new Intl.Collator(locale());
    return [...catalog].sort((a, b) => byName.compare(a.names[lang], b.names[lang]));
  }, [lang]);
  const terms = normalize(query.replace(/^at\s+/i, "arch tempered ")).split(" ");
  const matches = (text: string) => {
    const searchable = normalize(text);
    const compact = searchable.replaceAll(" ", "");
    return terms.every(term => searchable.includes(term) || compact.includes(term));
  };
  const recorded = st.quests.filter(q => {
    const monster = st.monsters.find(m => m.id === q.monster);
    return (q.name || q.id === value) && matches([q.name, q.stars, monster?.en, monster?.ja, monster?.tc].join(" "));
  });
  const results = sorted.filter(q => matches([...q.names, ...q.targets, q.category, tr(q.category), q.stars].join(" ")));
  const typed = query.trim();
  const hasExact = results.some(q => q.names.some(n => normalize(n) === normalize(typed)))
    || recorded.some(q => normalize(q.name) === normalize(typed));
  const custom = typed && normalize(typed) && !hasExact ? customPrefix + typed
    : value?.startsWith(customPrefix) ? value : "";
  return <>
    <label className="field">Search quests<input type="search" maxLength={160} value={query} placeholder="Quest title or monster"
      onChange={e => { setQuery(e.target.value); onChange(e.target.value.trim() ? null : ""); }} /></label>
    <label className="field">Quest<select value={value ?? "pending"} size={typed ? 5 : undefined}
      onChange={e => onChange(e.target.value)}>
      {value === null && <option value="pending" disabled>{results.length || recorded.length ? "Choose a quest" : "No matching quests"}</option>}
      {!typed && <option value="">All quests</option>}
      {!!recorded.length && <optgroup label={tr("Recorded quests")}>{recorded.map(q =>
        <option key={q.id} value={q.id} translate="no">{q.stars ? "★" + q.stars + " " : ""}{q.name || tr("Unnamed quest")}</option>)}</optgroup>}
      {!!results.length && <optgroup label={tr("Quest catalog")}>{results.map(q =>
        <option key={q.id} value={q.id} translate="no">{q.master ? "M★" : "★"}{q.stars} {q.names[lang]} · {tr(q.category)}</option>)}</optgroup>}
      {custom && <optgroup label={tr("Use a custom quest title")}><option value={custom} translate="no">{custom.slice(customPrefix.length)}</option></optgroup>}
    </select></label>
    {value?.startsWith(customPrefix) && <p className="dim small">Use the quest title shown on your result screen.</p>}
  </>;
}
