import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import type { Preview } from "./api";

// What the Go side is asked, and the preview it is told, as the window
// hears them. The preview hears the Go side only in a window.
const go = vi.hoisted(() => ({
  window: ((globalThis as { window?: unknown }).window ??= globalThis),
  told: null as ((p: Preview) => void) | null,
  answer: null as ((p: Preview) => void) | null,
  said: [] as [boolean, number][],
  // What was asked of a thread, in order, and what a save of its words
  // waits for.
  asked: [] as string[],
  keep: Promise.resolve() as Promise<unknown>,
  waits: [] as boolean[],
  kept: new Map<string, string>(),
  shown: { previewing: true, now: { brief: "b" } as { brief: string } | null, load: () => {}, unsaved: async () => go.lost },
  toasts: [] as string[],
  // Whether what was typed last could not be saved, and how Publish ends.
  lost: false,
  sent: null as (() => Promise<unknown>) | null,
}));
vi.mock("./api", () => ({
  api: {
    preview: () => new Promise<Preview>((done) => (go.answer = done)),
    previewing: (on: boolean, seq: number) => {
      go.said.push([on, seq]);
      return Promise.resolve();
    },
    rewordPost: async (_: string, network: string, text: string) => {
      go.asked.push(`${network}: ${text}`);
      await go.keep;
      return { brief: "b", threads: [] };
    },
    publish: (at: string, version: string) => {
      go.asked.push(`publish ${at || "now"} ${version}`);
      return go.sent!();
    },
    publishWaits: async (on: boolean) => void go.waits.push(on),
    markSent: async () => {
      go.asked.push("mark");
      return { preview: { brief: "b", step: "sent", threads: [] }, missing: "" };
    },
    postAgain: async () => {
      go.asked.push("post");
      return { brief: "b", threads: [] };
    },
  },
  errorText: (e: unknown) => String(e),
  onPreview: (fn: (p: Preview) => void) => {
    go.told = fn;
    return () => {};
  },
}));
vi.mock("./today.svelte", () => ({ today: go.shown }));
vi.mock("./tags.svelte", () => ({ tags: { load: async () => {} } }));
vi.mock("./toast.svelte", () => ({ toasts: { say: (_: string, words: string) => go.toasts.push(words) } }));

import { preview } from "./preview.svelte";

const made = (n: number, title: string) => ({ brief: "b", made: n, title, threads: [] }) as unknown as Preview;

describe("preview", () => {
  // A read and a preview told reach the window by separate ways, so the
  // older may come last. The window kept whichever came last, and with
  // no read after every Today told nothing put it right, review of #302.
  test("a read answered after a newer preview was told keeps the newer", async () => {
    const asked = preview.load();
    go.told!(made(7, "told"));
    go.answer!(made(6, "read"));
    await asked;
    expect(preview.now?.title).toBe("told");
    const again = preview.load();
    go.answer!(made(8, "read again"));
    await again;
    expect(preview.now?.title).toBe("read again");
  });

  // Post the rest pressed while the words typed for a post X refused are
  // being saved posts those words, never the ones before, and posts
  // nothing when they could not be saved. Issue 419.
  test("Post the rest waits for the words of the post, and stops when they are not kept", async () => {
    let done = () => {};
    go.keep = new Promise<void>((ok) => (done = ok));
    preview.waitFor(preview.reword("b", "X", "mine"));
    const posting = preview.postAgain();
    expect(preview.reposting).toBe(true);
    await Promise.resolve();
    expect(go.asked).toEqual(["X: mine"]);
    done();
    await posting;
    expect(go.asked).toEqual(["X: mine", "post"]);
    expect(preview.reposting).toBe(false);

    go.keep = Promise.reject(new Error("the disk is full"));
    // As Note says a save that failed, in a toast.
    preview.waitFor(preview.reword("b", "X", "lost").catch(() => {}));
    await preview.postAgain();
    expect(go.asked).toEqual(["X: mine", "post", "X: lost"]);
    expect(preview.reposting).toBe(false);
    // Said at the press, not only while it was typed.
    expect(go.toasts.at(-1)).toContain("nothing was posted");
    go.keep = Promise.resolve();
  });

  // The Go side posts the brief shown, so one opened while the words were
  // kept is not posted by a press made on another, and words not kept on
  // one brief take no press on another.
  test("Post the rest posts only the brief it was pressed on", async () => {
    go.asked.length = 0;
    let done = () => {};
    go.keep = new Promise<void>((ok) => (done = ok));
    preview.now = made(20, "b");
    preview.waitFor(preview.reword("b", "X", "mine"));
    const posting = preview.postAgain();
    go.shown.now = { brief: "c" };
    done();
    await posting;
    expect(go.asked).toEqual(["X: mine"]);
    expect(go.toasts.at(-1)).toContain("Another brief was opened");
    go.shown.now = { brief: "b" };

    go.keep = Promise.reject(new Error("the disk is full"));
    preview.waitFor(preview.reword("another", "X", "lost").catch(() => {}));
    preview.now = made(21, "b");
    await preview.postAgain();
    expect(go.asked).toEqual(["X: mine", "X: lost", "post"]);
    go.keep = Promise.resolve();
  });

  // A field that went mid-dictation still has its last words to come. Post
  // the rest waits for them, whatever field was opened since, and posts
  // nothing when they could not be written down.
  test("Post the rest waits for the words of a field that went, and stops when its dictation broke off", async () => {
    go.asked.length = 0;
    preview.now = made(25, "b");
    let written = (_: string) => {};
    const left = () => preview.reword("b", "X", new Promise<string>((ok) => (written = ok)));
    preview.waitFor(left());
    preview.waitFor(Promise.resolve());
    expect([preview.coming("b", "X"), preview.coming("c", "X")]).toEqual([true, false]);
    let posting = preview.postAgain();
    written("all of it");
    await posting;
    expect(go.asked).toEqual(["X: all of it", "post"]);
    expect(preview.coming("b", "X")).toBe(false);

    preview.waitFor(left().then(() => preview.cut("b")));
    posting = preview.postAgain();
    written("half of it");
    await posting;
    expect(go.asked).toEqual(["X: all of it", "post", "X: half of it"]);
    expect(go.toasts.at(-1)).toContain("nothing was posted");
  });

  // A field open in the panel says once the last words of a dictation
  // are kept, and Post the rest waits for that, review of #435. Cut
  // short, it posts nothing.
  test("Post the rest waits for a dictation to be written down", async () => {
    go.asked.length = 0;
    let written = (_: boolean) => {};
    const gone = preview.waitsFor(() => new Promise<boolean>((ok) => (written = ok)));
    preview.now = made(30, "b");
    let posting = preview.postAgain();
    await Promise.resolve();
    expect(go.asked).toEqual([]);
    written(true);
    await posting;
    expect(go.asked).toEqual(["post"]);

    preview.now = made(31, "b");
    posting = preview.postAgain();
    written(false);
    await posting;
    expect(go.asked).toEqual(["post"]);
    expect(go.toasts.at(-1)).toContain("nothing was posted");
    gone();
    await preview.postAgain();
    expect(go.asked).toEqual(["post", "post"]);
  });

  // The page can load again with the Go side running, after WebKit's
  // renderer went down, and must not count from 0 below what it said
  // before, review of #302.
  test("what the window says of Preview counts on from the clock", () => {
    vi.useFakeTimers({ now: 1_000_000 });
    preview.watch(true);
    preview.watch(false);
    vi.useRealTimers();
    expect(go.said).toEqual([
      [true, 1_000_000],
      [false, 1_000_001],
    ]);
  });
});

// Publish waits five seconds in which it can be taken back, in place of the
// box that asked first, as Tim asked on 29 December 2026.
describe("Publish, taken back or on its way", () => {
  const open = { brief: "b", step: "", findings: [], threads: [], version: "send day", version_now: "v1", places: { ghost: true } };
  const show = (more: object = {}) => (preview.now = { ...open, ...more } as unknown as Preview);
  // press presses act on the brief, which the Go side reads as it is now.
  async function press(act: "publish" | "mark" | "post", more: object = {}) {
    preview.press(act);
    await vi.advanceTimersByTimeAsync(0);
    go.answer?.({ ...open, ...more } as unknown as Preview);
    await vi.advanceTimersByTimeAsync(0);
  }
  const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);
  let answer = (_: object) => {};

  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("localStorage", { getItem: (k: string) => go.kept.get(k) ?? null, setItem: (k: string, v: string) => go.kept.set(k, v), removeItem: (k: string) => go.kept.delete(k) });
    go.kept.clear();
    go.asked.length = go.toasts.length = go.waits.length = 0;
    go.shown.now = { brief: "b" };
    go.shown.previewing = true;
    go.lost = false;
    go.answer = null;
    go.sent = () => new Promise((done) => (answer = (p) => done({ ...open, ...p })));
    show();
  });
  afterEach(async () => {
    // A Publish still out is answered, so the next test starts at rest.
    preview.undo();
    answer({ step: "sent" });
    await wait(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  test("nothing is asked of the Go side for five seconds, and then the very brief shown goes out once", async () => {
    await press("publish");
    expect(preview.held?.brief).toBe("b");
    expect(preview.going).toBe(false);
    // A second press starts no second countdown.
    await wait(3000);
    preview.press("publish");
    await wait(1999);
    expect(go.asked).toEqual([]);
    await wait(1);
    expect(preview.held).toBeNull();
    expect(go.asked).toEqual(["publish now v1"]);
    await wait(60_000);
    expect(go.asked).toEqual(["publish now v1"]);
  });

  test("Undo, up to the last moment, sends nothing, and Publish can be pressed again", async () => {
    await press("publish");
    await wait(4999);
    expect(preview.undo()).toBe(true);
    await wait(60_000);
    expect(go.asked).toEqual([]);
    expect(go.toasts).toEqual([]);
    expect(preview.undo()).toBe(false);
    await press("publish");
    await wait(5000);
    expect(go.asked).toEqual(["publish now v1"]);
  });

  // The rule ran only until the Go side answered, while Ghost was still
  // sending the email and before the first post, Tim found on 29 December.
  test("it is on its way from the end of the countdown until the email and every post are out", async () => {
    const x = (out: number, more: object = {}) => ({ network: "X", posting: out < 2, posts: [{ posted: out > 0 }, { posted: out > 1 }], ...more });
    await press("publish");
    await wait(5000);
    expect([preview.going, preview.share]).toEqual([true, -1]);
    answer({ step: "sending", threads: [x(0)] });
    await wait(0);
    expect(preview.publishing).toBe(false);
    expect([preview.going, preview.share]).toEqual([true, 0]);
    show({ step: "sent", threads: [x(1)] });
    expect(preview.going).toBe(true);
    expect(preview.share).toBeCloseTo(2 / 3);
    show({ step: "sent", threads: [x(2)] });
    expect(preview.going).toBe(false);
    // The email still on its way with every post out, and one with no post.
    show({ step: "sending", threads: [x(2)] });
    expect(preview.going).toBe(true);
    show({ step: "sending" });
    expect([preview.going, preview.share]).toEqual([true, -1]);
    // What stopped is on its way no more, nor is another brief shown.
    show({ step: "sending", stopped: true });
    expect(preview.going).toBe(false);
    show({ step: "sent", threads: [x(1, { posting: false, failed: "X is over capacity" })] });
    expect(preview.going).toBe(false);
    show({ step: "sending" });
    go.shown.now = { brief: "c" };
    expect(preview.going).toBe(false);
  });

  // The last post fills the line and ends going in the same step, so the
  // line went at four fifths and the word turned to Sent, Tim found on 30
  // December 2026.
  test("all out, the button keeps its word until its line ran to the end, and says Sent only then", () => {
    const x = (out: number, more: object = {}) => ({ network: "X", posting: out < 2, posts: [{ posted: out > 0 }, { posted: out > 1 }], ...more });
    show({ step: "sent", threads: [x(1)] });
    preview.drawing("Sending");
    expect(preview.finishing).toBe("");
    show({ step: "sent", threads: [x(2)] });
    expect([preview.going, preview.finishing]).toEqual([false, "Sending"]);
    // Another brief looked at meanwhile keeps nothing.
    go.shown.now = { brief: "c" };
    expect(preview.finishing).toBe("");
    go.shown.now = { brief: "b" };
    preview.drawn();
    expect(preview.finishing).toBe("");
    // An email with no post runs to its end too.
    preview.drawing("Sending");
    show({ step: "sent" });
    expect(preview.finishing).toBe("Sending");
    // What stopped, failed or was never drawn has no end to run to.
    show({ step: "sent", threads: [x(1, { posting: false, failed: "X is over capacity" })] });
    expect(preview.finishing).toBe("");
    show({ step: "sent", stopped: true });
    expect(preview.finishing).toBe("");
    show();
    expect(preview.finishing).toBe("");
    preview.drawn();
    show({ step: "sent" });
    expect(preview.finishing).toBe("");
  });

  test("words that could not be saved, or too many cashtags, end the countdown at once", async () => {
    go.lost = true;
    await press("publish");
    expect(preview.held).toBeNull();
    go.lost = false;
    await press("publish", { findings: [{ kind: "cashtags" }] });
    expect(preview.held).toBeNull();
    await wait(60_000);
    expect(go.asked).toEqual([]);
  });

  test("another brief on Today as the countdown ends sends nothing and says so, and one gone back to is sent", async () => {
    await press("publish");
    go.shown.now = { brief: "c" };
    await wait(5000);
    expect(go.asked).toEqual([]);
    expect(go.toasts).toEqual([expect.stringContaining("Another brief was opened")]);
    expect([preview.held, preview.going]).toEqual([null, false]);
    go.shown.now = { brief: "b" };
    await press("publish");
    go.shown.now = { brief: "c" };
    await wait(2000);
    go.shown.now = { brief: "b" };
    await wait(3000);
    expect(go.asked).toEqual(["publish now v1"]);
  });

  // The countdown stands still while the Mac sleeps, and hours later is not
  // when Tim pressed Publish.
  test("a Mac that slept sends nothing as it wakes, and says so", async () => {
    vi.setSystemTime("2026-12-29T23:10:00Z");
    await press("publish");
    vi.setSystemTime("2026-12-30T07:10:00Z");
    await wait(5000);
    expect(go.asked).toEqual([]);
    expect(go.toasts).toEqual([expect.stringContaining("nothing was sent")]);
  });

  // One asleep for less than a minute sent it, review of pull request 724.
  test("a timer a little late still sends, and one half a minute late does not", async () => {
    for (const [late, sent] of [[10_000, 1], [30_000, 0]]) {
      go.asked.length = 0;
      vi.setSystemTime("2026-12-29T23:10:00Z");
      await press("publish");
      vi.setSystemTime(Date.parse("2026-12-29T23:10:00Z") + late);
      await wait(5000);
      expect(go.asked.length).toBe(sent);
      answer({});
      await wait(0);
    }
  });

  // Review of pull request 724: words are saved 300 ms after the last key,
  // so typed as the time ran out they were left out of what went.
  test("a key typed into the brief takes the press back, and says so where the button is out of sight", async () => {
    await press("publish");
    preview.typed();
    expect(preview.held).toBeNull();
    expect(go.toasts).toEqual([]);
    go.shown.previewing = false;
    await press("publish");
    preview.typed();
    preview.typed();
    expect(go.toasts).toEqual([expect.stringContaining("You changed the brief before it went out")]);
    await wait(60_000);
    expect(go.asked).toEqual([]);
  });

  test("words that could not be saved as the time ends keep the brief from going out", async () => {
    await press("publish");
    go.lost = true;
    await wait(5000);
    expect(go.asked).toEqual([]);
    expect(preview.going).toBe(false);
  });

  // So the window closed in the five seconds asks first, see quit.go, and
  // an app that ended in them says it as it opens again.
  test("Go hears for how long a press waits, and an app that closed meanwhile says nothing was sent, once", async () => {
    await press("publish");
    expect(go.waits).toEqual([true]);
    preview.quits();
    await wait(60_000);
    expect(go.asked).toEqual([]);
    preview.closedOn();
    preview.closedOn();
    expect(go.toasts).toEqual([expect.stringContaining("The app was closed before the brief went out")]);
    // Taken back or sent, there is nothing to say.
    await press("publish");
    preview.undo();
    preview.closedOn();
    await press("publish");
    await wait(5000);
    preview.closedOn();
    expect(go.toasts.length).toBe(1);
    expect(go.waits).toEqual([true, true, false, true, false]);
  });

  test("Mark sent and Post the rest wait the same way", async () => {
    await press("mark");
    await wait(4999);
    expect(go.asked).toEqual([]);
    await wait(1);
    expect(go.asked).toEqual(["mark"]);
    show({ step: "sent", threads: [{ network: "X", posting: false, posts: [{ posted: false }] }] });
    await press("post", { step: "sent" });
    await wait(4999);
    expect(go.asked).toEqual(["mark"]);
    await wait(1);
    expect(go.asked).toEqual(["mark", "post"]);
  });
});
