// How Sources says its numbers, and which rows it shows, see the spec's
// Sources and Sources.svelte.

import type { Collecting, SourceFinding, SourcePlaces, SourceRow, SourcesPage } from "./api";
import { clock } from "./collecting";
import { asked, says, type Values } from "./narrow";
import { timeOf, type Column } from "./table";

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

// The rows of a tab whose name, kind or address holds what was typed,
// of the kind and the health asked for, or whose address is the one what was typed
// names, address, as Go writes it, see SourceAddress in sources.go, so a
// link pasted from twitter.com or with a share's ?s= finds its account.
// Which source is under Failing or Suggested is Go's to say, look,
// state and costly, so this only filters. Suggested holds what the app
// found, to add or remove, and the paid sources it suggests removing.
export function shown(rows: SourceRow[], tab: Tab, typed: string, address = ""): SourceRow[] {
  const of = asked(typed);
  const q = of.words;
  const at = address.toLowerCase();
  return rows.filter(
    (r) =>
      (tab === "sources" ? readForStories(r) : tab === "suggested" ? r.state === "suggested" || r.costly : tab === "retired" ? r.state === "retired" : tab === "wires" ? r.state === "wire" : r.look) &&
      says(of, values, r) &&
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
    { label: "Healthy", value: `${p.healthy} of ${p.read}`, sub: `${p.failing} failing` },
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
  const tone = { good: "", some: "warn", bad: "err", new: "off", wait: "warn" } as const;
  const why = r.why || "";
  if (r.state === "paused") return { tone: "off", words: "Paused", more: "" };
  if (r.state === "retired") return { tone: "off", words: "Retired", more: r.life };
  return { tone: tone[r.health], words: r.says, more: [r.life, why].filter(Boolean).join(". ") };
}

// The act a row offers on the source's life, in the words of its button:
// Add takes a suggested source in, Pause and Resume stop and start one,
// Bring back puts a retired one or a wire on probation, a wire by the
// mark of a link crossed out, the other half of Wire, see wires. Keep, on
// a source the app suggests removing for its cost, is the check Add is on
// any other suggestion, and the trash can removes either, since Tim asked
// on 24 December 2026 that the trash can be the one way to take a row
// away. So the check is always yes to the source.
export type LifeAct = "accept" | "pause" | "resume" | "bring back" | "keep" | "wire";
export function lifeAct(r: SourceRow, suggesting: boolean): { act: LifeAct; label: string } | null {
  // On the other tabs one suggested for its cost is a source like any
  // other.
  if (r.costly && suggesting) return { act: "keep", label: "Keep" };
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
// when any source on the page has a map, the mark of its life, Pause,
// Resume, Bring back or the check, that of Wire, and the trash can. The
// column is as wide as this, so narrowing the rows to a kind or a search
// moves no column, as Tim asked on 14 December 2026.
export function buttonRoom(rows: SourceRow[], suggesting: boolean): { places: boolean; life: boolean; wire: boolean } {
  return {
    places: rows.some((r) => r.places),
    life: rows.some((r) => r.state !== "wire" && lifeAct(r, suggesting)),
    wire: rows.some((r) => !suggesting && (r.state === "wire" || wires(r, suggesting))),
  };
}

// What a row that left its tab by an act says in its place, the way a
// removed row says Removed, with Undo.
export function actSaid(act: LifeAct, briefs: number): string {
  return {
    accept: `Added, on probation for ${briefs} briefs`,
    pause: "Paused",
    resume: "Resumed",
    "bring back": `Brought back, on probation for ${briefs} briefs`,
    keep: `Kept, not on Suggested again for ${briefs} briefs`,
    wire: "A wire, its links followed, under Wires",
  }[act];
}

// The health of a source as a click on it asks for it and as Health sorts
// it: what its row says, but one word for every site that some places
// failed of, 2 failed or 5 failed.
export function healthOf(r: SourceRow): string {
  const { words } = standing(r);
  return r.health === "some" && words === r.says ? "Some failed" : words;
}

// Where a source stands when Health sorts them, the worst last, so sorted
// from the most what needs a look is on top, and turned round come first
// all that are OK, then all paused, then all failed, as Tim asked on 28
// December 2026. It goes by the state and the health Go sends and not by
// its words, so one worded anew keeps its place and the compiler asks for
// the place of a new one. Of those read well, OK stands before Cut.
const places: Record<SourceRow["health"], number> = { good: 1, new: 2, wait: 5, some: 6, bad: 7 };
export function healthPlace(r: SourceRow): number {
  if (r.state === "retired") return 3;
  if (r.state === "paused") return 4;
  return r.health === "good" && r.says === "OK" ? 0 : places[r.health];
}

// What a search can ask for of a source, see lib/narrow.ts.
const values: Values<SourceRow> = { kind: (r) => r.kind, health: healthOf };

// The columns of a tab. Suggested shows what judges a suggestion, as
// Tim asked on 12 December 2026: the source with its kind and who found
// it, why, said whole, and its latest post, and no cost, since nothing
// suggested has been read yet. The others show how each source is read.
//
// What a share, a floor and the sort of a column are is in lib/table.ts.
//
// The heads are a word or two. That Items and In briefs count the last
// 30 days and Cost this month is said once, by the info mark in the
// table's corner, numbersSaid, and Health is one word, see
// store.Source.HealthAt, so the columns of numbers and the source's name
// keep the room, as Tim asked on 14 December 2026.
type SortKey = "name" | "kind" | "health" | "checked" | "items" | "in_briefs" | "cost" | "life" | "newest" | "moved";
const name = { key: "name", label: "Source", share: 30, least: 12, words: (r: SourceRow) => r.name } as const;
export function columnsOf(tab: Tab): Column<SourceRow, SortKey>[] {
  // Retired keeps every retired source with why and when it retired, so
  // one can be brought back, as Tim asked on 15 December 2026. A click on
  // the date sorts them by when. A wire is read as a source is, so Wires
  // has the columns of Sources, and why it is one is behind its Health.
  if (tab === "retired") {
    return [
      name,
      { key: "life", label: "Why it retired", share: 50, least: 14, words: (r) => r.life },
      { key: "moved", label: "Retired", share: 20, fit: true, amount: (r) => timeOf(r.moved) },
    ];
  }
  if (tab === "suggested") {
    return [
      name,
      { key: "life", label: "Why it is suggested", share: 40, least: 14, words: (r) => r.life },
      { key: "newest", label: "Latest post", share: 30, least: 10, amount: (r) => timeOf(r.newest?.at) },
    ];
  }
  return [
    name,
    { key: "kind", label: "Kind", share: 10, fit: true, words: (r) => r.kind },
    { key: "health", label: "Health", share: 15, fit: true, amount: healthPlace },
    { key: "checked", label: "Collected", share: 12, fit: true, amount: (r) => timeOf(r.checked) },
    { key: "items", label: "Items", share: 10, fit: true, n: true, amount: (r) => r.items },
    { key: "in_briefs", label: "In briefs", share: 11, fit: true, n: true, amount: (r) => r.in_briefs },
    { key: "cost", label: "Cost", share: 12, fit: true, n: true, amount: (r) => (r.cost < 0 ? null : r.cost) },
  ];
}

// What the info mark in the corner of the table says about its numbers.
export const numbersSaid = "Items and In briefs count the last 30 days. Cost is what the source cost this month so far.";

// How Find sources found a source, said under its name with its kind.
const foundBy: Record<string, string> = {
  Exa: "found by Exa",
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

// How a site's map is said under its row: how many places it holds, that
// each collection visits only some of them, and how many it visited so
// far, before the first walk that it is not mapped yet.
export function placesSaid(p: SourcePlaces): string {
  if (p.count === 0) return "Not mapped yet. The next collection reads the site's index";
  const places = p.count === 1 ? "1 place" : `${p.count.toLocaleString("en-GB")} places`;
  return `${places} on the site. Each collection visits some of them, ${p.seen.toLocaleString("en-GB")} so far`;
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
