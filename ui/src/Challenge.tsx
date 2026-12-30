import { useState } from "react";
import { api } from "./api";
import { Confirm, Dialog, useAct } from "./bits";
import { clearText, dayText, timeText, WEAPONS, weaponLabel, weaponName } from "./format";
import { tr } from "./i18n";
import { parseClear } from "./Review";
import type { State } from "./types";

type Props = { st: State; go: (to: string) => void; quest?: string; weapon?: string };

export function ChallengePanel({ st, go, quest, weapon }: Props) {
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
    <p className="dim">Track a faintless clear or beat a time across your next attempts.</p>
    {form && <GoalForm st={st} quest={quest} weapon={weapon} onClose={() => setForm(false)} />}
  </section>;

  const remaining = c.limit - c.attempts.length;
  const status = c.successes >= c.target ? "Goal reached" : remaining === 0 ? "Challenge finished" : "Challenge in progress";
  const questTitle = st.quests.find(q => q.id === c.quest)?.name || tr(c.quest ? "Unnamed quest" : "All quests");
  const scope = [questTitle, c.weapon ? weaponName(c.weapon) : tr("All weapons"), c.solo && tr("Solo only")].filter(Boolean).join(" · ");
  return <section className="challenge">
    <div className="row wrap"><h2>Hunt challenge</h2><strong>{status}</strong></div>
    <p>{c.kind === "faintless" ? "Clear without fainting" : `Clear under ${clearText(c.timeMs)}`}</p>
    <p translate="no" className="dim">{scope}</p>
    <div className="row wrap" aria-live="polite"><b>{`${c.successes} / ${c.target} qualifying clears`}</b><span>{`${remaining} attempts left`}</span></div>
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
    {remaining > 0 && <p className="dim small">Mark a reset only for a matching attempt missing from Records.</p>}
    {end && <Confirm title="End this challenge?" text="This clears the goal and its manual resets. Your hunts stay in Records." action="End challenge" onClose={() => setEnd(false)} onYes={() => change("end")} />}
  </section>;
}

function GoalForm({st, quest = "", weapon = "", onClose}: Omit<Props,"go"> & {onClose: () => void}) {
  const [kind, setKind] = useState("faintless"), [time, setTime] = useState("6:00");
  const [q, setQ] = useState(quest), [w, setW] = useState(weapon), [solo, setSolo] = useState(false);
  const [target, setTarget] = useState("1"), [limit, setLimit] = useState("10");
  const [busy, setBusy] = useState(false);
  const act = useAct();
  const ms = parseClear(time);
  return <Dialog title="Set challenge" onClose={onClose}><form onSubmit={async e => {
    e.preventDefault();
    if (busy || (kind === "time" && !ms)) return;
    setBusy(true);
    const saved = await act(() => api("POST", "challenge", { kind, quest:q, weapon:w, solo, timeMs:kind === "time" ? ms : 0, target:+target, limit:+limit }));
    setBusy(false);
    if (saved) onClose();
  }}>
    <label className="field">Goal<select value={kind} onChange={e => {setKind(e.target.value);setTarget(e.target.value === "time" ? "3" : "1")}}>
      <option value="faintless">Clear without fainting</option><option value="time">Beat a clear time</option></select></label>
    {kind === "time" && <label className="field">Clear under (m:ss)<input required pattern="[0-9]{1,2}:[0-5][0-9]([.][0-9]{1,2})?" value={time} onChange={e => setTime(e.target.value)} /></label>}
    <label className="field">Quest<select value={q} onChange={e => setQ(e.target.value)}><option value="">All quests</option>
      {st.quests.filter(x => x.name || x.id === q).map(x => <option key={x.id} value={x.id} translate="no">{x.name || tr("Unnamed quest")}</option>)}</select></label>
    <label className="field">Weapon<select value={w} onChange={e => setW(e.target.value)}><option value="">All weapons</option>
      {WEAPONS.map(([id]) => <option key={id} value={id}>{weaponLabel(st,id)}</option>)}</select></label>
    <label className="field">Qualifying clears<input type="number" min={1} max={+limit || 100} required value={target} onChange={e => setTarget(e.target.value)} /></label>
    <label className="field">Attempt limit<input type="number" min={1} max={100} required value={limit} onChange={e => setLimit(e.target.value)} /></label>
    <label><input type="checkbox" checked={solo} onChange={e => setSolo(e.target.checked)} /> Solo only</label>
    {solo && <p className="dim small">Only hunts with one confirmed player count.</p>}
    <p className="dim small">Counts matching hunts started after you set the goal. Imported videos are excluded.</p>
    <div className="row end"><button type="button" className="btn" onClick={onClose}>Cancel</button><button className="btn main" disabled={busy || (kind === "time" && !ms)}>Start challenge</button></div>
  </form></Dialog>;
}
