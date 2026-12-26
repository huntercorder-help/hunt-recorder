import { useEffect, useRef, useState } from "react";
import { Dialog, useAct, useTell } from "./bits";
import { beastText, clearText, dayText, questName, starsOf, weaponName } from "./format";
import { langNow, tr } from "./i18n";
import type { Hunt, Session, State, Timeline } from "./types";

const W = 1200, H = 675;
const C = { ground: "#1e2826", plate: "#283431", line: "#54665f", ink: "#edf1ea", ink2: "#a7b5ae", clear: "#c0911a", best: "#9d80f5", bestInk: "#b9a3ff", fail: "#de5577", health: "#8fb7a6" };

/** One picture of a result, to paste into a chat. All of it is drawn by this app. */
export function ResultPicture({ st, s, h, best, data, video, onClose }: { st: State; s: Session; h: Hunt; best: boolean; data: Timeline | null; video: HTMLVideoElement | null; onClose: () => void }) {
  const ref = useRef<HTMLCanvasElement>(null);
  const act = useAct(), tell = useTell();
  const [frame, setFrame] = useState(false);
  useEffect(() => {
    let off = false;
    (async () => {
      await Promise.all(["300", "400", "500", "600"].map((w) => document.fonts.load(`${w} 40px "Fira Sans"`))).catch(() => {});
      const g = ref.current?.getContext("2d");
      if (off || !g) return;
      const face = langNow() === 1 ? '"Fira Sans", "Yu Gothic UI", "Noto Sans CJK JP", sans-serif' : '"Fira Sans", "Microsoft JhengHei UI", "Noto Sans CJK TC", sans-serif';
      const text = (t: string, x: number, y: number, size: number, weight: number, colour: string, max = W - 2 * 64) => {
        g.fillStyle = colour;
        do { g.font = `${weight} ${size}px ${face}`; size -= 2; } while (g.measureText(t).width > max && size > 16);
        g.fillText(t, x, y);
        return g.measureText(t).width;
      };
      g.fillStyle = C.ground; g.fillRect(0, 0, W, H);
      if (frame && video && video.videoWidth) {
        const k = Math.max(W / video.videoWidth, H / video.videoHeight), w = video.videoWidth * k, v = video.videoHeight * k;
        g.drawImage(video, (W - w) / 2, (H - v) / 2, w, v);
        const shade = g.createLinearGradient(0, 0, W, 0);
        shade.addColorStop(0, "rgba(22,30,28,.94)"); shade.addColorStop(0.62, "rgba(22,30,28,.72)"); shade.addColorStop(1, "rgba(22,30,28,.38)");
        g.fillStyle = shade; g.fillRect(0, 0, W, H);
      }
      const X = 64, accent = best ? C.best : C.clear, monster = beastText(st, h), quest = questName(st, h);
      g.textBaseline = "alphabetic";
      const title = monster || quest, under = monster && !quest.includes(monster) ? quest : monster ? quest : "";
      text(title, X, 128, 72, 500, C.ink);
      let x = X;
      if (under && under !== title) x += text(under, x, 178, 30, 400, C.ink2, 760) + 16;
      if (starsOf(st, h)) text(`\u2605${starsOf(st, h)}`, x, 178, 30, 400, C.ink2);
      const tw = text(clearText(h.clearMs || 0), X - 6, 370, 172, 300, C.ink);
      if (best) text(tr("Personal best"), Math.min(X + tw + 22, W - 270), 370, 34, 500, C.bestInk, W - (X + tw + 22) - 40);
      const facts = [weaponName(h.weapon), h.faints >= 0 ? `${tr("Faints")} ${h.faints}` : "", h.healthSeen > 0.4 ? `${tr("Hits taken")} ${h.hits.length}` : "", dayText(new Date(s.began)) === tr("Today") ? new Date(s.began).toLocaleDateString(["en-GB", "ja-JP", "zh-TW"][langNow()]) : dayText(new Date(s.began))].filter(Boolean);
      x = X;
      for (const f of facts) x += text(f, x, 432, 30, 400, C.ink2) + 38;
      // The run itself: health over time, with every hit.
      const y0 = 484, hh = 92, x1 = W - X, len = Math.max(1, h.end - h.start), PX = (t: number) => X + ((t - h.start) / len) * (x1 - X);
      g.fillStyle = accent; g.fillRect(X, y0 + hh + 8, x1 - X, 10);
      const run = data && h.healthSeen > 0.4 ? data.t.map((t, i) => [t, data.health[i]]).filter(([t, v]) => t >= h.start && t <= h.end && v >= 0) : [];
      if (run.length > 4) {
        const top = Math.max(...run.map((r) => r[1])), PY = (v: number) => y0 + hh - (v / top) * (hh - 6);
        g.beginPath(); g.moveTo(PX(run[0][0]), y0 + hh);
        for (const [t, v] of run) g.lineTo(PX(t), PY(v));
        g.lineTo(PX(run[run.length - 1][0]), y0 + hh); g.closePath(); g.fillStyle = "rgba(143,183,166,.22)"; g.fill();
        g.beginPath(); run.forEach(([t, v], i) => (i ? g.lineTo(PX(t), PY(v)) : g.moveTo(PX(t), PY(v)))); g.strokeStyle = C.health; g.lineWidth = 3; g.lineJoin = "round"; g.stroke();
        g.fillStyle = C.fail; for (const x of h.hits) g.fillRect(PX(x.t) - 2, y0, 4, hh + 8);
      }
      g.textAlign = "right"; text(tr("Made with Hunt Recorder, a fan-made tool"), x1, H - 34, 20, 400, C.ink2); g.textAlign = "left";
    })();
    return () => { off = true; };
  }, [frame, h.id, st.lang]);
  const blob = () => new Promise<Blob>((ok, no) => ref.current!.toBlob((b) => (b ? ok(b) : no(new Error("The picture could not be made"))), "image/png"));
  const name = `${beastText(st, h) || questName(st, h)} ${clearText(h.clearMs || 0)}`.replace(/['"]/g, ".").replace(/[<>:/\\|?*]/g, "");
  return (
    <Dialog wide title="Result picture" onClose={onClose}>
      <canvas ref={ref} width={W} height={H} className="card" role="img" aria-label={name} />
      {!s.videoGone && <label className="also"><input type="checkbox" checked={frame} onChange={(e) => setFrame(e.target.checked)} />Use the paused moment of the video as the background</label>}
      <div className="row end">
        <button className="btn" onClick={onClose}>Close</button>
        <button className="btn" onClick={() => act(async () => { const a = document.createElement("a"), u = URL.createObjectURL(await blob()); a.href = u; a.download = name + ".png"; a.click(); setTimeout(() => URL.revokeObjectURL(u), 5000); }, "Saved to your downloads")}>Save picture</button>
        <button className="btn main" onClick={() => act(async () => { await navigator.clipboard.write([new ClipboardItem({ "image/png": blob() })]); tell("Picture copied. Paste it into your chat."); })}>Copy picture</button>
      </div>
    </Dialog>
  );
}
