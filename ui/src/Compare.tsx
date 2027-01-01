import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Clock, useWidth } from "./bits";
import { bestIds, clearsLike, clearText, dayIn, dayText, gapText, posText, questName, weaponName, type Ref, starsOf } from "./format";
import { Splits } from "./Splits";
import { Svg } from "./Review";
import type { State } from "./types";

const clamp = (t: number, end: number) => Math.max(0, Math.min(t, end));
function playableTime(r: Ref | null) {
  return r ? clamp((r.h.clearMs || 0) / 1000, Math.min(r.h.end, r.s.duration) - r.h.start) : 0;
}

/** Two runs of the same quest, played side by side on one quest clock. */
export function Compare({ st, ids, go }: { st: State; ids: string[]; go: (to: string) => void }) {
  const find = (sid: string, hid: string): Ref | null => { const s = st.sessions.find((x) => x.id === sid), h = s?.hunts.find((x) => x.id === hid); return s && h ? { s, h } : null; };
  const a = find(ids[0], ids[1]), b = find(ids[2], ids[3]);
  const va = useRef<HTMLVideoElement>(null), vb = useRef<HTMLVideoElement>(null);
  const [clock, setClock] = useState(0), [playing, setPlaying] = useState(false), [nudge, setNudge] = useState(0), [sound, setSound] = useState<"a" | "b">("a"), [speed, setSpeed] = useState(1);
  const best = useMemo(() => bestIds(st), [st]);
  const leftStart = a?.h.start ?? 0, rightStart = b?.h.start ?? 0;
  const leftEnd = playableTime(a), rightEnd = playableTime(b);
  const longest = Math.max(a?.h.clearMs || 0, b?.h.clearMs || 0) / 1000;
  const position = useRef(0);
  const goTo = useCallback((t: number, offset = nudge) => {
    t = Math.max(Math.min(0, -offset), Math.min(Math.max(leftEnd, rightEnd-offset), t));
    if (va.current) va.current.currentTime = leftStart + clamp(t, leftEnd);
    if (vb.current) vb.current.currentTime = rightStart + clamp(t+offset, rightEnd);
    setClock(position.current = t);
  }, [leftStart, rightStart, leftEnd, rightEnd, nudge]);
  const shift = (frames: number) => {
    const offset = Math.max(-leftEnd, Math.min(rightEnd, nudge + frames / 60));
    setNudge(offset);
    goTo(position.current, offset);
  };
  const align = (left: number, right: number) => {
    setPlaying(false);
    setNudge(right-left);
    goTo(left, right-left);
  };
  useEffect(() => {
    const x = va.current, y = vb.current;
    if (!x || !y) return;
    if (!playing) { x.pause(); y.pause(); return; }
    // Hold each video at its own boundaries. A large checkpoint offset
    // must never take the viewer into the next hunt in either recording.
    let id = 0, active = true;
    const sync = (v: HTMLVideoElement, start: number, elapsed: number, end: number) => {
      const target = start + clamp(elapsed,end);
      if (elapsed < 0 || elapsed >= end) {
        if (!v.paused) v.pause();
        if (Math.abs(v.currentTime-target) > 0.001) v.currentTime = target;
        return;
      }
      const off = v.currentTime - target;
      if (Math.abs(off) > 0.25) v.currentTime = target;
      v.playbackRate = speed * (Math.abs(off) > 0.012 ? 1 - Math.max(-0.1, Math.min(0.1, off * 2)) : 1);
      if (v.paused) v.play().catch(() => { if (active && v.paused) setPlaying(false); });
    };
    const tick = () => {
      let t = position.current;
      // The left video leads where possible. The right one runs the clock
      // during a head start or when only its final section remains.
      const lead = t >= 0 && t < leftEnd ? x : y;
      if ((!lead.paused && !lead.seeking) || lead.ended) {
        t = lead === x ? x.currentTime-leftStart : y.currentTime-rightStart-nudge;
        if (lead.ended) t = lead === x ? leftEnd : rightEnd-nudge;
      }
      const end = Math.max(leftEnd, rightEnd-nudge);
      t = Math.min(t,end);
      sync(x,leftStart,t,leftEnd);
      sync(y,rightStart,t+nudge,rightEnd);
      setClock(position.current = t);
      if (t >= end) setPlaying(false);
      else id = requestAnimationFrame(tick);
    };
    tick();
    return () => { active = false; cancelAnimationFrame(id); };
  }, [playing, leftStart, rightStart, leftEnd, rightEnd, nudge, speed]);
  const play = () => {
    if (!playing && clock >= Math.max(leftEnd,rightEnd-nudge)) {
      setNudge(0);
      goTo(0,0);
    }
    setPlaying(!playing);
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
  if (!a.h.quest || a.h.quest !== b.h.quest || (a.h.weapon || "") !== (b.h.weapon || "") ||
      a.h.outcome !== "clear" || b.h.outcome !== "clear" || !a.h.clearMs || !b.h.clearMs || a.h.id === b.h.id)
    return <main className="page empty"><h1>Choose two timed clears of the same quest and weapon.</h1>
      <button className="btn" onClick={() => go("records")}>Go to records</button></main>;
  const rivals = clearsLike(st, a.h).filter((r) => r.h.id !== a.h.id && !r.s.videoGone).sort((x, y) => x.h.clearMs! - y.h.clearMs!);
  const side = (r: Ref, ref: React.RefObject<HTMLVideoElement | null>, k: "a" | "b") => {
    const done = (clock + (k === "b" ? nudge : 0)) * 1000 >= (r.h.clearMs || 0);
    return (
      <figure className="run">
        <video ref={ref} src={`/media/${r.s.id}`} preload="auto" muted={sound !== k} onClick={play} onLoadedMetadata={() => goTo(clock)} />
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
      <Lanes a={a} b={b} clock={clock} offset={nudge} longest={longest} best={best} onSeek={goTo} />
      <div className="transport">
        <button className="btn icon big" onClick={play} aria-label={playing ? "Pause" : "Play"}><Svg d={playing ? "M3 2h4v12H3zM9 2h4v12H9z" : "M4 2l10 6-10 6z"} /></button>
        <button className="btn" onClick={() => align(0, 0)}>Quest start</button>
        <span className="quest-clock on"><Clock ms={Math.max(0, clock) * 1000} /></span>
        <span className="spacer" />
        <span className="dim">{a.h.clearMs === b.h.clearMs ? "Same clear time" : `${gapText(Math.abs((a.h.clearMs || 0) - (b.h.clearMs || 0))).slice(1)} apart`}</span>
        <span className="spacer" />
        <div className="seg" role="group" aria-label="Speed">{[0.25, 0.5, 1, 2].map((v) => <button key={v} aria-pressed={v === speed} onClick={() => setSpeed(v)}>{v}&times;</button>)}</div>
        <span className="inline">Shift right video
          <button className="btn icon" aria-label="One frame earlier" onClick={() => shift(-1)}>&minus;</button><span className="num">{gapText(nudge * 1000)}</span><button className="btn icon" aria-label="One frame later" onClick={() => shift(1)}>+</button>
        </span>
      </div>
      <Splits a={a} b={b} clock={clock} offset={nudge} playing={playing} align={align} />
    </main>
  );
}

function Lanes({ a, b, clock, offset, longest, best, onSeek }: { a: Ref; b: Ref; clock: number; offset: number; longest: number; best: Set<string>; onSeek: (t: number) => void }) {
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
      const adjust = e.clientY - e.currentTarget.getBoundingClientRect().top >= 27 ? offset : 0;
      onSeek(at(e.clientX) - adjust);
      const mv = (m: PointerEvent) => onSeek(at(m.clientX) - adjust), up = () => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); };
      addEventListener("pointermove", mv); addEventListener("pointerup", up);
    }}>
      {lane(a)}{lane(b)}
      <div className="axis">{ticks.map((t) => <span key={t} style={{ left: X(t) }}>{posText(t)}</span>)}</div>
      <div className="playhead" style={{ transform: `translateX(${X(clamp(clock,(a.h.clearMs || 0)/1000))}px)`, height:offset ? 22 : undefined }} />
      {!!offset && <div className="playhead" style={{ transform: `translateX(${X(clamp(clock+offset,(b.h.clearMs || 0)/1000))}px)`, height:22, top:27 }} />}
    </div>
  );
}
