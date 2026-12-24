import { describe, expect, it } from "vitest";
import { saving } from "./typed";

describe("what leaving a name typed over saves", () => {
  it.each([
    ["nothing for the words that stood there", "Austin Griffith", null],
    ["nothing for spaces round and in them", " Austin  Griffith ", null],
    ["the new words on one line", " Austin\tG. ", "Austin G."],
    ["words that differ only in their case", "austin griffith", "austin griffith"],
    // Go decides what no words mean: a source is named by its link again,
    // and a tag needs a name.
    ["no words, once they are emptied", "  ", ""],
  ])("%s", (_, typed, want) => {
    expect(saving(typed, "Austin Griffith")).toBe(want);
  });
});
