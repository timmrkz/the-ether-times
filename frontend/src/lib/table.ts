// What every table of the app does alike, Sources, Searches and Tags, as
// Tim asked on 22 December 2026, when Tags could not sort: each column
// sorts by a click on its head, a link in the search finds its row, and a
// row removed keeps its place while it offers itself back. How a table is
// drawn is components/Table.svelte, and the sort kept is
// lib/sorting.svelte.ts. A screen says only what its columns hold.

// A column of a table of R. What it sorts by comes with it, words or an
// amount, null where the row shows none, so there is no column a click on
// its head does not sort.
//
// share is its share of the width the row's buttons leave, out of 100,
// given once, so a long name ends in an ellipsis in its own column and
// moves no other, and never pushes the buttons out of the table, as Tim
// asked on 14 December 2026. A column of a kind, a health, a time, a
// count or a sum is never narrower than what it holds, fit, since a
// number cut short reads as another number. A column of words keeps room
// for its first words, least, in em. Where the window has less room than
// all the floors, the table scrolls sideways under the row's name, which
// stays, as Tim chose on 19 December 2026. n stands to the right.
export type Column<R, K extends string = string> = {
  key: K;
  label: string;
  share: number;
  least?: number;
  fit?: boolean;
  n?: boolean;
  // Rows the same in the column keep the order Go gave them, rather than
  // the order of their names, where that order says something.
  given?: boolean;
} & ({ words: (r: R) => string; amount?: undefined } | { amount: (r: R) => number | null; words?: undefined });

export type Sort<K extends string = string> = { key: K; down: boolean };

// The sort a column starts with: words from A, and numbers and times from
// the most, newest first, as Finder's Size and Date Modified do.
export function firstSort<R, K extends string>(c: Column<R, K>): Sort<K> {
  return { key: c.key, down: !c.words };
}

// What a click on a column's head makes of the sort there is: once sorts,
// again turns it round, as in Finder.
export function nextSort<R, K extends string>(now: Sort, c: Column<R, K>): Sort<K> {
  return now.key === c.key ? { key: c.key, down: !now.down } : firstSort(c);
}

// The sort read back as it was kept, null for anything that is no sort.
export function keptSort(text: string | null): Sort | null {
  try {
    const s = JSON.parse(text ?? "") as Sort | null;
    if (typeof s?.key === "string" && typeof s.down === "boolean") return { key: s.key, down: s.down };
  } catch {
    // Nothing kept, or something else.
  }
  return null;
}

// The sort a table shows: the one chosen when its column is there, and
// otherwise that of the column it starts with, start, or its first. So a
// column of one tab alone sorts nothing on another, and sorts again on
// going back.
export function sortOn<R, K extends string>(columns: Column<R, K>[], chosen: Sort, start?: K): Sort<K> {
  if (columns.some((c) => c.key === chosen.key)) return chosen as Sort<K>;
  return firstSort(columns.find((c) => c.key === start) ?? columns[0]);
}

// rows in the order of held, their keys as they stood when a person began to
// type in one of them, and the rows that came since at the end, in the
// order they have. So no row moves out from under the words typed in it,
// or from under the pointer on its way to the row's buttons.
export function inOrder<R>(rows: R[], held: (string | number)[], keyOf: (r: R) => string | number): R[] {
  const at = new Map(held.map((k, i) => [k, i]));
  const place = (r: R) => at.get(keyOf(r)) ?? held.length;
  return [...rows].sort((a, b) => place(a) - place(b));
}

const names = new Intl.Collator("en", { numeric: true, sensitivity: "base" });

// rows sorted by s, a new list. A row with nothing in the column, no word
// or no amount, a time that is Never or a dash, stands under those with
// something, whichever way it is sorted. Rows the
// same in the column keep the order of their names, the first column, A
// first, and then the order they came in, so the order never jumps about.
export function sorted<R, K extends string>(rows: R[], columns: Column<R, K>[], s: Sort): R[] {
  const by = columns.find((c) => c.key === s.key);
  if (!by) return rows;
  const way = s.down ? -1 : 1;
  const compare = (a: R, b: R, c: Column<R, K>, way: number) => {
    if (c.amount) {
      const [m, n] = [c.amount(a), c.amount(b)];
      if (m === null || n === null) return Number(m === null) - Number(n === null);
      return (m - n) * way;
    }
    const [x, y] = [c.words(a), c.words(b)];
    if (!x || !y) return Number(!x) - Number(!y);
    return names.compare(x, y) * way;
  };
  return [...rows].sort((a, b) => compare(a, b, by, way) || (by.given ? 0 : compare(a, b, columns[0], 1)));
}

// A column of a few words with an order of their own, a health or what
// became of a question, sorts by the place of what a row says in that
// order, so the rows that say the same stand together. It is worked out
// from the words shown and from nothing else: Health sorted by how a
// source was read last put paused sources among those that are OK, as Tim
// found on 28 December 2026.
export const placeIn = <R>(order: string[], said: (r: R) => string) => (r: R): number => order.indexOf(said(r));

// A time as an amount to sort by, null for never.
export const timeOf = (at: string | null | undefined): number | null => (at ? Date.parse(at) : null);

// The table's columns as the stylesheet lays them out: each its share
// of what is left, a column of words never more than its share whatever
// it holds, and none less than its floor, and last the buttons, as wide
// as the widest row of them needs. A window too narrow for every floor
// scrolls the table sideways rather than cut a column, see listing.css.
export function tracks(columns: { share: number; least?: number; fit?: boolean }[]): string {
  const floor = (c: { least?: number; fit?: boolean }) => (c.fit ? "max-content" : c.least ? `${c.least}em` : "0");
  return [...columns.map((c) => `minmax(${floor(c)}, ${c.share}fr)`), "max-content"].join(" ");
}

// A row that was removed, or moved to another list, and still offers
// itself back: the row as it was and its place in the list Go gave.
export type Gone<R> = { row: R; at: number };

// The rows Go gave with those gone, each where it was. A row Go still
// gives is there once, as it was when it went.
export function withGone<R>(rows: R[], gone: Gone<R>[], keyOf: (r: R) => string | number): R[] {
  const keys = new Set(gone.map((g) => keyOf(g.row)));
  const list = rows.filter((r) => !keys.has(keyOf(r)));
  for (const g of [...gone].sort((a, b) => a.at - b.at)) list.splice(Math.min(Math.max(g.at, 0), list.length), 0, g.row);
  return list;
}
