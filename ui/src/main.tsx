import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { api, useAppState, useRoute } from "./api";
import { Toasts, useAct } from "./bits";
import { Compare } from "./Compare";
import { count, posText, sizeText, waitText } from "./format";
import { setLang } from "./i18n";
import { Library, SavedVideos } from "./Library";
import { Records } from "./Records";
import { Review } from "./Review";
import { Settings, useSave } from "./Settings";
import { Setup } from "./Setup";
import type { State } from "./types";

function App() {
  const { state: st, lost } = useAppState();
  const [r, go] = useRoute();
  useEffect(() => { document.title = st?.status.mode === "recording" ? "Hunt Recorder, recording" : "Hunt Recorder"; }, [st?.status.mode]);
  if (!st) return lost ? <main className="page empty"><h1>Hunt Recorder has closed</h1><p>Start it again from its folder or the Start menu, then this window can be closed.</p></main> : null;
  setLang(st.lang);
  const first = !st.settings.setupDone;
  const showUpdate = !!st.update.version && st.update.version !== st.settings.skipVersion;
  const page = r[0] || "recordings";
  const tab = page === "recording" ? "recordings" : page === "compare" ? "records" : page;
  return (
    <>
      <header className="top">
        <img src="icon.svg" alt="" width="24" height="24" />
        {first ? <b className="brand">Hunt Recorder</b> : (
          <nav>{[["recordings", "Recordings"], ["saved", "Saved videos"], ["records", "Records"], ["settings", "Settings"]].map(([k, n]) => <a key={k} href={"#/" + k} aria-current={tab === k ? "page" : undefined}>{n}</a>)}</nav>
        )}
        <span className="spacer" />
        {!first && <StatusBar st={st} />}
      </header>
      {lost && <div className="banner bad">The connection to the app was lost. If it was closed, start it again.</div>}
      {!first && showUpdate && <UpdateBanner st={st} />}
      {!first && st.status.problem && <div className="banner bad">{st.status.problem} <a href="#/settings">Open settings</a></div>}
      {!first && !lost && page === "recordings" && st.status.promptSync && !st.status.problem && !showUpdate && <SoundReminder st={st} />}
      {first ? <Setup st={st} />
        : page === "recording" && r[1] ? <Review key={r[1]} st={st} sid={r[1]} hid={r[2]} go={go} />
        : page === "compare" && r[4] ? <Compare key={r.join("/")} st={st} ids={r.slice(1)} go={go} />
        : page === "records" ? <Records st={st} open={r[1]} go={go} />
        : page === "saved" ? <SavedVideos st={st} />
        : page === "settings" ? <Settings st={st} />
        : <Library st={st} go={go} />}
    </>
  );
}

function SoundReminder({ st }: { st: State }) {
  const save = useSave(st);
  return (
    <div className="banner new row wrap" role="status">
      <span>Before your next hunt, run a five-second test to sync game sound with video.</span>
      <a className="btn main" href="#/settings/sound-test">Open sound test</a>
      <button className="link" onClick={() => save({ syncReminder: false })}>Dismiss</button>
    </div>
  );
}

function UpdateBanner({ st }: { st: State }) {
  const act = useAct(), u = st.update;
  if (u.wait) return <div className="banner new">{waitText(u)}</div>;
  if (u.busy) return <div className="banner new">Installing version {u.version}. The window closes and opens again by itself.</div>;
  return (
    <div className="banner new">
      {u.failed ? <>Version {u.version} was not installed. {u.failed} </> : <>{st.settings.autoUpdate ? `${u.test ? "Test version" : "Version"} ${u.version} installs by itself when you close this window. You do not have to update by hand. ` : u.test ? `Test version ${u.version} is available. ` : `Hunt Recorder ${u.version} is available. `}</>}
      <button className="link" onClick={() => act(() => api("POST", "update/install"))}>{u.failed ? "Try again" : "Install now"}</button>
    </div>
  );
}

function StatusBar({ st }: { st: State }) {
  const act = useAct(), s = st.status;
  const pause = (Paused: boolean) => act(() => api("POST", "record/pause", { Paused }));
  if (s.mode === "recording")
    return (
      <div className="status rec">
        <i className="dot" /><span>Recording {s.game}</span><b className="num">{posText(s.elapsed)}</b>
        <span className="dim">{sizeText(s.bytes)}{s.marks ? `, ${count(s.marks, "bookmark")}` : ""}</span>
        {st.settings.sound && <span className="level" title="Sound level"><i style={{ transform: `scaleX(${Math.min(1, Math.sqrt(s.level) * 1.1)})` }} /></span>}
        <button className="btn" title="This hunt, or the one just finished, becomes its own video" onClick={() => act(() => api("POST", "record/keep"), "Saving. The video shows up on the timeline.")}>Save this hunt</button>
        <button className="btn" onClick={() => act(() => api("POST", "bookmark", { Label: "" }), "Bookmark added")}>Bookmark</button>
        <button className="btn" onClick={() => act(() => api("POST", "record/stop"))}>Stop</button>
      </div>
    );
  if (s.mode === "starting") return <div className="status"><i className="dot dimmed" />Starting to record {s.game}</div>;
  if (s.mode === "hidden") return <div className="status"><i className="dot dimmed" />{s.game} is minimised. Recording starts when you go back to it.</div>;
  if (s.mode === "game") return <div className="status"><i className="dot dimmed" />{s.game} is running, not recording <button className="btn main" onClick={() => act(() => api("POST", "record/start"))}>Record now</button></div>;
  if (s.mode === "paused") return <div className="status"><i className="dot dimmed" />Automatic recording is off <button className="btn" onClick={() => (s.paused ? pause(false) : act(() => api("PUT", "settings", { ...st.settings, auto: true })))}>Turn on</button></div>;
  if (s.mode === "setup") return <div className="status warn">FFmpeg is missing <a className="btn" href="#/settings" onClick={() => act(() => api("POST", "setup/install"))}>Download again</a></div>;
  return <div className="status"><i className="dot ready" />Waiting for the game</div>;
}

createRoot(document.getElementById("root")!).render(<Toasts><App /></Toasts>);
