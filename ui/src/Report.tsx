import { useEffect, useState } from "react";
import { api } from "./api";
import { Dialog, useAct } from "./bits";

/** Shows everything a report contains before it goes anywhere. The app itself never sends it. */
export function ReportDialog({ onClose }: { onClose: () => void }) {
  const act = useAct();
  const [what, setWhat] = useState(""), [tech, setTech] = useState("");
  useEffect(() => { act(async () => setTech((await api<{ text: string }>("GET", "diagnostics")).text)); }, []);
  const all = () => `What happened\n${what.trim() || "(not described)"}\n\n${tech}`;
  return (
    <Dialog wide title="Report a problem" onClose={onClose}>
      <label className="field tall">What happened?<textarea autoFocus rows={4} value={what} onChange={(e) => setWhat(e.target.value)} placeholder="What did you do, what did you expect, and what happened instead?" /></label>
      <p className="gap">This is added to it. Your Windows user name is taken out. Nothing is sent by itself: copy the report or save it, and give it to the person who gave you this app.</p>
      <pre className="tech" translate="no">{tech}</pre>
      <div className="row end">
        <button className="btn" onClick={onClose}>Close</button>
        <button className="btn" disabled={!tech} onClick={() => act(async () => { const a = document.createElement("a"), u = URL.createObjectURL(new Blob([all().replace(/\r?\n/g, "\r\n")], { type: "text/plain" })); a.href = u; a.download = "Hunt Recorder report.txt"; a.click(); setTimeout(() => URL.revokeObjectURL(u), 5000); }, "Saved to your downloads")}>Save as a file</button>
        <button className="btn main" disabled={!tech} onClick={() => act(() => navigator.clipboard.writeText(all()), "Report copied")}>Copy report</button>
      </div>
    </Dialog>
  );
}
