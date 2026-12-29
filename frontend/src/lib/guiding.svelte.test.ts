import { beforeEach, describe, expect, test, vi } from "vitest";
import type { MemoryCard, MemoryDeck, MemoryKind, MemoryPress } from "./api";

// What the Go side is asked, in order, each answered when the test says.
const go = vi.hoisted(() => ({
  window: ((globalThis as { window?: unknown }).window ??= globalThis),
  asked: [] as string[],
  answers: [] as ((v: unknown) => void)[],
  toasts: [] as string[],
  ask: (what: string) => {
    go.asked.push(what);
    return new Promise<never>((ok, no) => go.answers.push((v) => (v instanceof Error ? no(v) : ok(v as never))));
  },
}));
const said = (p: MemoryPress) => `${p.about} ${p.of} ${p.grade}`;
vi.mock("./api", () => ({
  errorText: (e: Error) => e.message,
  api: {
    memory: (kind: string) => go.ask(`deck ${kind}`),
    pressMemory: (_: string, p: MemoryPress) => go.ask(`press ${said(p)}`),
    unpressMemory: (_: string, p: MemoryPress) => go.ask(`undo ${p.about} ${p.of}`),
    openMemory: (_: string, p: MemoryPress) => go.ask(`open ${p.about} ${p.of}`),
  },
}));
vi.mock("./toast.svelte", () => ({ toasts: { say: (_: string, text: string) => go.toasts.push(text) } }));

const side = { words: "w", more: "", brief: "", from: "", page: "" };
const card = (about: string, kind: MemoryKind = "answers"): MemoryCard => ({ kind, about, of: "a", brief: "day", story: "", one: side, other: side });
const deck = (cards: MemoryCard[], waiting: number): MemoryDeck => ({ kind: "answers", cards, waiting: { answers: waiting, "goes on": 3 }, pressed: {} });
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
    go.asked.length = go.answers.length = go.toasts.length = 0;
    vi.resetModules();
    guiding = (await import("./guiding.svelte")).guiding;
    void guiding.load();
    await answer(deck([card("q1"), card("q2")], 2));
    go.asked.length = 0;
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

  test("a press the Go side refuses gives its card back and says why", async () => {
    guiding.take(1);
    await answer(new Error("the disk is full"));
    expect([guiding.card?.about, guiding.last, go.toasts]).toEqual(["q1", undefined, ["the disk is full"]]);
  });

  test("another tab has its own cards and its own last one, and its answer is not put on this one", async () => {
    guiding.take(2);
    guiding.show("goes on");
    expect([guiding.card, guiding.last]).toEqual([undefined, undefined]);
    await answer();
    guiding.show("answers");
    expect([guiding.card?.about, guiding.last?.card.about]).toEqual(["q2", "q1"]);
    await answer({ ...deck([card("s", "goes on")], 1), kind: "goes on" });
    expect(guiding.card?.about).toBe("q2");
  });

  test("more are asked for before the last is reached, and none answered comes twice", async () => {
    await run();
    guiding.show("goes on");
    await answer(deck([], 0));
    guiding.show("answers");
    await answer(deck([card("q1"), card("q2"), card("q3")], 30));
    go.asked.length = 0;
    guiding.take(1);
    await answer();
    expect(go.asked).toEqual(["press q1 a 1", "deck answers"]);
    await answer(deck([card("q1"), card("q3"), card("q4")], 29));
    expect(guiding.cards?.map((c) => c.about)).toEqual(["q2", "q3", "q4"]);
  });
});
