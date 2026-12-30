import { useMemo, useState } from "react";
import { ChallengePanel } from "./Challenge";
import { api } from "./api";
import { Confirm, Tip, useAct, useWidth } from "./bits";
import { allHunts, clearText, count, dayText, gapText, otherMonster, questName, timeText, weaponName, when, type Ref, starsOf } from "./format";
import type { State } from "./types";

type Row = { key: string; quest: string; weapon: string; clears: Ref[]; all: Ref[]; tries: number; best: Ref; last: Ref; avg: number };

function rowsOf(st: State): Row[] {
  const m = new Map<string, Ref[]>();
  for (const r of allHunts(st)) {
    if (!r.h.quest || r.h.outcome === "gaveup") continue;
    const k = r.h.quest + "|" + (r.h.weapon || "");
    m.set(k, [...(m.get(k) || []), r]);
  }
  const out: Row[] = [];
  for (const [key, all] of m) {
    const clears = all.filter((r) => r.h.outcome === "clear" && r.h.clearMs);
    if (!clears.length) continue;
    const best = clears.reduce((a, b) => (b.h.clearMs! < a.h.clearMs! ? b : a)), five = clears.slice(-5);
    out.push({ key, quest: all[0].h.quest!, weapon: all[0].h.weapon || "", clears, all, tries: all.length, best, last: clears[clears.length - 1], avg: five.reduce((n, r) => n + r.h.clearMs!, 0) / five.length });
  }
  return out.sort((a, b) => when(b.last) - when(a.last));
}

export function Records({ st, open, go }: { st: State; open?: string; go: (to: string) => void }) {
  const rows = useMemo(() => rowsOf(st), [st]);
  const [weapon, setWeapon] = useState("all");
  const used = [...new Set(rows.map((r) => r.weapon))];
  const list = rows.filter((r) => weapon === "all" || r.weapon === weapon);
  const sel = list.find((r) => r.key === open);
  const challenge = <ChallengePanel st={st} quest={sel?.quest} weapon={sel?.weapon ?? (weapon === "all" ? "" : weapon)} go={go} />;
  if (!rows.length) return <main className="page records">{challenge}<h1>No clears yet</h1><p>Your best time for every quest and weapon is kept here, together with how it developed. The first clear you record starts the list.</p></main>;
  return (
    <main className="page records">
      {challenge}
      {used.length > 1 && (
        <div className="bar"><label className="inline">Weapon<select value={weapon} onChange={(e) => setWeapon(e.target.value)}><option value="all">All weapons</option>{used.map((w) => <option key={w} value={w}>{weaponName(w) || "Not set"}</option>)}</select></label></div>
      )}
      <table className="sheet">
        <thead><tr><th>Quest</th><th>Weapon</th><th className="n">Best</th><th className="n">Last</th><th className="n">Last to best</th><th className="n">Average of last 5</th><th className="n">Clears</th><th className="n">Tries</th></tr></thead>
        <tbody>{list.map((r) => (
          <RowView key={r.key} st={st} r={r} on={sel === r} onClick={() => go(sel === r ? "records" : `records/${encodeURIComponent(r.key)}`)} go={go} />
        ))}</tbody>
      </table>
    </main>
  );
}

function RowView({ st, r, on, onClick, go }: { st: State; r: Row; on: boolean; onClick: () => void; go: (to: string) => void }) {
  const gap = r.last.h.clearMs! - r.best.h.clearMs!;
  return (
    <>
      <tr className={on ? "on" : ""} onClick={onClick}>
        <td><button className="link name" translate="no" aria-expanded={on} onClick={(e) => { e.stopPropagation(); onClick(); }}>{questName(st, r.best.h)}</button>{starsOf(st, r.best.h) ? <em> &#9733;{starsOf(st, r.best.h)}</em> : null}{otherMonster(st, r.best.h) && <span className="dim"> {otherMonster(st, r.best.h)}</span>}</td>
        <td className="dim">{weaponName(r.weapon) || "Not set"}</td>
        <td className="n best-cell"><i className="best" />{clearText(r.best.h.clearMs!)}</td>
        <td className="n">{clearText(r.last.h.clearMs!)}</td>
        <td className="n dim">{gap === 0 ? "Best" : gapText(gap)}</td>
        <td className="n">{clearText(Math.round(r.avg / 10) * 10)}</td>
        <td className="n">{r.clears.length}</td><td className="n">{r.tries}</td>
      </tr>
      {on && <tr className="more"><td colSpan={8}><Progress st={st} r={r} go={go} /></td></tr>}
    </>
  );
}

/** Every clear in order, with the best time so far stepping down through them. */
function Progress({ st, r, go }: { st: State; r: Row; go: (to: string) => void }) {
  const act = useAct();
  const [ask, setAsk] = useState<Ref | "all" | null>(null);
  const drop = (list: Ref[]) => act(() => api("POST", "hunts/delete", list.map((x) => ({ Session: x.s.id, Hunt: x.h.id }))), "Record deleted");
  const what = [questName(st, r.best.h), weaponName(r.weapon)].filter(Boolean).join(", ");
  const [ref, w] = useWidth<HTMLDivElement>();
  const [hot, setHot] = useState<number | null>(null);
  const H = 190, L = 62, R = 16, T = 14, B = 26, n = r.clears.length;
  const ms = r.clears.map((x) => x.h.clearMs!), lo = Math.min(...ms), hi = Math.max(...ms), pad = Math.max(1500, (hi - lo) * 0.12);
  const y0 = Math.max(0, lo - pad), y1 = hi + pad;
  const X = (i: number) => (n === 1 ? (L + w - R) / 2 : L + ((w - L - R) * i) / (n - 1)), Y = (v: number) => T + (H - T - B) * (1 - (v - y0) / (y1 - y0));
  const so: number[] = [];
  ms.forEach((v, i) => so.push(i ? Math.min(so[i - 1], v) : v));
  let d = "";
  so.forEach((v, i) => { d += i ? `H${X(i).toFixed(1)}V${Y(v).toFixed(1)}` : `M${X(0).toFixed(1)} ${Y(v).toFixed(1)}`; });
  const stepS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600].find((s) => (y1 - y0) / 1000 / s <= 4.5) || 600;
  const ticks: number[] = [];
  for (let v = Math.ceil(y0 / 1000 / stepS) * stepS; v * 1000 <= y1; v += stepS) ticks.push(v * 1000);
  const isBest = (i: number) => i === 0 || ms[i] < so[i - 1];
  const every = Math.max(1, Math.ceil(n / Math.max(1, Math.floor((w - L) / 90))));
  const pick = (e: React.PointerEvent) => { const x = e.clientX - ref.current!.getBoundingClientRect().left; setHot(Math.max(0, Math.min(n - 1, n === 1 ? 0 : Math.round(((x - L) / (w - L - R)) * (n - 1))))); };
  const open = (x: Ref) => go(`recording/${x.s.id}/${x.h.id}`);
  return (
    <div className="progress-chart">
      <div className="chart-head"><h2>Clear times in order played</h2><ul className="key"><li><i className="dot" />Hunt complete</li><li><i className="best dot" />New best</li><li><i className="best line" />Best so far</li></ul></div>
      <div ref={ref} className="chart" onPointerMove={pick} onPointerLeave={() => setHot(null)} onClick={() => hot !== null && open(r.clears[hot])}>
        {w > 0 && (
          <svg width={w} height={H} role="img" aria-label={`${count(n, "clear")}, best ${clearText(lo)}`}>
            {ticks.map((v) => <g key={v}><line x1={L} x2={w - R} y1={Y(v)} y2={Y(v)} className="grid" /><text x={L - 10} y={Y(v) + 4} textAnchor="end">{clearText(v).slice(0, 5)}&quot;</text></g>)}
            {r.clears.map((x, i) => (i % every === 0 || i === n - 1) && (i === n - 1 || n - 1 - i >= every * 0.7) ? <text key={i} x={X(i)} y={H - 6} textAnchor={i === 0 && n > 1 ? "start" : i === n - 1 && n > 1 ? "end" : "middle"}>{dayText(new Date(x.s.began))}</text> : null)}
            {n > 1 && <path d={d} className="best-line" />}
            {hot !== null && <line x1={X(hot)} x2={X(hot)} y1={T} y2={H - B} className="cross" />}
            {ms.map((v, i) => <circle key={i} cx={X(i)} cy={Y(v)} r={hot === i ? 6 : 4.5} className={isBest(i) ? "pt best" : "pt"} />)}
          </svg>
        )}
        {hot !== null && ref.current && (
          <Tip x={ref.current.getBoundingClientRect().left + X(hot)} y={ref.current.getBoundingClientRect().top + Y(ms[hot])}>
            <b>{clearText(ms[hot])}</b>{isBest(hot) && <span className="tip-best">New best</span>}<span>{dayText(new Date(r.clears[hot].s.began))} {timeText(new Date(when(r.clears[hot])))}</span>{ms[hot] !== lo && <span className="dim">{gapText(ms[hot] - lo)} to your best time</span>}
          </Tip>
        )}
      </div>
      <table className="sheet runs">
        <thead><tr><th>Played</th><th className="n">Clear time</th><th className="n">To best</th><th className="n">Faints</th><th className="n">Hits taken</th><th>Notes</th><th></th></tr></thead>
        <tbody>{[...r.clears].reverse().map((x) => (
          <tr key={x.h.id} onClick={() => open(x)}>
            <td><button className="link name" onClick={(e) => { e.stopPropagation(); open(x); }}>{dayText(new Date(x.s.began))} {timeText(new Date(when(x)))}</button></td>
            <td className="n">{clearText(x.h.clearMs!)}</td><td className="n dim">{x === r.best ? "Best" : gapText(x.h.clearMs! - r.best.h.clearMs!)}</td>
            <td className="n">{x.h.faints >= 0 ? x.h.faints : ""}</td><td className="n">{x.h.healthSeen > 0.4 ? x.h.hits.length : ""}</td><td className="note" translate="no">{x.h.note}</td>
            <td className="n">{x !== r.best && !x.s.videoGone && !r.best.s.videoGone && <button className="link" onClick={(e) => { e.stopPropagation(); go(`compare/${x.s.id}/${x.h.id}/${r.best.s.id}/${r.best.h.id}`); }}>Compare</button>} <button className="link" onClick={(e) => { e.stopPropagation(); setAsk(x); }}>Delete</button></td>
          </tr>
        ))}</tbody>
      </table>
      <div className="row drop"><button className="btn" onClick={() => setAsk("all")}>Delete this record</button></div>
      {ask === "all" ? <Confirm title="Delete this record?" action="Delete record" onClose={() => setAsk(null)} onYes={() => { go("records"); drop(r.all); }}
        text={r.all.length === 1 ? `The only try of ${what} leaves your records. The video is not touched. This cannot be undone.` : `All ${r.all.length} tries of ${what} leave your records, clears included. The videos are not touched. This cannot be undone.`} />
        : ask && <Confirm title="Delete this run?" action="Delete run" text={`${clearText(ask.h.clearMs!)} leaves your records. The video is not touched. This cannot be undone.`} onClose={() => setAsk(null)} onYes={() => drop([ask])} />}
    </div>
  );
}
