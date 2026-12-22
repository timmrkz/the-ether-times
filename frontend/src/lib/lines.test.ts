import { expect, test } from "vitest";
import { apart, linesOf } from "./lines";

const at = (left: number, right: number, top: number) => ({ left, right, top, bottom: top + 16 });

test("the pieces of a line are one box, so a wash shows no seam where they overlap", () => {
  // As WebKit and Chromium give them: the space at the end of a line lies
  // over its last word, and a break has no width.
  const lines = linesOf([at(100, 140, 0), at(136, 144, 0), at(0, 150, 19), at(150, 150, 19), at(0, 60, 38)]);
  expect(lines).toEqual([at(100, 144, 0), at(0, 150, 19), at(0, 60, 38)]);
});

test("lines reach over and under themselves and never into the next", () => {
  const [a, b] = apart([at(0, 150, 0), at(0, 60, 19)], 2);
  expect([a.top, a.bottom, b.top, b.bottom]).toEqual([-2, 17, 17, 37]);
});
