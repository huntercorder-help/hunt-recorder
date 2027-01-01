import type { Hunt, Session } from "./types";

type Run = {s:Session; h:Hunt};
type Point = { name:string; ms:number };
export const labelKey = (s:string) => s.normalize("NFKC").toLowerCase().trim().replace(/\s+/g, " ");
export function usableLabel(s:string) {
  return !!labelKey(s) && !["save this hunt","saved as a video"].includes(labelKey(s));
}

// Bookmarks are session-relative seconds. Use integer milliseconds from
// quest start throughout and the result screen for the finish.
export function checkpoints({s,h}:Run) {
  const marks = new Map<string, Point | null>();
  for (const mark of s.marks) {
    const ms = Math.round((mark.t - h.start) * 1000);
    if (mark.save || !usableLabel(mark.label) || ms <= 0 || ms >= (h.clearMs || 0) || mark.t > h.end) continue;
    const key = labelKey(mark.label);
    marks.set(key, marks.has(key) ? null : {name:mark.label.trim(), ms});
  }
  return marks;
}

function leg(h:Hunt, start:number, end:number) {
  const hits = h.healthSeen > 0.4 ? h.hits.filter(hit => {
    const t = Math.round((hit.t - h.start) * 1000);
    return (start === 0 ? t >= 0 : t > start) && t <= end;
  }).length : undefined;
  return { end, duration:end-start, hits };
}

export function splitReport(a:Run,b:Run) {
  const left = checkpoints(a), right = checkpoints(b);
  const pairs = [];
  for (const [key, x] of left) {
    const y = right.get(key);
    if (x && y) pairs.push({name:x.name, a:x.ms, b:y.ms});
  }
  pairs.sort((x,y)=>x.a-y.a);
  const rows = [];
  let ax=0, bx=0;
  // Never use ambiguous, reversed or zero-length segments.
  for (const p of [...pairs,{name:"",a:a.h.clearMs!,b:b.h.clearMs!}]) {
    if (p.a <= ax || p.b <= bx) continue;
    const x=leg(a.h,ax,p.a), y=leg(b.h,bx,p.b);
    rows.push({name:p.name, left:x, right:y, delta:x.duration-y.duration, gap:p.a-p.b});
    ax=p.a;
    bx=p.b;
  }
  return { rows, skipped:new Set([...left.keys(),...right.keys()]).size > rows.length - 1 };
}
