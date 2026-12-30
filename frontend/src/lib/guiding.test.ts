import { describe, expect, it } from "vitest";
import type { MemoryCard } from "./api";
import { BAD, cardKey, dealt, did, fromSaid, GRADES, GUIDED, keyDoes, pressOf, stepped, tabWithCards, type Grade } from "./guiding";

const card = (about: string, of: string): MemoryCard => {
  const side = { words: "w", more: "", brief: "", from: "", page: "" };
  return { kind: "answers", about, of, brief: "2026-12-29", story: "", grew: "", one: side, other: side, open: true, teaches: true, everywhere: false };
};

describe("the five steps of a card", () => {
  it("go one at a time and never past an end, and Return takes the one chosen", () => {
    let g: Grade = 0;
    for (const key of ["h", "ArrowLeft", "H"]) g = stepped(g, keyDoes(key) as -1 | 1);
    expect(g).toBe(-2);
    for (const key of ["l", "ArrowRight"]) g = stepped(g, keyDoes(key) as -1 | 1);
    expect(g).toBe(0);
    expect(keyDoes("Enter")).toBe("take");
    expect(keyDoes("b")).toBe(BAD);
    expect(["1", "5", " ", "j"].map(keyDoes)).toEqual([null, null, null, null]);
  });

  it("stand in one order with the middle in the middle", () => {
    expect(GRADES.map((g) => g.grade)).toEqual([-2, -1, 0, 1, 2]);
  });
});

it("a tab holds one kind of question, and no two hold the same", () => {
  expect(new Set(GUIDED.map((g) => g.kind)).size).toBe(GUIDED.length);
});

describe("the cards to come", () => {
  const [a, b, c, d] = [card("q1", "a"), card("q1", "b"), card("q2", "a"), card("q3", "a")];
  it("come in the order the app gives, but for the one on the screen, and none answered comes again", () => {
    expect(dealt(c, [a, d, c, b], new Set([cardKey(a)]))).toEqual([c, d, b]);
    expect(dealt(undefined, [d, c], new Set())).toEqual([d, c]);
  });

  it("are looked for on another tab only where the one shown has none", () => {
    expect(tabWithCards("known before", { answers: 0, "goes on": 3, "known before": 1 })).toBe("known before");
    expect(tabWithCards("answers", { answers: 0, "goes on": 3 })).toBe("goes on");
    expect(tabWithCards("answers", { answers: 0 })).toBe("answers");
  });
});

it("a bad question is a press on the question of its story, not on the answer shown", () => {
  const c = card("s1?4.a1b2", "f00");
  expect(pressOf(c, BAD)).toEqual({ kind: "worth asking", about: "s1", of: "s1?4.a1b2", grade: -2 });
  expect(pressOf(c, -2)).toEqual({ kind: "answers", about: "s1?4.a1b2", of: "f00", grade: -2 });
  // What the app had marked goes along where the sentence holds the answer.
  const marked = { ...c, other: { ...c.other, answer: { from: 3, to: 9 } } };
  expect(pressOf(marked, 2)).toMatchObject({ grade: 2, shown: { from: 3, to: 9 } });
  expect(pressOf(marked, 1, { from: 0, to: 2 })).toMatchObject({ marked: { from: 0, to: 2 }, shown: { from: 3, to: 9 } });
  expect(pressOf(marked, -2)).not.toHaveProperty("shown");
  expect(did(c, BAD)).toContain("Research looks for no answer to it any more");
});

it("where a side is from is its brief, or who wrote it and when", () => {
  const s = card("q", "a").one;
  expect(fromSaid({ ...s, brief: "2026-12-25" })).toBe("Brief of 25 Dec");
  expect(fromSaid({ ...s, from: "news.example", day: "2026-12-19T00:00:00Z" })).toBe("news.example, 19 Dec");
  expect(fromSaid({ ...s, from: "news.example" })).toBe("news.example");
});

it("what a press did names the story only where it reached it, and the lesson only where it is one", () => {
  const c = card("q", "a");
  expect(did(c, 2)).toBe("It is the answer now, and Write is handed it. One more lesson.");
  expect(did({ ...c, teaches: false }, 1)).toBe("A step closer. No lesson, since the app had kept nothing to learn from.");
  expect(did({ ...c, open: false }, -2)).toBe("Its brief went out and stays as it was. One more lesson.");
  expect(did({ ...c, kind: "goes on", open: false }, -2)).toBe("The two are kept apart. One more lesson.");
  expect(did({ ...c, teaches: false, everywhere: true }, 2)).toBe("It is the answer now, and Write is handed it. It counts for what the app finds in all it has kept.");
  expect(did(c, 0)).toBe("Nothing changed.");
});
