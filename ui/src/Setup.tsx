import { api } from "./api";
import { useAct } from "./bits";
import { sizeText, WEAPONS, weaponLabel } from "./format";
import { GameOnlyToggle, LanguageRow, Row, OwnRisk, SoundToggle, TestRecording, useSave } from "./Settings";
import type { State } from "./types";

/** First start: three things have to happen in this order, so they are numbered. */
export function Setup({ st }: { st: State }) {
  const act = useAct(), save = useSave(st);
  const u = st.status.setup, step = !st.tools.ready ? 1 : u.busy || !u.test?.ok || u.test.verificationFailed ? 2 : 3;
  const pct = u.total > 0 ? u.done / u.total : 0;
  return (
    <main className="page setup">
      <div className="bar"><h1>Three steps, then play</h1><span className="spacer" />
        <select aria-label="Language of this app" value={st.settings.uiLanguage || st.lang} onChange={(e) => save({ uiLanguage: e.target.value })}><option value="en">English</option><option value="ja">日本語</option><option value="zh-Hant">繁體中文</option></select>
      </div>
      <ol className="steps">
        <li className={step === 1 ? "now" : "done"}>
          <h2>Get FFmpeg</h2>
          {st.tools.ready ? <p className="dim">FFmpeg {st.tools.version} is ready.</p> : (
            <>
              <p>FFmpeg is the free tool that does the filming. It is downloaded once, about 110 MB, from gyan.dev, the Windows build that ffmpeg.org links to, and checked against its published fingerprint.</p>
              {u.busy === "downloading" || u.busy === "checking" ? (
                <div className="progress" role="progressbar" aria-valuenow={Math.round(pct * 100)} aria-valuemin={0} aria-valuemax={100}><div style={{ width: `${pct * 100}%` }} /><span>{u.busy === "checking" ? "Checking what your graphics card can do" : u.total > 0 ? `${sizeText(u.done)} / ${sizeText(u.total)}` : "Connecting"}</span></div>
              ) : <button className="btn main" onClick={() => act(() => api("POST", "setup/install"))}>Download FFmpeg</button>}
              {u.error && <><p className="warn gap">{u.error}</p><p className="dim small gap">You can also put ffmpeg.exe and ffprobe.exe next to HuntRecorder.exe yourself and start the app again.</p></>}
            </>
          )}
        </li>
        <li className={step === 2 ? "now" : step > 2 ? "done" : "later"}>
          <h2>Record a test</h2>
          <p className={step === 2 ? "" : "dim"}>Choose Auto setup to test this window or desktop with a flashing bar and soft tones. You can also run a single test.</p>
          {step >= 2 && <TestRecording st={st} />}
        </li>
        <li className={step === 3 ? "now" : "later"}>
          <h2>Tell it how you play</h2>
          <LanguageRow st={st} />
          <Row label="Weapon you play most" id="w0"><select id="w0" value={st.settings.weapon} onChange={(e) => save({ weapon: e.target.value })}><option value="">Not set</option>{WEAPONS.map(([id]) => <option key={id} value={id}>{weaponLabel(st, id)}</option>)}</select></Row>
          <GameOnlyToggle st={st} />
          <SoundToggle st={st} />
          <OwnRisk />
          <div className="row">
            <button className="btn main" disabled={!st.tools.ready || !!u.busy} onClick={() => act(async () => { await api("PUT", "settings", { ...st.settings, setupDone: true }); })}>Finish setup</button>
            {step === 2 && !u.busy && <span className="dim">You can finish without a test.</span>}
          </div>
        </li>
      </ol>
    </main>
  );
}
