import type { ChallengeGoal, Hunt, Session } from "./types";

export const needsReview = (h: Hunt) => h.outcome === "review" || h.outcome === "unfinished";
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

// Use only the selected session and older recordings. Look at up to ten
// attempts for form, but use the entire matching history for a PB target.
export function recommend(sessions: Session[], current: Session, sample: Hunt, priorBest?: number) {
  const recent: Hunt[] = [];
  let best = priorBest;
  for (const s of sessions) {
    if (s.source !== "recorded" || s.state !== "ready" || Date.parse(s.began) > Date.parse(current.began)) continue;
    const matched = s.hunts.filter(h => isAttempt(h) && groupKey(h) === groupKey(sample)).sort((a,b) => b.start - a.start);
    if (s.id === current.id) {
      for (const h of matched) if (isTimed(h) && (!best || h.clearMs! < best)) best = h.clearMs;
    }
    recent.push(...matched.slice(0, 10 - recent.length));
    if (recent.length === 10) break;
  }
  const goal: ChallengeGoal = { kind:"clear", quest:sample.quest || "", weapon:sample.weapon || "", solo:false, target:1, limit:10, timeMs:0 };
  const suggest = (reason: string) => ({ goal, reason, count: recent.length });
  const clears = recent.filter(h => h.outcome === "clear");
  if (!clears.length) return suggest("Focus on finishing before chasing a time.");
  const measured = clears.filter(h => h.faints >= 0);
  if (measured.length && measured.filter(h => h.faints > 0).length * 2 >= measured.length) {
    goal.kind = "faintless";
    return suggest("At least half your measured clears had a faint.");
  }
  const times = clears.filter(isTimed).map(h => h.clearMs!).sort((a,b) => a-b);
  const uneven = times.length >= 3 && times.at(-1)! > times[0] * 1.2;
  if ((recent.length >= 3 && clears.length / recent.length < 0.7) || !times.length || uneven) {
    goal.kind = "streak";
    goal.target = 3;
    return suggest(uneven ? "Your times vary. Build a repeatable route." : "Build consistency with three clears in a row.");
  }
  const middle = Math.floor(times.length / 2);
  const median = times.length % 2 ? times[middle] : (times[middle - 1] + times[middle]) / 2;
  if (best && best > 10000 && best < 3600000 && times.length >= 5 && times.length / recent.length >= 0.8 && median <= best * 1.05) {
    goal.kind = "time";
    // Strictly under PB minus 4.99 s means at least 5 s faster at 0.01 s resolution.
    goal.timeMs = best - 4990;
    return suggest("Your pace is close to your best. Aim to gain five seconds.");
  }
  const threshold = times.length < 3 ? (Math.floor(times[0] / 15000) + 1) * 15000 : Math.round(median * 0.95 / 1000) * 1000;
  goal.target = 3;
  if (threshold <= 0 || threshold >= 3600000) {
    goal.kind = "streak";
    return suggest("Build consistency with three clears in a row.");
  }
  goal.kind = "time";
  goal.timeMs = threshold;
  return suggest(times.length < 3 ? "Repeat your fastest recent pace." : "Aim about 5% below your recent median time.");
}
