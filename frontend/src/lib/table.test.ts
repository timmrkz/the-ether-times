import { describe, expect, test } from "vitest";

import { inOrder, keptSort, nextSort, sorted, sortOn, timeOf, tracks, withGone, type Column, type Sort } from "./table";

type Row = { id: number; name: string; x: string; at: string | null; n: number };
const row = (id: number, name: string, r: Partial<Row> = {}): Row => ({ id, name, x: "", at: null, n: 0, ...r });
const columns: Column<Row>[] = [
  { key: "name", label: "Name", share: 40, least: 10, words: (r) => r.name },
  { key: "x", label: "X", share: 30, least: 8, words: (r) => r.x },
  { key: "at", label: "When", share: 20, fit: true, amount: (r) => timeOf(r.at) },
  { key: "n", label: "Items", share: 10, fit: true, n: true, amount: (r) => r.n },
];
const by = (key: string) => columns.find((c) => c.key === key)!;
const start: Sort = { key: "name", down: false };

describe("a table's sort", () => {
  // As Finder's column heads: words from A, numbers and times from the
  // most, a second click turns it round.
  test("starts words at A and amounts at the most, and a second click turns it round", () => {
    expect(nextSort(start, by("x"))).toEqual({ key: "x", down: false });
    expect(nextSort(start, by("n"))).toEqual({ key: "n", down: true });
    expect(nextSort({ key: "n", down: true }, by("n"))).toEqual({ key: "n", down: false });
    expect(nextSort(start, by("name"))).toEqual({ key: "name", down: true });
  });

  test("reads a number in a name as a number, in any case, and gives ties by name", () => {
    const rows = [row(1, "source 10", { n: 3 }), row(2, "Source 9", { n: 3 }), row(3, "aave", { n: 3 }), row(4, "zora", { n: 7 })];
    const ids = (s: Sort) => sorted(rows, columns, s).map((r) => r.id);
    expect(ids(start)).toEqual([3, 2, 1, 4]);
    expect(ids({ key: "name", down: true })).toEqual([4, 1, 2, 3]);
    expect(ids({ key: "n", down: true })).toEqual([4, 3, 2, 1]);
    expect(ids({ key: "n", down: false })).toEqual([3, 2, 1, 4]);
    // The rows it was given stand as they were.
    expect(rows.map((r) => r.id)).toEqual([1, 2, 3, 4]);
  });

  // A tag with no account on X is no answer to a sort by X, either way.
  test("keeps a row with no word in the column under those with one, both ways", () => {
    const rows = [row(1, "a"), row(2, "b", { x: "lido" }), row(3, "c"), row(4, "d", { x: "aave" })];
    expect(sorted(rows, columns, { key: "x", down: false }).map((r) => r.id)).toEqual([4, 2, 1, 3]);
    expect(sorted(rows, columns, { key: "x", down: true }).map((r) => r.id)).toEqual([2, 4, 1, 3]);
  });

  // Last tagged turned round put every Never on top, as the review of
  // pull request 463 found.
  test("keeps a row with no amount in the column under those with one, both ways", () => {
    const rows = [row(1, "a", { at: "2026-12-10T10:00:00Z" }), row(2, "b"), row(3, "c", { at: "2026-12-14T10:00:00Z" })];
    expect(sorted(rows, columns, { key: "at", down: true }).map((r) => r.id)).toEqual([3, 1, 2]);
    expect(sorted(rows, columns, { key: "at", down: false }).map((r) => r.id)).toEqual([1, 3, 2]);
  });

  test("keeps the order Go gave where the column says it means something", () => {
    const given = columns.map((c) => (c.key === "n" ? { ...c, given: true } : c));
    const rows = [row(1, "c"), row(2, "a"), row(3, "b", { n: 1 })];
    expect(sorted(rows, given, { key: "n", down: true }).map((r) => r.id)).toEqual([3, 1, 2]);
  });

  test("is read back as it was kept, and nothing else is", () => {
    expect(keptSort(JSON.stringify({ key: "n", down: true }))).toEqual({ key: "n", down: true });
    for (const no of [null, "", "not json", "null", "3", '{"key":"n"}', '{"key":4,"down":true}']) expect(keptSort(no)).toBeNull();
  });

  // One sort for the tabs of a page: a column of one tab alone sorts
  // nothing on another.
  test("falls to the column a table starts with when it has none of the one chosen", () => {
    expect(sortOn(columns, { key: "n", down: false })).toEqual({ key: "n", down: false });
    expect(sortOn(columns, { key: "cost", down: true })).toEqual({ key: "name", down: false });
    expect(sortOn(columns, { key: "cost", down: false }, "at")).toEqual({ key: "at", down: true });
  });
});

test("the stylesheet's columns are a share each, over a floor, and the buttons last", () => {
  expect(tracks(columns)).toBe("minmax(10em, 40fr) minmax(8em, 30fr) minmax(max-content, 20fr) minmax(max-content, 10fr) max-content");
});

describe("a row that went", () => {
  const list = [row(1, "a"), row(2, "b"), row(3, "c")];
  const ids = (rows: Row[]) => rows.map((r) => r.id);

  test("keeps its place while it offers itself back, whether Go still gives it or not", () => {
    expect(ids(withGone(list, [{ row: list[1], at: 1 }], (r) => r.id))).toEqual([1, 2, 3]);
    expect(ids(withGone([list[0], list[2]], [{ row: list[1], at: 1 }], (r) => r.id))).toEqual([1, 2, 3]);
    expect(ids(withGone([list[2]], [{ row: list[1], at: 1 }, { row: list[0], at: 0 }], (r) => r.id))).toEqual([1, 2, 3]);
    expect(ids(withGone([], [{ row: list[2], at: 2 }], (r) => r.id))).toEqual([3]);
  });
});

// Tags copied the look of Sources' table and none of what it did, so it
// could not sort, as Tim found on 22 December 2026. A page's rows are
// Table.svelte's to draw. The one other <table> is the calendar's month.
test("every table of the app is the one table", () => {
  const files = import.meta.glob("../**/*.svelte", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
  const drawn = Object.keys(files).filter((f) => /<table[\s>]|role="table"/.test(files[f]));
  expect(drawn.sort()).toEqual(["../components/DayStep.svelte", "../components/Table.svelte"]);
});

describe("a table being typed in", () => {
  test("keeps its rows where they stood, and puts the new ones at the end in their order", () => {
    const rows = [row(4, "Aave"), row(1, "Beam"), row(5, "Geth"), row(2, "Zora")];
    expect(inOrder(rows, [2, 3, 1], (r) => r.id).map((r) => r.id)).toEqual([2, 1, 4, 5]);
  });
});
