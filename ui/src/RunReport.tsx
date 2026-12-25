import { useEffect, useMemo, useState } from "react";
import { api } from "./api";
import { dayIn, posText, type Ref } from "./format";
import type { Hunt, Timeline } from "./types";

type Measured = { hits: number; lost: number; heal: number; low: number; lowAt: number; lowLen: number; worst?: { t: number; loss: number }; first?: number };

/** What the health gauge says about a run. One value a second is enough for this. */
export function measure(h: Hunt, d: Timeline | null): Measured | null {
  if (!d || h.healthSeen <= 0.4) return null;
  const run = d.t.map((t, i) => ({ t, v: d.health[i] })).filter((x) => x.t >= h.start && x.t <= h.end && x.v >= 0);
  if (run.length < 5) return null;
  const full = Math.max(...run.map((x) => x.v));
  let heal = 0, low = 0, lowAt = 0, lowLen = 0, from = -1;
  run.forEach((x, i) => {
    const was = run[i - 1], dt = was ? x.t - was.t : 0;
    if (!was || dt > 2.5) { from = -1; return; }
    if (x.v - was.v > full * 0.015) heal += dt;
    if (x.v < full * 0.35) { low += dt; if (from < 0) from = was.t; if (x.t - from > lowLen) { lowLen = x.t - from; lowAt = from; } } else from = -1;
  });
  const worst = h.hits.reduce<{ t: number; loss: number } | undefined>((a, b) => (!a || b.loss > a.loss ? b : a), undefined);
  return { hits: h.hits.length, lost: h.hits.reduce((n, x) => n + x.loss, 0), heal: Math.round(heal), low: Math.round(low), lowAt, lowLen, worst, first: h.hits[0]?.t };
}

const more = (n: number, unit: "" | "s") => (n === 0 ? "Same" : unit ? (n > 0 ? `${n} s longer` : `${-n} s shorter`) : n > 0 ? `${n} more` : `${-n} fewer`);

/** Compares a run with another clear of the same quest and says what to try next. */
export function RunReport({ h, data, other, isBest, onSeek }: { h: Hunt; data: Timeline | null; other?: Ref; isBest: boolean; onSeek: (t: number) => void }) {
  const [their, setTheir] = useState<Timeline | null>(null);
  const oid = other?.s.id;
  useEffect(() => { setTheir(null); if (oid) api<Timeline>("GET", `sessions/${oid}/timeline`).then(setTheir).catch(() => {}); }, [oid]);
  const me = useMemo(() => measure(h, data), [h, data]), ref = useMemo(() => (other ? measure(other.h, their) : null), [other?.h.id, their]);
  if (h.outcome !== "clear" || !me) return null;
  const rows: { name: string; value: string; diff?: number; unit: "" | "s"; at?: number }[] = [
    { name: "Hits taken", value: String(me.hits), diff: ref ? me.hits - ref.hits : undefined, unit: "", at: me.worst?.t },
    { name: "Time spent healing", value: `${me.heal} s`, diff: ref ? me.heal - ref.heal : undefined, unit: "s" },
    { name: "Time on low health", value: `${me.low} s`, diff: ref ? me.low - ref.low : undefined, unit: "s", at: me.low ? me.lowAt : undefined },
  ];
  const slower = !!ref && !!other && h.clearMs! > other.h.clearMs!;
  const next = !ref ? (me.hits ? "Clear this quest again with the same weapon, and the next report compares both runs." : "No hits taken. Clear this quest again with the same weapon to compare both runs.")
    : me.hits > ref.hits ? "Take fewer hits. Watch the biggest one and see what you could have done instead."
    : me.heal > ref.heal + 3 ? "Spend less time healing. Look for a knockdown or an area change to heal in."
    : me.low > ref.low + 3 ? "Heal earlier. You stayed on low health for longer than in the other run."
    : slower ? "Your health was as good as in the other run, so the time was lost elsewhere. Compare both runs to find out where."
    : "Nothing stands out. Keep playing it this way.";
  return (
    <section className="report">
      <h2>Run report</h2>
      <table><tbody>{rows.map((r) => (
        <tr key={r.name}>
          <th>{r.name}</th><td className="n">{r.value}</td>
          <td className={r.diff === undefined ? "" : r.diff > 0 ? "worse" : r.diff < 0 ? "better" : "dim"}>{r.diff === undefined ? "" : more(r.diff, r.unit)}</td>
          <td className="n">{r.at !== undefined && <button className="link" onClick={() => onSeek(r.at! - 2)}>{posText(r.at)}</button>}</td>
        </tr>
      ))}</tbody></table>
      {me.worst && <p className="small"><button className="link" onClick={() => onSeek(me.worst!.t - 2)}>{`Biggest hit: about ${Math.round(me.worst.loss)} health`}</button></p>}
      <p className="next"><b>Try next</b><span>{next}</span></p>
      <p className="dim small">{other && ref ? (isBest ? `Compared with your next fastest run, ${dayIn(new Date(other.s.began))}.` : `Compared with your best run, ${dayIn(new Date(other.s.began))}.`) : ""} From the health gauge only. It cannot see your attacks.</p>
    </section>
  );
}
