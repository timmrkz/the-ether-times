import { describe, expect, it } from "vitest";
import { amountsIn, sameAmount } from "./amounts";
// The cases Go's internal/stories reads too, so both read a draft alike.
import shared from "../../../internal/stories/testdata/amounts.json";

describe("amounts", () => {
  it.each(shared.texts)("reads $text as Go does", ({ text, amounts }) => {
    expect(amountsIn(text).map(({ value, percent }) => ({ value, percent }))).toEqual(amounts.map((a) => ({ value: a.value, percent: !!(a as { percent?: boolean }).percent })));
  });

  it.each(shared.pairs)("$a and $b, one amount: $same", ({ a, b, same }) => {
    expect(sameAmount(amountsIn(a)[0], amountsIn(b)[0])).toBe(same);
  });

  it("knows the letters each stands in, its sign and its unit with it", () => {
    const text = "It lost $1.63 million, 22 per cent.";
    expect(amountsIn(text).map((a) => text.slice(a.start, a.end))).toEqual(["$1.63 million", "22 per cent"]);
  });
});
