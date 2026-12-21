import { describe, expect, it } from "vitest";
import type { DraftCard } from "./api";
import { before, changedAt } from "./polished";

const marked = (was: string, now: string) => changedAt(was, now).map(([s, e]) => now.slice(s, e));

// What Tim sees marked on a card once Polish is done.
describe("changedAt", () => {
  it("marks where two sentences were joined, and nothing of what stayed", () => {
    expect(
      marked(
        "The Rattle tool has verified 570k leanSPHINCS signatures. It synced a devnet of 37,045 blocks.",
        "The Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks.",
      ),
    ).toEqual(["signatures and"]);
  });

  it("marks a sentence moved to the front, where it stands now", () => {
    expect(marked("Taxes rise in May for every fund. A court ruled today.", "A court ruled today. Taxes rise in May for every fund.")).toEqual(["A court ruled today.", "fund."]);
  });

  it("marks a sentence written anew as one mark, over the small words it shares", () => {
    expect(marked("Kept words stand here first. The rate of the pool fell.", "Kept words stand here first. Yields in the largest pool dropped.")).toEqual(["Yields in the largest pool dropped."]);
  });

  it("marks the word before a cut where words were only taken out, or the first", () => {
    expect(marked("One two three four. Five six seven eight. Nine ten.", "One two three four. Nine ten.")).toEqual(["four."]);
    expect(marked("Today one two three four.", "one two three four.")).toEqual(["one"]);
  });

  it("marks nothing where nothing changed, however the lines run, or no word is left", () => {
    expect(marked("One two.\nThree four.", "One two. Three four.")).toEqual([]);
    expect(marked("One two.", "")).toEqual([]);
  });

  it("marks every word of a text that was empty", () => {
    expect(marked("", "One two three four.")).toEqual(["One two three four."]);
  });
});

// Which card shows the marks: the one polished, while it shows the polish.
describe("before", () => {
  const card = (n: number, at: number) => ({ n, at }) as DraftCard;
  const was = { at: 1, headline: "H", blurb: "B" };
  it("is for the card polished alone, and not for its Original", () => {
    expect(before(card(-1, 1), was)).toBe(was);
    expect(before(card(1, 1), was)).toBeNull();
    expect(before(card(-1, 0), was)).toBeNull();
    expect(before(card(-1, 1), undefined)).toBeNull();
  });
});
