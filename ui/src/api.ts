import { useEffect, useRef, useState } from "react";
import type { State, Status } from "./types";

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let r: Response;
  try {
    r = await fetch("/api/" + path, { method, headers: body === undefined ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new Error("Hunt Recorder is not running. Start it again from the Start menu or its folder.");
  }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `The app answered ${r.status}`);
  return j as T;
}

/** A quest that was restarted or left has no result, so it is not shown anywhere. */
const finished = (st: State): State => ({ ...st, sessions: st.sessions.map((s) => ({ ...s, hunts: s.hunts.filter((h) => h.outcome !== "unfinished") })) });

/** Keeps the whole app state fresh: a full copy when something changed, and small status updates in between. */
export function useAppState(): { state: State | null; lost: boolean; reload: () => Promise<void> } {
  const [state, setState] = useState<State | null>(null);
  const [lost, setLost] = useState(false);
  const busy = useRef(false), again = useRef(false);
  const load = useRef(async () => {
    if (busy.current) { again.current = true; return; }
    busy.current = true;
    try {
      do { again.current = false; setState(finished(await api<State>("GET", "state"))); setLost(false); } while (again.current);
    } catch { setLost(true); } finally { busy.current = false; }
  });
  useEffect(() => {
    const es = new EventSource("/api/events");
    es.onmessage = async (e) => {
      if (e.data === "state") return load.current();
      const s = await api<Status>("GET", "status").catch(() => null);
      if (s) setState((o) => (o ? { ...o, status: s } : o));
    };
    es.onerror = () => setLost(true);
    es.onopen = () => setLost(false);
    return () => es.close();
  }, []);
  const mode = state?.status.mode;
  useEffect(() => {
    if (mode !== "recording") return;
    const t = setInterval(async () => {
      const s = await api<Status>("GET", "status").catch(() => null);
      if (s) setState((o) => (o ? { ...o, status: s } : o));
    }, 1000);
    return () => clearInterval(t);
  }, [mode]);
  return { state, lost, reload: load.current };
}

/** The address after # decides which page shows. */
export function useRoute(): [string[], (to: string) => void] {
  const read = () => location.hash.replace(/^#\/?/, "").split("/").filter(Boolean).map(decodeURIComponent);
  const [r, set] = useState(read);
  useEffect(() => {
    const f = () => set(read());
    addEventListener("hashchange", f);
    return () => removeEventListener("hashchange", f);
  }, []);
  return [r, (to) => { location.hash = "/" + to; }];
}
