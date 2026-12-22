import { describe, expect, test } from "vitest";
import { asked, withKind } from "./kindsearch";

// kind:forum in a search, as Finder writes it, on Sources and on Today.
describe("the kind a search asks for", () => {
  test("a click on a kind asks for it and keeps the words typed", () => {
    expect(withKind("", "Forum")).toBe("kind:forum");
    expect(withKind("magicians", "Forum")).toBe("kind:forum magicians");
  });

  test("a second click on it asks for every kind again", () => {
    expect(withKind("kind:forum", "Forum")).toBe("");
    expect(withKind("kind:forum magicians", "Forum")).toBe("magicians");
  });

  test("a click on another kind asks for that one instead", () => {
    expect(withKind("kind:forum magicians", "Feed")).toBe("kind:feed magicians");
  });

  test("the kind is read wherever it stands among the words", () => {
    expect(asked("blog kind:feed")).toEqual({ kind: "feed", words: "blog" });
    expect(asked("KIND:Data")).toEqual({ kind: "data", words: "" });
    expect(asked("ethresear.ch")).toEqual({ kind: "", words: "ethresear.ch" });
    // Still being typed, it asks for none yet.
    expect(asked("kind:")).toEqual({ kind: "", words: "" });
  });
});
