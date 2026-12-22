// How Sources says its numbers, and which rows it shows, see the spec's
// Sources and Sources.svelte.

import type { AddedSources, Collecting, SourceFinding, SourcePlaces, SourceRow, SourcesPage } from "./api";
import { clock } from "./collecting";

// Money comes in millionths of a dollar and is said in cents, $13.40. A
// source that costs nothing says so with a dash.
export function dollars(micros: number): string {
  if (micros < 0) return "—";
  return `$${(Math.round(micros / 10_000) / 100).toFixed(2)}`;
}

// When a source was last collected: the time on a day it was today, the
// day before that, as 8 Dec, and a dash before the first.
export function lastCollected(checked: string | null, now: Date): string {
  if (!checked) return "—";
  const at = new Date(checked);
  if (at.toDateString() === now.toDateString()) return clock(at);
  return at.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

// A sum said in whole dollars, $46, where cents would only be noise.
const whole = (micros: number) => `$${Math.round(micros / 1_000_000)}`;

// Sources holds the sources read for stories, active, on probation or
// paused, and Wires the news wires, read for stories too and their links
// followed, apart, since they mean different things, as Tim asked on 16
// December 2026.
export type Tab = "sources" | "suggested" | "failing" | "wires" | "retired";

// Whether a row is on Sources: a source read for stories that is no
// wire, or paused.
const readForStories = (r: SourceRow) => r.state === "active" || r.state === "probation" || r.state === "paused";

// A kind asked for in the search, kind:forum, the way Finder's search
// reads kind:pdf, and the words around it.
const kindWord = /(?:^|\s)kind:(\S*)/i;
const around = (typed: string) => typed.replace(new RegExp(kindWord, "gi"), " ").trim().replace(/\s+/g, " ");
export function asked(typed: string): { kind: string; words: string } {
  return { kind: (typed.match(kindWord)?.[1] ?? "").toLowerCase(), words: around(typed).toLowerCase() };
}

// What a click on a kind makes of the search: the rows of that kind
// alone, with the words typed kept, and all kinds again when it is the
// kind asked for already, as Tim asked on 14 December 2026.
export function withKind(typed: string, kind: string): string {
  const rest = around(typed);
  if (asked(typed).kind === kind.toLowerCase()) return rest;
  return [`kind:${kind.toLowerCase()}`, rest].filter(Boolean).join(" ");
}

// A paste into the field on one line, its lines parted by a space: a
// text field takes line breaks out and joins the lines, so a list of links
// pasted, as Tim asked to add on 21 December 2026, would run together.
export function oneLine(text: string): string {
  return text.replace(/\s*[\r\n]+\s*/g, " ").trim();
}

// What adding left for the field to say: why the links not added were
// not, or that every link was a source already.
export function addedProblem(r: AddedSources): string {
  if (r.left) return r.why;
  if (!r.added && r.there) return r.there === 1 ? "this source is there already" : "these sources are there already";
  return "";
}

// The rows of a tab whose name, kind or address holds what was typed,
// of the kind asked for, or whose address is the one what was typed
// names, address, as Go writes it, see SourceAddress in sources.go, so a
// link pasted from twitter.com or with a share's ?s= finds its account.
// Which source is under Failing or Suggested is Go's to say, look,
// state and costly, so this only filters. Suggested holds what the app
// found, to add or remove, and the paid sources it suggests removing.
export function shown(rows: SourceRow[], tab: Tab, typed: string, address = ""): SourceRow[] {
  const { kind, words: q } = asked(typed);
  const at = address.toLowerCase();
  return rows.filter(
    (r) =>
      (tab === "sources" ? readForStories(r) : tab === "suggested" ? r.state === "suggested" || r.costly : tab === "retired" ? r.state === "retired" : tab === "wires" ? r.state === "wire" : r.look) &&
      (!kind || r.kind.toLowerCase() === kind) &&
      (!q || r.name.toLowerCase().includes(q) || r.kind.toLowerCase().includes(q) || r.address.toLowerCase().includes(q) || (at !== "" && r.address.toLowerCase() === at)),
  );
}

// The rows a tab shows: those shown holds, and a row being removed or
// moved, still offering itself back, only on the tab it was acted on,
// goneOn by its id. It showed on every tab, so a source removed on
// Sources counted down on Suggested too, as the user found on 16
// December 2026.
export function inView(rows: SourceRow[], tab: Tab, typed: string, goneOn: Map<number, Tab>, address = ""): SourceRow[] {
  return rows.filter((r) => {
    const on = goneOn.get(r.id);
    return on ? on === tab : shown([r], tab, typed, address).length > 0;
  });
}

// How many rows each tab has, as Go counted them.
export function counts(p: SourcesPage): Record<Tab, number> {
  return { sources: p.sources.filter(readForStories).length, suggested: p.suggested, failing: p.look, wires: p.sources.filter((r) => r.state === "wire").length, retired: p.sources.filter((r) => r.state === "retired").length };
}

// The three numbers on top, each with its line.
export function stats(p: SourcesPage): { label: string; value: string; sub: string }[] {
  return [
    {
      label: "Cost this month",
      value: dollars(p.spent),
      sub: `of ${whole(p.budget)} · about ${whole(p.on_course)} by month's end`,
    },
    { label: "Healthy", value: `${p.healthy} of ${p.read}`, sub: `${p.failing} failing · ${p.empty} empty` },
    { label: "Suggested", value: String(p.suggested), sub: "to add or remove" },
  ];
}

// standing is what a source's Health says: its health alone, as for every
// source, and Paused or Retired for one the app does not read. Where it
// is in its life, why the app suggested it, and the rest of its health,
// like why it failed or that it was not collected yet, are in more,
// which the row's info mark opens when asked, not in the column,
// so the column stays as narrow as its words. Never on hover, see No
// hover text in CLAUDE.md.
export function standing(r: SourceRow): { tone: "" | "warn" | "err" | "off"; words: string; more: string } {
  const tone = { good: "", warn: "warn", some: "warn", bad: "err", new: "off", wait: "warn" } as const;
  const why = r.why || "";
  if (r.state === "paused") return { tone: "off", words: "Paused", more: "" };
  if (r.state === "retired") return { tone: "off", words: "Retired", more: r.life };
  return { tone: tone[r.health], words: r.says, more: [r.life, why].filter(Boolean).join(". ") };
}

// The act a row offers on the source's life, in the words of its button:
// Add takes a suggested source in, Pause and Resume stop and start one,
// Bring back puts a retired one or a wire on probation, a wire by the
// mark of a link crossed out, the other half of Wire, see wires. Keep, the
// trash can on a source the app suggests removing for its cost, has no
// button of its own.
export type LifeAct = "accept" | "pause" | "resume" | "bring back" | "keep" | "wire";
export function lifeAct(r: SourceRow, suggesting: boolean): { act: LifeAct; label: string } | null {
  // On Suggested, one the app suggests removing for its cost offers
  // Remove in words instead, and its trash can removes the suggestion,
  // Keep, as on every suggestion, as Tim asked on 12 December 2026. On
  // the other tabs it is a source like any other.
  if (r.costly && suggesting) return null;
  switch (r.state) {
    case "suggested":
      return { act: "accept", label: "Add" };
    case "paused":
      return { act: "resume", label: "Resume" };
    case "retired":
      return { act: "bring back", label: "Bring back" };
    case "wire":
      return { act: "bring back", label: "Make a source" };
    case "active":
    case "probation":
      return { act: "pause", label: "Pause" };
  }
  return null;
}

// Whether a row offers Wire, the mark of a link, which follows the
// source's links from now, as the app does by itself with a source
// of mostly weak stories: any source the user has taken in and is not a
// wire yet, paused and retired too, as Tim asked on 15 December 2026,
// "Is this just a button?".
export function wires(r: SourceRow, suggesting: boolean): boolean {
  return !suggesting && (r.state === "active" || r.state === "probation" || r.state === "paused" || r.state === "retired");
}

// The room the column of buttons keeps, whichever rows are shown: Places
// when any source on the page has a map, the widest button in words any
// of them offers, or else the mark of Pause, and the trash can. The
// column is as wide as this, so narrowing the rows to a kind or a search
// moves no column, as Tim asked on 14 December 2026. The words are
// listed widest first.
const widest: string[] = ["Bring back", "Remove", "Add"];
export function buttonRoom(rows: SourceRow[], suggesting: boolean): { places: boolean; word: string; mark: boolean; wire: boolean } {
  const words = new Set<string>();
  let mark = false;
  let wire = false;
  for (const r of rows) {
    if (wires(r, suggesting) || r.state === "wire") wire = true;
    if (r.costly && suggesting) words.add("Remove");
    const life = lifeAct(r, suggesting);
    if (life?.act === "pause" || life?.act === "resume") mark = true;
    else if (life && r.state !== "wire") words.add(life.label);
  }
  return { places: rows.some((r) => r.places), word: widest.find((w) => words.has(w)) ?? "", mark, wire };
}

// What a row that left its tab by an act says in its place, the way a
// removed row says Removed, with Undo.
export function actSaid(act: LifeAct, briefs: number): string {
  return {
    accept: `Added, on probation for ${briefs} briefs`,
    pause: "Paused",
    resume: "Resumed",
    "bring back": `Brought back, on probation for ${briefs} briefs`,
    keep: `Removed from Suggested for ${briefs} briefs`,
    wire: "A wire, its links followed, under Wires",
  }[act];
}

// The columns Sources sorts by, as a column head clicked sorts in Finder:
// once sorts, again turns it round. Words start from A, and numbers and
// times from the most, newest first, as Finder's Size and Date Modified
// do. Rows the same in the column keep the order of their names, A first,
// and then of when they were added, so the order never jumps about.
export type SortKey = "name" | "kind" | "health" | "checked" | "items" | "in_briefs" | "cost" | "life" | "newest" | "moved";
export type Sort = { key: SortKey; down: boolean };

export const startSort: Sort = { key: "name", down: false };

// What a click on a column head makes of the sort there is.
export function nextSort(now: Sort, key: SortKey): Sort {
  if (now.key === key) return { key, down: !now.down };
  return { key, down: !["name", "kind", "life"].includes(key) };
}

// The sort read back as it was kept, the one to start with for anything
// that is no sort.
export function keptSort(text: string | null): Sort {
  try {
    const s = JSON.parse(text ?? "") as Sort;
    if (["name", "kind", "health", "checked", "items", "in_briefs", "cost", "life", "newest", "moved"].includes(s.key) && typeof s.down === "boolean") return s;
  } catch {
    // Nothing kept, or something else: the sort to start with.
  }
  return startSort;
}

// How bad a source's health is, the worst the most, so Health sorted
// from the most puts what needs a look on top.
const badness: Record<SourceRow["health"], number> = { bad: 5, some: 4, warn: 3, wait: 2, new: 1, good: 0 };

const names = new Intl.Collator("en", { numeric: true, sensitivity: "base" });

function compare(a: SourceRow, b: SourceRow, key: SortKey): number {
  switch (key) {
    case "name":
      return names.compare(a.name, b.name);
    case "kind":
      return names.compare(a.kind, b.kind);
    case "health":
      return badness[a.health] - badness[b.health];
    case "checked":
      return (a.checked ? Date.parse(a.checked) : 0) - (b.checked ? Date.parse(b.checked) : 0);
    case "items":
      return a.items - b.items;
    case "in_briefs":
      return a.in_briefs - b.in_briefs;
    case "cost":
      return a.cost - b.cost;
    case "life":
      return names.compare(a.life, b.life);
    case "newest":
      return (a.newest ? Date.parse(a.newest.at) : 0) - (b.newest ? Date.parse(b.newest.at) : 0);
    case "moved":
      return (a.moved ? Date.parse(a.moved) : 0) - (b.moved ? Date.parse(b.moved) : 0);
  }
}

// The columns of a tab. Suggested shows what judges a suggestion, as
// Tim asked on 12 December 2026: the source with its kind and who found
// it, why, said whole, and its latest post, and no cost, since nothing
// suggested has been read yet. The others show how each source is read.
//
// Each column has its share of the width the row's buttons leave, out
// of 100, given once, so a long name or a why ends in an ellipsis in its
// own column and moves no other, and never pushes the buttons out of the
// table, as Tim asked on 14 December 2026.
//
// A column of a kind, a health, a time, a count or a sum is never
// narrower than what it holds, fit, since a number cut short reads as
// another number and a health cut to its first letter says nothing. A
// column of words, the name, why or a post, keeps room for its first
// words, least, in em. Where the window has less room than all the
// floors, the table scrolls sideways under the source's name, which
// stays, as Tim chose on 19 December 2026.
//
// The heads are a word or two. That Items and In briefs count the last
// 30 days and Cost this month is said once, by the info mark in the
// table's corner, numbersSaid, and Health is one word, see
// store.Source.HealthAt, so the columns of numbers and the source's name
// keep the room, as Tim asked on 14 December 2026.
export type Column = { key: SortKey; label: string; share: number; least?: number; fit?: boolean; n?: boolean };
export function columnsOf(tab: Tab): Column[] {
  // Retired keeps every retired source with why and when it retired, so
  // one can be brought back, as Tim asked on 15 December 2026. A click on
  // the date sorts them by when. A wire is read as a source is, so Wires
  // has the columns of Sources, and why it is one is behind its Health.
  if (tab === "retired") {
    return [
      { key: "name", label: "Source", share: 30, least: 12 },
      { key: "life", label: "Why it retired", share: 50, least: 14 },
      { key: "moved", label: "Retired", share: 20, fit: true },
    ];
  }
  if (tab === "suggested") {
    return [
      { key: "name", label: "Source", share: 30, least: 12 },
      { key: "life", label: "Why it is suggested", share: 40, least: 14 },
      { key: "newest", label: "Latest post", share: 30, least: 10 },
    ];
  }
  return [
    { key: "name", label: "Source", share: 30, least: 12 },
    { key: "kind", label: "Kind", share: 10, fit: true },
    { key: "health", label: "Health", share: 15, fit: true },
    { key: "checked", label: "Collected", share: 12, fit: true },
    { key: "items", label: "Items", share: 10, fit: true, n: true },
    { key: "in_briefs", label: "In briefs", share: 11, fit: true, n: true },
    { key: "cost", label: "Cost", share: 12, fit: true, n: true },
  ];
}

// What the info mark in the corner of the table says about its numbers.
export const numbersSaid = "Items and In briefs count the last 30 days. Cost is what the source cost this month so far.";

// The table's columns as the stylesheet lays them out: each its share
// of what is left, a column of words never more than its share whatever
// it holds, and none less than its floor, and last the buttons, as wide
// as the widest row of them needs. A window too narrow for every floor scrolls the
// table sideways rather than cut a column, see Sources.svelte.
export function tracks(columns: Pick<Column, "share" | "least" | "fit">[]): string {
  const floor = (c: Pick<Column, "least" | "fit">) => (c.fit ? "max-content" : c.least ? `${c.least}em` : "0");
  return [...columns.map((c) => `minmax(${floor(c)}, ${c.share}fr)`), "max-content"].join(" ");
}

// How Find sources found a source, said under its name with its kind.
const foundBy: Record<string, string> = {
  Exa: "found by Exa",
  // Find sources no longer asks for a team's other repositories, as Tim
  // chose on 16 December 2026, but those it suggested before still say so.
  GitHub: "found among the team's repositories",
  Briefs: "found in your briefs",
  Note: "found in your notes",
  Research: "found by research",
  Wires: "found behind your wires",
  Picks: "found in your bookmarks",
};
export function foundSaid(r: SourceRow): string {
  const by = foundBy[r.by];
  return by ? `${r.kind}, ${by}` : r.kind;
}

// How long ago something was published, as Suggested says it under a
// post: today, 1 day ago, 9 days ago.
export function agoSaid(at: string, now: Date): string {
  const days = Math.floor((now.getTime() - Date.parse(at)) / (24 * 3600 * 1000));
  return days <= 0 ? "today" : days === 1 ? "1 day ago" : `${days} days ago`;
}

// The sort a tab shows: the one chosen when its column is on the tab,
// and otherwise the name, or the newest first on Retired and Wires once
// a column of its own was chosen elsewhere, so Newest chosen on Suggested
// sorts nothing on Sources, which has no such column, and sorts again on
// going back.
export function sortOn(columns: Column[], s: Sort): Sort {
  if (columns.some((c) => c.key === s.key)) return s;
  return columns.some((c) => c.key === "moved") ? { key: "moved", down: true } : startSort;
}

// rows sorted by s, a new list.
export function sorted(rows: SourceRow[], s: Sort): SourceRow[] {
  return [...rows].sort((a, b) => {
    const by = compare(a, b, s.key) * (s.down ? -1 : 1);
    return by || compare(a, b, "name") || a.id - b.id;
  });
}

// How a site's map is said under its row: how many places it holds, that
// each collection visits only some of them, and how many it visited so
// far, before the first walk that it is not mapped yet.
export function placesSaid(p: SourcePlaces): string {
  if (p.count === 0) return "Not mapped yet. The next collection reads the site's index";
  const places = p.count === 1 ? "1 place" : `${p.count.toLocaleString("en-GB")} places`;
  return `${places} on the site. Each collection visits some of them, ${p.seen.toLocaleString("en-GB")} so far`;
}

// What a site's walk could not read on its last visits: the places that
// failed, each with why, and the site's index when it could not be
// read. Empty when every place read. Places stays in sight on the row
// while there is any. What no reader reads is said only when Places is
// opened, since it stays the same from one day to the next.
export function cannotRead(p: SourcePlaces | null): string[] {
  if (!p) return [];
  return p.failed.map((f) => `${f.name}: ${f.why}`);
}

// When Sources reads its list again: as a collection reads each source
// and as it starts or ends, so the rows say what happened while it
// happens, and as Find sources starts or ends, since it writes what it
// found only then. The Go side tells a running job about once a second
// and once for each story judged, each time a new object, so Sources
// reads on a change of this and not of the job, see #228.
export function readsWhen(c: Collecting | null, f: SourceFinding | null): string {
  return `${c?.done ?? 0} ${!!c?.running} ${!!f?.running}`;
}
