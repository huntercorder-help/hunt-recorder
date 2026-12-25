import { Fragment, jsx as jsx0, jsxs as jsxs0 } from "react/jsx-runtime";
import { langNow, tr } from "../i18n";

/**
 * Every visible text passes through here on its way to the page, so screens are
 * written in plain English and shown in the chosen language. Pieces of text
 * that stand next to each other are one text. Names a player typed or the game
 * showed are marked translate="no".
 */
const ATTRS = ["title", "aria-label", "placeholder", "alt"];
type Props = Record<string, unknown> & { children?: unknown };

function kids(c: unknown): unknown {
  if (typeof c === "string") return tr(c);
  if (!Array.isArray(c)) return c;
  const out: unknown[] = [];
  let run = "", parts = 0, first = 0;
  const flush = () => { if (parts) { out[first] = tr(run); } run = ""; parts = 0; };
  c.forEach((x, i) => {
    if (typeof x === "string" || typeof x === "number") { if (!parts) first = i; run += x; parts++; out.push(""); }
    else { if (x !== null && x !== undefined && typeof x !== "boolean") flush(); out.push(x); }
  });
  flush();
  return out;
}

function fix(type: unknown, p: Props): Props {
  if (!langNow() || p.translate === "no" || (typeof type !== "string" && type !== Fragment)) return p;
  const o: Props = { ...p, children: kids(p.children) };
  if (typeof type === "string") for (const a of ATTRS) if (typeof o[a] === "string") o[a] = tr(o[a] as string);
  return o;
}
type J = typeof jsx0;
export const jsx: J = (t, p, k) => jsx0(t, fix(t, p as Props), k);
export const jsxs: J = (t, p, k) => jsxs0(t, fix(t, p as Props), k);
export { Fragment };
