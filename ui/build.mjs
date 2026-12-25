// Bundles the interface into ../internal/server/dist, where the Go build picks
// it up and packs it into the program.
import { build } from "esbuild";
import { cp, mkdir, rm } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const out = fileURLToPath(new URL("../internal/server/dist/", import.meta.url));
await rm(out, { recursive: true, force: true });
await mkdir(out, { recursive: true });
await build({
  entryPoints: { app: "src/main.tsx", style: "src/style.css" },
  bundle: true, minify: true, outdir: out, format: "esm", target: "chrome120", jsx: "automatic", jsxImportSource: "tr", alias: { "tr/jsx-runtime": fileURLToPath(new URL("src/tr/jsx-runtime.ts", import.meta.url)) },
  define: { "process.env.NODE_ENV": '"production"' }, loader: { ".woff": "file" }, assetNames: "[name]", legalComments: "linked",
});
await cp("src/index.html", out + "index.html");
await cp("src/icon.svg", out + "icon.svg");
