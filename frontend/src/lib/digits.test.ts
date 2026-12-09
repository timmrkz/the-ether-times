import { describe, expect, test } from "vitest";
import { pieces } from "./digits";

describe("a count's digits", () => {
  test("the last digit moves first, 40 ms before the one to its left", () => {
    expect(pieces("042").map((p) => [p.digit, p.wait])).toEqual([
      [0, 80],
      [4, 40],
      [2, 0],
    ]);
  });

  test("words and signs stand still, and only digits count for the wait", () => {
    const p = pieces("1.2 GB of 16.8 GB");
    expect(p.filter((x) => x.digit >= 0).map((x) => x.wait)).toEqual([160, 120, 80, 40, 0]);
    expect(p.find((x) => x.char === "G")!.digit).toBe(-1);
  });

  test("a digit keeps its place from the right as the number grows, so it rolls", () => {
    const before = pieces("99 s left");
    const after = pieces("100 s left");
    const ones = (ps: ReturnType<typeof pieces>) => ps.find((p) => p.key === 7)!;
    expect(ones(before).digit).toBe(9);
    expect(ones(after).digit).toBe(0);
  });
});
