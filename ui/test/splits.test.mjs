import { test } from "node:test";
import assert from "node:assert/strict";
import { splitReport } from "../src/splitTimes.ts";

const run = (start,clearMs,marks,extra={}) => ({
  s:{marks:marks.map(([label,t,save])=>({label,t:start+t,save}))},
  h:{start,end:start+clearMs/1000,clearMs,healthSeen:1,hits:[], ...extra}
});

test("compare from each quest start, partition boundary hits and reconcile with official times",()=>{
  const a=run(50,80320,[[" Open ",20],["Ride",55]],{hits:[{t:50},{t:70},{t:70.1},{t:131}]});
  const b=run(100,82530,[["ride",50],["OPEN",25]],{healthSeen:0});
  const {rows,skipped}=splitReport(a,b);
  assert.equal(skipped,false);
  assert.deepEqual(rows.map(r=>r.delta),[-5000,10000,-7210]);
  assert.deepEqual(rows.map(r=>r.gap),[-5000,5000,-2210]);
  assert.deepEqual(rows.map(r=>r.left.hits),[2,1,0]);
  assert.equal(rows[0].right.hits,undefined);
  assert.equal(rows.reduce((n,r)=>n+r.delta,0),rows.at(-1).gap);
});

test("ignore ambiguous, reversed, automated and out-of-hunt marks",()=>{
  const marks=[["Repeat",10],["repeat",11],["",8],["Save this hunt",30],["Saved as a video",31],["auto",12,true],["start",0],["post",101],["B",50],["A",40]];
  const {rows,skipped}=splitReport(run(0,100000,marks),run(0,100000,[...marks.slice(0,-2),["B",30],["A",35]]));
  assert.equal(skipped,true);
  assert.deepEqual(rows.map(x=>x.name),["A",""]);
  assert.ok(rows.every(x=>x.left.duration>0 && x.right.duration>0));
});

test("no common labels still gives a useful finish comparison",()=>{
  const {rows}=splitReport(run(0,13000,[["a",2]]),run(30,12700,[["b",2]]));
  assert.equal(rows.length,1);
  assert.equal(rows[0].delta,300);
});
