import { describe, expect, test } from "vitest";
import { Place } from "./keepscroll.svelte";

// A search typed over a list that stands at top: where it goes back to.
const search = (p: Place, typed: string, top: number, of = "left out") => {
  p.before(typed, of, () => top);
  return p.after(typed, of);
};

describe("a list a search narrows", () => {
  test("goes back to where it stood once the search is empty again", () => {
    const p = new Place("");
    expect(search(p, "kind:data", 1500)).toBeNull();
    // Another kind and words on the way keep the place it had at first.
    expect(search(p, "kind:news", 40)).toBeNull();
    expect(search(p, "kind:news lido", 10)).toBeNull();
    expect(search(p, "", 0)).toBe(1500);
    // Told again with no search, it stays where it is.
    expect(search(p, "", 700)).toBeNull();
    // And the next search goes back to where it stood then.
    search(p, "lido", 700);
    expect(search(p, "", 0)).toBe(700);
  });

  test("stays where it is when another tab was chosen meanwhile", () => {
    const p = new Place("");
    search(p, "kind:data", 1500);
    expect(search(p, "", 30, "brief")).toBeNull();
  });

  test("stays where it is when it opened with a search already", () => {
    const p = new Place("lido");
    search(p, "lido v3", 20);
    expect(search(p, "", 20)).toBeNull();
  });
});
