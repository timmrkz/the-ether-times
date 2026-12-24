import { describe, expect, test } from "vitest";

import type { SearchesPage, SearchRow } from "./api";
import { actLabel, answered, canPause, columns, groupOf, kindOf, madeSaid, offers, ownedByStory, sections, shownSearches, siteTyped, summary } from "./searches";
import { firstSort, sorted } from "./table";

// The Searches screen as it is written, to hold how it labels its rows.
const screen = (import.meta.glob("../screens/Searches.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>)[
  "../screens/Searches.svelte"
];

const row = (r: Partial<SearchRow>): SearchRow => ({
  key: "s1",
  words: "Blob streaming",
  way: "story",
  from: "Blob streaming",
  next: false,
  asked: null,
  pages: 0,
  failed: "",
  paused: false,
  found: 0,
  added: 0,
  data: false,
  ...r,
});

const now = new Date(2026, 11, 12, 15, 0);

describe("Searches", () => {
  test("a search says what made it", () => {
    expect(madeSaid(row({}))).toBe("Where “Blob streaming” started");
    expect(madeSaid(row({ way: "like", from: "Blob fees fall" }))).toBe("More like “Blob fees fall”");
    // A search that still brings stories outlives the one it came from.
    expect(madeSaid(row({ way: "like", from: "" }))).toBe("More like a story you took in");
    expect(madeSaid(row({ way: "yours", from: "" }))).toBe("Added by you");
    expect(madeSaid(row({ way: "built", from: "Prop AMMs" }))).toBe("Built in: Prop AMMs");
    // The own site of a maker of several stories, as the model named it.
    expect(madeSaid(row({ way: "home", from: "Gattaca" }))).toBe("Home of Gattaca");
    expect(madeSaid(row({ way: "gap", from: "Blob streaming" }))).toBe("Left open by research on “Blob streaming”");
    // A story outside Brief and Queued gives no headline.
    expect(madeSaid(row({ way: "gap", from: "" }))).toBe("Left open by research");
    // Its own research asks a question once, so there is nothing to pause,
    // and one paused before that can still be resumed.
    expect([row({ way: "gap" }), row({ way: "gap", paused: true }), row({ way: "yours" })].map(canPause)).toEqual([false, true, true]);
  });

  // A question that asks for a number over time wants a source of data,
  // not a page, so it is listed as that, and a click on its kind shows all
  // the data research wants.
  test("data research wants is listed as such, alone at a click on its kind", () => {
    const wanted = row({ key: "d", way: "gap", from: "Blob streaming", words: "How did blob fees move over a year?", data: true });
    expect(madeSaid(wanted)).toBe("Data wanted by research on “Blob streaming”");
    expect(kindOf(wanted)).toBe("Data");
    const rows = [row({ key: "g", way: "gap" }), wanted, row({ key: "s" })];
    expect(shownSearches(rows, "kind:data").map((r) => r.key)).toEqual(["d"]);
    expect(shownSearches(rows, "kind:question").map((r) => r.key)).toEqual(["g"]);
    expect(ownedByStory(wanted)).toBe(true);
  });

  // Next is in the order the run takes its searches, which a sort by when
  // they were asked last would mix up, so that sort leaves it.
  test("sorts by every column, and by when leaves Next in the run's order", () => {
    const at = (day: number) => new Date(2026, 11, day, 9, 30).toISOString();
    const rows = [
      row({ key: "a", words: "zk proofs", asked: at(9), pages: 4, found: 1 }),
      row({ key: "b", words: "blobs", way: "yours", asked: at(11), pages: 9, failed: "Exa answered 500" }),
      row({ key: "c", words: "aggregation", asked: at(10), pages: 2, found: 3, added: 1 }),
    ];
    const keys = (key: string, rs = rows) => sorted(rs, columns, firstSort(columns.find((c) => c.key === key)!)).map((r) => r.key);
    expect(keys("asked")).toEqual(["b", "c", "a"]);
    expect(keys("words")).toEqual(["c", "b", "a"]);
    expect(keys("found")).toEqual(["c", "a", "b"]);
    expect(keys("added")[0]).toBe("c");
    expect(keys("kind").at(-1)).toBe("b");
    // The pages of a search that failed are not known, so it stands last.
    expect(keys("pages")).toEqual(["a", "c", "b"]);
    expect(answered(rows[1])).toBe(false);
    expect(keys("asked", rows.map((r) => ({ ...r, next: true })))).toEqual(["a", "b", "c"]);
    expect(columns.reduce((sum, c) => sum + c.share, 0)).toBe(100);
  });

  test("the summary counts what there is", () => {
    const page = (p: Partial<SearchesPage>): SearchesPage => ({ searches: [], all: 0, added: 0, paused: 0, open: { weeks: [], spent: 0, budget: 0, few: 0 }, excluded: [], ...p });
    expect(summary(page({ all: 1 }))).toBe("1 search");
    expect(summary(page({ all: 12, added: 2, paused: 1 }))).toBe("12 searches, 2 led to sources you added, 1 paused");
    // A search typed that finds nothing says so, never the whole count
    // over an empty list.
    expect(summary(page({ all: 11 }), "prop amm", 0)).toBe("0 of 11 searches");
    expect(summary(page({ all: 11 }), "  ", 0)).toBe("11 searches");
  });

  test("each row falls in the group its head names", () => {
    const at = new Date(2026, 11, 12, 9, 30).toISOString();
    expect(groupOf(row({ next: true }))).toBe("next");
    expect(groupOf(row({ asked: at }))).toBe("asked");
    expect(groupOf(row({ way: "built" }))).toBe("waiting");
    expect(groupOf(row({ paused: true, next: true, asked: at }))).toBe("paused");
  });

  test("each list is a card of its own, in Go's order, and Next is there even when empty", () => {
    const at = new Date(2026, 11, 12, 9, 30).toISOString();
    const rows = [row({ key: "a", next: true }), row({ key: "b", next: true }), row({ key: "c", asked: at }), row({ key: "d", paused: true })];
    expect(sections(rows, false).map((s) => [s.group, s.rows.map((r) => r.key)])).toEqual([
      ["next", ["a", "b"]],
      ["asked", ["c"]],
      ["paused", ["d"]],
    ]);
    expect(sections([row({ key: "c", asked: at })], true).map((s) => [s.group, s.rows.length])).toEqual([
      ["next", 0],
      ["asked", 1],
    ]);
    expect(sections([], false)).toEqual([]);
    // A row paused in the frame of the click, before the page is read
    // again, goes to Paused, and no list is there twice.
    const mid = [row({ key: "a", next: true }), row({ key: "b", next: true, paused: true }), row({ key: "c", next: true })];
    expect(sections(mid, false).map((s) => [s.group, s.rows.map((r) => r.key)])).toEqual([
      ["next", ["a", "c"]],
      ["paused", ["b"]],
    ]);
    // Next never seems gone while nothing is typed, even with nothing due.
    expect(sections([row({ key: "c", asked: at })], true).map((s) => s.group)).toEqual(["next", "asked"]);
  });

  test("typing narrows by the words and by what made a search", () => {
    const rows = [row({ key: "a", words: "Blob streaming" }), row({ key: "b", words: "w", way: "like", from: "ethresear.ch" })];
    expect(shownSearches(rows, " ETHRESEAR ").map((r) => r.key)).toEqual(["b"]);
    expect(shownSearches(rows, "blob").map((r) => r.key)).toEqual(["a"]);
    expect(shownSearches(rows, "")).toHaveLength(2);
    expect(kindOf(rows[1])).toBe("Similar");
    expect(shownSearches(rows, "kind:similar").map((r) => r.key)).toEqual(["b"]);
    expect(shownSearches(rows, "kind:similar blob")).toEqual([]);
  });

  // Tim clicked Add on an empty field on 13 December 2026 and got an
  // error he could not leave. One field now finds and adds, and only
  // offers what can be done.
  test("the field offers nothing for nothing typed", () => {
    expect(offers([row({})], [], "")).toEqual([]);
    expect(offers([row({})], [], "   ")).toEqual([]);
    // Nor for a kind, which a click on one asks for.
    expect(offers([row({})], [], "kind:yours")).toEqual([]);
  });

  test("words no search asks are offered as a search, spaces made one", () => {
    expect(offers([row({})], [], "  prop   amm ")).toEqual([{ kind: "add", words: "prop amm" }]);
  });

  test("words a search asks already are not offered again, in any case", () => {
    expect(offers([row({ words: "Release notes of Ethereum consensus clients" })], [], "release notes of ethereum CONSENSUS clients")).toEqual([]);
  });

  test("a site is offered first to leave out, unless it is left out already", () => {
    expect(offers([], [], "coindesk.com")).toEqual([
      { kind: "leave", site: "coindesk.com" },
      { kind: "add", words: "coindesk.com" },
    ]);
    expect(offers([], ["coindesk.com"], "https://www.CoinDesk.com/markets")).toEqual([{ kind: "add", words: "https://www.CoinDesk.com/markets" }]);
  });

  test("a site is read as the Go side reads it", () => {
    expect(siteTyped("coindesk.com")).toBe("coindesk.com");
    expect(siteTyped("https://www.theblock.co/post/1")).toBe("theblock.co");
    expect(siteTyped("prop amm")).toBe("");
    expect(siteTyped("ethereum")).toBe("");
    expect(siteTyped("me@x.com")).toBe("");
    expect(siteTyped("https://user:pw@x.com")).toBe("");
    expect(siteTyped("a_b.com")).toBe("");
  });

  // The log names a pressed button by its data-log and then its label, so
  // a label alone that held a search's words wrote them into the log, a
  // story's too, issue 226. So every button that says a search's words
  // has a data-log. A story's search is named without them, and the screen labels
  // every button of a row through actLabel and marks the words private
  // through ownedByStory, never by hand.
  test("a story's search is labelled and marked without its words, by the one rule", () => {
    expect(actLabel("Pause", row({}))).toBe("Pause this search");
    expect(actLabel("Remove", row({ way: "yours", words: "blob fees" }))).toBe("Remove blob fees");
    expect(ownedByStory(row({}))).toBe(true);
    expect(ownedByStory(row({ way: "gap" }))).toBe(true);
    expect(ownedByStory(row({ way: "like" }))).toBe(true);
    expect(["yours", "built", "home"].some((way) => ownedByStory(row({ way: way as SearchRow["way"] })))).toBe(false);
    const labels = [...screen.matchAll(/aria-label=("[^"]*"|\{[^}]*\})/g)].map((m) => m[1]);
    expect(labels.filter((l) => l.includes("r.words"))).toEqual([]);
    expect(labels.filter((l) => l.includes("actLabel("))).toHaveLength(2);
    for (const said of ["actLabel(", "o.words"]) {
      const buttons = [...screen.matchAll(/<button.*?<\/button>/gs)].map((m) => m[0]).filter((b) => b.includes(said));
      expect(buttons.length).toBeGreaterThan(0);
      expect(buttons.filter((b) => !/^<button[^>]*?data-log=/.test(b))).toEqual([]);
    }
    expect(screen).not.toContain('r.way === "story"');
  });
});
