import { describe, expect, it } from "vitest";
import type { TagRow } from "./api";
import { edited, findTags, firstTag, offered, profileLink, tagEdits, typing, withoutTag } from "./tags";
// The cases Go's internal/store reads too, so both read a draft alike.
import shared from "../../../internal/store/testdata/tag-tokens.json";

const row = (id: number, name: string, x: string, farcaster: string, free = true): TagRow => ({
  id,
  name,
  x,
  farcaster,
  handle: x || farcaster,
  link: "",
  tagged: null,
  free,
  from: "",
});

const tags = [
  row(1, "Austin Griffith", "austingriffith", ""),
  row(2, "Vitalik Buterin", "VitalikButerin", "vitalik.eth"),
  row(3, "Dan Romero", "", "dwr", false),
  row(4, "Uniswap Labs", "Uniswap_Labs", ""),
];

describe("a tag in a draft", () => {
  it("is read as Go reads it, in every case the two share", () => {
    // The Tags page lists no tag Tim rejected, so the interface never
    // has one, as Go's Find skips it.
    const kept = shared.tags.filter((t) => !("never" in t && t.never)).map((t, i) => row(i + 1, t.name, t.x, t.farcaster));
    for (const c of shared.cases) {
      expect(findTags(c.text, kept).map((s) => c.text.slice(s.start, s.end)), c.text).toEqual(c.want);
    }
  });

  it("is the token of a tag kept, where a word starts, as Go reads it", () => {
    const text = "As @AustinGriffith said, mail a@austingriffith.com, and (@dwr). @vitalik.eth and @nobody.";
    expect(findTags(text, tags).map((s) => text.slice(s.start, s.end))).toEqual(["@AustinGriffith", "@dwr"]);
    expect(firstTag("No tag here.", tags)).toBeNull();
  });

  it("goes back to its name when removed", () => {
    const text = "@austingriffith ships it.";
    const span = firstTag(text, tags)!;
    expect(withoutTag(text, span)).toBe("Austin Griffith ships it.");
  });

  it("is put where it was typed, and a draft's tag before becomes the name", () => {
    const text = "@austingriffith met @Uni with Dan.";
    const at = text.indexOf("@Uni");
    // The edits the field makes, one after the other, see Drafts.
    const got = tagEdits(text, at, at + 4, tags[3], tags);
    const after = edited(text, got.edits);
    expect(after).toBe("Austin Griffith met @Uniswap_Labs with Dan.");
    expect(after.slice(0, got.caret)).toBe("Austin Griffith met @Uniswap_Labs ");
    // The tag before after the place typed: named first, so the place
    // typed still holds.
    const later = "Met @va, then @austingriffith.";
    const two = tagEdits(later, 4, 7, tags[1], tags);
    expect(edited(later, two.edits)).toBe("Met @VitalikButerin, then Austin Griffith.");
    expect(two.caret).toBe(19);
    const end = tagEdits("Met @va", 4, 7, tags[1], tags);
    expect({ text: edited("Met @va", end.edits), caret: end.caret }).toEqual({ text: "Met @VitalikButerin ", caret: 20 });
  });
});

describe("the @ list", () => {
  it("opens on an @ being typed where a word starts", () => {
    expect(typing("Met @aus", 8)).toEqual({ start: 4, end: 8, query: "aus" });
    expect(typing("Met @", 5)).toEqual({ start: 4, end: 5, query: "" });
    expect(typing("mail a@b", 8)).toBeNull();
    expect(typing("Met @aus and", 12)).toBeNull();
  });

  it("reads the whole handle around the caret, the letters after it too", () => {
    expect(typing("Weekly operations on @Arbitrum One", 22)).toEqual({ start: 21, end: 30, query: "Arbitrum" });
    expect(typing("on @Arbi, down", 6)).toEqual({ start: 3, end: 8, query: "Arbi" });
  });

  it("offers the tags free now, those that start with the words first", () => {
    expect(offered(tags, "").map((t) => t.id)).toEqual([1, 4, 2]);
    expect(offered(tags, "dan")).toEqual([]);
    expect(offered(tags, "lab").map((t) => t.id)).toEqual([4]);
    expect(offered(tags, "bu").map((t) => t.id)).toEqual([2]);
  });

  it("offers by the letters typed in order, as a search field does", () => {
    expect(offered(tags, "agrif").map((t) => t.id)).toEqual([1]);
    expect(offered(tags, "vbut").map((t) => t.id)).toEqual([2]);
    expect(offered(tags, "zzz")).toEqual([]);
  });
});

it("knows a profile link from other words", () => {
  expect(profileLink("https://x.com/austingriffith")).toBe("https://x.com/austingriffith");
  expect(profileLink("farcaster.xyz/dwr")).toBe("farcaster.xyz/dwr");
  expect(profileLink("austin griffith")).toBeNull();
  expect(profileLink("https://example.com/a")).toBeNull();
});
