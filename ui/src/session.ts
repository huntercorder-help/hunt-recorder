import type { ChallengeGoal, Hunt, Session } from "./types";

export const isAttempt = (h: Hunt) => h.outcome === "clear" || h.outcome === "failed" || h.outcome === "gaveup";
export const isTimed = (h: Hunt) => h.outcome === "clear" && (h.clearMs ?? 0) > 0;
export const groupKey = (h: Hunt) => JSON.stringify([h.quest || "", h.weapon || ""]);

export function summarize(hunts: Hunt[]) {
  const attempts = hunts.filter(isAttempt);
  const clears = attempts.filter(h => h.outcome === "clear");
  const timed = clears.filter(isTimed);
  const best = timed.reduce<Hunt | undefined>((b,h) => !b || h.clearMs! < b.clearMs! ? h : b, undefined);
  const seen = attempts.filter(h => h.healthSeen > 0.4);
  return {
    tries: attempts.length, clears: clears.length,
    failed: attempts.filter(h => h.outcome === "failed").length,
    gaveUp: attempts.filter(h => h.outcome === "gaveup").length,
    rate: attempts.length ? Math.round(100 * clears.length / attempts.length) : undefined,
    best, average: timed.length ? Math.round(timed.reduce((n,h) => n + h.clearMs!, 0) / timed.length / 10) * 10 : undefined,
    // An unreadable gauge or results screen is not evidence of a hitless or faintless hunt.
    hits: seen.length ? seen.reduce((n,h) => n + (h.hits?.length ?? 0), 0) / seen.length : undefined,
    faints: attempts.length && attempts.every(h => h.faints >= 0) ? attempts.reduce((n,h) => n + h.faints, 0) : undefined,
  };
}

export function questGroups(session: Session) {
  const groups = new Map<string, Hunt[]>();
  for (const h of session.hunts) {
    if (!isAttempt(h)) continue;
    const key = groupKey(h);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key)!.push(h);
  }
  return [...groups].sort((a,b) => b[1].length - a[1].length);
}

// Sessions arrive newest first. Compare only the same quest and weapon.
// Imported clears can set a record but are not a recorded practice session.
export function priorResults(sessions: Session[], current: Session, hunt: Hunt) {
  let previous: ReturnType<typeof summarize> | undefined;
  let priorBest: number | undefined;
  if (hunt.quest) for (const s of sessions) {
    if (s.state !== "ready" || Date.parse(s.began) >= Date.parse(current.began)) continue;
    const matches = s.hunts.filter(h => isAttempt(h) && h.quest === hunt.quest && (h.weapon || "") === (hunt.weapon || ""));
    if (!matches.length) continue;
    if (!previous && s.source === "recorded") previous = summarize(matches);
    for (const h of matches) if (isTimed(h) && (!priorBest || h.clearMs! < priorBest)) priorBest = h.clearMs;
  }
  return { previous, priorBest };
}

// Start with a clean clear. Once the player has one, suggest repeating
// their best pace three times under the next 15-second mark.
export function practiceGoal(hunts: Hunt[]): ChallengeGoal {
  const { best } = summarize(hunts);
  const threshold = best ? (Math.floor(best.clearMs! / 15000) + 1) * 15000 : 0;
  const timed = threshold > 0 && threshold < 3600000 && hunts.some(h => h.outcome === "clear" && h.faints === 0);
  return {
    quest: hunts[0].quest || "", weapon: hunts[0].weapon || "", solo: false,
    kind: timed ? "time" : "faintless", timeMs: timed ? threshold : 0, target: timed ? 3 : 1, limit: 10,
  };
}
