import { describe, expect, test } from "vitest";
import { asked, narrowed, says, widened, withOnly } from "./narrow";

// kind:forum in a search, as Finder writes it, and since 28 December 2026
// health:paused and every other column of a few values the same way.
describe("the values a search asks for", () => {
  test("a click on a value asks for it and keeps the words typed", () => {
    expect(withOnly("", "kind", "Forum")).toBe("kind:forum");
    expect(withOnly("magicians", "kind", "Forum")).toBe("kind:forum magicians");
    expect(withOnly("Magicians", "health", "Paused")).toBe("health:paused Magicians");
  });

  test("a second click on it asks for every value again", () => {
    expect(withOnly("kind:forum", "kind", "Forum")).toBe("");
    expect(withOnly("kind:forum magicians", "kind", "Forum")).toBe("magicians");
    expect(withOnly('answer:"not found" bridge', "answer", "Not found")).toBe("bridge");
  });

  test("a click on another value of the column asks for that one instead", () => {
    expect(withOnly("kind:forum magicians", "kind", "Feed")).toBe("kind:feed magicians");
  });

  // The paused feeds: a click on each of two columns asks for both.
  test("values of two columns are asked for together, and each goes on its own", () => {
    const both = withOnly("kind:feed blog", "health", "Paused");
    expect(asked(both)).toEqual({ values: { kind: "feed", health: "paused" }, words: "blog" });
    expect(withOnly(both, "health", "Paused")).toBe("kind:feed blog");
    expect(withOnly(both, "kind", "Feed")).toBe("health:paused blog");
  });

  test("a value of several words stands in quotes", () => {
    expect(withOnly("", "answer", "In a draft")).toBe('answer:"in a draft"');
    expect(asked('answer:"in a draft" bridge')).toEqual({ values: { answer: "in a draft" }, words: "bridge" });
    // The quotes still open, as they are being typed.
    expect(asked('answer:"in a')).toEqual({ values: { answer: "in a" }, words: "" });
  });

  test("a value is read wherever it stands among the words", () => {
    expect(asked("blog kind:feed")).toEqual({ values: { kind: "feed" }, words: "blog" });
    expect(asked("KIND:Data")).toEqual({ values: { kind: "data" }, words: "" });
    expect(asked("ethresear.ch")).toEqual({ values: {}, words: "ethresear.ch" });
    // Still being typed, it asks for none yet.
    expect(asked("kind:")).toEqual({ values: {}, words: "" });
  });

  // A link and a search: for the scout hold a colon and ask for nothing.
  test("only the columns that can be asked for are", () => {
    for (const typed of ["https://x.com/lido", "search: prop amm", "mankind:feed"]) {
      expect(narrowed(typed)).toBe(false);
      expect(asked(typed).words).toBe(typed);
    }
    expect(narrowed("health:ok")).toBe(true);
  });

  test("Escape takes every value away and keeps the words, and another tab only those it has no column of", () => {
    expect(widened("kind:feed EF health:ok blog")).toBe("EF blog");
    expect(widened("kind:feed EF health:ok blog", ["kind"])).toBe("kind:feed EF blog");
  });

  test("a row is shown when it says every value asked for, whole and in any case", () => {
    const of = { kind: (r: string[]) => r[0], health: (r: string[]) => r[1] };
    expect(says(asked("kind:feed health:paused"), of, ["Feed", "Paused"])).toBe(true);
    expect(says(asked("kind:feed health:paused"), of, ["Feed", "OK"])).toBe(false);
    expect(says(asked("health:pause"), of, ["Feed", "Paused"])).toBe(false);
    expect(says(asked("words"), of, ["Feed", "OK"])).toBe(true);
    // A table without the column has no row that says it.
    expect(says(asked("answer:answered"), of, ["Feed", "OK"])).toBe(false);
  });
});
