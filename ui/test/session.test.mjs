// node --test test/session.test.mjs (Node 22.18+)
import { test } from "node:test";
import assert from "node:assert/strict";
import { needsReview, summarize, priorResults, recommend, questGroups } from "../src/session.ts";

const clear = { quest:"q", weapon:"ls", outcome:"clear", healthSeen:0.8, hits:[{}], faints:0, clearMs:345000 };
const failed = { ...clear, outcome:"failed", faints:3, clearMs:15000 };
const quit = { ...clear, outcome:"gaveup", faints:-1, healthSeen:0.2, hits:[] };
const session = (day,hunts) => ({source:"recorded", state:"ready", began:"2026-12-0"+day, hunts});

test("give-ups and untimed clears count, unknown measurements do not become zero", () => {
  const stats = summarize([clear, failed, quit, {...clear,clearMs:0}, {...clear,outcome:"unfinished"}]);
  assert.deepEqual(stats, {tries:4, clears:2, failed:1, gaveUp:1, rate:50, average:345000, best:clear, hits:1, faints:undefined});
  assert.equal(summarize([quit]).hits, undefined);
  assert.equal(summarize([failed]).best, undefined);
  assert.equal(summarize([clear, failed]).faints,3);
});
test("compare only earlier recorded sessions of the same quest and weapon", () => {
  const current = session(5,[clear,failed,{...clear,weapon:"gs"}]);
  const older = session(1,[{...clear,clearMs:330000}]);
  const imported = {...session(4,[{...clear,clearMs:320000}]),source:"imported"};
  const all = [session(6,[{...clear,clearMs:1000}]),current,imported,session(3,[{...clear,quest:"b"},{...clear,weapon:"gs"}]),session(2,[failed]),older];
  assert.deepEqual(questGroups(current).map(([,list])=>list.length),[2,1]);
  const result = priorResults(all,current,clear);
  assert.equal(result.previous.failed,1);
  assert.equal(result.priorBest,320000);
  assert.equal(priorResults(all,current,{...clear,quest:""}).previous,undefined);
});
test("recommendations change with the evidence, never treating unknown faints as zero", () => {
  const suggest = hunts => {
    const s = session(2, hunts);
    return recommend([s],s,clear).goal;
  };
  assert.equal(suggest([failed]).kind,"clear");
  assert.equal(suggest([{...clear,faints:1}]).kind,"faintless");
  assert.equal(suggest([{...clear,faints:-1,clearMs:0}]).kind,"streak");
  assert.equal(suggest([clear,failed,failed]).kind,"streak");
  assert.deepEqual(suggest([clear]),{quest:"q",weapon:"ls",kind:"time",timeMs:360000,solo:false,target:3,limit:10});
  assert.equal(suggest([clear,clear,{...clear,clearMs:355000},{...clear,clearMs:357000}]).timeMs,333000);
  assert.equal(suggest(Array(5).fill(clear)).timeMs,340010);
});
test("only the last ten matching recorded attempts up to this session influence form", () => {
  const s = session(4, [quit, {...clear,weapon:"gs"}]);
  const all = [session(5,[clear]),s,{...session(3,[clear]),source:"imported"},session(2,Array(9).fill(failed)),session(1,[clear])];
  const rec = recommend(all,s,quit);
  assert.equal(rec.count,10);
  assert.equal(rec.goal.kind,"clear");
});

test("pending results stay out of attempts, PBs and recommendations until confirmed", () => {
  const pending = { ...clear, outcome: "review", suggestedMs: 123000, clearMs: 0 };
  const interrupted = { ...pending, outcome: "unfinished", suggestedMs: undefined };
  const before = session(1,[clear]);
  const after = session(2,[pending,interrupted]);
  assert.ok(needsReview(pending) && needsReview(interrupted));
  assert.equal(summarize(after.hunts).tries,0);
  assert.deepEqual(questGroups(after),[]);
  assert.deepEqual(summarize([clear,...after.hunts]),summarize([clear]));
  assert.deepEqual(recommend([after,before],after,clear),recommend([before],after,clear));
  const confirmed = { ...pending, outcome: "clear", clearMs: pending.suggestedMs };
  assert.equal(needsReview(confirmed),false);
  assert.equal(summarize([confirmed,interrupted]).tries,1);
  assert.equal(summarize([confirmed,interrupted]).best,confirmed);
});
