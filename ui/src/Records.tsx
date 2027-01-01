import { useMemo, useState } from "react";
import { isAttempt, isTimed } from "./session";
import { ChallengePanel } from "./Challenge";
import { api } from "./api";
import { Confirm, Tip, useAct, useWidth } from "./bits";
import { allHunts, clearText, count, dayText, gapText, otherMonster, questName, timeText, weaponName, when, type Ref, starsOf } from "./format";
import type { State } from "./types";

type Row = { key: string; quest: string; weapon: string; clears: Ref[]; all: Ref[]; wins: number; times?: { best: Ref; last: Ref; avg: number } };

function rowsOf(st: State): Row[] {
  const m = new Map<string, Ref[]>();
  for (const r of allHunts(st)) {
    if (!r.h.quest || !isAttempt(r.h)) continue;
    const k = r.h.quest + "|" + (r.h.weapon || "");
    if (!m.has(k)) m.set(k, []);
    m.get(k)!.push(r);
  }
  const out: Row[] = [];
  for (const [key, all] of m) {
    const clears = all.filter(r => isTimed(r.h));
    const row: Row = { key, quest: all[0].h.quest!, weapon: all[0].h.weapon || "", clears, all,
      wins: all.filter(r => r.h.outcome === "clear").length };
    if (clears.length) {
      const best = clears.reduce((a,b) => b.h.clearMs! < a.h.clearMs! ? b : a);
      const five = clears.slice(-5);
      row.times = { best, last: clears[clears.length - 1], avg: five.reduce((n,r) => n + r.h.clearMs!, 0) / five.length };
    }
    out.push(row);
  }
  return out.sort((a,b) => when(b.all.at(-1)!) - when(a.all.at(-1)!));
}

export function Records({ st, open, go }: { st: State; open?: string; go: (to: string) => void }) {
  const rows = useMemo(() => rowsOf(st), [st]);
  const [weapon, setWeapon] = useState("all");
  const used = [...new Set(rows.map((r) => r.weapon))];
  const list = rows.filter((r) => weapon === "all" || r.weapon === weapon);
  const sel = list.find((r) => r.key === open);
  const challenge = <ChallengePanel st={st} quest={sel?.quest} weapon={sel?.weapon ?? (weapon === "all" ? "" : weapon)} go={go} />;
  if (!rows.length) return <main className="page records">{challenge}<h1>No quest records yet</h1><p>Attempts appear here once a quest is identified.</p></main>;
  return (
    <main className="page records">
      {challenge}
      {used.length > 1 && (
        <div className="bar"><label className="inline">Weapon<select value={weapon} onChange={(e) => setWeapon(e.target.value)}><option value="all">All weapons</option>{used.map((w) => <option key={w} value={w}>{weaponName(w) || "Not set"}</option>)}</select></label></div>
      )}
      <p className="dim small try-note">Tries include clears, failures and give-ups. Records include imports. Manual resets only count in challenges.</p>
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
  const t = r.times, latest = r.all.at(-1)!;
  const label = t?.best.h ?? latest.h;
  const gap = t ? t.last.h.clearMs! - t.best.h.clearMs! : 0;
  return (
    <>
      <tr className={on ? "on" : ""} onClick={onClick}>
        <td><button className="link name" translate="no" aria-expanded={on} onClick={(e) => { e.stopPropagation(); onClick(); }}>{questName(st, label)}</button>{starsOf(st, label) ? <em> &#9733;{starsOf(st, label)}</em> : null}{otherMonster(st, label) && <span className="dim"> {otherMonster(st, label)}</span>}</td>
        <td className="dim">{weaponName(r.weapon) || "Not set"}</td>
        {t ? <><td className="n best-cell"><i className="best" />{clearText(t.best.h.clearMs!)}</td>
        <td className="n">{clearText(t.last.h.clearMs!)}</td>
        <td className="n dim">{gap === 0 ? "Best" : gapText(gap)}</td>
        <td className="n">{clearText(Math.round(t.avg / 10) * 10)}</td></> :
          <td className="n dim" colSpan={4}>No timed clears</td>}
        <td className="n">{r.wins}</td><td className="n">{r.all.length}</td>
      </tr>
      {on && <tr className="more"><td colSpan={8}>{t ? <Progress st={st} r={{ ...r, ...t }} go={go} /> :
        <button className="link" onClick={() => go(`recording/${latest.s.id}/${latest.h.id}`)}>Review last attempt</button>}</td></tr>}
    </>
  );
}

/** Every clear in order, with the best time so far stepping down through them. */
function Progress({ st, r, go }: { st: State; r: Row & { best: Ref }; go: (to: string) => void }) {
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
  const playable = r.clears.filter(x => !x.s.videoGone).sort((a,b) => a.h.clearMs! - b.h.clearMs!);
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
            <td className="n">{!x.s.videoGone && playable.length > 1 && <button className="link" onClick={(e) => { e.stopPropagation(); const other = playable[0] === x ? playable[1] : playable[0]; go(`compare/${x.s.id}/${x.h.id}/${other.s.id}/${other.h.id}`); }}>Compare</button>} <button className="link" onClick={(e) => { e.stopPropagation(); setAsk(x); }}>Delete</button></td>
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
