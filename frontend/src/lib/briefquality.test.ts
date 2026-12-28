// The words of the tab Briefs of Performance, see lib/briefquality.ts. The
// numbers are Go's, tested in internal/quality.
import { describe, expect, it } from "vitest";
import type { BriefMeasureKey, BriefPoint, BriefQuality, CountedBrief, CountedStory } from "./api";
import { briefAt, cards, columns, headOf, headlineSaid, shownStories, toldSaid } from "./briefquality";
import { sorted } from "./table";

const noon = Date.UTC(2026, 11, 23, 12);
const day = 24 * 3600 * 1000;
const story = (more: Partial<CountedStory>): CountedStory => ({ id: "s", headline: "Fork is live", kind: "news", area: "Protocol", from: "The Block", named: true, told: null, edit: { words: 50, changed: 4, headline: true, blurb: false }, checked: 0, mended: 0, red: 0, ...more });
const brief = (id: string, at: number, ...stories: Partial<CountedStory>[]): CountedBrief => ({ id, at, stories: stories.map(story) });
const none: BriefPoint = { value: 0, of: 0 };
const quality = (key: BriefMeasureKey, briefs: CountedBrief[], points: BriefPoint[], usual = none): BriefQuality => ({ briefs, measures: [{ key, points, usual }] });

describe("a card", () => {
  const two = [brief("a", noon - day, {}), brief("b", noon, { area: "DeFi and apps", kind: "data" }, { area: "DeFi and apps", kind: "bookmark", from: "aave" }, { told: { name: "Metis", at: noon - day } })];
  const of = (key: BriefMeasureKey, at = 1, points = [none, { value: 2, of: 3 }], usual = none) => cards(quality(key, two, points, usual), at)[0];

  it("says what the brief's stories say of its number", () => {
    expect(of("areas")).toMatchObject({ value: "2 of 3", sub: "2 of 3 stories in DeFi and apps" });
    expect(of("mix").sub).toBe("1 news, 1 data, 1 bookmark");
    expect(of("new").sub).toBe("Told of before: Metis");
    expect(of("sources").sub).toBe("2 from The Block");
    expect(of("words", 1, [none, { value: 7.125, of: 3 }])).toMatchObject({ value: "7.1", sub: "a blurb of 50 words" });
  });
  it("says what is usual with the newest, and the day of an earlier one", () => {
    const points = [{ value: 1, of: 1 }, { value: 2, of: 3 }];
    expect(of("new", 1, points, { value: 5, of: 8 }).corner).toBe("usually 5 of 8");
    expect(of("new", 1, points).corner).toBe("");
    expect(of("new", 0, points, { value: 5, of: 8 })).toMatchObject({ corner: "22 Dec", value: "1 of 1", sub: "None told of before" });
  });
  it("says what there was nothing to count of", () => {
    expect(of("facts", 0)).toMatchObject({ value: "Not counted", sub: "Counted since 23 Dec" });
    expect(of("facts", 1, [none, none]).sub).toBe("Counted from the next brief on");
    expect(of("blurbs", 0)).toMatchObject({ value: "None", sub: "No story the model wrote" });
    expect(of("new", 0).sub).toBe("No headline to go by");
    expect(of("sources", 0).sub).toBe("No story has a link");
  });
  it("draws its bars against all there could be, and those of few against their highest", () => {
    const points = [{ value: 1, of: 4 }, { value: 2, of: 4 }];
    expect(of("new", 1, points).bars.map((b) => [b.share, b.says])).toEqual([[0.25, "1"], [0.5, "2"]]);
    expect(of("facts", 1, points).bars.map((b) => b.share)).toEqual([0.5, 1]);
    expect(of("facts", 1, points).bars[0].label).toBe("Sentences put right, 22 Dec: 1 of 4");
  });
  it("draws each brief of the mix whole, in the parts it is made of", () => {
    const card = of("mix", 1, [{ value: 1, of: 1 }, { value: 1, of: 3 }]);
    expect(card.legend).toEqual([{ kind: "news", says: "1 news" }, { kind: "data", says: "1 data" }, { kind: "bookmark", says: "1 bookmark" }]);
    expect(card.bars.map((b) => [b.share, b.says, b.label])).toEqual([[1, "", "22 Dec: 1 news, 0 data, 0 bookmarks"], [1, "", "23 Dec: 1 news, 1 data, 1 bookmark"]]);
    expect(card.bars[0].parts).toEqual([{ kind: "news", share: 1 }]);
    expect(card.bars[1].parts?.map((p) => p.kind)).toEqual(["news", "data", "bookmark"]);
  });
  it("has no numbers over bars too many for them", () => {
    const many = Array.from({ length: 9 }, (_, i) => brief(`b${i}`, noon + i * day, {}));
    expect(cards(quality("new", many, many.map(() => ({ value: 1, of: 1 }))), 8)[0].bars.every((b) => b.says === "")).toBe(true);
  });
});

describe("the brief kept", () => {
  const briefs = [brief("a", noon - day), brief("b", noon)];
  it("is the one picked, and the newest once that is not on the page", () => {
    expect([briefAt(briefs, "a"), briefAt(briefs, ""), briefAt(briefs, "gone")]).toEqual([0, 1, 1]);
    expect(headOf(briefs[1])).toBe("The brief of 23 December");
  });
  it("says whom a story told of before, and in which brief", () => {
    expect(toldSaid(story({ told: { name: "Aave", at: noon - 2 * day } }), briefs[1])).toBe("Aave, 21 Dec");
    expect(toldSaid(story({ told: { name: "Aave", at: noon } }), briefs[1])).toBe("Aave, the same day");
    expect(toldSaid(story({}), briefs[1])).toBe("");
    expect(toldSaid(story({ named: false }), briefs[1])).toBe("Not counted");
  });
  it("shows the stories of the kind, the area and the headline clicked, and those that hold the words typed", () => {
    const all = [story({ id: "1" }), story({ id: "2", kind: "data", area: "DeFi and apps" }), story({ id: "3", edit: { words: 50, changed: 4, headline: false, blurb: false } }), story({ id: "4", edit: null, from: "ethresear.ch" })];
    const ids = (typed: string) => shownStories(all, typed).map((s) => s.id);
    expect(ids("")).toEqual(["1", "2", "3", "4"]);
    expect(ids("kind:data")).toEqual(["2"]);
    expect(ids('area:"defi and apps"')).toEqual(["2"]);
    expect(ids("headline:kept kind:news")).toEqual(["1"]);
    expect(ids("headline:changed")).toEqual(["3"]);
    expect(ids("Ethresear")).toEqual(["4"]);
  });
  it("has the stories the model did not write, or the check did not read, last", () => {
    const [own, few, many] = [story({ headline: "Own", edit: null }), story({ headline: "Few" }), story({ headline: "Many", edit: { words: 50, changed: 20, headline: false, blurb: false } })];
    for (const down of [true, false]) expect(sorted([own, few, many], columns(briefs[1]), { key: "changed", down }).at(-1)).toBe(own);
    expect([own, few, many].map(headlineSaid)).toEqual(["", "Kept", "Changed"]);
  });
});
