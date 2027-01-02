import { isAttempt, needsReview } from "./session";
import { RecordingHealth } from "./RecordingHealth";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "./api";
import { Clock, Confirm, Dialog, useAct, useTell } from "./bits";
import { bookmarkLabel, beastName, bestIds, clearsLike, clearText, count, gapText, lengthText, monsterName, otherMonster, posText, questName, questOf, sizeText, timeText, dayIn, WEAPONS, weaponLabel, weaponName, starsOf } from "./format";
import { ResultPicture } from "./ResultPicture";
import { RunReport } from "./RunReport";
import { kindOf, resultText } from "./Tape";
import { Timeline, type Range } from "./Timeline";
import type { Clip, Hunt, Outcome, Session, State, Timeline as Data } from "./types";

const SPEEDS = [0.25, 0.5, 1, 1.5, 2];

export function Review({ st, sid, hid, go }: { st: State; sid: string; hid?: string; go: (to: string) => void }) {
  const s = st.sessions.find((x) => x.id === sid);
  const best = useMemo(() => bestIds(st), [st]);
  const act = useAct(), tell = useTell();
  const video = useRef<HTMLVideoElement>(null);
  const [data, setData] = useState<Data | null>(null);
  const [time, setTime] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);
  const [whole, setWhole] = useState(false);
  const [clip, setClip] = useState<Range | null>(null);
  const [saving, setSaving] = useState(false);
  const [edit, setEdit] = useState<{ index: number; t: number; previous: string; label: string } | null>(null);
  const [broken, setBroken] = useState(false);
  const h = s?.hunts.find((x) => x.id === hid) ?? (hid ? undefined : s?.hunts.find((x) => x.outcome === "clear") ?? s?.hunts[0]);

  useEffect(() => { setData(null); api<Data>("GET", `sessions/${sid}/timeline`).then(setData).catch(() => {}); }, [sid, s?.state]);
  const seek = useCallback((t: number) => { const v = video.current; if (v) { v.currentTime = Math.max(0, Math.min(t, (v.duration || 1e9) - 0.05)); setTime(v.currentTime); } }, []);
  const hidNow = h?.id, jump = useRef<number | null>(null);
  useEffect(() => { // opening a hunt jumps to a moment before its start
    const v = video.current;
    if (!v || !h) return;
    const to = jump.current ?? (needsReview(h) ? Math.max(h.start, (h.results || h.end) - 4) : h.start - 1);
    jump.current = null;
    const f = () => seek(to);
    if (v.readyState >= 1) f(); else v.addEventListener("loadedmetadata", f, { once: true });
    setClip(null);
    return () => v.removeEventListener("loadedmetadata", f);
  }, [hidNow, sid]);
  useEffect(() => { if (video.current) video.current.playbackRate = speed; }, [speed]);

  const watch = useCallback((t: number) => { seek(t); video.current?.play().catch(() => {}); }, [seek]);
  const play = useCallback(() => { const v = video.current; if (v) v.paused ? v.play().catch(() => {}) : v.pause(); }, []);
  const near = (d: number) => {
    if (!s?.hunts.length) return;
    const i = s.hunts.findIndex((x) => x.id === h?.id), n = s.hunts[Math.max(0, Math.min(s.hunts.length - 1, i + d))];
    if (n) go(`recording/${sid}/${n.id}`);
  };
  const addMark = useCallback(() => {
    if (!s || !video.current) return;
    const t = video.current.currentTime;
    act(() => api("POST", `sessions/${sid}/marks`, { t }), "Bookmark added");
  }, [s, sid]);
  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      if (el.closest("input,textarea,select,dialog") || e.ctrlKey || e.metaKey || e.altKey) return;
      const v = video.current;
      if (!v) return;
      const k = e.key;
      if (k === " " && el.tagName !== "BUTTON") play();
      else if (k === "ArrowLeft") seek(v.currentTime - (e.shiftKey ? 1 : 5));
      else if (k === "ArrowRight") seek(v.currentTime + (e.shiftKey ? 1 : 5));
      else if (k === ",") { v.pause(); seek(v.currentTime - 1 / 60); }
      else if (k === ".") { v.pause(); seek(v.currentTime + 1 / 60); }
      else if (k === "Home" && h) seek(h.start);
      else if (k === "n") near(1);
      else if (k === "p") near(-1);
      else if (k === "m") addMark();
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", f);
    return () => removeEventListener("keydown", f);
  });

  if (!s) return <main className="page empty"><h1>This recording is gone</h1><p>It may have been deleted or its folder moved.</p><div className="row"><button className="btn main" onClick={() => go("")}>Back to recordings</button></div></main>;
  const view: Range = whole || !h ? { a: 0, b: Math.max(1, s.duration) } : { a: Math.max(0, h.start - 4), b: Math.min(s.duration, (h.stop || Math.max(h.done || 0, h.end) + 3) + 2) };
  const huntRange = (x: Hunt): Range => ({ a: Math.max(0, x.start - 3), b: Math.min(s.duration, x.stop ? x.stop + 0.3 : Math.max(x.done || 0, x.end) + 4) });
  const saveClip = async () => {
    if (!clip) return;
    setSaving(true);
    const name = [h ? questName(st, h) : s.gameName, h?.clearMs ? clearText(h.clearMs) : "", h ? weaponName(h.weapon) : ""].filter(Boolean).join(" ");
    const c = await act(() => api<Clip>("POST", `sessions/${sid}/clips`, { Start: clip.a, End: clip.b, Name: name }));
    setSaving(false);
    if (c) {
      setClip(null);
      tell(<>Clip saved, {sizeText(c.size)}. <button className="link" onClick={() => act(() => api("POST", "open", { What: "clip", File: c.file }))}>Show file</button></>);
    }
  };
  const saveHunt = async () => {
    if (!h) return;
    setSaving(true);
    const c = await act(() => api<Clip>("POST", `sessions/${sid}/hunts/${h.id}/save`));
    setSaving(false);
    if (c) tell(<>Saved as its own video, {sizeText(c.size)}. <button className="link" onClick={() => act(() => api("POST", "open", { What: "clip", File: c.file }))}>Show file</button></>);
  };
  const inside = h && time >= h.start - 0.02 && time <= (h.done || h.end) + 0.5;
  const questMs = h ? Math.max(0, Math.min(time - h.start, h.clearMs ? h.clearMs / 1000 : h.end - h.start)) * 1000 : 0;
  return (
    <main className="review" onClickCapture={(e) => { if (e.detail) (e.target as HTMLElement).closest("button")?.blur(); }}>
      <div className="stage">
        <div className="screen">
          {s.videoGone ? <div className="broken"><p>The video of this recording was deleted. Its times stay in your records.</p></div> : <video ref={video} src={`/media/${sid}`} preload="metadata" onClick={play} onPlay={() => setPlaying(true)} onPause={() => setPlaying(false)} onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)} onSeeked={(e) => setTime(e.currentTarget.currentTime)} onError={() => setBroken(true)} onLoadedMetadata={() => setBroken(false)} />}
          {broken && <div className="broken"><p>This video cannot be played here. The file may have moved, or it uses a format this window does not support. Its hunts and times are still correct.</p></div>}
        </div>
        <div className="transport">
          <button className="btn icon" onClick={() => near(-1)} aria-label="Previous hunt" title="Previous hunt (P)"><Svg d="M4 3h2v10H4zM14 3v10L7 8z" /></button>
          <button className="btn icon big" onClick={play} aria-label={playing ? "Pause" : "Play"} title="Play or pause (Space)"><Svg d={playing ? "M3 2h4v12H3zM9 2h4v12H9z" : "M4 2l10 6-10 6z"} /></button>
          <button className="btn icon" onClick={() => near(1)} aria-label="Next hunt" title="Next hunt (N)"><Svg d="M10 3h2v10h-2zM2 3l7 5-7 5z" /></button>
          <span className="pos">{posText(time)} <span className="dim">/ {posText(s.duration)}</span></span>
          <span className="spacer" />
          <span className={inside ? "quest-clock on" : "quest-clock"} title="Time on the quest clock"><Clock ms={questMs} /></span>
          <span className="spacer" />
          <div className="seg" role="group" aria-label="Speed">{SPEEDS.map((v) => <button key={v} aria-pressed={v === speed} onClick={() => setSpeed(v)}>{v}&times;</button>)}</div>
          {!s.videoGone && <button className="btn" onClick={addMark} title="Bookmark this moment (M)">Bookmark</button>}
          {s.videoGone ? null : clip ? (
            <><button className="btn" onClick={() => setClip(null)}>Cancel</button><button className="btn main" disabled={saving} onClick={saveClip}>{saving ? "Saving" : `Save clip, ${lengthText(clip.b - clip.a)}`}</button></>
          ) : (
             <button className="btn" title="Choose a part and save it as a video" onClick={() => { setWhole(false); setClip(h ? huntRange(h) : { a: time, b: Math.min(s.duration, time + 30) }); }}>Make a clip</button>
          )}
        </div>
        <Timeline st={st} s={s} data={data} view={view} best={best} current={h?.id} video={video} clip={clip} onClip={setClip} onSeek={seek} onWatch={watch} onPick={(x, t) => { if (x.id === h?.id) return seek(t); jump.current = t; go(`recording/${sid}/${x.id}`); }} />
        <div className="under">
          <div className="seg" role="group" aria-label="Zoom"><button aria-pressed={!whole && !!h} disabled={!h} onClick={() => setWhole(false)}>This hunt</button><button aria-pressed={whole || !h} onClick={() => setWhole(true)}>Whole recording</button></div>
          <span className="dim">{clip ? "Drag the two handles to choose the clip. It is copied without losing quality." : "Space plays, arrows jump 5 s, comma and full stop step one frame."}</span>
        </div>
      </div>
      <aside className="side">
        {h ? <Details key={h.id} st={st} s={s} h={h} best={best} go={go} saving={saving} onSave={saveHunt} data={data} video={video} onSeek={seek} onWatch={watch} onClip={(r) => { setWhole(false); setClip(r); seek(r.a); }} /> : <><h1>{s.gameName}</h1><p className="dim">{s.state === "analysing" ? "Hunts appear here once the recording has been analysed." : s.analysed ? "No hunts were found in this recording. If there should be some, mark one by hand." : "This recording has not been searched for hunts."}</p>{s.state === "ready" && !s.analysed && !s.videoGone && <button className="btn gap" onClick={() => act(() => api("POST", `sessions/${sid}/analyse`))}>Find hunts</button>}</>}
        <RecordingHealth s={s} onSeek={broken ? undefined : (at) => { setWhole(true); seek(at); }} />
        {s.marks.length > 0 && <details className="others">
          <summary>Bookmarks</summary>
          {s.marks.map((mark, index) => ({ mark, index })).sort((a, b) => a.mark.t - b.mark.t).map(({ mark, index }) => (
            <div className="bookmark-row" key={index}>
              <button className="link" disabled={s.videoGone || broken} onClick={() => {
                if (mark.t < view.a || mark.t > view.b) setWhole(true);
                seek(mark.t);
              }}>{posText(mark.t)}</button>
              <span translate="no">{bookmarkLabel(mark.label)}</span>
              <button className="btn" onClick={() => setEdit({ index, t: mark.t, previous: mark.label, label: mark.label })}>Edit label</button>
            </div>
          ))}
        </details>}
        {edit && <Dialog title="Edit label" onClose={() => setEdit(null)}>
          <form onSubmit={async (e) => {
            e.preventDefault();
            const { index, ...changes } = edit;
            const saved = await act(() => api("PATCH", `sessions/${sid}/marks/${index}`, changes));
            if (saved) setEdit(null);
          }}>
            <label>Bookmark label <input autoFocus maxLength={100} value={edit.label} onChange={(e) => setEdit({ ...edit, label: e.target.value })} /></label>
            <div className="row"><button type="submit" className="btn main">Save</button><button type="button" className="btn" onClick={() => setEdit(null)}>Cancel</button></div>
          </form>
        </Dialog>}
        <section className="others">
          <h2>{count(s.hunts.filter(isAttempt).length, "try", "tries")} in this recording</h2>
          <p className="dim small">{s.gameName}, {dayIn(new Date(s.began))} {timeText(new Date(s.began))}, {s.width}&times;{s.height}</p>
          <ul>{s.hunts.map((x) => (
            <li key={x.id}><button className={x.id === h?.id ? "try on" : "try"} onClick={() => go(`recording/${sid}/${x.id}`)}>
              <i className={kindOf(x, best)} /><span><span className={x.guessed ? "dim" : ""} translate="no">{questName(st, x)}</span></span><b>{resultText(x)}</b>
            </button></li>
          ))}</ul>
          {s.analysed && !s.videoGone && s.state === "ready" && s.hunts.length > 0 && !showQuestLanguageCheck(st, s, h) && <p><button className="link small" onClick={() => act(() => api("POST", `sessions/${sid}/analyse`))}>Analyse again</button></p>}
          {!s.videoGone && <ManualHunt s={s} time={time} />}
          {s.clips.some((c) => !c.old) && <><h2>Saved videos</h2><ul>{s.clips.filter((c) => !c.old).map((c) => <li key={c.file}><button className="try" onClick={() => act(() => api("POST", "open", { What: "clip", File: c.file }))}><span translate="no">{c.name}</span><b className="dim">{sizeText(c.size)}</b></button></li>)}</ul></>}
          {s.warnings?.map((w) => <p key={w} className="warn small">{w}</p>)}
        </section>
      </aside>
    </main>
  );
}

export const Svg = ({ d }: { d: string }) => <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d={d} fill="currentColor" /></svg>;

function showQuestLanguageCheck(st: State, s: Session, h?: Hunt) {
  return !!h?.namePic && !h.readName && !questOf(st, h)?.name && !h.manual && !h.edited &&
    (h.outcome === "clear" || h.outcome === "failed") && !s.videoGone && s.state === "ready";
}

/** A missing name is a reason to check the language, never proof of a mismatch. */
export function QuestLanguageCheck({ st, s, h }: { st: State; s: Session; h: Hunt }) {
  const act = useAct();
  const [choice, setChoice] = useState("");
  const [saving, setSaving] = useState(false);
  if (!showQuestLanguageCheck(st, s, h)) return null;
  const language = choice || st.settings.language;
  const changed = language !== st.settings.language;
  const queued = st.status.jobs.some(job => job.id === s.id);
  const retry = () => act(async () => {
    setSaving(true);
    try {
      if (changed) await api("PUT", "settings", { ...st.settings, language });
      await api("POST", `sessions/${s.id}/analyse`);
    } finally { setSaving(false); }
  });
  return (
    <section className="review-box">
      <p>Could not read the quest name. Check that the language matches the text in the game.</p>
      <div className="row wrap">
        <label htmlFor="quest-language">Language of the game's text</label>
        <select id="quest-language" value={language} disabled={saving || queued} onChange={e => setChoice(e.target.value)}>
          {st.languages.map(([code, name]) => <option key={code} value={code} translate="no">{name}</option>)}
        </select>
      </div>
      {changed && <p className="dim small">This also changes the language used to read future hunts.</p>}
      <button className="btn gap" disabled={saving || queued} onClick={retry}>{changed ? "Save language and analyse again" : "Analyse again"}</button>
    </section>
  );
}

function Details({ st, s, h, best, go, saving, onSave, data, video, onSeek, onWatch, onClip }: { st: State; s: Session; h: Hunt; best: Set<string>; go: (to: string) => void; saving: boolean; onSave: () => void; data: Data | null; video: React.RefObject<HTMLVideoElement | null>; onSeek: (t: number) => void; onWatch: (t: number) => void; onClip: (r: Range) => void }) {
  const act = useAct();
  const [dlg, setDlg] = useState<"" | "quest" | "result" | "delete" | "picture">("");
  const [note, setNote] = useState(h.note || "");
  const patch = (b: object, msg?: string) => act(() => api("PATCH", `sessions/${s.id}/hunts/${h.id}`, b), msg);
  const q = questOf(st, h), like = clearsLike(st, h);
  const isBest = best.has(h.id);
  const others = like.filter((r) => r.h.id !== h.id).sort((a, b) => a.h.clearMs! - b.h.clearMs!);
  const rival = others[0];
  const playable = others.find(r => !r.s.videoGone);
  const pending = needsReview(h);
  const nextReview = s.hunts.find(x => needsReview(x) && x.start > h.start) ?? s.hunts.find(x => needsReview(x) && x.id !== h.id);
  const lost = h.hits.reduce((n, x) => n + x.loss, 0);
  return (
    <section className="details">
      {!q?.name && h.namePic && <img className="name-pic" src={`/pictures/${s.id}/${h.namePic}`} alt="The quest name as shown on the result screen" />}
      <h1 translate="no">{questName(st, h)}{starsOf(st, h) ? <em> &#9733;{starsOf(st, h)}</em> : null}</h1>
      {otherMonster(st, h) && <p className="beast" translate="no">{otherMonster(st, h)}</p>}
      <button className="link small" onClick={() => setDlg("quest")}>{h.guessed ? "Change quest" : q?.name ? "Change quest or monster" : "Name this quest"}</button>{h.guessed && <span className="dim small"> Guessed from your next clear</span>}
      <QuestLanguageCheck st={st} s={s} h={h} />
      {pending ? (
        <section className="review-box">
          <h2><i className="review" />Needs review</h2>
          <p>{h.outcome === "unfinished" ? "The hunt ended or the recording stopped before a result was visible." : "A time was visible, but the result could not be confirmed."}</p>
          {!!h.suggestedMs && <p>Detected time <b translate="no">{clearText(h.suggestedMs)}</b></p>}
          <p className="dim small">Excluded from attempts, records and challenges until you confirm the result.</p>
          <div className="row wrap">
            <button className="btn main" onClick={() => setDlg("result")}>Review result</button>
            {!s.videoGone && <button className="btn" onClick={() => onWatch(Math.max(h.start, (h.results || h.end) - 8))}>Watch ending</button>}
          </div>
        </section>
      ) : h.outcome === "clear" && !h.clearMs ? (
        <p className="outcome"><i className="clear" /><span>Cleared, but the result screen was not seen</span></p>
      ) : h.outcome === "clear" ? (
        <>
          <Clock ms={h.clearMs || 0} className={isBest ? "hero best" : "hero"} />
          <p className="versus">
            {isBest ? (rival ? <><b className="best-text">Personal best</b> {gapText(h.clearMs! - rival.h.clearMs!)} on your next fastest</> : <><b className="best-text">First clear</b> of this quest{h.weapon ? ` with ${weaponName(h.weapon).toLowerCase()}` : ""}</>)
              : rival ? <>{gapText(h.clearMs! - rival.h.clearMs!)} to your best, {clearText(rival.h.clearMs!)}</> : "No other clears to compare with yet"}
          </p>
        </>
      ) : <p className="outcome"><i className={h.outcome} />{`${h.outcome === "gaveup" ? "Gave up" : "Hunt failure"} after ${lengthText(h.end - h.start)}`}</p>}
      <div className="row wrap">
        {h.outcome === "clear" && !!h.clearMs && playable && !s.videoGone && <button className="btn main" onClick={() => go(`compare/${s.id}/${h.id}/${playable.s.id}/${playable.h.id}`)}>Compare both runs</button>}
        {!s.videoGone && <button className="btn" disabled={saving} onClick={onSave} title="The whole hunt with its result, as its own video">{saving ? "Saving" : "Save this hunt"}</button>}
        {!!h.clearMs && h.outcome === "clear" && <button className="btn" onClick={() => setDlg("picture")}>Result picture</button>}
        {!pending && <button className="btn" onClick={() => setDlg("result")}>{h.outcome === "clear" && !h.clearMs ? "Enter the time" : "Correct result"}</button>}
        {nextReview && <button className="link" onClick={() => go(`recording/${s.id}/${nextReview.id}`)}>Next review</button>}
      </div>
      {!!h.clearMs && h.outcome === "clear" && <RunReport h={h} data={data} other={rival} isBest={isBest} onSeek={onSeek} />}
      {!!h.down?.length && <Faints s={s} h={h} onWatch={onWatch} onClip={onClip} />}
      <dl className="facts">
        <dt><label htmlFor="weapon">Weapon</label></dt>
        <dd><select id="weapon" value={h.weapon || ""} onChange={(e) => patch({ Weapon: e.target.value })}><option value="">Not set</option>{WEAPONS.map(([id]) => <option key={id} value={id}>{weaponLabel(st, id)}</option>)}</select></dd>
        {(h.faints >= 0 || !!h.down?.length) && <><dt>Faints</dt><dd>{h.faints >= 0 ? h.faints : h.down!.length}</dd></>}
        {h.party > 0 && <><dt>Party size</dt><dd>{h.party}</dd></>}
        {h.healthSeen > 0.4 && <><dt>Hits taken</dt><dd>{h.hits.length}{h.hits.length > 0 && <span className="dim">, about {lost} health</span>}</dd></>}
        {!h.exact && <><dt>Start</dt><dd className="dim">Estimated from the result screen</dd></>}
      </dl>
      <textarea placeholder="Notes on this run" aria-label="Notes on this run" value={note} rows={2} onChange={(e) => setNote(e.target.value)} onBlur={() => note !== (h.note || "") && patch({ Note: note })} />
      {dlg === "picture" && <ResultPicture st={st} s={s} h={h} best={isBest} data={data} video={video.current} onClose={() => setDlg("")} />}
      {dlg === "quest" && <QuestDialog st={st} s={s} h={h} onClose={() => setDlg("")} />}
      {dlg === "result" && <ResultDialog h={h} onSave={(b) => { setDlg(""); patch(b, "Result corrected"); }} onRemove={() => setDlg("delete")} onClose={() => setDlg("")} />}
      {dlg === "delete" && <Confirm title="Remove this hunt?" action="Remove hunt" text="It leaves the list and your records. The video is not touched." onClose={() => setDlg("")} onYes={() => act(async () => { await api("DELETE", `sessions/${s.id}/hunts/${h.id}`); go(`recording/${s.id}`); })} />}
    </section>
  );
}

/** The seconds before every faint, and the hits that led to it. */
function Faints({ s, h, onWatch, onClip }: { s: Session; h: Hunt; onWatch: (t: number) => void; onClip: (r: Range) => void }) {
  return (
    <section className="faints">
      <h2>How you fainted</h2>
      <ul>{h.down!.map((f) => {
        const hits = h.hits.filter((x) => x.t >= f.from - 1 && x.t <= f.t + 1.6);
        return (
          <li key={f.t}>
            <p><b>{`Fainted at ${posText(f.t)}`}</b></p>
            {hits.map((x, i) => <button key={x.t} className="link small" onClick={() => onWatch(x.t - 2)}>{i === hits.length - 1 ? `${posText(x.t)}, last hit: about ${Math.round(x.loss)} health` : `${posText(x.t)}, hit: about ${Math.round(x.loss)} health`}</button>)}
            {!s.videoGone && <div className="row wrap"><button className="btn main" onClick={() => onWatch(f.from)}>{`Watch the last ${Math.round(f.t - f.from)} seconds`}</button><button className="btn" onClick={() => onClip({ a: f.from, b: Math.min(s.duration, f.t + 3) })}>Make a clip</button></div>}
          </li>
        );
      })}</ul>
      {h.faints > h.down!.length && <p className="dim small">Not every faint was found in the picture. In a party, the others count as well.</p>}
    </section>
  );
}

function QuestDialog({ st, s, h, onClose }: { st: State; s: Session; h: Hunt; onClose: () => void }) {
  const act = useAct();
  const q = questOf(st, h);
  const [name, setName] = useState(q?.name || h.readName || "");
  const [only, setOnly] = useState(!q || !!h.guessed);
  const [monster, setMonster] = useState(monsterName(st, h));
  const [rank, setRank] = useState<string | null>(null), [level, setLevel] = useState(starsOf(st, h));
  const known = [...new Set(st.quests.map((x) => x.name))].filter(Boolean);
  // Left as it was, the app may work it out again from the new name.
  const monsterId = () => { const t = monster.trim(); return t === monsterName(st, h) && name.trim() !== (q?.name || "") ? "" : st.monsters.find((m) => [m.tc, m.en, m.ja].some((n) => n && n.toLowerCase() === t.toLowerCase()))?.id || t; };
  const save = () => act(async () => {
    // The strength follows from the name until the player picks one.
    const edit = { Name: name, Monster: monsterId(), Stars: level, Rank: rank ?? (q && name.trim() === q.name ? undefined : "") };
    if (q && !only) await api("PUT", `quests/${q.id}`, edit);
    else { const { id } = await api<{ id: string }>("POST", "quests", { Name: name, Stars: level }); await api("PATCH", `sessions/${s.id}/hunts/${h.id}`, { Quest: id }); await api("PUT", `quests/${id}`, edit); }
    onClose();
  }, "Quest saved");
  return (
    <Dialog title="Which quest is this?" onClose={onClose}>
      {h.namePic && <img className="name-pic" src={`/pictures/${s.id}/${h.namePic}`} alt="The quest name as shown on the result screen" />}
      <form onSubmit={(e) => { e.preventDefault(); if (name.trim()) save(); }}>
        <label className="field">Quest name<input autoFocus value={name} onChange={(e) => setName(e.target.value)} list="known" placeholder="As shown on the result screen" /></label>
        <datalist id="known">{known.map((n) => <option key={n} value={n} />)}</datalist>
        <label className="field">Monster<input value={monster} onChange={(e) => setMonster(e.target.value)} list="beasts" placeholder="Shown on the timeline" /></label>
        <datalist id="beasts">{st.monsters.map((m) => <option key={m.id} value={beastName(m)} />)}</datalist>
        <label className="field">Strength<select value={rank ?? (q?.rank || "normal")} onChange={(e) => setRank(e.target.value)}><option value="normal">Normal</option><option value="tempered">Tempered</option><option value="arch">Arch-tempered</option></select></label>
        <label className="field">Quest level<select value={level} onChange={(e) => setLevel(+e.target.value)}><option value={0}>Not known</option>{Array.from({ length: 10 }, (_, i) => <option key={i} value={i + 1} translate="no">{`\u2605${i + 1}`}</option>)}</select></label>
        {q && !h.guessed && (
          <div className="choices">
            <label><input type="radio" checked={!only} onChange={() => setOnly(false)} />Rename the quest. Every hunt with this name on screen follows, now and later.</label>
            <label><input type="radio" checked={only} onChange={() => setOnly(true)} />Move only this hunt to another quest.</label>
          </div>
        )}
        <div className="row end"><button type="button" className="btn" onClick={onClose}>Cancel</button><button className="btn main" disabled={!name.trim()}>Save quest</button></div>
      </form>
    </Dialog>
  );
}

/** Reads 04'32"10, 4:32.10 or 43210 as a clear time. */
export function parseClear(t: string): number | null {
  const n = t.match(/\d+/g);
  if (!n) return null;
  let m = 0, s = 0, c = 0;
  if (n.length >= 3) [m, s, c] = [+n[0], +n[1], +n[2].padEnd(2, "0").slice(0, 2)];
  else if (n.length === 2) [m, s] = [+n[0], +n[1]];
  else { const d = n[0].padStart(6, "0"); [m, s, c] = [+d.slice(0, -4), +d.slice(-4, -2), +d.slice(-2)]; }
  return s < 60 && m < 60 && m * 6000 + s * 100 + c > 0 ? (m * 60 + s) * 1000 + c * 10 : null;
}

function ResultDialog({ h, onSave, onRemove, onClose }: { h: Hunt; onSave: (b: object) => void; onRemove: () => void; onClose: () => void }) {
  const detected = h.clearMs || h.suggestedMs;
  const [t, setT] = useState(detected ? clearText(detected) : "");
  const [f, setF] = useState(h.faints >= 0 ? String(h.faints) : "");
  const [o, setO] = useState<Outcome | "">(needsReview(h) ? "" : h.outcome);
  const ms = o === "clear" && t.trim() ? parseClear(t) : 0;
  return (
    <Dialog title="Correct this result" onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); if (o && ms !== null) onSave({ Outcome: o, ClearMs: ms, Faints: f === "" ? -1 : +f }); }}>
        <label className="field">Result<select value={o} onChange={(e) => setO(e.target.value as Outcome)}>{needsReview(h) && <option value="" disabled>Choose a result</option>}<option value="clear">Hunt complete</option><option value="failed">Hunt failure</option><option value="gaveup">Gave up</option></select></label>
        {o === "clear" && <label className="field">Clear time<input autoFocus placeholder="Leave blank if unknown" value={t} onChange={(e) => setT(e.target.value)} aria-invalid={ms === null} /></label>}
        {ms === null && <p className="warn small">Write it like 04&#39;32&quot;10</p>}
        <label className="field">Faints<input type="number" min={0} max={9} placeholder="Unknown" value={f} onChange={(e) => setF(e.target.value)} /></label>
        <div className="row"><button type="button" className="link" onClick={onRemove}>This is not a hunt</button><span className="spacer" /><button type="button" className="btn" onClick={onClose}>Cancel</button><button className="btn main" disabled={!o || ms === null}>Save result</button></div>
      </form>
    </Dialog>
  );
}

/** For the rare hunt that was missed: mark its start and end on the video. */
function ManualHunt({ s, time }: { s: Session; time: number }) {
  const act = useAct();
  const [from, setFrom] = useState<number | null>(null);
  if (s.state === "recording") return null;
  if (from === null) return <button className="link small" onClick={() => setFrom(time)}>A hunt is missing? Pause where it starts, then press here</button>;
  return (
    <p className="small manual">Starts at {posText(from, true)}. Now go to the moment the quest clock stops.<br />
      <button className="link" disabled={time <= from + 1} onClick={() => act(async () => { await api("POST", `sessions/${s.id}/hunts`, { Start: from, End: time, ClearMs: 0, Quest: "" }); setFrom(null); }, "Hunt added")}>It ends here ({clearText(Math.max(0, time - from) * 1000)})</button>{" "}
      <button className="link" onClick={() => setFrom(null)}>Cancel</button></p>
  );
}
