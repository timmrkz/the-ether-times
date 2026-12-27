import { describe, expect, it } from "vitest";
import shared from "../../../internal/store/testdata/marks.json";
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

  // The cases Go's own test reads too, so a mark Go keeps is one the card draws.
  it("marks what Go says stands, and where", () => {
    for (const { text, mark, at } of shared)
      expect(unstatedAt(text, [mark]), `${mark} in ${text}`).toEqual(at.map((a) => [a, a + mark.length]));
  });

  // Go's fact check marks a sentence the sources say otherwise whole, its
  // full stop too, beside a number in it that no source states.
  it("marks a whole sentence, and a headline", () => {
    const text = "Aztec leads. The SEC keeps the rule, up 9 %. More on Monday.";
    expect(unstatedAt(text, ["9 %", "The SEC keeps the rule, up 9 %."])).toEqual([
      [13, 44],
      [40, 43],
    ]);
    expect(unstatedAt("SEC keeps the rule", ["SEC keeps the rule"])).toEqual([[0, 18]]);
    expect(unstatedAt("The SEC keeps the rule, for now.", ["The SEC keeps the rule."])).toEqual([]);
  });

  it("marks nothing for no numbers, or an empty one", () => {
    expect(unstatedAt("Aztec hit 40,000.", [])).toEqual([]);
    expect(unstatedAt("Aztec hit 40,000.", [""])).toEqual([]);
  });
});
