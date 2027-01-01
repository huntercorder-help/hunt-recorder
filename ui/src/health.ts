import type { Session } from "./types";

export function recordingHealth(s: Session) {
  const { capture, timing } = s;
  if (s.state === "recording" || (!capture && !timing && !s.audio)) return null;
  const disabled = capture && !capture.sound && !capture.mic;
  const audio = disabled ? "off" as const : s.audio;
  const checkAudio = !!capture && (audio === "quiet" || audio === "missing");
  // Keep cap comparisons out of imports and menus. A low saved rate
  // does not identify the source of the slowdown.
  const lowRate = !!capture && !!timing?.huntFps && timing.huntFps < capture.limit * 0.8;
  const dropped = (capture?.totals?.dropped ?? 0) > 0;
  return { audio, checkAudio, lowRate, dropped };
}
