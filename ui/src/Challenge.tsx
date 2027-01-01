import { useState } from "react";
import { ChallengeQuest, challengeQuestName } from "./ChallengeQuest";
import { api } from "./api";
import { Confirm, Dialog, useAct } from "./bits";
import { clearText, dayText, timeText, WEAPONS, weaponLabel, weaponName } from "./format";
import { tr } from "./i18n";
import { parseClear } from "./Review";
import type { ChallengeGoal, State } from "./types";

type Props = { st: State; go: (to: string) => void; quest?: string; weapon?: string };

function scopeOf(st: State, c: ChallengeGoal) {
  return [challengeQuestName(st, c.quest), c.weapon ? weaponName(c.weapon) : tr("All weapons"), c.solo && tr("Solo only")].filter(Boolean).join(" · ");
}

export function goalText(c: ChallengeGoal) {
  switch (c.kind) {
    case "clear": return "Clear the quest";
    case "streak": return "Consecutive clears";
    case "faintless": return "Clear without fainting";
    case "time": return `Clear under ${clearText(c.timeMs)}`;
  }
}

function progress(c: ChallengeGoal & { successes: number }) {
  return c.kind === "streak" ? `Best streak: ${c.successes} / ${c.target}` : `${c.successes} / ${c.target} qualifying clears`;
}

export function ChallengePanel(props: Props) {
  const { st } = props;
  const [retry, setRetry] = useState<ChallengeGoal>();
  const history = st.challengeHistory;
  return <>
    <ActiveChallenge key={st.challenge?.started ?? "new"} {...props} />
    {!!history?.length && <details className="past-goals">
      <summary>{`Challenge history (${history.length})`}</summary>
      <ol>{history.map(c => {
        const won = c.successes >= c.target;
        const ended = new Date(c.ended);
        return <li key={c.started}>
          <div><b className={won ? "won" : ""}>{won ? "Goal reached" : c.attempts >= c.limit ? "Goal missed" : "Ended early"}</b>
            <div className="dim small">{dayText(ended)} {timeText(ended)}</div></div>
          <div><b>{goalText(c)}</b><div className="dim" translate="no">{scopeOf(st, c)}</div></div>
          <div className="num"><div>{progress(c)}</div>
            <span className="dim small">{`${c.attempts} / ${c.limit} attempts`}</span>
            {c.manual > 0 && <span className="dim small">{` · Manual resets: ${c.manual}`}</span>}</div>
          {!st.challenge && <button className="btn" onClick={() => setRetry(c)}>Retry</button>}
        </li>;
      })}</ol>
    </details>}
    {retry && !st.challenge && <GoalForm st={st} preset={retry} onClose={() => setRetry(undefined)} />}
  </>;
}

function ActiveChallenge({ st, go, quest, weapon }: Props) {
  const c = st.challenge;
  const [form, setForm] = useState(false);
  const [end, setEnd] = useState(false);
  const [busy, setBusy] = useState(false);
  const act = useAct();
  const change = async (action: string) => {
    if (!c || busy) return;
    setBusy(true);
    await act(() => api("POST", "challenge/" + action, { started: c.started, revision: c.revision }));
    setBusy(false);
  };
  if (!c) return <section className="challenge">
    <div className="row wrap"><h2>Hunt challenge</h2><button className="btn" onClick={() => setForm(true)}>Set challenge</button></div>
    <p className="dim">Practice a clear, a streak, a faintless hunt or a faster time.</p>
    {form && <GoalForm st={st} quest={quest} weapon={weapon} onClose={() => setForm(false)} />}
  </section>;

  const remaining = c.limit - c.attempts.length;
  const status = c.successes >= c.target ? "Goal reached" : remaining === 0 ? "Challenge finished" : "Challenge in progress";
  return <section className="challenge">
    <div className="row wrap"><h2>Hunt challenge</h2><strong>{status}</strong></div>
    <p>{goalText(c)}</p>
    <p translate="no" className="dim">{scopeOf(st, c)}</p>
    <div className="row wrap" aria-live="polite"><b>{progress(c)}</b><span>{`${remaining} attempts left`}</span></div>
    <details><summary>{`Attempts (${c.attempts.length})`}</summary>
      {!c.attempts.length && <p className="dim">New matching hunts appear after analysis.</p>}
      <ol className="challenge-attempts">{c.attempts.map((a, i) => {
        const date = new Date(a.at), s = st.sessions.find(x => x.id === a.session);
        const result = a.outcome === "reset" ? "Manual reset" : a.outcome === "failed" ? "Hunt failure" : a.outcome === "gaveup" ? "Gave up" : "Hunt complete";
        return <li key={a.session ? a.session + "/" + a.hunt : a.at}>
          <div className="row wrap"><span>{result}</span>{!!a.clearMs && <span>{clearText(a.clearMs)}</span>}
            {a.outcome === "clear" && c.kind === "faintless" && <span>{a.faints < 0 ? "Faints unknown" : `Faints: ${a.faints}`}</span>}
            {a.met && <b>Qualifies</b>}
            <small className="dim">{dayText(date)} {timeText(date)}</small>
            {s && !s.videoGone && <button className="link" aria-label={`Replay attempt ${i + 1}`} onClick={() => go(`recording/${s.id}/${a.hunt}`)}>Replay</button>}
          </div></li>;
      })}</ol>
    </details>
    <div className="row wrap">{remaining > 0 && <button className="btn" disabled={busy} onClick={() => change("reset")}>Mark reset</button>}
      {!!c.resets?.length && <button className="link" disabled={busy} onClick={() => change("undo")}>Undo last manual reset</button>}
      <button className="link" disabled={busy} onClick={() => setEnd(true)}>End challenge</button></div>
    {remaining > 0 && <p className="dim small">Gave up already counts. Mark a reset only if the attempt is missing after analysis.</p>}
    {end && <Confirm title="End this challenge?" text="This saves the current result in challenge history. Later edits and pending analysis will not change it." action="End challenge" onClose={() => setEnd(false)} onYes={() => change("end")} />}
  </section>;
}

export function GoalForm({st, quest = "", weapon = "", preset, onClose, onStarted}: Omit<Props,"go"> & {
  preset?: ChallengeGoal; onClose: () => void; onStarted?: () => void;
}) {
  const [kind, setKind] = useState<string>(preset?.kind ?? "faintless");
  const [time, setTime] = useState(() => {
    const ms = preset?.timeMs || 360000;
    return Math.floor(ms / 60000) + ":" + ((ms % 60000) / 1000).toFixed(2).padStart(5,"0").replace(/\.00$/, "");
  });
  const [q, setQ] = useState<string | null>(preset?.quest ?? quest), [w, setW] = useState(preset?.weapon ?? weapon);
  const [solo, setSolo] = useState(preset?.solo ?? false);
  const [target, setTarget] = useState(String(preset?.target ?? 1)), [limit, setLimit] = useState(String(preset?.limit ?? 10));
  const [busy, setBusy] = useState(false);
  const act = useAct();
  const ms = parseClear(time);
  return <Dialog title="Set challenge" onClose={onClose}><form onSubmit={async e => {
    e.preventDefault();
    if (busy || q === null || (kind === "time" && !ms)) return;
    setBusy(true);
    const saved = await act(() => api("POST", "challenge", { kind, quest:q, weapon:w, solo, timeMs:kind === "time" ? ms : 0, target:+target, limit:+limit }));
    setBusy(false);
    if (saved) { onClose(); onStarted?.(); }
  }}>
    <label className="field">Goal<select value={kind} onChange={e => {setKind(e.target.value);setTarget(["time","streak"].includes(e.target.value) ? "3" : "1")}}>
      <option value="clear">Clear the quest</option><option value="streak">Consecutive clears</option>
      <option value="faintless">Clear without fainting</option><option value="time">Beat a clear time</option></select></label>
    {kind === "time" && <label className="field">Clear under (m:ss)<input required pattern="[0-9]{1,2}:[0-5][0-9]([.][0-9]{1,2})?" value={time} onChange={e => setTime(e.target.value)} /></label>}
    <ChallengeQuest st={st} value={q} onChange={setQ} />
    <label className="field">Weapon<select value={w} onChange={e => setW(e.target.value)}><option value="">All weapons</option>
      {WEAPONS.map(([id]) => <option key={id} value={id}>{weaponLabel(st,id)}</option>)}</select></label>
    <label className="field">{kind === "streak" ? "Consecutive clears" : "Qualifying clears"}<input type="number" min={1} max={+limit || 100} required value={target} onChange={e => setTarget(e.target.value)} /></label>
    <label className="field">Attempt limit<input type="number" min={1} max={100} required value={limit} onChange={e => setLimit(e.target.value)} /></label>
    <label><input type="checkbox" checked={solo} onChange={e => setSolo(e.target.checked)} /> Solo only</label>
    {solo && <p className="dim small">Only hunts with one confirmed player count.</p>}
    <p className="dim small">Counts matching hunts started after you set the goal. Imported videos are excluded.</p>
    <div className="row end"><button type="button" className="btn" onClick={onClose}>Cancel</button><button className="btn main" disabled={busy || q === null || (kind === "time" && !ms)}>Start challenge</button></div>
  </form></Dialog>;
}
