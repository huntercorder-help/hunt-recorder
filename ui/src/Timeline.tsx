import { useEffect, useMemo, useRef, useState } from "react";
import { Tip, useWidth } from "./bits";
import { bookmarkLabel, clearText, posText } from "./format";
import { tr } from "./i18n";
import { BlockText, HuntTip, kindOf, outcomeText } from "./Tape";
import type { Hunt, Session, State, Timeline as Data } from "./types";

export type Range = { a: number; b: number };
const HP = 46, SND = 24;
/** A click on a faint or a kill plays from this many seconds before it. */
const LEAD = 4;

/** The scrubbing area: hunts, health and sound on one time axis. */
export function Timeline({ st, s, data, view, best, current, video, clip, onClip, onSeek, onWatch, onPick }: {
  st: State; s: Session; data: Data | null; view: Range; best: Set<string>; current?: string; video: React.RefObject<HTMLVideoElement | null>;
  clip: Range | null; onClip: (r: Range) => void; onSeek: (t: number) => void; onWatch: (t: number) => void; onPick: (h: Hunt, t: number) => void;
}) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const head = useRef<HTMLDivElement>(null);
  const [tip, setTip] = useState<{ x: number; y: number; h?: Hunt; text?: string } | null>(null);
  const span = Math.max(0.5, view.b - view.a), k = w / span;
  const X = (t: number) => (t - view.a) * k;
  const at = (clientX: number) => Math.min(view.b, Math.max(view.a, view.a + (clientX - ref.current!.getBoundingClientRect().left) / k));

  useEffect(() => {
    let id = 0;
    const f = () => {
      const v = video.current, el = head.current;
      if (v && el) { const x = (v.currentTime - view.a) * k; el.style.transform = `translateX(${x}px)`; el.style.opacity = x < -1 || x > w + 1 ? "0" : "1"; }
      id = requestAnimationFrame(f);
    };
    f();
    return () => cancelAnimationFrame(id);
  }, [k, w, view.a, video]);

  const health = useMemo(() => {
    if (!data?.t?.length || !w) return { line: "", area: "" };
    let line = "", area = "", px = 0, open = false, last = 0;
    const y = (v: number) => (HP - 4 - v * (HP - 8)).toFixed(1);
    data.t.forEach((t, i) => {
      const v = data.health[i];
      if (t < view.a - 3 || t > view.b + 3 || v < 0 || (open && t - last > 3.2)) { if (open) area += `L${px.toFixed(1)} ${HP}Z`; open = false; if (v < 0 || t < view.a - 3 || t > view.b + 3) return; }
      px = X(t); last = t;
      line += `${open ? "L" : "M"}${px.toFixed(1)} ${y(v)}`;
      area += open ? `L${px.toFixed(1)} ${y(v)}` : `M${px.toFixed(1)} ${HP}L${px.toFixed(1)} ${y(v)}`;
      open = true;
    });
    if (open) area += `L${px.toFixed(1)} ${HP}Z`;
    return { line, area };
  }, [data, view.a, view.b, w]);

  const sound = useMemo(() => {
    if (!data?.loud?.length || !w) return "";
    const n = data.loud.length, step = Math.max(1, Math.floor((span / w) * 3));
    let d = "";
    for (let i = Math.max(0, Math.floor(view.a / step) * step); i < Math.min(n, view.b + 1); i += step) {
      let m = 0;
      for (let j = i; j < Math.min(n, i + step); j++) m = Math.max(m, data.loud[j]);
      const h = Math.max(0.5, m * (SND - 2)), x = X(i), bw = Math.max(1, step * k - 1);
      d += `M${x.toFixed(1)} ${SND}v${-h.toFixed(1)}h${bw.toFixed(1)}v${h.toFixed(1)}Z`;
    }
    return d;
  }, [data, view.a, view.b, w]);

  const step = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600].find((x) => x * k >= 78) || 3600;
  const ticks: number[] = [];
  for (let t = Math.ceil(view.a / step) * step; t <= view.b; t += step) ticks.push(t);
  const hunts = s.hunts.filter((h) => h.end > view.a && h.start < view.b);
  const drag = (f: (t: number) => void) => (e: React.PointerEvent) => {
    if (e.button !== 0) return;
    e.preventDefault();
    f(at(e.clientX));
    const mv = (m: PointerEvent) => f(at(m.clientX)), up = () => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); };
    addEventListener("pointermove", mv);
    addEventListener("pointerup", up);
  };
  const anyHealth = data?.health?.some((v) => v >= 0);
  return (
    <div className="timeline">
      <div className="labels" aria-hidden="true"><span style={{ height: 28 }}>Hunts</span>{anyHealth && <span style={{ height: HP + 8 }}>Health</span>}<span style={{ height: SND + 8 }}>Sound</span></div>
      <div className="tracks" ref={ref} onPointerDown={drag(onSeek)}>
        <div className="track hunts">
          <div className="rail" />
          {hunts.map((h) => {
            const x = Math.max(-4, X(h.start)), width = Math.max(5, Math.min(w + 8, X(h.end)) - x - 2);
            return (
              <button key={h.id} className={`block ${kindOf(h, best)}${current === h.id ? " current" : ""}`} style={{ left: x, width }} aria-label={h.clearMs ? clearText(h.clearMs) : outcomeText(h)}
                onPointerDown={(e) => { if (current !== h.id) e.stopPropagation(); /* the open hunt is part of the scrubbing area */ }}
                onClick={(e) => { if (!e.detail) onPick(h, h.start); else if (current !== h.id) onPick(h, Math.max(h.start, at(e.clientX))); }}
                onPointerEnter={(e) => { const r = e.currentTarget.getBoundingClientRect(); setTip({ h, x: Math.min(innerWidth, Math.max(0, e.clientX)), y: r.top }); }} onPointerLeave={() => setTip(null)}>
                <BlockText st={st} h={h} width={width} size={13} />
              </button>
            );
          })}
          {hunts.flatMap((h) => [
            ...(h.outcome === "clear" ? [{ t: h.end, to: h.end - LEAD, kind: "kill", text: `Monster defeated at ${posText(h.end)}` }] : []),
            ...(h.down || []).map((f) => ({ t: f.t, to: Math.max(h.start, f.t - LEAD), kind: "faint", text: `Fainted at ${posText(f.t)}. Click to watch how it happened.` })),
          ].filter((e) => e.t >= view.a && e.t <= view.b).map((e) => (
            <button key={h.id + e.kind + e.t} className={`event ${e.kind}`} style={{ left: Math.max(0, Math.min(w - 18, X(e.t) - (e.kind === "kill" ? 20 : 9))) }} aria-label={tr(e.text)} onPointerDown={(p) => p.stopPropagation()} onClick={() => onWatch(e.to)}
              onPointerEnter={(p) => { const r = p.currentTarget.getBoundingClientRect(); setTip({ x: r.left + 9, y: r.top, text: e.text }); }} onPointerLeave={() => setTip(null)}>
              <svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d={e.kind === "kill" ? "M3 1h2v14H3zM6 2l8 3.5L6 9z" : "M8 1a6 6 0 0 0-6 6c0 2.200 1.100 3.700 2.500 4.500V14h7v-2.500C12.900 10.700 14 9.200 14 7a6 6 0 0 0-6-6zM5.500 6a1.500 1.500 0 1 1 0 3 1.500 1.500 0 0 1 0-3zm5 0a1.500 1.500 0 1 1 0 3 1.500 1.500 0 0 1 0-3z"} fillRule="evenodd" fill="currentColor" /></svg>
            </button>
          )))}
        </div>
        {anyHealth && (
          <svg className="track" width={w} height={HP} aria-hidden="true">
            <path d={health.area} className="hp-area" /><path d={health.line} className="hp-line" />
            {hunts.flatMap((h) => h.hits.filter((x) => x.t >= view.a && x.t <= view.b).map((x) => (
              <g key={h.id + x.t} className="hit" onPointerEnter={(e) => setTip({ x: e.clientX, y: e.currentTarget.getBoundingClientRect().top, text: `Hit for about ${Math.round(x.loss)} health at ${posText(x.t)}` })} onPointerLeave={() => setTip(null)}>
                <rect x={X(x.t) - 8} width={18} height={HP} fill="transparent" /><rect x={X(x.t)} width={2} height={HP} rx={1} />
              </g>
            )))}
          </svg>
        )}
        <svg className="track" width={w} height={SND} aria-hidden="true"><path d={sound} className="snd" /></svg>
        <div className="axis">
          {ticks.map((t) => <span key={t} style={{ left: X(t) }}>{posText(t)}</span>)}
          {s.marks.filter((m) => m.t >= view.a && m.t <= view.b).map((m, i) => (
            <button key={i} className="mark" style={{ left: X(m.t) }} aria-label={`${bookmarkLabel(m.label) || tr("Bookmark")}, ${posText(m.t)}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => onSeek(m.t)}
              onPointerEnter={(e) => setTip({ x: e.clientX, y: e.currentTarget.getBoundingClientRect().top, text: `${bookmarkLabel(m.label) || tr("Bookmark")}, ${posText(m.t)}` })} onPointerLeave={() => setTip(null)} />
          ))}
        </div>
        {clip && (
          <>
            <div className="outside" style={{ left: 0, width: Math.max(0, X(clip.a)) }} /><div className="outside" style={{ left: Math.min(w, X(clip.b)), right: 0 }} />
            <div className="handle in" role="slider" tabIndex={0} aria-label="Clip start" aria-valuenow={Math.round(clip.a)} style={{ left: X(clip.a) }}
              onPointerDown={(e) => { e.stopPropagation(); drag((t) => { onClip({ a: Math.min(t, clip.b - 1), b: clip.b }); onSeek(Math.min(t, clip.b - 1)); })(e); }}
              onKeyDown={(e) => { const d = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0; if (d) { e.stopPropagation(); onClip({ a: Math.max(0, Math.min(clip.a + d, clip.b - 1)), b: clip.b }); } }} />
            <div className="handle out" role="slider" tabIndex={0} aria-label="Clip end" aria-valuenow={Math.round(clip.b)} style={{ left: X(clip.b) }}
              onPointerDown={(e) => { e.stopPropagation(); drag((t) => { onClip({ a: clip.a, b: Math.max(t, clip.a + 1) }); onSeek(Math.max(t, clip.a + 1)); })(e); }}
              onKeyDown={(e) => { const d = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0; if (d) { e.stopPropagation(); onClip({ a: clip.a, b: Math.min(s.duration, Math.max(clip.b + d, clip.a + 1)) }); } }} />
          </>
        )}
        <div className="playhead" ref={head} />
      </div>
      {tip && <Tip x={tip.x} y={tip.y}>{tip.h ? <HuntTip st={st} h={tip.h} best={best} /> : <span>{tip.text}</span>}</Tip>}
    </div>
  );
}
