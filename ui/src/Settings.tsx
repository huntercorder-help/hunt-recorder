import { useEffect, useRef, useState, type ReactNode } from "react";
import { api } from "./api";
import { needsReview } from "./session";
import { Confirm, useAct, useTell } from "./bits";
import { sizeText, waitText, WEAPONS, weaponLabel } from "./format";
import { ReportDialog } from "./Report";
import type { Device, Settings as S, State } from "./types";

/** Bytes per hour, by the same rule the recorder uses. */
export function perHour(w: number, h: number, s: S) {
  if (s.height && h > s.height) { w = (w * s.height) / h; h = s.height; }
  const q = s.quality === "compact" ? 0.55 : s.quality === "high" ? 1.7 : 1;
  return ((20e6 * ((w * h) / 2073600) ** 0.75 * (s.fps / 60) ** 0.7 * q + 192000) / 8) * 3600;
}

export function useSave(st: State) {
  const act = useAct();
  return (patch: Partial<S>) => act(() => api("PUT", "settings", { ...st.settings, ...patch }));
}

export function Settings({ st }: { st: State }) {
  const s = st.settings, save = useSave(st), act = useAct(), tell = useTell();
  const [dev, setDev] = useState<{ out: Device[]; in: Device[] } | null>(null);
  const [report, setReport] = useState(false);
  const [extra, setExtra] = useState(s.extraGames.join(", "));
  useEffect(() => { api<{ out: Device[] | null; in: Device[] | null }>("GET", "devices").then((d) => setDev({ out: d.out || [], in: d.in || [] })).catch(() => setDev({ out: [], in: [] })); }, []);
  useEffect(() => setExtra(s.extraGames.join(", ")), [s.extraGames.join()]); // a reset empties it
  const last = st.sessions.find((x) => x.source === "recorded" && x.width);
  const [w, h] = last && !s.height ? [last.width, last.height] : [2560, 1440];
  const est = perHour(w, h, s);
  return (
    <main className="page settings">
      <Group title="Language">
        <Row label="Language of this app" id="ui"><select id="ui" value={s.uiLanguage} onChange={(e) => save({ uiLanguage: e.target.value })}><option value="">Same as Windows</option><option value="en">English</option><option value="ja">日本語</option><option value="zh-Hant">繁體中文</option></select></Row>
        <LanguageRow st={st} />
      </Group>
      <Group title="Recording">
        <Toggle label="Record whenever the game runs" on={s.auto} set={(auto) => save({ auto })}>Covers Monster Hunter Wilds, the Ascendance beta tests and the prologue demo.</Toggle>
        <GameOnlyToggle st={st} />
        <Row label="Quality" id="quality" help={`About ${sizeText(est)} per hour at ${s.height ? `${s.height}p` : `${w}\u00d7${h}`}.`}>
          <select id="quality" value={s.quality} onChange={(e) => save({ quality: e.target.value as S["quality"] })}><option value="compact">Smaller files</option><option value="balanced">Balanced</option><option value="high">Best picture</option></select>
        </Row>
        <Row label="Picture size" id="size"><select id="size" value={s.height} onChange={(e) => save({ height: +e.target.value })}><option value={0}>Same as the game</option><option value={1440}>1440p at most</option><option value={1080}>1080p at most</option></select></Row>
        <Row label="Frame rate" id="fps"><select id="fps" value={s.fps} onChange={(e) => save({ fps: +e.target.value })}><option value={30}>30 fps</option><option value={60}>60 fps</option><option value={120}>120 fps</option></select></Row>
        {!s.gameOnly && <Row label="What to capture" id="method" help={s.method === "screen" ? "Anything that covers the game is recorded too." : st.tools.window ? "Only the game window is recorded, even when something covers it." : "This FFmpeg version can only capture the whole screen."}>
          <select id="method" value={s.method} onChange={(e) => save({ method: e.target.value as S["method"] })}><option value="auto">Choose for me</option><option value="window">Game window</option><option value="screen">Whole screen</option></select>
        </Row>}
        <Toggle label="Show the mouse pointer" on={s.cursor} set={(cursor) => save({ cursor })} />
      </Group>
      <Group title="Sound">
        <SoundToggle st={st} />
        {s.sound && <Row label="Sound sync" id="sound-sync" help="The five-second test below can adjust game sound for future recordings on this PC. Microphone timing stays the same.">
          <select id="sound-sync" value={s.manualSoundSync ? "manual" : "auto"} onChange={e => save({ manualSoundSync: e.target.value === "manual", soundOffsetMs: 0 })}>
            <option value="auto">Automatic</option>
            <option value="manual">Manual (advanced)</option>
          </select>
        </Row>}
        {s.sound && s.manualSoundSync && <Row label="Manual offset" id="sound-offset" help="If you hear a hit before you see it, choose Later. If the sound trails the picture, choose Earlier. Applies to new recordings and tests. Microphone timing stays the same.">
          <select id="sound-offset" value={s.soundOffsetMs ?? 0} onChange={e => save({ soundOffsetMs: +e.target.value })}>
            {Array.from({ length: 61 }, (_,i) => (i-10)*10).map(ms => <option key={ms} value={ms}>
              {ms === 0 ? "Default (0 ms)" : ms > 0 ? `Later by ${ms} ms` : `Earlier by ${-ms} ms`}
            </option>)}
          </select>
        </Row>}
        {s.sound && !s.gameOnly && <Row label="From" id="out" help="Some controllers, such as the DualSense, show up as a sound device of their own. If recordings are silent, pick your headphones or speakers here."><DeviceSelect id="out" list={dev?.out} value={s.soundDevice} set={(soundDevice) => save({ soundDevice })} /></Row>}
        <Toggle label="Record my microphone" on={s.mic} set={(mic) => save({ mic })} />
        {s.mic && <Row label="Microphone" id="in"><DeviceSelect id="in" list={dev?.in} value={s.micDevice} set={(micDevice) => save({ micDevice })} /></Row>}
      </Group>
      <Group title="Hunts">
        <Toggle label="Find the hunts in new recordings" on={s.analyse} set={(analyse) => save({ analyse })}>Reads the finished video after the game has closed. Turn it off to use the app as a plain recorder.</Toggle>
        {s.analyse && <Row label="Weapon for new hunts" id="weapon"><select id="weapon" value={s.weapon} onChange={(e) => save({ weapon: e.target.value })}><option value="">Not set</option>{WEAPONS.map(([id]) => <option key={id} value={id}>{weaponLabel(st, id)}</option>)}</select></Row>}
      </Group>
      <Group title="Hotkeys">
        <p className="dim">To change a key, click it and press the new one. Backspace turns it off.</p>
        <Row label="Save this hunt as a video" id="k0" help="Press it once the result is on screen. The video is on the timeline a few seconds later, while the game stays open, and its ending is added by itself."><HotkeyInput id="k0" value={s.hotSave} set={(hotSave) => save({ hotSave })} /></Row>
        <Toggle label="Show a popup after pressing it" on={s.popup} set={(popup) => save({ popup })}>A small window in the corner of the screen for a few seconds. It is a normal Windows window: nothing is added to the game. It shows if the game runs in a borderless or normal window.</Toggle>
        <Row label="Bookmark a moment" id="k1"><HotkeyInput id="k1" value={s.hotMark} set={(hotMark) => save({ hotMark })} /></Row>
        <Row label="Start or stop recording" id="k2"><HotkeyInput id="k2" value={s.hotRecord} set={(hotRecord) => save({ hotRecord })} /></Row>
      </Group>
      <Group title="Files">
        <Row label="Recordings folder" id="folder" help={st.folder}><button id="folder" className="btn" onClick={() => act(async () => { const { path } = await api<{ path: string }>("POST", "pick", { Kind: "folder" }); if (path) await api("PUT", "settings", { ...s, folder: path }); })}>Change folder</button></Row>
        <Row label="Stop recording when free space drops below" id="free" help={`${sizeText(st.freeBytes)} free now.`}><select id="free" value={s.minFreeGB} onChange={(e) => save({ minFreeGB: +e.target.value })}>{[4, 8, 20, 50, 100].map((n) => <option key={n} value={n}>{n} GB</option>)}</select></Row>
        <KeepRow st={st} />
        <Row label="Backup of your records" id="backup" help="Times, quests, notes and graphs in one file, without the videos. Keep it on another drive or in the cloud, in case this PC breaks.">
          <button id="backup" className="btn" onClick={() => act(async () => { const { file } = await api<{ file: string }>("POST", "backup"); if (file) tell(`Backup saved: ${file}`); })}>Save a backup</button>
          <button className="btn" onClick={() => act(async () => { const r = await api<{ file: string; added?: number; known?: number }>("POST", "restore"); if (r.file) tell(r.added ? `${r.added} recordings restored, without their videos` : "Everything in that backup is already here"); })}>Restore a backup</button>
        </Row>
      </Group>
      <Group title="Windows">
        <Toggle label="Open the app when Windows starts" on={st.autoStart !== "off"} set={(On) => act(() => api("PUT", "autostart", { On }))}>{st.autoStart === "blocked" ? "Windows has switched it off. Open Windows Settings, Apps, Startup to allow it." : "It waits next to the clock, without a window. If Windows Security warns about it, leave this off and open the app before you play."}</Toggle>
        <UpdateRow st={st} />
        <Toggle label="Show notifications" on={s.notify} set={(notify) => save({ notify })} />
        <Row label="Also record these programs" id="extra" help="Program names such as Game.exe, separated by commas. Useful if a future beta test uses a different name."><input id="extra" value={extra} placeholder="None" onChange={(e) => setExtra(e.target.value)} onBlur={() => { const l = extra.split(",").map((x) => x.trim()).filter(Boolean); if (l.join() !== s.extraGames.join()) save({ extraGames: l }); }} /></Row>
      </Group>
      <Group title="Check that it works">
        <TestRecording st={st} />
        <Row label="Something is wrong?" id="diag" help="Describe it and add a short technical report, without your Windows user name. You see everything before you pass it on.">
          <button id="diag" className="btn" onClick={() => setReport(true)}>Report a problem</button>
          <button className="btn" onClick={() => act(() => api("POST", "open", { What: "logs" }))}>Open log folder</button>
        </Row>
        {report && <ReportDialog onClose={() => setReport(false)} />}
      </Group>
      <Group title="Start over"><ResetRow /></Group>
      <Group title="About this app">
        <p className="dim small">Hunt Recorder {st.version}. FFmpeg {st.tools.version || "not installed"}{st.encoderLabels.length ? ` (${st.encoderLabels[0]})` : ""}. A fan-made tool, not made or approved by Capcom. It films the screen like any recorder: it never opens the game&#39;s program, memory or files, adds nothing to the game and never presses anything.</p>
        <OwnRisk />
      </Group>
    </main>
  );
}

/** Says what stays, because "reset" sounds as if the recordings were going too. */
function ResetRow() {
  const act = useAct();
  const [ask, setAsk] = useState(false);
  return (
    <>
      <Row label="All settings back to default" id="reset" help="Your recordings, saved videos and records stay, and so do the recordings folder, both languages and your weapon."><button id="reset" className="btn" onClick={() => setAsk(true)}>Reset settings</button></Row>
      {ask && <Confirm title="Reset all settings?" action="Reset settings" onClose={() => setAsk(false)} onYes={() => act(() => api("POST", "settings/reset"), "Settings are back to default")}
        text="Quality, sound, hotkeys, notifications and the other choices on this page go back to how they were when the app was new. The microphone, opening with Windows and deleting old videos are switched off. No video or record is deleted." />}
    </>
  );
}

/** Shown before setup is finished and in Settings, for everybody who never opens the licence. */
export function OwnRisk() {
  return <p className="dim gap">Hunt Recorder is a free tool for recording your own gameplay and reviewing how it went. You use it at your own risk, and you are responsible for following the game&#39;s terms and the law where you live. As far as the law allows, the author is not responsible for account bans or suspensions, legal problems or lost data.</p>;
}

function Group({ title, children }: { title: string; children: ReactNode }) { return <section className="group"><h2>{title}</h2><div>{children}</div></section>; }

export function Row({ label, id, help, children }: { label: string; id: string; help?: ReactNode; children: ReactNode }) {
  return <div className="set"><label htmlFor={id}>{label}</label><div className="ctl">{children}</div>{help && <p className="help">{help}</p>}</div>;
}

export function Toggle({ label, on, set, children }: { label: string; on: boolean; set: (v: boolean) => void; children?: ReactNode }) {
  return <div className="set"><label><input type="checkbox" role="switch" checked={on} onChange={(e) => set(e.target.checked)} />{label}</label>{children && <p className="help">{children}</p>}</div>;
}

function DeviceSelect({ id, list, value, set }: { id: string; list?: Device[]; value: string; set: (v: string) => void }) {
  const def = list?.find((d) => d.default);
  return <select id={id} value={value} onChange={(e) => set(e.target.value)}><option value="">Windows default{def ? ` (${def.name})` : ""}</option>{list?.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}{value && list && !list.some((d) => d.id === value) && <option value={value}>Unplugged device</option>}</select>;
}

export function LanguageRow({ st }: { st: State }) {
  const save = useSave(st), act = useAct();
  const name = st.languages.find((l) => l[0] === st.settings.language)?.[1];
  return (
    <Row label="Language of the game's text" id="lang" help={!st.ocr.checked ? "Checking whether Windows can read it." : st.ocr.ready ? "Quest names are read automatically." : (
      <>Windows cannot read {name} yet, so you name each quest once and it is recognised by its looks from then on. To have names filled in for you, open Windows Settings, Time &amp; language, Language &amp; region, and add {name} as a language. <button className="link" onClick={() => act(() => api("POST", "setup/language"), "Checking again")}>Check again</button></>
    )}>
      <select id="lang" value={st.settings.language} onChange={(e) => save({ language: e.target.value })}>{st.languages.map(([c, n]) => <option key={c} value={c}>{n}</option>)}</select>
    </Row>
  );
}

/** Shown in setup as well: other people's voices are in the recording too, and they should know. */
export function SoundToggle({ st }: { st: State }) {
  const save = useSave(st);
  return <Toggle label="Record sound" on={st.settings.sound} set={(sound) => save({ sound })}>{st.settings.gameOnly ? "Only the game's own sound. Voice chat inside the game is part of it, so tell the people you talk to there and get their OK first." : "Everything this PC plays is recorded, including voice chat and music. Tell the people you talk to and get their OK first."} Your own microphone stays off unless you turn it on in Settings.</Toggle>;
}

export function GameOnlyToggle({ st }: { st: State }) {
  const save = useSave(st);
  return <Toggle label="Record only the game" on={st.settings.gameOnly} set={(gameOnly) => save({ gameOnly })}>Just the game&#39;s window and its own sound. Discord, music, notifications and other windows stay out. Needs Windows 11.</Toggle>;
}

/** What the button does, step by step, with the present step marked. */
function UpdateSteps({ st }: { st: State }) {
  const u = st.update, at = u.looking ? 0 : u.busy ? 2 : 1;
  const steps = ["Look for a newer version", "Wait until it can be installed", "Download it, check it and install it", "This window closes and opens again with the new version"];
  return (
    <div className="steps-box" role="status">
      <b>{u.looking ? "Looking for a newer version" : u.busy ? `Installing version ${u.version}` : `Version ${u.version} was found`}</b>
      <ol>{steps.map((t, i) => (i === 1 && at !== 1 ? null : <li key={t} className={i < at ? "done" : i === at ? "now" : ""}>{t}</li>))}</ol>
      <p>{u.wait ? waitText(u) : "You do not have to do anything. Your recordings and settings stay."}</p>
    </div>
  );
}

/** Where new versions come from is not shown: nobody has to know or enter it. */
function UpdateRow({ st }: { st: State }) {
  const save = useSave(st), act = useAct(), tell = useTell(), u = st.update, auto = st.settings.autoUpdate;
  const [ask, setAsk] = useState(false);
  const running = u.looking || u.busy || !!u.wait;
  const help = u.failed ? `Version ${u.version} was not installed. ${u.failed}`
    : u.error ? u.error
    : u.version && u.version === st.settings.skipVersion ? `You went back from version ${u.version}. The next one installs as usual.`
    : u.version ? `Version ${u.version} is available.`
    : u.checked ? `You have the newest version, ${st.version}.` : "Checking";
  const check = () => act(async () => {
    await api("POST", "update/check");
    const n = (await api<State>("GET", "state")).update;
    if (n.checked && !n.version) tell(`You have the newest version, ${st.version}.`);
  });
  return (
    <>
      <Toggle label="Install new versions by itself" on={auto} set={(autoUpdate) => save({ autoUpdate })}>Right after you open the app, or while its window is closed. Never while the game runs, or during a recording or analysis.</Toggle>
      <Toggle label="Get test versions first" on={st.settings.testVersions} set={(testVersions) => save({ testVersions })}>For the person who publishes this app. Everyone else gets a version only once it is no longer marked as a pre-release.</Toggle>
      {u.back && <Row label="Previous version" id="back" help="If a new version causes trouble. Your recordings and records stay."><button id="back" className="btn" disabled={u.busy} onClick={() => setAsk(true)}>{`Go back to ${u.back}`}</button></Row>}
      {ask && <Confirm title={`Go back to version ${u.back}?`} action="Go back" onClose={() => setAsk(false)} onYes={() => act(() => api("POST", "update/back"))} text={`The app restarts. Version ${st.version} is not installed again by itself, only a newer one.`} />}
      <Row label="App updates" id="update" help={running ? undefined : help}>
        <button id="update" className="btn" disabled={running} onClick={check}>{u.looking ? "Checking" : u.busy ? "Installing" : u.wait ? "Waiting" : "Check for updates"}</button>
      </Row>
      {running && <UpdateSteps st={st} />}
    </>
  );
}

/** Off unless chosen, because it deletes for good. */
function KeepRow({ st }: { st: State }) {
  const save = useSave(st), n = st.settings.keepDays;
  const [ask, setAsk] = useState(0);
  const old = (days: number) => st.sessions.filter((s) => s.source === "recorded" && s.state === "ready" && !s.keep && !s.videoGone && !s.hunts.some(needsReview) && Date.now() - new Date(s.began).getTime() > days * 864e5);
  const pick = (d: number) => (d && old(d).length ? setAsk(d) : save({ keepDays: d }));
  return (
    <>
      <Row label="Delete old videos by itself" id="keep" help="Recordings awaiting review are kept. Times and records stay, and your best runs are saved as clips first. Other old videos are permanently deleted.">
        <select id="keep" value={n} onChange={(e) => pick(+e.target.value)}><option value={0}>Never</option>{[3, 7, 14, 30, 90].map((d) => <option key={d} value={d}>After {d} days</option>)}</select>
      </Row>
      {!!ask && <Confirm title={old(ask).length === 1 ? "Delete one old video now?" : `Delete ${old(ask).length} old videos now?`} action="Delete old videos" onClose={() => setAsk(0)} onYes={() => save({ keepDays: ask })}
        text={`Recordings older than ${ask} days take up ${sizeText(old(ask).reduce((a, s) => a + s.size, 0))}. Their videos are deleted for good. Times and records stay, and your best runs are saved as clips first.`} />}
    </>
  );
}

function HotkeyInput({ id, value, set }: { id: string; value: string; set: (v: string) => void }) {
  const [wait, setWait] = useState(false);
  const key = (e: React.KeyboardEvent) => {
    if (e.key === "Tab") return;
    e.preventDefault();
    if (e.key === "Escape") return setWait(false);
    if (e.key === "Backspace" || e.key === "Delete") { set(""); return setWait(false); }
    if (["Control", "Shift", "Alt", "Meta"].includes(e.key)) return;
    const c = e.code, main = /^F\d+$/.test(c) ? c : /^Key[A-Z]$/.test(c) ? c.slice(3) : /^Digit\d$/.test(c) ? c.slice(5) : ["Insert", "Home", "End", "PageUp", "PageDown", "Pause"].includes(c) ? c : "";
    if (!main) return;
    set([e.ctrlKey && "Ctrl", e.altKey && "Alt", e.shiftKey && "Shift", main].filter(Boolean).join("+"));
    setWait(false);
  };
  return <button id={id} className={wait ? "btn hotkey wait" : "btn hotkey"} onClick={() => setWait(true)} onBlur={() => setWait(false)} onKeyDown={wait ? key : undefined}>{wait ? "Press the keys, or Backspace for none" : value || "None"}</button>;
}

/** Keeps the window moving during the trial: Windows only hands over a picture when something on it changes. */
function Sweep() {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    // A short pulse every 1.25 seconds gives the picture and sound a common
    // cue. Schedule ahead on the audio clock so rendering cannot delay a beep.
    const c = new AudioContext(), o = c.createOscillator(), g = c.createGain();
    o.frequency.value = 660;
    g.gain.value = 0;
    o.connect(g).connect(c.destination);
    o.start();
    ref.current?.parentElement?.scrollIntoView({ block: "nearest" });
    const period = 1.25;
    let next = period, id = 0;
    const f = (t: number) => {
      const now = c.currentTime;
      if (next < now) next = (Math.floor(now / period) + 1) * period;
      if (next <= now + 1) {
        g.gain.setValueAtTime(0, next);
        g.gain.linearRampToValueAtTime(0.06, next + 0.004);
        g.gain.setValueAtTime(0.06, next + 0.085);
        g.gain.linearRampToValueAtTime(0, next + 0.1);
        next += period;
      }
      if (ref.current) {
        ref.current.style.left = `${((t / 24) % 116) - 16}%`;
        ref.current.parentElement?.classList.toggle("pulse", now >= period && now % period < 0.1);
      }
      id = requestAnimationFrame(f);
    };
    id = requestAnimationFrame(f);
    return () => { cancelAnimationFrame(id); c.close(); };
  }, []);
  return <div className="sweep" role="progressbar" aria-label="Test recording in progress"><i ref={ref} /></div>;
}

/** A five-second trial that goes through exactly the same steps as a real recording. */
export function TestRecording({ st }: { st: State }) {
  const act = useAct();
  const testVideo = useRef<HTMLVideoElement>(null);
  const testButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (location.hash === "#/settings/sound-test") {
      testButton.current?.focus({ preventScroll: true });
      testButton.current?.scrollIntoView({ block: "center" });
    }
  }, []);
  const u = st.status.setup, t = u.test, busy = u.busy === "testing";
  const disabled = !!u.busy || !st.tools.ready || st.status.mode === "recording" || st.status.mode === "starting";
  const occupied = !!st.status.game || st.status.jobs.length > 0 || st.update.busy;
  const replayWithSound = () => {
    const preview = testVideo.current;
    if (!preview) return;
    preview.muted = false;
    preview.currentTime = 0;
    act(() => preview.play());
  };
  return (
    <div className="test">
      {st.settings.sound && !st.settings.manualSoundSync && <p className="dim">Keep the flashing bar visible. If the beeps are consistently out of sync, the test will adjust future recordings automatically.</p>}
      <div className="row wrap trial-actions">
        <button ref={testButton} className="btn" disabled={disabled} onClick={() => act(() => api("POST", "setup/test"))}>{busy && !u.automatic ? "Recording for five seconds" : t ? "Test again" : "Record a five-second test"}</button>
        <button className="btn main" disabled={disabled || occupied} onClick={() => act(() => api("POST", "setup/auto"))}>{busy && u.automatic ? u.verifying ? "Verifying sound timing" : u.comparing ? "Comparing capture methods" : "Testing this PC" : "Auto setup"}</button>
      </div>
      {!busy && <p className="small dim">{occupied ? "Close the game and let processing finish before running Auto setup." : "Auto setup checks disk space and tests recording. It may run extra five-second tests to compare capture methods or verify sound timing."}</p>}
      {busy && u.automatic && <p role="status">{u.verifying ? "Checking the adjustment before saving it. Keep the flashing bar visible." : "Keep this window open and the flashing bar visible."}</p>}
      {t && !busy && t.ok && <div className="trial-result">
        {t.encoder && <b translate="no">{t.encoder}</b>}
        {t.pipeline && <span className="small dim" translate="no">{t.pipeline}</span>}
        <span translate="no">{t.width} × {t.height} · {t.fps.toFixed(1)} fps</span>
        {st.settings.sound && <span className={t.peak > 0.002 ? "" : "warn"}>{t.peak > 0.002 ? "Sound was heard." : "No sound was heard. The test plays a soft tone, so check the sound settings."}</span>}
      </div>}
      {t?.ok && !busy && t.otherPipeline && <p className="small dim">Other method tested <span translate="no">{t.otherPipeline} · {t.otherFps?.toFixed(1)} fps</span></p>}
      {t?.ok && !busy && t.automatic && t.fps > 0 && t.fps < st.settings.fps * 0.8 && <p className="warn small">This test ran below the frame rate cap. Check Recording health after a hunt to see the in-game rate.</p>}
      {busy && <Sweep />}
      {t?.verificationFailed && !busy && <p className="warn">Auto setup could not verify sound timing. Your previous settings are unchanged.</p>}
      {t?.ok && !busy && !t.verificationFailed && st.settings.sound && t.peak > 0.002 && (
        t.verified && t.soundCalibrated ? <p className="recovered">Sound timing adjusted and verified within 60 ms.</p> :
        t.soundCalibrated ? <p className="small">Sound timing adjusted for future recordings. Test again to check the new timing.</p> :
        t.soundLeadMs == null ? <p className="dim small">Could not measure sync. Keep the test bar visible and try again.</p> :
        Math.abs(t.soundLeadMs) <= 60 ? <p className="small">The test beeps and flashes matched within 60 ms.</p> :
        t.soundLeadMs > 0 ? <p className="warn small">Sound was about {t.soundLeadMs} ms early in this test.</p> :
        <p className="warn small">Sound was about {-t.soundLeadMs} ms late in this test.</p>
      )}
      {t && !busy && t.ok && <><video ref={testVideo} key={t.made} src={`/media/test?${t.made}`} controls muted />
        {t.peak > 0.002 && <button className="link" onClick={replayWithSound}>Unmute to check audio</button>}</>}
      {t && !busy && !t.ok && t.automatic && <p className="warn small">{t.error}</p>}
      {t && !busy && !t.ok && !t.automatic && <p className="warn small">{t.error}. Press Report a problem in Settings and send the report to whoever is helping you. An outdated graphics driver can also cause this.</p>}
      {t && !busy && t.ok && t.error && <p className="warn small">{t.error}</p>}
    </div>
  );
}
