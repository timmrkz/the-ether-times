import { beforeEach, describe, expect, test, vi } from "vitest";

// What the Go side is asked, in order, each answered when the test says.
const go = vi.hoisted(() => ({
  window: ((globalThis as { window?: unknown }).window ??= globalThis),
  asked: [] as string[],
  answers: [] as ((e?: Error) => void)[],
  ask: (what: string) => {
    go.asked.push(what);
    return new Promise<void>((ok, no) => go.answers.push((e) => (e ? no(e) : ok())));
  },
  today: {
    saves: null as unknown as import("./saves.svelte").Saves,
    story: null,
    stood: [] as string[],
    stand: (id: string) => void go.today.stood.push(id),
    seen: () => {},
    // What its row and the reading time were told, at each key.
    shown: [] as string[],
    typing: (id: string, w: { headline: string; seconds: number }) => void go.today.shown.push(`${id}: ${w.headline}, ${w.seconds} s`),
    logged: (_: string, done: () => Promise<unknown>) => done(),
  },
  toasts: [] as string[],
}));
vi.mock("./api", () => ({
  api: {
    editEmail: (_brief: string, id: string, draft: number, before: { blurb: string }, now: { blurb: string }) => go.ask(`${id}${draft}: ${before.blurb} > ${now.blurb}`),
    editDone: (_brief: string, id: string) => go.ask(`done ${id}`),
  },
}));
vi.mock("./preview.svelte", () => ({ preview: { load: () => go.ask("preview"), typed: () => {} } }));
vi.mock("./today.svelte", () => ({ today: go.today }));

import { Saves } from "./saves.svelte";
import { mailTyping } from "./typing.svelte";

// answer lets the Go side answer the oldest call out, and what follows
// from it run.
async function answer(e?: Error) {
  go.answers.shift()!(e);
  await run();
}
const reads = (blurb: string) => ({ headline: "H", blurb });
const run = async () => {
  for (let i = 0; i < 20; i++) await Promise.resolve();
};

describe("typing into the email", () => {
  beforeEach(async () => {
    vi.useFakeTimers();
    go.today.saves ??= new Saves({ failed: (e) => go.toasts.push(String(e)), over: () => false, dropped: () => {}, shown: async () => {} });
    mailTyping.left();
    while (go.answers.length) await answer();
    go.asked.length = go.toasts.length = go.today.stood.length = go.today.shown.length = 0;
  });

  test("the words are kept once the hand rests, logged once the story is left, and the email is held until it has them", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    expect(go.today.stood).toEqual(["a"]);
    mailTyping.typed("a", reads("o"));
    mailTyping.typed("a", reads("on"));
    await run();
    expect(go.asked).toEqual([]);
    vi.advanceTimersByTime(300);
    await run();
    expect(go.asked).toEqual(["a0: was > on"]);
    mailTyping.typed("a", reads("one"));
    mailTyping.into("day", "");
    // Left, but not kept yet: another email now would bring the old
    // words back.
    expect(mailTyping.holds).toBe(true);
    await answer();
    await answer();
    await answer();
    expect(mailTyping.holds).toBe(true);
    await answer();
    expect(go.asked).toEqual(["a0: was > on", "a0: on > one", "done a", "preview"]);
    expect(mailTyping.holds).toBe(false);
  });

  // Tim, 24 December 2026: what he types shows wherever it stands as he
  // types it, not once the field is left.
  test("its row and the reading time follow every key, and the checks Publish waits for every time the words are kept", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    mailTyping.typed("a", { headline: " A new\nheadline ", blurb: "and one two three" });
    expect(go.today.shown).toEqual(["a: A new headline, 2 s"]);
    expect(go.asked).toEqual([]);
    vi.advanceTimersByTime(300);
    await run();
    await answer();
    expect(go.asked).toEqual(["a0: was > and one two three", "preview"]);
    expect(mailTyping.holds).toBe(true);
  });

  test("a story gone into and left with nothing typed asks for nothing", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    expect(mailTyping.holds).toBe(true);
    mailTyping.into("day", "");
    await run();
    expect(go.asked).toEqual([]);
    expect(mailTyping.holds).toBe(false);
  });

  test("going on to another story keeps the first under its own name, and holds the email for the second", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    mailTyping.typed("a", reads("one"));
    mailTyping.into("day", "b", 1, reads("was"));
    // Words of the story left, on their way as it was left.
    mailTyping.typed("a", reads("late"));
    await run();
    while (go.answers.length) await answer();
    expect(go.asked).toEqual(["a0: was > one", "done a", "preview"]);
    expect(mailTyping.holds).toBe(true);
    mailTyping.left();
    expect(mailTyping.holds).toBe(false);
  });

  test("words that could not be kept are in the next try, from what was kept before them", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    mailTyping.typed("a", reads("one"));
    vi.advanceTimersByTime(300);
    await run();
    await answer(new Error("the disk is full"));
    mailTyping.typed("a", reads("two"));
    mailTyping.left();
    await run();
    while (go.answers.length) await answer();
    expect(go.asked.filter((a) => a !== "preview")).toEqual(["a0: was > one", "a0: was > two", "done a"]);
  });

  // Issue 571: they went from the email, and Publish sent the old ones.
  test("words that could not be kept are said in a toast, and stay until they are, logged only then", async () => {
    mailTyping.into("day", "a", 0, reads("was"));
    mailTyping.typed("a", reads("one"));
    mailTyping.left();
    await run();
    await answer(new Error("the disk is full"));
    // Tried again as the story is left.
    await answer(new Error("the disk is full"));
    expect(go.toasts).toEqual(["Error: the disk is full"]);
    expect(go.asked).toEqual(["a0: was > one", "a0: was > one"]);
    expect(go.today.saves.lost({ brief: "day", story: "a", field: "wording" })).toEqual(reads("one"));
    // The email is shown again, with them over it, see BriefPreview.svelte.
    expect(mailTyping.holds).toBe(false);
    const kept = go.today.saves.settled();
    await run();
    while (go.answers.length) await answer();
    expect(await kept).toBe(true);
    expect(go.asked.slice(2)).toEqual(["a0: was > one", "done a", "preview"]);
  });
});
