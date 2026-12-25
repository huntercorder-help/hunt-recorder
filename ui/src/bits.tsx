import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { clearText } from "./format";

/** A clear time set like the game's own, with quieter minute and second marks. */
export function Clock({ ms, className = "" }: { ms: number; className?: string }) {
  const t = clearText(ms);
  return (
    <span className={"clock " + className} aria-label={t}>
      <span aria-hidden="true">{t.slice(0, 2)}<i>&#39;</i>{t.slice(3, 5)}<i>&quot;</i>{t.slice(6)}</span>
    </span>
  );
}

type Toast = { id: number; text: ReactNode; bad?: boolean };
type Tell = (text: ReactNode, bad?: boolean) => void;
const ToastCtx = createContext<Tell>(() => {});
export const useTell = () => useContext(ToastCtx);

export function Toasts({ children }: { children: ReactNode }) {
  const [list, set] = useState<Toast[]>([]);
  const tell = useCallback<Tell>((text, bad) => {
    const id = Date.now() + Math.random();
    set((l) => [...l.slice(-2), { id, text, bad }]);
    setTimeout(() => set((l) => l.filter((t) => t.id !== id)), bad ? 9000 : 6000);
  }, []);
  return (
    <ToastCtx.Provider value={tell}>
      {children}
      <div className="toasts" role="status">{list.map((t) => <div key={t.id} className={t.bad ? "toast bad" : "toast"}>{t.text}</div>)}</div>
    </ToastCtx.Provider>
  );
}

/** Runs something and shows what went wrong if it fails. */
export function useAct() {
  const tell = useTell();
  return useCallback(async <T,>(f: () => Promise<T>, done?: ReactNode): Promise<T | undefined> => {
    try { const v = await f(); if (done) tell(done); return v; } catch (e) { tell((e as Error).message, true); return undefined; }
  }, [tell]);
}

export function Dialog({ title, onClose, children, wide, name }: { title: string; onClose: () => void; children: ReactNode; wide?: boolean; name?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => { const d = ref.current!; d.showModal(); return () => d.close(); }, []);
  return (
    <dialog ref={ref} className={wide ? "wide" : ""} onCancel={(e) => { e.preventDefault(); onClose(); }} onClick={(e) => { if (e.target === ref.current) onClose(); }}>
      <div className="dialog-body"><h2 translate={name ? "no" : undefined}>{title}</h2>{children}</div>
    </dialog>
  );
}

export function Confirm({ title, text, action, onYes, onClose }: { title: string; text: ReactNode; action: string; onYes: () => void; onClose: () => void }) {
  return (
    <Dialog title={title} onClose={onClose}>
      <p>{text}</p>
      <div className="row end"><button className="btn" onClick={onClose}>Cancel</button><button className="btn danger" onClick={() => { onClose(); onYes(); }}>{action}</button></div>
    </Dialog>
  );
}

export function useWidth<T extends HTMLElement>(): [React.RefObject<T | null>, number] {
  const ref = useRef<T>(null);
  const [w, set] = useState(0);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const o = new ResizeObserver(() => set(el.clientWidth));
    o.observe(el);
    set(el.clientWidth);
    return () => o.disconnect();
  }, []);
  return [ref, w];
}

export function Tip({ x, y, children }: { x: number; y: number; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  const [at, set] = useState({ left: -999, top: -999 });
  useLayoutEffect(() => {
    const r = ref.current!.getBoundingClientRect();
    set({ left: Math.min(innerWidth - r.width - 10, Math.max(10, x - r.width / 2)), top: y - r.height - 12 < 8 ? y + 20 : y - r.height - 12 });
  }, [x, y]);
  return <div ref={ref} className="tip" style={at}>{children}</div>;
}
