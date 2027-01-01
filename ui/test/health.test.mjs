import test from "node:test";
import assert from "node:assert/strict";
import { minutesRemaining, recordingHealth } from "../src/health.ts";

const capture = { limit: 60, sound: true, mic: false, offsetMs: 0 };
test("legacy sessions and live recordings have no final report", () => {
  assert.equal(recordingHealth({ state: "ready" }), null);
  assert.equal(recordingHealth({ state: "recording", capture }), null);
});
test("imports and menu pauses never imply dropped frames", () => {
  const timing = { fps: 20, gaps: 10, huntFps: 55 };
  const report = recordingHealth({ capture, timing });
  assert.equal(report.lowRate, false);
  assert.equal(report.dropped, false);
  const imported = recordingHealth({ timing: { ...timing, huntFps: 20 }, audio: "missing" });
  assert.equal(imported.lowRate, false);
  assert.equal(imported.checkAudio, false);
  assert.equal(imported.dropped, false);
});
test("FFmpeg counters and low rate are independent", () => {
  const slow = recordingHealth({ capture, timing: { fps: 32, huntFps: 33 } });
  assert.ok(slow.lowRate && !slow.dropped);
  const drops = recordingHealth({ capture: { ...capture, totals: { dropped: 2 } }, timing: { huntFps: 59 } });
  assert.ok(drops.dropped && !drops.lowRate);
});
test("only warn for missing or quiet audio when sound was requested", () => {
  const muted = recordingHealth({ capture: { ...capture, sound: false }, audio: "missing" });
  assert.equal(muted.audio, "off");
  assert.equal(muted.checkAudio, false);
  assert.equal(recordingHealth({ capture, audio: "track" }).checkAudio, false);
  assert.equal(recordingHealth({ capture, audio: "missing" }).checkAudio, true);
  assert.equal(recordingHealth({ capture: { ...capture, sound: false, mic: true }, audio: "quiet" }).checkAudio, true);
});

test("remaining time excludes the reserve and ignores incomplete measurements", () => {
  const gb = 2 ** 30;
  assert.equal(minutesRemaining(10 * gb, 8, gb, 300), 10);
  assert.equal(minutesRemaining(7 * gb, 8, gb, 300), 0);
  assert.equal(minutesRemaining(undefined, 8, gb, 300), undefined);
  assert.equal(minutesRemaining(10 * gb, 8, 0, 300), undefined);
  assert.equal(minutesRemaining(10 * gb, 8, gb, 10), undefined);
});
