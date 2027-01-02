import { needsReview } from "./session";
import { useMemo, useState } from "react";
import { Tip, useWidth } from "./bits";
import { blockText, clearText, otherMonster, posText, questName, weaponName, starsOf } from "./format";
import { tr } from "./i18n";
import type { Hunt, Session, State } from "./types";

export const kindOf = (h: Hunt, best: Set<string>) => (h.outcome === "clear" ? (best.has(h.id) ? "best" : "clear") : needsReview(h) ? "review" : h.outcome);

export const outcomeText = (h: Hunt) => tr(needsReview(h) ? "Needs review" : h.outcome === "clear" ? "Hunt complete" : h.outcome === "gaveup" ? "Gave up" : "Hunt failure");

/** The clear time, or a word when there is none. */
export const resultText = (h: Hunt) => (h.outcome === "clear" && h.clearMs ? clearText(h.clearMs) : outcomeText(h));

/**
 * One recording drawn to scale from its first to its last second, with every
 * hunt printed on it. The clear times go inside the blocks where they fit.
 */
export function Tape({ st, s, best, tall, current, onPick }: { st: State; s: Session; best: Set<string>; tall?: boolean; current?: string; onPick: (h: Hunt) => void }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const [tip, setTip] = useState<{ h: Hunt; x: number; y: number } | null>(null);
  const blocks = useMemo(() => {
    const k = w / Math.max(1, s.duration);
    return s.hunts.map((h) => {
      const x = h.start * k, width = Math.max(5, (h.end - h.start) * k - 2);
      return { h, x, width };
    });
  }, [s, w]);
  return (
    <div className={tall ? "tape tall" : "tape"} ref={ref}>
      <div className="rail" />
      {blocks.map(({ h, x, width }) => (
        <button key={h.id} className={`block ${kindOf(h, best)}${current === h.id ? " current" : ""}`} style={{ left: x, width }}
          aria-label={`${otherMonster(st, h) ? otherMonster(st, h) + ", " : ""}${questName(st, h)}, ${outcomeText(h)}${h.clearMs ? ", " + clearText(h.clearMs) : ""}`}
          onClick={() => onPick(h)}
          onPointerEnter={(e) => { const r = e.currentTarget.getBoundingClientRect(); setTip({ h, x: r.left + r.width / 2, y: r.top }); }}
          onFocus={(e) => { const r = e.currentTarget.getBoundingClientRect(); setTip({ h, x: r.left + r.width / 2, y: r.top }); }}
          onPointerLeave={() => setTip(null)} onBlur={() => setTip(null)}>
          <BlockText st={st} h={h} width={width} size={tall ? 15 : 13} tall={tall} />
        </button>
      ))}
      {tip && <Tip x={tip.x} y={tip.y}><HuntTip st={st} h={tip.h} best={best} /></Tip>}
    </div>
  );
}

export function BlockText({ st, h, width, size, tall }: { st: State; h: Hunt; width: number; size: number; tall?: boolean }) {
  if (needsReview(h)) return width >= 112 ? <span className="in">Needs review</span> : width >= 18 ? <span className="in">?</span> : null;
  const [m, t] = blockText(st, h, width, size, tall);
  if (!m && !t && h.outcome === "failed" && width >= size * 7) return <span className="in"><span>{outcomeText(h)}</span></span>;
  if (!m && !t && h.outcome === "gaveup" && width > 72) return <span className="in">{outcomeText(h)}</span>;
  return m || t ? <span className="in" translate="no">{m && <span>{m}</span>}{t && <span>{t}</span>}</span> : null;
}

export function HuntTip({ st, h, best }: { st: State; h: Hunt; best: Set<string> }) {
  return (
    <>
      <b>{resultText(h)}</b>
      {best.has(h.id) && <span className="tip-best">Personal best</span>}
      <span translate="no">{questName(st, h)}{starsOf(st, h) ? ` \u2605${starsOf(st, h)}` : ""}</span>
      {otherMonster(st, h) && <span>{otherMonster(st, h)}</span>}
      {h.weapon && <span>{weaponName(h.weapon)}</span>}
      <span className="dim">{posText(h.start)} into the recording</span>
    </>
  );
}

export function Key() {
  return (
    <ul className="key" aria-label="What the colours mean">
      <li><i className="best" />Personal best</li><li><i className="clear" />Hunt complete</li><li><i className="failed" />Hunt failure</li><li><i className="gaveup" />Gave up</li><li><i className="review" />Needs review</li>
    </ul>
  );
}
