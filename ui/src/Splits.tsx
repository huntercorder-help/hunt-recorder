import { useMemo, useState } from "react";
import { api } from "./api";
import { useAct } from "./bits";
import { clearText, gapText, type Ref } from "./format";
import { checkpoints, labelKey, splitReport, usableLabel } from "./splitTimes";

type Props = {
  a: Ref; b: Ref; clock: number; offset: number; playing: boolean;
  align: (left: number, right: number) => void;
};

const time = (ms:number) => clearText(Math.round(ms / 10) * 10);
const color = (d:number) => d < 0 ? "ahead" : d > 0 ? "behind" : "";

export function Splits({ a, b, clock, offset, playing, align }: Props) {
  const [label,setLabel] = useState("");
  const [busy,setBusy] = useState(false);
  const act = useAct();
  const {rows,skipped} = useMemo(() => splitReport(a,b),[a.h,b.h,a.s.marks,b.s.marks]);
  const mark = (r:Ref, elapsed:number, button:string) => {
    const t = r.h.start + elapsed;
    const exists = checkpoints(r).has(labelKey(label));
    const valid = usableLabel(label) && Math.round(elapsed*1000)>0 && Math.round(elapsed*1000)<r.h.clearMs! && t<=r.h.end && t<=r.s.duration;
    return <button className="btn" type="button" disabled={busy || playing || exists || !valid} onClick={async () => {
      setBusy(true);
      await act(() => api("POST", `sessions/${r.s.id}/marks`, { t, label:label.trim() }),"Bookmark added");
      setBusy(false);
    }}><span>{button}</span>{exists && " ✓"}</button>;
  };
  return <details className="splits">
    <summary>Split comparison</summary>
    <div className="split-panel">
      <p className="dim small">Pause at the same event in each run. Give it a unique name and mark each side separately. You can also rename bookmarks in Review.</p>
      <div className="row wrap">
        <input placeholder="Checkpoint name" aria-label="Checkpoint name" value={label} maxLength={100} onChange={e => setLabel(e.target.value)} />
        {mark(a,clock,"Mark left")}{mark(b,clock+offset,"Mark right")}
        <span className="spacer" />
        <span className="dim small">Negative means the left run is faster.</span>
      </div>
      {skipped && <p className="small dim">Only unique, matching bookmarks in the same order are used.</p>}
      {(!a.h.exact || !b.h.exact) && <p className="small dim">Quest start was estimated. Checkpoint times are approximate.</p>}
      <table className="num">
        <thead><tr><th>Checkpoint</th><th>Left time</th><th>Right time</th><th>Total gap</th><th>Left split</th><th>Right split</th><th>Split gap</th><th>Hits (L / R)</th></tr></thead>
        <tbody>{rows.map(row => <tr key={row.name}>
          <th scope="row"><button className="link" onClick={() => align(row.left.end/1000,row.right.end/1000)}>
            {row.name ? <span translate="no">{row.name}</span> : "Finish"}</button></th>
          <td>{time(row.left.end)}</td><td>{time(row.right.end)}</td><td className={color(row.gap)}>{gapText(row.gap)}</td>
          <td>{time(row.left.duration)}</td><td>{time(row.right.duration)}</td><td className={color(row.delta)}>{gapText(row.delta)}</td>
          <td>{row.left.hits ?? "—"} / {row.right.hits ?? "—"}</td>
        </tr>)}</tbody>
      </table>
      <p className="small dim">Select a checkpoint to align both videos. Quest start restores the original timing.</p>
    </div>
  </details>;
}
