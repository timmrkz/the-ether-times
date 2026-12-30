import { describe, expect, test } from "vitest";
import { cut, wholeWords } from "./answer";

const words = "Acme’s 𝕏 account said “about $39.3 million” was taken, a third.";
const marked = (piece: string, skip = 0) => {
  const start = words.indexOf(piece) + skip;
  const at = wholeWords(words, [start, words.indexOf(piece) + piece.length]);
  return at && cut(words, at)[1];
};

describe("the answer in its sentence", () => {
  test("a selection means its whole words, without the marks around them", () => {
    expect(marked("$39.3 mill")).toBe("$39.3 million");
    expect(marked("said “about $39.3", 5)).toBe("about $39.3");
    expect(marked(" said “about $39.3 million” ", 7)).toBe("about $39.3 million");
    expect(marked("third.")).toBe("third");
    expect(marked("hird")).toBe("third");
  });

  test("a selection of no words marks nothing", () => {
    expect(wholeWords(words, [6, 7])).toBeNull();
    expect(wholeWords("one — two", [4, 5])).toEqual({ from: 4, to: 5 });
    expect(wholeWords("one ... two", [4, 7])).toBeNull();
  });

  test("the letters count as the Go side counts them, a letter of two units as one", () => {
    const at = wholeWords(words, [words.indexOf("account"), words.indexOf("account") + 7])!;
    expect(at).toEqual({ from: 9, to: 16 });
    expect(cut(words, at)).toEqual(["Acme’s 𝕏 ", "account", " said “about $39.3 million” was taken, a third."]);
  });

  test("a place the sentence does not have marks nothing", () => {
    for (const at of [undefined, { from: 0, to: 0 }, { from: 5, to: 900 }, { from: -1, to: 3 }]) expect(cut(words, at)).toEqual([words, "", ""]);
  });
});
