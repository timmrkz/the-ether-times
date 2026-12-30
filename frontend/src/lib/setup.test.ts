import { beforeEach, expect, test, vi } from "vitest";
import type { Need, Setup } from "./api";

const said = vi.hoisted(() => [] as string[]);
vi.mock("./toast.svelte", () => ({ toasts: { say: (_: string, words: string) => said.push(words) } }));

import { keymap } from "./keymap.svelte";
import { setup } from "./setup.svelte";
import settings from "../screens/Settings.svelte?raw";

const need = (id: string, state: Need["state"]): Need => ({ id, state, name: id, why: "", find: id, fetching: false });
const told = (...needs: Need[]): Setup => ({ needs, places: [] });

beforeEach(() => {
  setup.now = null;
  keymap.chosen = {};
  said.length = 0;
});

test("the dot on Settings is as bad as the worst row of it", () => {
  expect(setup.dot).toBe("");
  setup.now = told(need("speech", "warn"));
  expect(setup.dot).toBe("warn");
  setup.now = told(need("reading", "err"), need("speech", "warn"));
  expect(setup.dot).toBe("err");
});

test("only what the app does no work without holds a press, and says what", () => {
  setup.now = told(need("speech", "warn"));
  expect(setup.refuses("today")).toBe(false);
  setup.now = told(need("Reading model", "err"), need("speech", "warn"));
  expect(setup.refuses("today")).toBe(true);
  expect(said).toEqual(["Set this up in Settings first: Reading model"]);
});

test("a shortcut with no key, whose tile warns, is on the dot too", () => {
  // J given to Previous story leaves Next story with none.
  keymap.chosen = { previous: "j" };
  expect(setup.dot).toBe("warn");
  expect(setup.of("shortcuts")).toBeDefined();
});

// Every warning and every error drawn on Settings, by the words of its markup
// that draw it. The first list reads the setup, or how a model stands, line,
// which the Go side counts there too, see modelNeeds in setup.go. The second is
// no state of the setup. A row that warned by something of its own said nothing
// in the sidebar, as the reading model did on 30 December 2026, so a new one
// fails here until it is drawn from the setup and joins the first list.
const FROM_THE_SETUP = [
  '{#if need}<Icon name="warn" />',
  '{ muted: !need, warn: need?.state === "warn", error: need?.state === "err" }',
  "warn: !p.busy && !!need }",
  '<span class={["mark", server.state]} aria-hidden="true"><Icon name="warn" /></span>',
  '<span class="small error line">{server.why}</span>',
  '{:else if line.state}<Icon name="warn" />',
  '{ whole: line.whole, muted: !line.tone, warn: line.tone === "warn", error: line.tone === "err" }',
  'tone={line.state === "warn" || line.state === "err" ? line.state : undefined}',
  // A shortcut with no key, which setup.svelte.ts counts itself, and beside it
  // a key refused as it was typed.
  "{ warn: !key, err: wrong === s.act }",
  '{#if !key}<span class="mark" aria-hidden="true"><Icon name="warn" /></span>{/if}',
];
const NO_STATE = [
  // Something typed or pressed that was refused, said at its field.
  '<span class="small error">{fieldError[',
  '<span class="small error selectable">{refused[k.kind] || k.failed}</span>',
  '<p class="error selectable">{problem}</p>',
  ".catch((err) => (problem = sentence(errorText(err))))",
  // Why a download failed, whose row the setup has.
  '<span class="small error selectable whole">{download?.error}</span>',
  // A toast the log keeps, which is over.
  '<span class="mark err" aria-hidden="true"><Icon name="warn" /></span>',
  // A list to pick from, which wears what it is handed, drawn above.
  'warn: tone === "warn", err: tone === "err" }',
  // How much memory a model takes, in that list and in the one of those here.
  "{ warn: option.warn }",
  "{ muted: !model.warn, warn: model.warn }",
];

const drawn = (text: string) =>
  text
    .replace(/<script[\s\S]*?<\/script>/g, "")
    .replace(/<style[\s\S]*?<\/style>/g, "")
    .replace(/<!--[\s\S]*?-->/g, "");
const strangers = (text: string) => {
  const rest = [...FROM_THE_SETUP, ...NO_STATE].reduce((left, known) => left.replaceAll(known, ""), drawn(text));
  return rest.split("\n").filter((l) => /\b(warn|err|error)\b/.test(l));
};

// Settings, and every component drawn in it, however deep.
const files = import.meta.glob("../components/*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
function page(): string[] {
  const seen = new Set<string>();
  const texts = [settings];
  for (let i = 0; i < texts.length; i++)
    for (const [, name] of texts[i].matchAll(/from "\.{1,2}\/(?:components\/)?(\w+)\.svelte"/g)) {
      const text = files[`../components/${name}.svelte`];
      if (seen.has(name) || !text) continue;
      seen.add(name);
      texts.push(text);
    }
  return texts;
}

test("every row of Settings that warns is one the sidebar knows of", () => {
  const texts = page();
  expect(texts.length).toBeGreaterThan(8);
  expect(texts.flatMap(strangers), "draw it from setup, and give setup.go the need, so the dot on Settings shows it").toEqual([]);
  const all = texts.map(drawn).join("\n");
  expect([...FROM_THE_SETUP, ...NO_STATE].filter((known) => !all.includes(known)), "no longer drawn, take it out of the list").toEqual([]);
});

test("a row that warns by something of its own is found", () => {
  expect(strangers('<span class={["small line", { warn: !model }]}>Not downloaded yet.</span>')).toHaveLength(1);
  expect(strangers('<span class="small error">Missing key.</span>')).toHaveLength(1);
  expect(strangers('<span class="mark"><Icon name="warn" /></span> needs a server')).toHaveLength(1);
});
