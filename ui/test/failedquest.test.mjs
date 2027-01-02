import test from "node:test";
import assert from "node:assert/strict";
import { build } from "esbuild";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";

const bundle = await build({
  stdin: { contents: 'export { QuestLanguageCheck } from "./src/Review"; export { TestRecording } from "./src/Settings"; export { BlockText } from "./src/Tape"; export { Library } from "./src/Library";', resolveDir: fileURLToPath(new URL("../", import.meta.url)) },
  platform: "node", format: "cjs", packages: "external", jsx: "automatic", bundle: true, write: false,
});
const mod = { exports: {} };
new Function("require", "module", bundle.outputFiles[0].text)(createRequire(import.meta.url), mod);
const { BlockText, Library } = mod.exports;
const title = "走出孤獨重獲自由";
const h = { id: "one", quest: "q", outcome: "failed", weapon: "ls", stars: 10, faints: 3, hits: [], start: 1, end: 146 };
const st = {
  quests: [{ id: "q", name: title, stars: 10, monster: "arkveld", rank: "arch" }],
  monsters: [{ id: "arkveld", en: "Arkveld" }],
  status: { jobs: [] }, settings: {}, freeBytes: 0,
  sessions: [{ id: "s", source: "recorded", began: "2027-01-02T00:01:00Z", state: "ready", duration: 200, size: 123, hunts: [h], clips: [] }],
};
const label = hunt => renderToStaticMarkup(createElement(BlockText, { st, h: hunt, width: 600, size: 15 }));

test("a failed hunt shows its title and difficulty on the timeline and in the latest results", () => {
  assert.match(label(h), /走出孤獨重獲自由 ★10/);
  const page = renderToStaticMarkup(createElement(Library, { st, go() {} }));
  assert.match(page, /<ul class="results">.*走出孤獨重獲自由.*<b>Hunt failure<\/b>/s);
  assert.match(page, /走出孤獨重獲自由 · Long sword/);
});

test("failure stripes have a readable fallback without claiming a guessed name", () => {
  assert.match(label({ ...h, quest: "" }), /Hunt failure/);
  assert.doesNotMatch(label({ ...h, guessed: true }), /走出孤獨/);
});

test("a missing text match still displays the saved title strip on the latest failure", () => {
  const hunt = { ...h, quest: "", namePic: "name1.png" };
  const state = { ...st, sessions: [{ ...st.sessions[0], hunts: [hunt] }] };
  const page = renderToStaticMarkup(createElement(Library, { st: state, go() {} }));
  assert.match(page, /class="result-title" src="\/pictures\/s\/name1.png"/);
});

test("review offers the language check for unreadable result titles only", () => {
  const state = { ...st, settings: { language: "en" }, languages: [["en", "English"], ["zh-Hant", "繁體中文"]] };
  const render = (hunt, session = {}) => renderToStaticMarkup(createElement(mod.exports.QuestLanguageCheck,
    { st: state, h: hunt, s: { ...st.sessions[0], ...session } }));
  const unknown = { ...h, quest: "", namePic: "name1.png" };
  assert.match(render(unknown), /Could not read the quest name/);
  assert.match(render(unknown), /繁體中文/);
  assert.match(render({ ...unknown, outcome: "clear" }), /Analyse again/);
  for (const changes of [{ outcome: "gaveup" }, { namePic: "" }, { readName: title }, { quest: "q" }, { manual: true }, { edited: true }]) {
    assert.equal(render({ ...unknown, ...changes }), "");
  }
  assert.equal(render(unknown, { videoGone: true }), "");
  assert.equal(render(unknown, { state: "analysing" }), "");
});

test("auto setup shows both measured rates and flags a slow result", () => {
  const render = fps => renderToStaticMarkup(createElement(mod.exports.TestRecording, { st: {
    ...st, settings: { sound: true, fps: 60 }, tools: { ready: true }, update: {},
    status: { jobs: [], setup: { test: { ok: true, automatic: true, width: 1920, height: 1080, fps,
      pipeline: "window + h264_nvenc (GPU only)", otherPipeline: "window + h264_nvenc", otherFps: 32.5, peak: 0.5, verified: true, soundLeadMs: 0 } } },
  } }));
  const page = render(59.1);
  assert.match(page, /59.1 fps/);
  assert.match(page, /32.5 fps/);
  assert.doesNotMatch(page, /below the frame rate cap/);
  assert.match(render(33.2), /below the frame rate cap/);
});
