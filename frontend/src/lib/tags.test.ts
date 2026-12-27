import { describe, expect, it } from "vitest";
import type { TagRow } from "./api";
import { columnsOf, edited, findCashtags, findTags, firstTag, marksIn, offered, offeredIn, refusedIn, shownTags, staysOut, tagEdits, taggingOf, tagsFull, typing, whyOut, withoutTag } from "./tags";
import { firstSort, sorted } from "./table";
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
  again: null,
  from: "",
  met: "",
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

  it("finds a name written with a dot, an underscore, a hyphen or none of them", () => {
    const etherFi: TagRow = { ...tags[0], id: 9, name: "EtherFi", handle: "ether_fi", x: "ether_fi", farcaster: "" };
    const lido: TagRow = { ...tags[0], id: 8, name: "Lido.fi", handle: "LidoFinance", x: "LidoFinance", farcaster: "" };
    for (const typed of ["ether.fi", "ether_fi", "ether-fi", "etherfi", "Ether.Fi", "ether."]) expect(offered([lido, etherFi], typed).map((t) => t.id), typed).toEqual([9]);
    expect(offered([etherFi, lido], "lidofi").map((t) => t.id)).toEqual([8]);
    expect(offered([etherFi, lido], "ether.fo")).toEqual([]);
  });

  it("stays closed past a tag, in the full stop its sentence ends on", () => {
    const text = "Met @VitalikButerin. Then";
    expect(typing(text, 20, tags)).toBeNull();
    expect(typing(text, 19, tags)?.query).toBe("VitalikButerin.");
    expect(typing("Met @Vitalik.", 13, tags)?.query).toBe("Vitalik.");
  });
});

it("reads a cashtag as Go reads it, in every case the two share", () => {
  for (const c of shared.cashtags) {
    expect(findCashtags(c.text).map((s) => c.text.slice(s.start, s.end)), c.text).toEqual(c.want);
  }
});

describe("the tags of a brief", () => {
  it("holds a story to the cashtags X takes while it is in a brief still to go out", () => {
    expect(taggingOf(today({}), "a").cashtags).toBe(1);
    expect(taggingOf(today({}), "queued").cashtags).toBe(0);
    expect(taggingOf(today({}, "2026-12-21"), "a").cashtags).toBe(0);
  });

  const today = (tagging: Record<string, string>, went = "") => ({
    in_brief: [{ id: "a" }, { id: "b" }, { id: "c" }],
    tagging,
    tags_a_brief: 2,
    cashtags_a_post: 1,
    went,
  });

  it("offers no more names once the other stories tag as many as a brief sends", () => {
    const full = taggingOf(today({ a: "austingriffith", b: "VitalikButerin" }), "c");
    expect(tagsFull(full)).toBe(true);
    expect(offeredIn(tags, "", full)).toEqual([]);
    const room = taggingOf(today({ a: "austingriffith", c: "Uniswap_Labs" }), "c");
    expect(tagsFull(room)).toBe(false);
    expect(offeredIn(tags, "", room).map((t) => t.id)).toEqual([4, 2]);
  });

  it("marks red a tag that would go out as the name, in the brief only", () => {
    const [austin, vitalik, dan] = [tags[0], tags[1], tags[2]];
    const full = taggingOf(today({ a: "austingriffith", b: "VitalikButerin" }), "c");
    expect(staysOut(vitalik, full)).toBe(true);
    const first = taggingOf(today({ a: "austingriffith", b: "VitalikButerin" }), "a");
    expect(staysOut(austin, first)).toBe(false);
    expect(staysOut(vitalik, first)).toBe(true);
    expect(staysOut(dan, first)).toBe(true);
    const queued = taggingOf(today({ a: "austingriffith", b: "VitalikButerin" }), "q");
    expect(staysOut(dan, queued)).toBe(false);
    const sent = taggingOf(today({}, "2026-12-21"), "a");
    expect(staysOut(dan, sent)).toBe(false);
  });

  // Tim typed @DefiLlama, tagged four days before, and the list offered
  // only a link to paste, 27 December 2026.
  it("says why a name typed cannot be tagged, for each of the three reasons", () => {
    const rested: TagRow = { ...row(5, "DefiLlama", "DefiLlama", "", false), tagged: "2026-12-23T21:39:34Z", again: "2027-01-03T12:00:00Z" };
    const all = [...tags, rested];
    const said = (typed: string, g: ReturnType<typeof taggingOf>) => refusedIn(all, typed, g).map((r) => `${r.tag.name}: ${r.why}`);
    const alone = taggingOf(today({}), "c");
    for (const typed of ["defi", "DefiLlama", "Defi-Ll"]) expect(said(typed, alone), typed).toEqual(["DefiLlama: Tagged 23 Dec, again 3 Jan"]);
    expect(offeredIn(all, "defi", alone)).toEqual([]);
    // Typed from its middle too, as the list finds it while it is free, but
    // not beside a name the list does offer.
    expect(said("llama", alone)).toEqual(["DefiLlama: Tagged 23 Dec, again 3 Jan"]);
    const llamas: TagRow = row(6, "Llama Swap", "llamaswap", "", true);
    expect(refusedIn([...all, llamas], "llama", alone)).toEqual([]);
    // Its days count for a story outside the brief too, and no other story does.
    expect(said("defi", taggingOf(today({ a: "austingriffith" }), "q"))).toEqual(["DefiLlama: Tagged 23 Dec, again 3 Jan"]);
    expect(said("austin", taggingOf(today({ a: "austingriffith" }), "q"))).toEqual([]);
    expect(said("austin", taggingOf(today({ a: "austingriffith" }), "c"))).toEqual(["Austin Griffith: Another story tags them"]);
    // A full brief says so once, a name that can be tagged is offered, and
    // before a letter is typed there is nobody to miss.
    const full = taggingOf(today({ a: "austingriffith", b: "VitalikButerin" }), "c");
    expect(said("defi", full)).toEqual([]);
    expect(said("vitalik", alone)).toEqual([]);
    expect(said("", alone)).toEqual([]);
    expect(whyOut(rested, full)).toBe("Tagged 23 Dec, again 3 Jan");
    expect(whyOut(tags[3], full)).toBe("The brief tags 2 already");
    expect(whyOut(tags[3], alone)).toBe("");
  });
});

// Tim could not sort the tags, 22 December 2026.
describe("the Tags page", () => {
  const kept = [
    { ...row(1, "Geth", "go_ethereum", ""), tagged: "2026-12-10T10:00:00Z" },
    { ...row(2, "Dan Romero", "", "dwr"), tagged: "2026-12-19T10:00:00Z" },
    row(3, "Aave", "aave", "aave"),
  ];
  const suggested = [
    { ...row(0, "Lido", "LidoFinance", ""), from: "Lido stakes more", met: "Named" },
    { ...row(0, "Austin Griffith", "austingriffith", ""), from: "A wallet adds passkeys", met: "Posted" },
  ];
  const names = (rows: TagRow[], tab: "tags" | "suggested", key: string) => {
    const columns = columnsOf(tab);
    return sorted(rows, columns, firstSort(columns.find((c) => c.key === key)!)).map((r) => r.name);
  };

  it("sorts by every column it shows, those tagged last first and never last", () => {
    expect(names(kept, "tags", "name")).toEqual(["Aave", "Dan Romero", "Geth"]);
    expect(names(kept, "tags", "x")).toEqual(["Aave", "Geth", "Dan Romero"]);
    expect(names(kept, "tags", "farcaster")).toEqual(["Aave", "Dan Romero", "Geth"]);
    expect(names(kept, "tags", "tagged")).toEqual(["Dan Romero", "Geth", "Aave"]);
    expect(names(suggested, "suggested", "kind")).toEqual(["Lido", "Austin Griffith"]);
    expect(names(suggested, "suggested", "from")).toEqual(["Austin Griffith", "Lido"]);
    for (const tab of ["tags", "suggested"] as const) expect(columnsOf(tab).reduce((sum, c) => sum + c.share, 0)).toBe(100);
  });

  it("finds a tag by its name, its account with an @ and its story", () => {
    const found = (rows: TagRow[], typed: string) => shownTags(rows, typed).map((r) => r.name);
    expect(found(kept, "")).toHaveLength(3);
    expect(found(kept, "ROMERO")).toEqual(["Dan Romero"]);
    expect(found(kept, "@go_eth")).toEqual(["Geth"]);
    expect(found(suggested, "passkeys")).toEqual(["Austin Griffith"]);
    // A row with no account on X has no @ for one to find.
    expect(found(kept, "@")).toEqual(["Geth", "Dan Romero", "Aave"]);
    expect(found([row(4, "Nobody", "", "")], "@")).toEqual([]);
  });

  it("shows one kind alone, kind:named, with the words typed", () => {
    expect(shownTags(suggested, "kind:named").map((r) => r.name)).toEqual(["Lido"]);
    expect(shownTags(suggested, "kind:named passkeys")).toEqual([]);
  });

  it("finds the tag a pasted link names, on its own network, and those of a list", () => {
    expect(shownTags(kept, "https://twitter.com/Go_Ethereum?s=21").map((r) => r.name)).toEqual(["Geth"]);
    expect(shownTags(kept, "https://x.com/dwr")).toEqual([]);
    expect(shownTags(kept, "farcaster.xyz/dwr https://x.com/aave").map((r) => r.name)).toEqual(["Dan Romero", "Aave"]);
    expect(shownTags(kept, "farcaster.xyz/dwr;https://x.com/aave").map((r) => r.name)).toEqual(["Dan Romero", "Aave"]);
    expect(shownTags(kept, "https://example.com/aave")).toEqual([]);
  });
});

// Tim, 24 December 2026: a cashtag typed into the email took its colour
// only once the field was left.
describe("what is coloured as a story is typed", () => {
  const at = (text: string, words: string, out: boolean) => ({ start: text.indexOf(words), end: text.indexOf(words) + words.length, out });

  it("is its first tag and its cashtags, red past those a post takes, the headline's counted first", () => {
    const g = { inBrief: true, others: [], most: 2, cashtags: 1 };
    const blurb = "@austingriffith sold $ARB, says @Uniswap_Labs";
    expect(marksIn({ headline: "Up: $ETH", blurb }, tags, g)).toEqual({
      headline: [at("Up: $ETH", "$ETH", false)],
      blurb: [at(blurb, "@austingriffith", false), at(blurb, "$ARB", true)],
    });
    expect(marksIn({ headline: "", blurb }, tags, { ...g, cashtags: 0, others: ["austingriffith"] }).blurb).toEqual([at(blurb, "@austingriffith", true), at(blurb, "$ARB", false)]);
  });
});
