import { useMemo, useState } from "react";
import { GoalForm } from "./Challenge";
import { useAct } from "./bits";
import { clearText, count, dayText, gapText, questName, timeText, weaponName } from "./format";
import { tr } from "./i18n";
import { isAttempt, practiceGoal, priorResults, questGroups, summarize } from "./session";
import type { State } from "./types";

type Props = { st: State; go: (to: string) => void };
const clock = (n?: number) => n ? clearText(n) : "—";
const rate = (n?: number) => n === undefined ? "—" : n + "%";

export function SessionSummary({ st, go }: Props) {
  const [id, setID] = useState("");
  const [group, setGroup] = useState("");
  const [form, setForm] = useState<ReturnType<typeof practiceGoal>>();
  const act = useAct();
  const sessions = useMemo(() => st.sessions.filter(s => s.source === "recorded" && s.state === "ready" && s.hunts.some(isAttempt)), [st.sessions]);
  // Empty selection follows newly analysed sessions until the player picks an older one.
  const current = sessions.find(s => s.id === id) ?? sessions[0];
  const groups = useMemo(() => current ? questGroups(current) : [], [current]);
  const selected = groups.find(([key]) => key === group) ?? groups[0];
  const sample = selected?.[1][0];
  const prior = useMemo(() => sample && priorResults(st.sessions, current, sample), [st.sessions, current, sample]);
  if (!current || !sample || !prior) return null;

  const [key, hunts] = selected;
  const total = summarize(current.hunts), now = summarize(hunts);
  const { previous: prev, priorBest } = prior;
  const title = (h: typeof sample) => [questName(st,h), weaponName(h.weapon)].filter(Boolean).join(" · ");
  const preset = practiceGoal(hunts);
  const metrics = [
    ["Tries", now.tries, prev?.tries],
    ["Clears", now.clears, prev?.clears],
    ["Clear rate", rate(now.rate), rate(prev?.rate)],
    ["Best", clock(now.best?.clearMs), clock(prev?.best?.clearMs)],
    ["Average time", clock(now.average), clock(prev?.average)],
    ["Avg. hits", now.hits?.toFixed(1), prev?.hits?.toFixed(1)],
    ["Faints", now.faints, prev?.faints],
  ] as const;
  const review = now.best ?? hunts[hunts.length - 1];
  const improvement = now.best && priorBest ? now.best.clearMs! - priorBest : 0;
  const copy = () => act(async () => {
    const text = [title(sample), ...metrics.map(([label,value]) => tr(label) + "  " + (value ?? "—"))].join("\n");
    await navigator.clipboard.writeText(text);
  }, "Summary copied");
  return <details className="recap" key={current.id} open>
    <summary>
      <strong>Session summary</strong>
      <span className="dim">{dayText(new Date(current.began))} {timeText(new Date(current.began))}</span>
      <span className="recap-total">{groups.length > 1 && <>{tr("All quests")} · </>}{`${count(total.clears, "clear")} from ${count(total.tries, "try", "tries")}`}</span>
      <span className="dim">{`${total.failed} failed · ${total.gaveUp} given up`}</span>
    </summary>
    <div className="recap-body">
      <div className="row wrap">
        {groups.length > 1 ? <select aria-label="Quest and weapon" value={key} onChange={e => setGroup(e.target.value)}>
          {groups.map(([k, list]) => <option translate="no" key={k} value={k}>{title(list[0])} ({list.length})</option>)}
        </select> : <h2 translate="no">{title(sample)}</h2>}
        {improvement < 0 && <b className="recap-pb">{`New best · ${gapText(improvement)}`}</b>}
        <span className="spacer" />
        {sessions.length > 1 && <select aria-label="Recording session" value={current.id} onChange={e => {
          setID(e.target.value === sessions[0].id ? "" : e.target.value); setGroup("");
        }}>
          {sessions.map((s,i) => <option translate="no" key={s.id} value={s.id}>{i === 0 ? tr("Latest session") : dayText(new Date(s.began)) + " · " + timeText(new Date(s.began))}</option>)}
        </select>}
      </div>
      <table className="recap-table num">
        <thead><tr><th scope="col">Session</th>{metrics.map(([label]) => <th key={label} scope="col">{label}</th>)}</tr></thead>
        <tbody>
          <tr><th scope="row">Selected</th>{metrics.map(([label,value]) => <td key={label}>{value ?? "—"}</td>)}</tr>
          {prev && <tr className="dim"><th scope="row">Previous</th>{metrics.map(([label,,value]) => <td key={label}>{value ?? "—"}</td>)}</tr>}
        </tbody>
      </table>
      <div className="row wrap recap-actions">
        {st.challenge ? <button className="btn" onClick={() => go("records")}>View challenge</button> :
          sample.quest && <><button className="btn main" onClick={() => setForm(preset)}>Set challenge</button>
            <span className="dim">{preset.kind === "time" ? `3 clears under ${clearText(preset.timeMs)} in 10 tries` : "Clear without fainting"}</span></>}
        <span className="spacer" />
        {!current.videoGone && <button className="link" onClick={() => go(`recording/${current.id}/${review.id}`)}>{now.best ? "Review best run" : "Review last attempt"}</button>}
        <button className="link" onClick={copy}>Copy summary</button>
      </div>
      {form && !st.challenge && <GoalForm st={st} preset={form} onClose={() => setForm(undefined)} onStarted={() => go("records")} />}
    </div>
  </details>;
}
