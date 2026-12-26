import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Clock, useWidth } from "./bits";
import { bestIds, clearsLike, clearText, dayIn, dayText, gapText, posText, questName, weaponName, type Ref, starsOf } from "./format";
import { Svg } from "./Review";
import type { State } from "./types";

/** Two runs of the same quest, played side by side on one quest clock. */
export function Compare({ st, ids, go }: { st: State; ids: string[]; go: (to: string) => void }) {
  const find = (sid: string, hid: string): Ref | null => { const s = st.sessions.find((x) => x.id === sid), h = s?.hunts.find((x) => x.id === hid); return s && h ? { s, h } : null; };
  const a = find(ids[0], ids[1]), b = find(ids[2], ids[3]);
  const va = useRef<HTMLVideoElement>(null), vb = useRef<HTMLVideoElement>(null);
  const [clock, setClock] = useState(0), [playing, setPlaying] = useState(false), [nudge, setNudge] = useState(0), [sound, setSound] = useState<"a" | "b">("a"), [speed, setSpeed] = useState(1);
  const best = useMemo(() => bestIds(st), [st]);
  const longest = Math.max(a?.h.clearMs || 0, b?.h.clearMs || 0) / 1000;
  const goTo = useCallback((t: number) => {
    if (!a || !b) return;
    t = Math.max(-3, Math.min(longest + 2, t));
    if (va.current) va.current.currentTime = Math.max(0, a.h.start + t);
    if (vb.current) vb.current.currentTime = Math.max(0, b.h.start + t + nudge);
    setClock(t);
  }, [a?.h.id, b?.h.id, nudge, longest]);
  useEffect(() => { goTo(0); }, [a?.h.id, b?.h.id, nudge]);
  useEffect(() => { for (const v of [va.current, vb.current]) if (v) v.playbackRate = speed; }, [speed]);
  useEffect(() => { // the left video leads; the right one is pulled back whenever it drifts
    if (!a || !b) return;
    let id = 0;
    const f = () => {
      const x = va.current, y = vb.current;
      if (x && y) {
        const t = x.currentTime - a.h.start;
        if (!x.paused) {
          const off = y.currentTime - (b.h.start + t + nudge);
          if (Math.abs(off) > 0.25) y.currentTime = b.h.start + t + nudge;
          else y.playbackRate = speed * (Math.abs(off) > 0.012 ? 1 - Math.max(-0.1, Math.min(0.1, off * 2)) : 1);
          setClock(t);
          if (t > longest + 3) { x.pause(); y.pause(); }
        }
      }
      id = requestAnimationFrame(f);
    };
    f();
    return () => cancelAnimationFrame(id);
  }, [a?.h.id, b?.h.id, nudge, speed, longest]);
  const play = () => {
    const x = va.current, y = vb.current;
    if (!x || !y) return;
    if (x.paused) { if (clock > longest + 1) goTo(0); x.play().catch(() => {}); y.play().catch(() => {}); } else { x.pause(); y.pause(); }
  };
  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).closest("select,input")) return;
      if (e.key === " " && (e.target as HTMLElement).tagName !== "BUTTON") play(); else if (e.key === "ArrowLeft") goTo(clock - 5); else if (e.key === "ArrowRight") goTo(clock + 5);
      else if (e.key === ",") goTo(clock - 1 / 60); else if (e.key === ".") goTo(clock + 1 / 60); else return;
      e.preventDefault();
    };
    addEventListener("keydown", f);
    return () => removeEventListener("keydown", f);
  });
  if (!a || !b || a.s.videoGone || b.s.videoGone) return <main className="page empty"><h1>Those videos are gone</h1><p>Both runs need their video to be compared.</p><div className="row"><button className="btn main" onClick={() => go("records")}>Go to records</button></div></main>;
  const rivals = clearsLike(st, a.h).filter((r) => r.h.id !== a.h.id && !r.s.videoGone).sort((x, y) => x.h.clearMs! - y.h.clearMs!);
  const side = (r: Ref, ref: React.RefObject<HTMLVideoElement | null>, k: "a" | "b") => {
    const done = clock * 1000 >= (r.h.clearMs || 0);
    return (
      <figure className="run">
        <video ref={ref} src={`/media/${r.s.id}`} preload="auto" muted={sound !== k} onClick={play} onPlay={k === "a" ? () => setPlaying(true) : undefined} onPause={k === "a" ? () => setPlaying(false) : undefined} onLoadedMetadata={() => goTo(0)} />
        <figcaption>
          <Clock ms={r.h.clearMs || 0} className={best.has(r.h.id) ? "best" : ""} />
          <span>{best.has(r.h.id) ? `Personal best, ${dayIn(new Date(r.s.began))}` : dayText(new Date(r.s.began))}{done ? ". Cleared" : ""}</span><span className="spacer" />
          <button className="link" aria-pressed={sound === k} onClick={() => setSound(k)}>{sound === k ? "Sound on" : "Hear this one"}</button>
        </figcaption>
      </figure>
    );
  };
  return (
    <main className="compare">
      <header>
        <button className="link" onClick={() => go(`recording/${a.s.id}/${a.h.id}`)}>Back to the run</button>
        <h1 translate="no">{questName(st, a.h)}{starsOf(st, a.h) ? <em> &#9733;{starsOf(st, a.h)}</em> : null}</h1>
        <span className="dim">{weaponName(a.h.weapon)}</span><span className="spacer" />
        <label className="inline">Compare with
          <select value={b.h.id} onChange={(e) => { const r = rivals.find((x) => x.h.id === e.target.value); if (r) go(`compare/${a.s.id}/${a.h.id}/${r.s.id}/${r.h.id}`); }}>
            {rivals.map((r) => <option key={r.h.id} value={r.h.id}>{clearText(r.h.clearMs!)}, {dayText(new Date(r.s.began))}</option>)}
          </select>
        </label>
      </header>
      <div className="pair">{side(a, va, "a")}{side(b, vb, "b")}</div>
      <Lanes a={a} b={b} clock={clock} longest={longest} best={best} onSeek={goTo} />
      <div className="transport">
        <button className="btn icon big" onClick={play} aria-label={playing ? "Pause" : "Play"}><Svg d={playing ? "M3 2h4v12H3zM9 2h4v12H9z" : "M4 2l10 6-10 6z"} /></button>
        <button className="btn" onClick={() => goTo(0)}>Quest start</button>
        <span className="quest-clock on"><Clock ms={Math.max(0, clock) * 1000} /></span>
        <span className="spacer" />
        <span className="dim">{a.h.clearMs === b.h.clearMs ? "Same clear time" : `${gapText(Math.abs((a.h.clearMs || 0) - (b.h.clearMs || 0))).slice(1)} apart`}</span>
        <span className="spacer" />
        <div className="seg" role="group" aria-label="Speed">{[0.25, 0.5, 1, 2].map((v) => <button key={v} aria-pressed={v === speed} onClick={() => setSpeed(v)}>{v}&times;</button>)}</div>
        <span className="inline">Shift right video
          <button className="btn icon" aria-label="One frame earlier" onClick={() => setNudge((n) => +(n - 1 / 60).toFixed(4))}>&minus;</button><span className="num">{Math.round(nudge * 60)}</span><button className="btn icon" aria-label="One frame later" onClick={() => setNudge((n) => +(n + 1 / 60).toFixed(4))}>+</button>
        </span>
      </div>
    </main>
  );
}

function Lanes({ a, b, clock, longest, best, onSeek }: { a: Ref; b: Ref; clock: number; longest: number; best: Set<string>; onSeek: (t: number) => void }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const k = w / (longest + 3), X = (t: number) => (t + 1) * k;
  const step = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600].find((x) => x * k >= 70) || 600;
  const ticks: number[] = [];
  for (let t = 0; t <= longest + 1; t += step) ticks.push(t);
  const lane = (r: Ref) => (
    <div className="lane">
      <div className={"block " + (best.has(r.h.id) ? "best" : "clear")} style={{ left: X(0), width: Math.max(4, ((r.h.clearMs || 0) / 1000) * k) }}><span>{clearText(r.h.clearMs || 0)}</span></div>
      {r.h.hits.map((x) => <i key={x.t} className="hit-dot" style={{ left: X(x.t - r.h.start) }} title={`Hit for about ${Math.round(x.loss)} health`} />)}
    </div>
  );
  return (
    <div className="lanes" ref={ref} onPointerDown={(e) => {
      const at = (x: number) => (x - ref.current!.getBoundingClientRect().left) / k - 1;
      onSeek(at(e.clientX));
      const mv = (m: PointerEvent) => onSeek(at(m.clientX)), up = () => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); };
      addEventListener("pointermove", mv); addEventListener("pointerup", up);
    }}>
      {lane(a)}{lane(b)}
      <div className="axis">{ticks.map((t) => <span key={t} style={{ left: X(t) }}>{posText(t)}</span>)}</div>
      <div className="playhead" style={{ transform: `translateX(${X(clock)}px)` }} />
    </div>
  );
}
