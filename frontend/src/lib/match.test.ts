import { describe, expect, it } from "vitest";
import { heldAt, marked, matchedAt, matches } from "./match";

// The search field over the Font list. Tim found it too strict, often
// finding nothing, after letters from inside a word stopped counting.
describe("matches", () => {
  it("finds a name by the letters that start its words", () => {
    expect(matches("American Typewriter", "amtyp")).toBe(true);
    expect(matches("Bridge Narrow", "brnar")).toBe(true);
    expect(matches("Helvetica Neue", "hn")).toBe(true);
    expect(matches("FreeSerif", "fs")).toBe(true);
  });

  it("finds a name that holds what was typed, anywhere in it", () => {
    expect(matches("American Typewriter", "writer")).toBe(true);
    expect(matches("American Typewriter", "AMERICAN TYPE")).toBe(true);
    expect(matches("Georgia", "")).toBe(true);
  });

  it("finds a name with a letter left out of it", () => {
    expect(matches("Helvetica", "helvtica")).toBe(true);
    expect(matches("Baskerville", "baskervile")).toBe(true);
    expect(matches("Garamond", "garmond")).toBe(true);
  });

  it("finds a name by a few letters from inside it", () => {
    expect(matches("Times New Roman", "tms")).toBe(true);
    expect(matches("Georgia", "ga")).toBe(true);
  });

  it("finds no name whose every letter was picked from somewhere else", () => {
    expect(matches("Chalkboard", "hlbr")).toBe(false);
    expect(matches("Arial Rounded MT Bold", "iudl")).toBe(false);
  });

  it("keeps the letters in the order they were typed", () => {
    expect(matches("American Typewriter", "tyam")).toBe(false);
  });

  it("costs nothing much on a name of one letter over and over", () => {
    expect(matches("a".repeat(64), "a".repeat(30) + "b")).toBe(false);
  });
});

// The letters a search marks, in Settings. Tim asked on 18 December 2026
// for a letter left out to mark the word whole, Budget in Budgets for
// budgt, not Budg and t.
describe("marked", () => {
  const drawn = (text: string, typed: string) =>
    marked(text, matchedAt(text, typed))
      .map((p) => (p.hit ? `[${p.text}]` : p.text))
      .join("");

  it("marks what was typed where the name holds it", () => {
    expect(drawn("Substack address", "substack")).toBe("[Substack] address");
    expect(drawn("Send through", "THROUGH")).toBe("Send [through]");
  });

  it("marks a word whole from its first letter typed to its last", () => {
    expect(drawn("Budgets", "budgt")).toBe("[Budget]s");
    expect(drawn("Substack", "sbstk")).toBe("[Substack]");
  });

  it("marks letters in two words as two marks", () => {
    expect(drawn("American Typewriter", "amtyp")).toBe("[Am]erican [Typ]ewriter");
    expect(drawn("Judge and draft with", "jdw")).toBe("[J]udge and [d]raft [w]ith");
  });

  it("marks nothing in a name that does not answer, nor with nothing typed", () => {
    expect(matchedAt("Chalkboard", "hlbr")).toBeNull();
    expect(drawn("Chalkboard", "hlbr")).toBe("Chalkboard");
    expect(drawn("Theme", "")).toBe("Theme");
  });

  it("answers no name whose letters do not come in the order typed", () => {
    expect(matchedAt("Theme", "mt")).toBeNull();
    expect(matchedAt("Rollup", "pr")).toBeNull();
    expect(matchedAt("Rollup", "rlp")).toEqual([0, 2, 5]);
  });
});

describe("heldAt", () => {
  it("finds the words behind an info mark only where they hold what was typed", () => {
    const note = "When the brief goes out, Berlin time, like 13:00";
    expect(marked(note, heldAt(note, "berlin")).find((p) => p.hit)?.text).toBe("Berlin");
    expect(heldAt(note, "brln")).toBeNull();
  });

  it("takes what was typed from the start of a word", () => {
    expect(heldAt("The models folder", "odel")).toBeNull();
    expect(heldAt("The models folder", "model")).toEqual([4, 5, 6, 7, 8]);
    expect(heldAt("in English, then the language", "lang")).toEqual([21, 22, 23, 24]);
  });

  it("takes no fewer than three letters", () => {
    expect(heldAt("Berlin time", "be")).toBeNull();
  });
});
