import { describe, expect, test } from "vitest";

import { addedProblem, oneLine } from "./added";

// A list of links pasted into the field stays one link a line apart, as
// Tim asked to add a list of X accounts at once on 21 December 2026: a
// text field joins the lines of a paste, which ran the links together.
describe("a paste of links", () => {
  test("lands on one line, its lines parted by a space", () => {
    expect(oneLine("https://x.com/lookonchain\nhttps://x.com/OnchainLens\r\n  https://x.com/zachxbt\n")).toBe(
      "https://x.com/lookonchain https://x.com/OnchainLens https://x.com/zachxbt",
    );
    expect(oneLine("one line")).toBe("one line");
  });
  const one = "that account is tagged already";
  const many = "those accounts are tagged already";
  test("says why the links left were not added, or that all were there", () => {
    expect(addedProblem({ added: 2, there: 1, left: "https://x.com/home", why: "https://x.com/home: not an X account." }, one, many)).toBe("https://x.com/home: not an X account.");
    expect(addedProblem({ added: 0, there: 3, left: "", why: "" }, one, many)).toBe(many);
    expect(addedProblem({ added: 0, there: 1, left: "", why: "" }, one, many)).toBe(one);
    expect(addedProblem({ added: 2, there: 1, left: "", why: "" }, one, many)).toBe("");
  });
});
