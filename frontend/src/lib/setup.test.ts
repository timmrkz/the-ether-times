import { beforeEach, expect, test, vi } from "vitest";
import type { Need, Setup } from "./api";

const said = vi.hoisted(() => [] as string[]);
vi.mock("./toast.svelte", () => ({ toasts: { say: (_: string, words: string) => said.push(words) } }));

import { keymap } from "./keymap.svelte";
import { setup } from "./setup.svelte";
import settings from "../screens/Settings.svelte?raw";
import card from "../components/ModelCard.svelte?raw";
import list from "../components/ModelList.svelte?raw";
import shortcuts from "../components/Shortcuts.svelte?raw";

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

// Every mark of a warning or an error on Settings is drawn from what the
// sidebar's dot reads, setup, or from how a model stands, line, which the Go
// side counts there too, see modelNeeds in setup.go. A row that warned by
// something of its own said nothing in the sidebar, as the reading model did
// on 30 December 2026. What stands here is no state of the setup.
const NO_STATE: Record<string, string> = {
  "{ muted: !model.warn, warn: model.warn }": "how much memory a model takes, in the list of those downloaded",
  '{#if !key}': "a shortcut with no key, which setup.svelte.ts counts itself",
  "{ warn: !key, err: wrong === s.act }": "the same tile, and a key refused as it was typed",
  '<span class="mark err" aria-hidden="true"><Icon name="warn" /></span>': "a toast the log keeps, which is over",
};

test("every row of Settings that warns is one the sidebar knows of", () => {
  const drawn = (text: string) =>
    text
      .replace(/<script[\s\S]*?<\/script>/g, "")
      .replace(/<style[\s\S]*?<\/style>/g, "")
      .replace(/<!--[\s\S]*?-->/g, "")
      .split("\n");
  const marks = [settings, card, list, shortcuts].flatMap(drawn).filter((l) => /\bwarn\b|\b(mark|dot) err\b/.test(l));
  expect(marks.length).toBeGreaterThan(6);
  const strangers = marks.filter((l) => !/\b(need|server|line)\b[?.]?/.test(l) && !Object.keys(NO_STATE).some((known) => l.includes(known)));
  expect(strangers, "draw it from setup, and give setup.go the need, so the dot on Settings shows it").toEqual([]);
});
