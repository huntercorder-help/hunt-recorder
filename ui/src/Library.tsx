import { minutesRemaining } from "./health";
import { RecordingHealth } from "./RecordingHealth";
import { SessionSummary } from "./SessionSummary";
import { isAttempt, needsReview } from "./session";
import { useState } from "react";
import { api } from "./api";
import { Confirm, Dialog, useAct } from "./bits";
import { bestIds, clearText, count, dayIn, dayText, lengthText, otherMonster, questName, sizeText, timeText, starsOf } from "./format";
import { Key, kindOf, resultText, Tape } from "./Tape";
import type { Clip, Hunt, Session, State } from "./types";

export function Library({ st, go }: { st: State; go: (to: string) => void }) {
  const act = useAct();
  const best = bestIds(st);
  const list = st.sessions.filter((s) => s.state !== "recording");
  const importVideo = () => act(async () => {
    const { path } = await api<{ path: string }>("POST", "pick", { Kind: "video" });
    if (path) await api("POST", "import", { Path: path });
  });
  const live = st.sessions.find((s) => s.state === "recording");
  if (!list.length && !live)
    return (
      <main className="page empty">
        <h1>No recordings yet</h1>
        <p>Leave this app running and start the game. Recording begins by itself and stops when you quit, then your hunts show up here with their clear times.</p>
        <p>Already have footage from another recorder, such as clips exported from Steam? Import it and the hunts in it are found the same way.</p>
        <div className="row"><button className="btn main" onClick={importVideo}>Import a video</button></div>
      </main>
    );
  const total = list.reduce((n, s) => n + (s.source === "recorded" ? s.size : 0), 0);
  let day = "";
  return (
    <main className="page">
      <div className="bar">
        <Key />
        <span className="spacer" />
        <span className="dim">{sizeText(total)} used, {sizeText(st.status.driveFree ?? st.freeBytes)} free</span>
        <button className="btn" onClick={() => act(() => api("POST", "open", { What: "folder" }))}>Open folder</button>
        <button className="btn" onClick={importVideo}>Import a video</button>
      </div>
      {!live && <SessionSummary st={st} go={go} />}
      <ol className="log">
        {live && <LiveEntry st={st} s={live} />}
        {list.map((s, i) => {
          const d = dayText(new Date(s.began)), head = d !== day;
          day = d;
          return <Entry key={s.id} st={st} s={s} best={best} first={i === 0 && !live} day={head ? d : ""} go={go} />;
        })}
      </ol>
    </main>
  );
}

type Ref = { s: Session; c: Clip; n: number };
const clipsOf = (l: Session[]): Ref[] => l.flatMap((s) => s.clips.map((c, n) => ({ s, c, n }))).filter((x) => !x.c.old).sort((a, b) => +new Date(b.c.made) - +new Date(a.c.made));
/** Asked for with the key, but not even the first part is there yet. */
const isWaiting = (s: Session) => s.state === "recording" && s.marks.some((m) => m.save && !s.clips.some((c) => c.start <= m.t && m.t <= c.end + 1));
const Waiting = () => <p className="dim" role="status">Saving this hunt. It appears here in a moment.</p>;

/** Every hunt saved as its own video, newest first. */
export function SavedVideos({ st }: { st: State }) {
  const act = useAct();
  const [ask, setAsk] = useState<Clip | null>(null), [open, setOpen] = useState<Ref | null>(null);
  const list = clipsOf(st.sessions), waiting = st.sessions.some(isWaiting);
  if (!list.length && !waiting)
    return (
      <main className="page empty">
        <h1>No saved videos yet</h1>
        <p>A saved video holds one hunt, from its start to the end of the result screen.</p>
        {st.settings.hotSave && <p>{`While you play, press ${st.settings.hotSave} when the result is on screen.`}</p>}
        <p>Or open a hunt under Recordings and choose Save this hunt.</p>
      </main>
    );
  return (
    <main className="page">
      <div className="bar"><span className="dim">One hunt each, from its start to the end of the result screen</span><span className="spacer" /><button className="btn" onClick={() => act(() => api("POST", "open", { What: "clips" }))}>Open folder</button></div>
      <section className="saved">
        {waiting && <Waiting />}
        <ul>{list.map((x) => (
          <li key={x.c.file}>
            <button className="link name" translate="no" onClick={() => setOpen(x)}>{x.c.name}</button>
            <span className="dim">{lengthText(x.c.end - x.c.start)}</span>{x.c.part && <span className="dim">The ending is added by itself</span>}<span className="spacer" />
            <button className="link" onClick={() => act(() => api("POST", "open", { What: "clip", File: x.c.file }))}>Show file</button>
            <button className="link" onClick={() => setAsk(x.c)}>Delete</button>
            <span className="dim">{timeText(new Date(x.c.made))}, {dayIn(new Date(x.c.made))}</span><span className="dim size">{sizeText(x.c.size)}</span>
          </li>
        ))}</ul>
      </section>
      {ask && <Confirm title="Delete this video?" action="Move to Recycle Bin" text={`${ask.name} goes to the Recycle Bin. The recording it came from and your records stay.`} onClose={() => setAsk(null)} onYes={() => act(() => api("POST", "clips/delete", { File: ask.file }), "Moved to the Recycle Bin")} />}
      {open && <Player x={open} onClose={() => setOpen(null)} />}
    </main>
  );
}

function Player({ x, onClose }: { x: Ref; onClose: () => void }) {
  const [gone, setGone] = useState(false);
  return (
    <Dialog wide name title={x.c.name} onClose={onClose}>
      {gone ? <p>This video cannot be played. The file may have been moved or deleted.</p> : <video className="clip" src={`/media/${x.s.id}/clip/${x.n}`} controls autoPlay onError={() => setGone(true)} />}
      <div className="row end"><button className="btn" onClick={onClose}>Close</button></div>
    </Dialog>
  );
}

/** The videos saved from one recording, right under its timeline. */
function ClipRows({ s, onOpen }: { s: Session; onOpen: (x: Ref) => void }) {
  const list = clipsOf([s]);
  if (!list.length) return null;
  return (
    <ul className="results clips">
      {list.slice(0, 4).map((x) => (
        <li key={x.c.file}><button className="link plain" onClick={() => onOpen(x)}><svg viewBox="0 0 10 12" width="10" height="12" aria-hidden="true"><path d="M0 0v12l10-6z" /></svg>Saved video <span translate="no">{x.c.name}</span>{x.c.part && <span className="dim">The ending is added by itself</span>}</button></li>
      ))}
      {list.length > 4 && <li><a href="#/saved">All saved videos</a></li>}
    </ul>
  );
}

/** The game that is running now. Its saved hunts are already on the timeline. */
function LiveEntry({ st, s }: { st: State; s: Session }) {
  const [open, setOpen] = useState<Ref | null>(null);
  const remaining = minutesRemaining(st.status.driveFree, st.settings.minFreeGB, st.status.bytes, st.status.elapsed);
  const len = Math.max(st.status.elapsed, 1, ...s.clips.map((c) => c.end));
  return (
    <li className="entry first">
      <div className="when"><b>Now</b><span>{timeText(new Date(s.began))}</span></div>
      <div className="what">
        <div className="entry-head"><span className="name live" translate="no">{s.gameName}</span><span className="dim">Recording, {lengthText(st.status.elapsed)}</span>
          {st.status.noFrames ? <span className="warn" role="status">No new frames for 3 seconds. Check whether the game is paused.</span>
            : st.status.fps > 0 && <span className="dim" translate="no">{st.status.fps.toFixed(1)} fps</span>}
        </div>
        {remaining != null && remaining < 15 && <p role="status" className="warn">{remaining < 1 ? "Less than a minute until recording may stop for low space." : `About ${remaining} min left before the free space limit.`}</p>}
        <div className="tape tall now"><div className="rail" />
          {s.clips.map((c, n) => !c.old && <button key={c.file} className="block own" title={c.name} aria-label={c.name} translate="no" style={{ left: `${(c.start / len) * 100}%`, width: `max(6px, ${((c.end - c.start) / len) * 100}%)` }} onClick={() => setOpen({ s, c, n })}><span className="in">{c.name}</span></button>)}
        </div>
        {isWaiting(s) && <Waiting />}
        <ClipRows s={s} onOpen={setOpen} />
        <p className="dim small">All hunts show up here after you close the game. Hunts you save while playing are here right away.</p>
        {open && <Player x={open} onClose={() => setOpen(null)} />}
      </div>
    </li>
  );
}

function Entry({ st, s, best, first, day, go }: { st: State; s: Session; best: Set<string>; first: boolean; day: string; go: (to: string) => void }) {
  const act = useAct();
  const [ask, setAsk] = useState(false), [open, setOpen] = useState<Ref | null>(null);
  const clears = s.hunts.filter((h) => h.outcome === "clear");
  const pending = s.hunts.filter(needsReview);
  const left = s.hunts.filter((h) => h.outcome === "gaveup").length, tries = s.hunts.filter(isAttempt).length;
  const job = st.status.jobs.find((j) => j.id === s.id);
  const fast = clears.filter((h) => best.has(h.id));
  const results = first ? s.hunts.filter(h => h.outcome === "clear" || h.outcome === "failed") : fast;
  return (
    <li className={first ? "entry first" : "entry"}>
      <div className="when"><b>{day}</b><span>{timeText(new Date(s.began))}</span></div>
      <div className="what">
        <div className="entry-head">
          <button className="link name" onClick={() => go(`recording/${s.id}`)}>{s.gameName}</button>
          <span className="dim">{lengthText(s.duration)}</span>
          {s.state === "ready" && <span className="dim">{tries ? `${count(clears.length, "clear")} from ${count(tries, "try", "tries")}` : s.hunts.length ? "No completed attempts" : s.analysed ? "No hunts found" : "Recording only"}</span>}
          {!job && pending.length > 0 && <button className="link review-count" onClick={() => go(`recording/${s.id}/${pending[0].id}`)}>Needs review <b>{pending.length}</b></button>}
          {s.state === "ready" && left > 0 && <span className="dim">{`${left} given up`}</span>}
          {s.state === "failed" && <span className="warn">{s.recovery === "pending" ? "Recovery needed" : "Analysis failed"}</span>}
          {s.recovery === "repaired" && <span className="recovered">Repaired recording</span>}
          {s.recovery === "interrupted" && <span className="recovered">Recovered recording</span>}
          {s.keep && !s.videoGone && <span className="dim">Video kept</span>}
          <span className="spacer" />
          <span className={s.recovery === "pending" ? "tools recovery-actions" : "tools"}>
            {!job && !s.videoGone && (s.state === "failed" || (s.state === "ready" && !s.hunts.length)) && <button className="link" onClick={() => act(() => api("POST", `sessions/${s.id}/analyse`))}>{s.recovery === "pending" ? "Retry recovery" : s.analysed || s.state === "failed" ? "Analyse again" : "Find hunts"}</button>}
            {st.settings.keepDays > 0 && s.source === "recorded" && !s.videoGone && <button className="link" onClick={() => act(() => api("PATCH", `sessions/${s.id}`, { Keep: !s.keep }))}>{s.keep ? "Allow deleting" : "Keep video"}</button>}
            {!s.videoGone && <button className="link" onClick={() => act(() => api("POST", "open", { What: "session", ID: s.id }))}>Show file</button>}
            <button className="link" onClick={() => setAsk(true)}>Delete</button>
          </span>
          <span className="dim size">{s.videoGone ? "No video" : sizeText(s.size)}</span>
        </div>
        {job ? (
          <div className="progress" role="progressbar" aria-valuenow={Math.round(job.frac * 100)} aria-valuemin={0} aria-valuemax={100} aria-label={job.stage}>
            <div style={{ width: `${job.frac * 100}%` }} />
            <span>{job.stage}{job.active ? ` ${Math.round(job.frac * 100)}%` : ""}</span>
            {!job.active && st.status.game && <button className="link" onClick={() => act(() => api("POST", `sessions/${s.id}/analyse`))}>Analyse now anyway</button>}
          </div>
        ) : (
          <Tape st={st} s={s} best={best} tall={first} onPick={(h) => go(`recording/${s.id}/${h.id}`)} />
        )}
        {s.state === "failed" && s.error && <p className="warn small">{s.error}</p>}
        {!job && results.length > 0 && (
          <ul className="results">
            {results.map((h) => (
              <li key={h.id}><button className="link plain" onClick={() => go(`recording/${s.id}/${h.id}`)}>
                <i className={kindOf(h, best)} />
                {h.outcome === "failed" && !h.quest && !h.readName && h.namePic?.startsWith("name")
                  ? <img className="result-title" src={`/pictures/${s.id}/${h.namePic}`} alt="The quest name as shown on the result screen" />
                  : <span translate="no">{questName(st, h)}{starsOf(st, h) ? <em> &#9733;{starsOf(st, h)}</em> : null}</span>}
                {h.guessed ? <span className="dim">Guessed from your next clear</span> : otherMonster(st, h) && <span className="dim">{otherMonster(st, h)}</span>}
                <b>{resultText(h)}</b>
              </button></li>
            ))}
          </ul>
        )}
        <ClipRows s={s} onOpen={setOpen} />
        {!job && <RecordingHealth s={s} />}
      </div>
      {open && <Player x={open} onClose={() => setOpen(null)} />}
      {ask && (s.source === "imported" || s.videoGone || !s.hunts.length ? (
        <Confirm title={s.source === "imported" ? "Remove this video from the library?" : s.videoGone ? "Delete these results?" : "Delete this recording?"} action={s.source === "imported" ? "Remove from library" : s.videoGone ? "Delete results" : "Move to Recycle Bin"} onClose={() => setAsk(false)}
          text={s.source === "imported" ? "The hunts found in it leave your records. The video file itself stays where it is." : s.videoGone ? "The video is already gone. This also takes its times out of your records. Clips you saved are kept." : `The video takes up ${sizeText(s.size)}. Clips you saved from it are kept.`}
          onYes={() => act(() => api("DELETE", `sessions/${s.id}`))} />
      ) : <DeleteDialog st={st} s={s} fast={fast} onClose={() => setAsk(false)} />)}
    </li>
  );
}

/** Videos are what takes up space, so by default only the video goes. */
function DeleteDialog({ st, s, fast, onClose }: { st: State; s: Session; fast: Hunt[]; onClose: () => void }) {
  const act = useAct();
  const [all, setAll] = useState(false), [clips, setClips] = useState(true), [busy, setBusy] = useState(false);
  const go = async () => {
    setBusy(true);
    await act(() => api("DELETE", all ? `sessions/${s.id}` : `sessions/${s.id}/video?clips=${clips && fast.length ? 1 : 0}`), "Moved to the Recycle Bin. Empty it to get the space back.");
    onClose();
  };
  return (
    <Dialog title="Delete this recording?" onClose={onClose}>
      <div className="choices">
        <label><input type="radio" checked={!all} onChange={() => setAll(false)} />Only the video, {sizeText(s.size)}. Its times and your records stay.</label>
        <label><input type="radio" checked={all} onChange={() => setAll(true)} />Everything. Its times leave your records too.</label>
      </div>
      {fast.length > 0 && !all && (
        <label className="also"><input type="checkbox" checked={clips} onChange={(e) => setClips(e.target.checked)} />{fast.length === 1 ? `Save a clip of your best run first, ${questName(st, fast[0])} ${clearText(fast[0].clearMs || 0)}` : `Save clips of your ${fast.length} best runs first`}</label>
      )}
      <div className="row end"><button className="btn" onClick={onClose}>Cancel</button><button className="btn danger" disabled={busy} onClick={go}>{busy ? "Deleting" : "Move to Recycle Bin"}</button></div>
    </Dialog>
  );
}
