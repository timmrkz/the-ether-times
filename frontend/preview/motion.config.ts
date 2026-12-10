// The motion bench: the Controls and motion artboard, built from the
// app's own buttons and marks of work in hand, on one page.
//
//   make motion
//
// It is a page of its own rather than a state of the app, because seeing
// every mark at once in the app would mean starting several jobs and
// catching them at the right moment. It is in preview/ and never in the
// build the app embeds.
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { resolve } from "node:path";

const here = import.meta.dirname;
const frontend = resolve(here, "..");

export default defineConfig({
  root: resolve(here, "motion"),
  // The bench uses the app's own stylesheet and components, which live
  // above its root.
  server: { host: "127.0.0.1", port: 9246, strictPort: true, fs: { allow: [frontend] } },
  build: { outDir: resolve(here, "dist-motion"), emptyOutDir: true },
  plugins: [svelte({ configFile: resolve(frontend, "svelte.config.js") })],
});
