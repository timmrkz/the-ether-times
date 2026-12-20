import { describe, expect, it } from "vitest";
import { unstatedAt } from "./unstated";

// Where a card marks the numbers of a draft no source states.
describe("unstatedAt", () => {
  it("finds every number as the draft writes it, in order", () => {
    const text = "Aztec hit 40,000 a day, worth $1.2 billion. That is 40,000 more.";
    expect(unstatedAt(text, ["$1.2 billion", "40,000"])).toEqual([
      [10, 16],
      [30, 42],
      [52, 58],
    ]);
  });

  it("marks a number only where it stands alone", () => {
    expect(unstatedAt("It hit 140,000, then 40,000.5 and 40,0001.", ["40,000"])).toEqual([]);
    expect(unstatedAt("v40,000 and 40,000x", ["40,000"])).toEqual([]);
    expect(unstatedAt("Up 47 %, from 47.", ["47 %"])).toEqual([[3, 7]]);
    expect(unstatedAt("It ended at 40,000. Then", ["40,000"])).toEqual([[12, 18]]);
  });

  it("marks nothing for no numbers, or an empty one", () => {
    expect(unstatedAt("Aztec hit 40,000.", [])).toEqual([]);
    expect(unstatedAt("Aztec hit 40,000.", [""])).toEqual([]);
  });
});
