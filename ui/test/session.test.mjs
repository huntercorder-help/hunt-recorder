// node --test test/session.test.mjs (Node 22.18+)
import { test } from "node:test";
import assert from "node:assert/strict";
import { summarize, priorResults, practiceGoal, questGroups } from "../src/session.ts";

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
test("goals are achievable, scoped and use a strict upper bound", () => {
  assert.equal(practiceGoal([failed]).kind,"faintless");
  assert.equal(practiceGoal([{...clear,faints:1}]).kind,"faintless");
  assert.deepEqual(practiceGoal([clear]),{quest:"q",weapon:"ls",kind:"time",timeMs:360000,solo:false,target:3,limit:10});
});
