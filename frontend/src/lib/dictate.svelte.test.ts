import { beforeEach, describe, expect, test, vi } from "vitest";

// The Go side's answers: StopListening when the test says, and why it could
// not write the last words down.
const go = vi.hoisted(() => ({ stop: (_: { recording: number; said: string[] }) => {}, fails: (_: Error) => {}, cancelled: 0 }));
vi.mock("./api", () => ({
  api: {
    listen: async () => 1,
    stopListening: () => new Promise((yes, no) => ([go.stop, go.fails] = [yes, no])),
    cancelListening: async () => void go.cancelled++,
  },
  onDictation: () => () => {},
  onLoudness: () => () => {},
}));

import { Dictate } from "./dictate.svelte";

// A field with a note in it and the cursor at its end, which is gone from
// the page once the test says so, as Svelte takes it away.
let field: HTMLTextAreaElement | null;
let problems: string[];
let d: Dictate;
beforeEach(() => {
  const text = "Ask why.";
  field = { value: text, selectionStart: text.length, selectionEnd: text.length, focus: () => {}, setSelectionRange: () => {} } as unknown as HTMLTextAreaElement;
  problems = [];
  go.cancelled = 0;
  d = new Dictate({ place: "note", field: () => field!, changed: () => {}, problem: (p) => problems.push(p), home: () => {} });
});
const run = async () => {
  for (let i = 0; i < 10; i++) await Promise.resolve();
};

describe("a field that goes before the last words are in it, issue 672", () => {
  test("still gives the text with them, once they are written down", async () => {
    const unfollow = d.follows();
    await d.press();
    void d.keep();
    const text = d.leaves();
    field = null;
    unfollow();
    await run();
    go.stop({ recording: 1, said: ["Who sold?"] });
    expect(await text).toBe("Ask why. Who sold?");
    expect(go.cancelled).toBe(0);
  });

  test("while it still records, ends the recording and keeps what was said", async () => {
    const unfollow = d.follows();
    await d.press();
    const text = d.leaves();
    field = null;
    unfollow();
    await run();
    go.stop({ recording: 1, said: ["Who sold?"] });
    expect(await text).toBe("Ask why. Who sold?");
    expect(go.cancelled).toBe(0);
  });

  test("keeps the text it had when the last words could not be written down, and says why", async () => {
    await d.press();
    const text = d.leaves();
    field = null;
    await run();
    go.fails(new Error("the speech model stopped"));
    expect(await text).toBe("Ask why.");
    expect(problems).toEqual(["The speech model stopped"]);
  });

  test("gives nothing when nobody dictates", () => {
    expect(d.leaves()).toBeNull();
  });
});
