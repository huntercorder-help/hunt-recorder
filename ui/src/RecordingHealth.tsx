import { posText } from "./format";
import { recordingHealth } from "./health";
import { locale } from "./i18n";
import type { Session } from "./types";

const sound = { off: "Off", missing: "No audio track", track: "Audio track present", quiet: "Very quiet or silent", present: "Sound detected" };
const rate = (n: number) => n.toFixed(1) + " fps";

export function RecordingHealth({ s, onSeek }: { s: Session; onSeek?: (at: number) => void }) {
  const health = recordingHealth(s);
  if (!health) return null;
  const { capture: c, timing: t } = s;
  const totals = c?.totals;
  const { audio, checkAudio, lowRate, dropped } = health;
  return (
    <details className="recording-health">
      <summary>
        <b>Recording health</b>
        {t && <span translate="no">{rate(t.fps)}</span>}
        {checkAudio && <span className="warn">Check sound</span>}
        {dropped && <span className="warn">Dropped frames</span>}
        {lowRate && <span>Below cap during hunts</span>}
      </summary>
      <div className="health-body">
        <dl>
          {s.width > 0 && <div><dt>Picture size</dt><dd translate="no">{s.width} × {s.height}</dd></div>}
          {c && <div><dt>Frame rate cap</dt><dd translate="no">{c.limit} fps</dd></div>}
          {t && <div><dt>Video average</dt><dd translate="no">{rate(t.fps)}</dd></div>}
          {t?.huntFps && <div><dt>During detected hunts</dt><dd translate="no">{rate(t.huntFps)}</dd></div>}
          {(t || totals) && <div><dt>Video frames</dt><dd translate="no">{(t?.frames ?? totals?.frames)?.toLocaleString(locale())}</dd></div>}
          <div><dt>FFmpeg drops / duplicates</dt><dd>{totals ? <span translate="no">{totals.dropped} / {totals.duplicated}</span> : "Unavailable"}</dd></div>
          {t && <>
            <div><dt>95th percentile frame interval</dt><dd translate="no">{t.p95Ms === 250 ? "≥ " : ""}{t.p95Ms} ms</dd></div>
            <div><dt>Gaps of 250 ms or more</dt><dd>{t.gaps}</dd></div>
            {t.huntFps && t.gaps > 0 && <div><dt>Gaps during hunts</dt><dd>{t.huntGaps}</dd></div>}
            <div><dt>Longest interval</dt><dd translate="no">{t.longestMs} ms · {posText(t.longestAt, true)}</dd></div>
          </>}
          {s.pipeline && <div><dt>Capture method</dt><dd translate="no">{s.pipeline}</dd></div>}
          {audio && <div><dt>Recorded audio</dt><dd className={checkAudio ? "warn" : ""}>{sound[audio]}</dd></div>}
          {c?.sound && <div><dt>Game sound adjustment</dt><dd translate="no">{c.offsetMs > 0 ? "+" : ""}{c.offsetMs} ms</dd></div>}
        </dl>
        {t && t.gaps > 0 && <p>Loading screens and pauses can cause gaps. A gap alone cannot tell us how many frames were lost.</p>}
        {onSeek && t && t.gaps > 0 && !s.videoGone && <button className="link" onClick={() => onSeek(Math.max(0, t.longestAt - 1))}>Review longest gap</button>}
        {lowRate && (s.pipeline?.startsWith("window + h264_nvenc") ? <p>Close the game and run Auto setup in Settings to test window capture. Compare the frame rate during your next hunt.</p> : <p>The cap is a maximum. If playback looks uneven, try a lower picture size and compare another hunt.</p>)}
        {dropped && <p>FFmpeg reported dropped frames. Try closing other recording apps before your next hunt.</p>}
        {checkAudio && <p>Check the selected audio source and run the five-second test in Settings.</p>}
        {c?.sound && !checkAudio && <p>The adjustment was applied during capture. Use the five-second test in Settings to check sync.</p>}
      </div>
    </details>
  );
}
