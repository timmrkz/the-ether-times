import { describe, expect, test, vi } from "vitest";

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
  shown: { now: { brief: "b" } },
  toasts: [] as string[],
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
    preview.words = preview.reword("b", "X", "mine");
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
    preview.words = preview.reword("b", "X", "lost").catch(() => {});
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
    preview.words = preview.reword("b", "X", "mine");
    const posting = preview.postAgain();
    go.shown.now = { brief: "c" };
    done();
    await posting;
    expect(go.asked).toEqual(["X: mine"]);
    expect(go.toasts.at(-1)).toContain("Another brief was opened");
    go.shown.now = { brief: "b" };

    go.keep = Promise.reject(new Error("the disk is full"));
    preview.words = preview.reword("another", "X", "lost").catch(() => {});
    preview.now = made(21, "b");
    await preview.postAgain();
    expect(go.asked).toEqual(["X: mine", "X: lost", "post"]);
    go.keep = Promise.resolve();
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
