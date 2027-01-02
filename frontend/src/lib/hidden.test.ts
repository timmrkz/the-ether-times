import { describe, expect, it } from "vitest";
import { around, share } from "./hidden";

describe("words hidden in the Laboratory", () => {
  it("says a share with its count, and nothing where nobody can say", () => {
    expect(share(298, 1000)).toBe("30 % (298 of 1,000)");
    expect(share(0, 90)).toBe("0 % (0 of 90)");
    expect(share(-1, 90)).toBe("—");
  });

  // From English Wikinews.
  it("writes the words round a gap the way they were written", () => {
    const words = ["The", "panel", "was", "founded", "in", "1988", "by", "the", "United", "Nations", "."];
    expect(around({ words, at: 5, before: [], after: [] })).toEqual(["The panel was founded in", "by the United Nations."]);
  });
});
