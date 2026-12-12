import { describe, expect, test } from "vitest";

import type { SearchesPage, SearchRow } from "./api";
import { added, madeSaid, searchLine, shownSearches, summary } from "./searches";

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
  ...r,
});

const now = new Date(2026, 11, 12, 15, 0);

describe("Searches", () => {
  test("a search says what made it", () => {
    expect(madeSaid(row({}))).toBe("Where “Blob streaming” started");
    expect(madeSaid(row({ way: "like", from: "ethresear.ch" }))).toBe("Sites like ethresear.ch");
    expect(madeSaid(row({ way: "yours", from: "" }))).toBe("Yours");
  });

  test("the line says the next run, or when it was asked and what it gave", () => {
    expect(searchLine(row({ next: true }), now)).toBe("Where “Blob streaming” started · Next run");
    const at = new Date(2026, 11, 12, 9, 30).toISOString();
    expect(searchLine(row({ asked: at, pages: 4, found: 2 }), now)).toBe("Where “Blob streaming” started · asked 09:30 · 4 pages · 2 found");
    expect(searchLine(row({ asked: at, pages: 1 }), now)).toBe("Where “Blob streaming” started · asked 09:30 · 1 page");
    // Why it failed is a line of its own under the row, so this line only
    // leaves out the pages it did not get.
    expect(searchLine(row({ asked: at, failed: "Exa answered 500" }), now)).toBe("Where “Blob streaming” started · asked 09:30");
    expect(searchLine(row({ way: "yours", paused: true }), now)).toBe("Yours · Paused");
  });

  test("how many finds were added leads in green, only when some were", () => {
    expect(added(row({ found: 3, added: 1 }))).toBe("1 added");
    expect(added(row({ found: 3 }))).toBe("");
  });

  test("the summary counts what there is", () => {
    const page = (p: Partial<SearchesPage>): SearchesPage => ({ searches: [], all: 0, added: 0, paused: 0, excluded: [], ...p });
    expect(summary(page({ all: 1 }))).toBe("1 search");
    expect(summary(page({ all: 12, added: 2, paused: 1 }))).toBe("12 searches, 2 led to sources you added, 1 paused");
  });

  test("typing narrows by the words and by what made a search", () => {
    const rows = [row({ key: "a", words: "Blob streaming" }), row({ key: "b", words: "w", way: "like", from: "ethresear.ch" })];
    expect(shownSearches(rows, " ETHRESEAR ").map((r) => r.key)).toEqual(["b"]);
    expect(shownSearches(rows, "blob").map((r) => r.key)).toEqual(["a"]);
    expect(shownSearches(rows, "")).toHaveLength(2);
  });
});
