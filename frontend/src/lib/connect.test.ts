import { describe, expect, it } from "vitest";
import { offered } from "./connect";

const story = (id: string, headline: string, blurb = "") => ({ brief: "2026-12-24", story: id, headline, blurb });
const all = [
  story("a", "Aave plans a devnet", "A bank in Korea joins it."),
  story("b", "South Korea opens tokenized stocks"),
  story("c", "Korea's central bank waits"),
];
const ids = (typed: string, of = all) => offered(of, typed).map((o) => o.of.story);

describe("the search for a story of another day", () => {
  it("offers every story in the order they came, the closest first, until something is typed", () => {
    expect(ids("")).toEqual(["a", "b", "c"]);
  });

  it("finds a headline by pieces of its words, and marks them", () => {
    expect(ids("tokstk")).toEqual(["b"]);
    expect(offered(all, "aave")[0]).toMatchObject({ headline: [0, 1, 2, 3], blurb: [] });
  });

  it("puts the stories whose headline answers before those told of it in their blurb", () => {
    expect(ids("korea")).toEqual(["b", "c", "a"]);
    expect(offered(all, "korea")[2]).toMatchObject({ headline: [], blurb: [10, 11, 12, 13, 14] });
    expect(ids("nothing like it")).toEqual([]);
  });

  it("offers no more than anybody reads down", () => {
    expect(ids("", Array.from({ length: 300 }, (_, i) => story(`${i}`, `Story ${i}`)))).toHaveLength(40);
  });
});
