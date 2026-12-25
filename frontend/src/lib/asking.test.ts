import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { asking, REST } from "./asking";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

// A screen that asks Go for its list, whose answers come when the test
// gives them, each with the number of the ask it answers.
function screen() {
  const waiting: { answer: () => void; fail: () => void }[] = [];
  const why: unknown[] = [];
  const it = { asks: 0, most: 0, shown: [] as number[] };
  const list = asking(
    () => {
      const n = ++it.asks;
      return new Promise<number>((done, failed) => {
        waiting.push({ answer: () => done(n), fail: () => failed(new Error("down")) });
        it.most = Math.max(it.most, waiting.length);
      });
    },
    (n) => it.shown.push(n),
    (e) => why.push(e),
  );
  const end = async (how: "answer" | "fail" = "answer") => {
    waiting.shift()![how]();
    await vi.advanceTimersByTimeAsync(0);
  };
  return { it, why, list, answer: () => end(), fail: () => end("fail") };
}

describe("news of a run", () => {
  test("200 sources read during one ask have the list asked for once more, a moment after it", async () => {
    const { it, list, answer } = screen();
    list.soon();
    expect(it.asks).toBe(1);
    for (let n = 0; n < 200; n++) list.soon();
    expect(it.asks).toBe(1);
    await answer();
    expect(it).toMatchObject({ asks: 1, shown: [1] });
    await vi.advanceTimersByTimeAsync(REST);
    expect(it.asks).toBe(2);
    await answer();
    await vi.advanceTimersByTimeAsync(10 * REST);
    expect(it).toEqual({ asks: 2, most: 1, shown: [1, 2] });
  });

  test("the last news of a run is shown, whenever it comes", async () => {
    const { it, list, answer } = screen();
    list.soon();
    await answer();
    // While it rests, and once it rested.
    list.soon();
    await vi.advanceTimersByTimeAsync(REST);
    await answer();
    expect(it.shown).toEqual([1, 2]);
    await vi.advanceTimersByTimeAsync(REST);
    list.soon();
    expect(it.asks).toBe(3);
    await answer();
    expect(it.shown).toEqual([1, 2, 3]);
  });

  test("an ask that fails keeps what is shown, and the next news asks again", async () => {
    const { it, list, answer, fail } = screen();
    list.soon();
    await answer();
    await vi.advanceTimersByTimeAsync(REST);
    list.soon();
    list.soon();
    await fail();
    expect(it.shown).toEqual([1]);
    await vi.advanceTimersByTimeAsync(REST);
    await answer();
    expect(it).toEqual({ asks: 3, most: 1, shown: [1, 3] });
  });
});

// Issue 572: Sources showed 0 of everything, as if all were gone.
test("an ask that fails says why to the screen, and none does once the screen is gone", async () => {
  const { it, why, list, fail } = screen();
  void list.now();
  await fail();
  expect(why).toEqual([new Error("down")]);
  expect(it.shown).toEqual([]);
  void list.now();
  list.leave();
  await fail();
  expect(why.length).toBe(1);
});

describe("an act", () => {
  test("is answered by an ask that began after it, never by the one under way", async () => {
    const { it, list, answer } = screen();
    list.soon();
    let done = false;
    void list.now().then(() => (done = true));
    void list.now();
    expect(it.asks).toBe(1);
    await answer();
    expect(done).toBe(false);
    // Asked at once, and the answer from before the act is not drawn.
    expect(it).toMatchObject({ asks: 2, shown: [] });
    await answer();
    expect(done).toBe(true);
    await vi.advanceTimersByTimeAsync(10 * REST);
    expect(it).toEqual({ asks: 2, most: 1, shown: [2] });
  });

  test("waits for no rest, and takes the news that waited with it", async () => {
    const { it, list, answer } = screen();
    list.soon();
    await answer();
    list.soon();
    void list.now();
    expect(it.asks).toBe(2);
    await answer();
    await vi.advanceTimersByTimeAsync(10 * REST);
    expect(it).toEqual({ asks: 2, most: 1, shown: [1, 2] });
  });

  test("being saved is never taken back on screen by what was read before it was", async () => {
    const { it, list, answer } = screen();
    list.soon();
    let saved = () => {};
    let done = false;
    void list.act(new Promise<void>((go) => (saved = go))).then(() => (done = true));
    // Read before the click, and answered while Go still saves it.
    await answer();
    list.soon();
    await vi.advanceTimersByTimeAsync(10 * REST);
    expect(it).toMatchObject({ asks: 1, shown: [] });
    saved();
    await vi.advanceTimersByTimeAsync(0);
    expect(it.asks).toBe(2);
    expect(done).toBe(false);
    await answer();
    expect(done).toBe(true);
    expect(it.shown).toEqual([2]);
  });

  test("waits for another still being saved, which its answer would take back", async () => {
    const { it, list, answer } = screen();
    const save: (() => void)[] = [];
    const ended: string[] = [];
    for (const name of ["first", "second"]) void list.act(new Promise<void>((go) => save.push(go))).then(() => ended.push(name));
    save[0]();
    await vi.advanceTimersByTimeAsync(0);
    expect(it.asks).toBe(0);
    save[1]();
    await vi.advanceTimersByTimeAsync(0);
    expect(it.asks).toBe(1);
    // The other's end asks once more, over the one just begun.
    await answer();
    await answer();
    expect(ended.sort()).toEqual(["first", "second"]);
    expect(it).toEqual({ asks: 2, most: 1, shown: [2] });
  });

  test("Go refuses ends refused, once the list was asked for again", async () => {
    const { it, list, answer } = screen();
    let why = "";
    list.act(Promise.reject(new Error("there is no source 1"))).catch((e: Error) => (why = e.message));
    await vi.advanceTimersByTimeAsync(0);
    expect(why).toBe("");
    await answer();
    expect(why).toBe("there is no source 1");
    expect(it.shown).toEqual([1]);
  });

  test("that follows on another's answer has no second ask out", async () => {
    const { it, list, answer } = screen();
    void list.now().then(() => list.now());
    void list.now();
    for (let n = 0; n < 3; n++) await answer().catch(() => {});
    expect(it.most).toBe(1);
  });

  test("ends when the ask that answers it fails", async () => {
    const { it, list, fail } = screen();
    const act = list.now();
    await fail();
    await act;
    expect(it.shown).toEqual([]);
  });
});

test("a screen that was left draws nothing and asks nothing more", async () => {
  const { it, list, answer } = screen();
  list.soon();
  list.soon();
  list.leave();
  await answer();
  await vi.advanceTimersByTimeAsync(10 * REST);
  expect(it).toEqual({ asks: 1, most: 1, shown: [] });
});
