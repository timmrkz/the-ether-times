import { describe, expect, it } from "vitest";
import type { MemoryCard } from "./api";
import { cardKey, dealt, fromSaid, GRADES, GUIDED, keyDoes, stepped, type Grade } from "./guiding";

const card = (about: string, of: string): MemoryCard => {
  const side = { words: "w", more: "", brief: "", from: "", page: "" };
  return { kind: "answers", about, of, brief: "2026-12-29", story: "", one: side, other: side };
};

describe("the five steps of a card", () => {
  it("go one at a time and never past an end, and Return takes the one chosen", () => {
    let g: Grade = 0;
    for (const key of ["h", "ArrowLeft", "H"]) g = stepped(g, keyDoes(key) as -1 | 1);
    expect(g).toBe(-2);
    for (const key of ["l", "ArrowRight"]) g = stepped(g, keyDoes(key) as -1 | 1);
    expect(g).toBe(0);
    expect(keyDoes("Enter")).toBe("take");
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
  it("keep their place, and one answered meanwhile is not asked again", () => {
    const [a, b, c, d] = [card("q1", "a"), card("q1", "b"), card("q2", "a"), card("q3", "a")];
    expect(dealt([b, c], [a, c, d], new Set([cardKey(a)]))).toEqual([b, c, d]);
  });
});

it("where a side is from is its brief, or who wrote it and when", () => {
  const s = card("q", "a").one;
  expect(fromSaid({ ...s, brief: "2026-12-25" })).toBe("Brief of 25 Dec");
  expect(fromSaid({ ...s, from: "news.example", day: "2026-12-19T00:00:00Z" })).toBe("news.example, 19 Dec");
  expect(fromSaid({ ...s, from: "news.example" })).toBe("news.example");
});
