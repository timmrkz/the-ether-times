import { beforeEach, describe, expect, test, vi } from "vitest";
import type { MemoryCard, MemoryDeck, MemoryKind, MemoryPress } from "./api";

// What the Go side is asked, in order, each answered when the test says.
const go = vi.hoisted(() => ({
  window: ((globalThis as { window?: unknown }).window ??= globalThis),
  asked: [] as string[],
  answers: [] as ((v: unknown) => void)[],
  toasts: [] as string[],
  marks: [] as unknown[],
  looks: 0, // how often marks were asked for
  held: undefined as Promise<unknown[]> | undefined,
  ask: (what: string) => {
    go.asked.push(what);
    return new Promise<never>((ok, no) => go.answers.push((v) => (v instanceof Error ? no(v) : ok(v as never))));
  },
}));
const said = (p: MemoryPress) => `${p.about} ${p.of} ${p.grade}${p.marked ? ` marked ${p.marked.from} to ${p.marked.to}` : ""}`;
vi.mock("./api", () => ({
  errorText: (e: Error) => e.message,
  api: {
    memory: () => go.ask("deck"),
    memoryMarks: () => (go.looks++, go.held ?? Promise.resolve(go.marks)),
    pressMemory: (_: string, p: MemoryPress) => go.ask(`press ${said(p)}`),
    unpressMemory: (_: string, p: MemoryPress) => go.ask(`undo ${p.about} ${p.of}`),
    openMemory: (_: string, p: MemoryPress) => go.ask(`open ${p.about} ${p.of}`),
  },
}));
vi.mock("./toast.svelte", () => ({ toasts: { say: (_: string, text: string) => go.toasts.push(text) } }));

const side = { words: "w", more: "", brief: "", from: "", page: "" };
const card = (about: string, kind: MemoryKind = "answers"): MemoryCard => ({ kind, about, of: "a", brief: "day", story: "", grew: "", one: side, other: side, open: true, teaches: true, everywhere: false });
const deck = (cards: MemoryCard[], waiting: number, lines: MemoryCard[] = [card("s", "goes on")]): MemoryDeck => ({ cards: { answers: cards, "goes on": lines }, waiting: { answers: waiting, "goes on": lines.length }, pressed: {} });
const run = async () => {
  for (let i = 0; i < 20; i++) await Promise.resolve();
};
async function answer(v?: unknown) {
  await run();
  go.answers.shift()!(v);
  await run();
}

let guiding: typeof import("./guiding.svelte").guiding;

describe("the cards of Memory", () => {
  beforeEach(async () => {
    go.asked.length = go.answers.length = go.toasts.length = go.marks.length = 0;
    vi.resetModules();
    guiding = (await import("./guiding.svelte")).guiding;
    void guiding.open();
    await answer(deck([card("q1"), card("q2")], 2));
    go.asked.length = 0;
  });

  test("answers marked after the cards came are on them, and the ones the user marked stay", async () => {
    const answer1 = { from: 2, to: 4 };
    go.marks.push({ about: "q1", of: "a", answer: answer1 }, { about: "q2", of: "other", answer: answer1 });
    void guiding.load();
    guiding.mark({ from: 0, to: 1 });
    await answer(deck([card("q1"), card("q2")], 2));
    expect(guiding.cards?.map((c) => c.other.answer)).toEqual([answer1, undefined]);
    expect([guiding.marked, guiding.grade]).toEqual([{ from: 0, to: 1 }, 2]);
  });

  test("a page opened again while answers are marked asks for no second look", async () => {
    let end = (_: unknown[]) => {};
    go.held = new Promise((ok) => (end = ok));
    go.looks = 0;
    for (let i = 0; i < 2; i++) {
      void guiding.load();
      await answer(deck([card("q1")], 1));
    }
    expect(go.looks).toBe(1);
    end([{ about: "q1", of: "a", answer: { from: 2, to: 4 } }]);
    go.held = undefined;
    await run();
    expect(guiding.card?.other.answer).toEqual({ from: 2, to: 4 });
    void guiding.load();
    await answer(deck([card("q1")], 1));
    expect(go.looks).toBe(2);
  });

  test("two to the left and Return is Wrong, and the next card starts in the middle", async () => {
    guiding.move(-1);
    guiding.move(-1);
    guiding.move(-1);
    guiding.take();
    expect([guiding.card?.about, guiding.grade, guiding.waiting("answers")]).toEqual(["q2", 0, 1]);
    guiding.take();
    expect([guiding.card, guiding.waiting("answers"), guiding.last?.grade]).toEqual([undefined, 0, 0]);
    await answer();
    await answer();
    expect(go.asked).toEqual(["press q1 a -2", "press q2 a 0"]);
  });

  test("Undo brings the card back on what was said, and reaches the Go side after its press", async () => {
    guiding.take(2);
    guiding.undo();
    expect([guiding.card?.about, guiding.grade, guiding.waiting("answers"), guiding.last]).toEqual(["q1", 2, 2, undefined]);
    await run();
    expect(go.asked).toEqual(["press q1 a 2"]);
    await answer();
    expect(go.asked).toEqual(["press q1 a 2", "undo q1 a"]);
  });

  test("words marked by hand choose Right, go with the press, and come back with Undo", async () => {
    guiding.mark({ from: 3, to: 9 });
    expect([guiding.grade, guiding.marked]).toEqual([2, { from: 3, to: 9 }]);
    guiding.take();
    expect([guiding.card?.about, guiding.marked]).toEqual(["q2", undefined]);
    guiding.undo();
    expect([guiding.card?.about, guiding.grade, guiding.marked]).toEqual(["q1", 2, { from: 3, to: 9 }]);
    guiding.take(1);
    guiding.mark({ from: 0, to: 2 });
    guiding.take(-2);
    for (let i = 0; i < 4; i++) await answer();
    // Closer holds the answer too, and a sentence that is none has no words of it.
    expect(go.asked).toEqual(["press q1 a 2 marked 3 to 9", "undo q1 a", "press q1 a 1 marked 3 to 9", "press q2 a -2"]);
  });

  test("words marked by mistake come off again before the last card comes back", async () => {
    guiding.take(1);
    guiding.move(-1);
    guiding.mark({ from: 3, to: 9 });
    guiding.mark({ from: 3, to: 12 });
    guiding.undo();
    expect([guiding.card?.about, guiding.grade, guiding.marked]).toEqual(["q2", -1, undefined]);
    guiding.undo();
    expect([guiding.card?.about, guiding.grade]).toEqual(["q1", 1]);
  });

  test("a bad question ends its card and Undo brings it back in the middle, and no other kind of card has one", async () => {
    guiding.take("bad");
    expect([guiding.card?.about, guiding.last?.grade]).toEqual(["q2", "bad"]);
    guiding.undo();
    expect([guiding.card?.about, guiding.grade]).toEqual(["q1", 0]);
    await answer();
    await answer();
    expect(go.asked).toEqual(["press q1 q1 -2", "undo q1 q1"]);
    guiding.show("goes on");
    guiding.take("bad");
    expect(guiding.card?.about).toBe("s");
  });

  test("a press the Go side refuses gives its card back and says why", async () => {
    guiding.take(1);
    await answer(new Error("the disk is full"));
    expect([guiding.card?.about, guiding.last, go.toasts]).toEqual(["q1", undefined, ["the disk is full"]]);
  });

  test("another tab shows its own card at once, and its own last one", async () => {
    guiding.take(2);
    guiding.show("goes on");
    expect([guiding.card?.about, guiding.last]).toEqual(["s", undefined]);
    guiding.show("answers");
    expect([guiding.card?.about, guiding.last?.card.about]).toEqual(["q2", "q1"]);
  });

  // The user's 11 answers of 29 December 2026 all went to cards held from before,
  // which taught nothing, while the ones that teach stood behind them.
  test("opened again, the cards that teach most come first, not the ones held from before", async () => {
    void guiding.open();
    await answer(deck([card("new"), card("q1"), card("q2")], 3));
    expect(guiding.cards?.map((c) => c.about)).toEqual(["new", "q1", "q2"]);
  });

  test("while a card is on the screen it stays, and the rest come in their new order", async () => {
    void guiding.load();
    await answer(deck([card("new"), card("q2"), card("q1")], 3));
    expect(guiding.cards?.map((c) => c.about)).toEqual(["q1", "new", "q2"]);
  });

  test("it opens on a tab with something to do, but an emptied tab stays, and so does one picked meanwhile", async () => {
    guiding.take();
    guiding.take();
    await answer();
    await answer();
    expect(guiding.tab).toBe("answers");
    void guiding.open();
    guiding.show("known before");
    await run();
    go.answers.shift()!(deck([], 0));
    await answer(deck([], 0));
    expect(guiding.tab).toBe("known before");
    guiding.show("answers");
    await answer(deck([], 0));
    void guiding.open();
    await answer(deck([], 0));
    expect([guiding.tab, guiding.card?.about]).toEqual(["goes on", "s"]);
  });

  test("more are asked for before the last is reached", async () => {
    void guiding.load();
    await answer(deck([card("q1"), card("q2"), card("q3")], 30));
    go.asked.length = 0;
    guiding.take(1);
    await answer();
    expect(go.asked).toEqual(["press q1 a 1", "deck"]);
    await answer(deck([card("q3"), card("q4")], 29));
    expect(guiding.cards?.map((c) => c.about)).toEqual(["q2", "q3", "q4"]);
  });

  test("one answered while more were on their way neither comes twice nor counts", async () => {
    void guiding.load();
    await run();
    guiding.take(1);
    await answer(deck([card("q1"), card("q2")], 2));
    expect([guiding.cards?.map((c) => c.about), guiding.waiting("answers")]).toEqual([["q2"], 1]);
  });
});
