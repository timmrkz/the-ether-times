// What Today shows and what its keys do, worked out from Today as the Go
// side tells it, see internal/review/view.go, as plain values with no
// page in them, so each is tested on its own. Today.svelte draws it.

import type { StoryItem, StoryRow, Today } from "./api";
import { matches } from "./match";

export type Group = StoryRow["group"];

// The lists of Today, one shown at a time under its tab, the way People
// in Speaker Trail shows one list: the brief, the undecided and the
// rejected. Tim chose the tabs on the mockup, 11 December 2026.
export const TABS: [Group, string][] = [
  ["brief", "Brief"],
  ["undecided", "Undecided"],
  ["left out", "Rejected"],
];

// The rows of one list, all of them.
export function rowsIn(t: Today | null, tab: Group): StoryRow[] {
  if (!t) return [];
  return tab === "brief" ? t.in_brief : tab === "undecided" ? t.undecided : t.left_out;
}

// Whether a story answers what was typed in the search: the whole of it
// in what the story says, or else every word typed in one word of it, by
// its letters in order, so rolup finds Rollup and lido v3 finds Lido v3
// vaults. A word at a time, since a story says many words, and letters
// picked out of a whole paragraph would find almost anything.
export function found(r: StoryRow, typed: string): boolean {
  const want = typed.trim().toLowerCase();
  if (!want) return true;
  const have = (r.find || r.headline).toLowerCase();
  if (have.includes(want)) return true;
  const words = have.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  return want.split(/\s+/).every((w) => words.some((h) => matches(h, w)));
}

// The rows the list shows and the keys walk: those of the tab chosen
// that answer the search.
export function walked(t: Today | null, tab: Group, typed = ""): StoryRow[] {
  return rowsIn(t, tab).filter((r) => found(r, typed));
}

// How many stories each tab holds, or holds of what was searched for, so
// the tabs say where the rest of what was found is.
export function counts(t: Today | null, typed = ""): Record<Group, number> {
  return {
    brief: walked(t, "brief", typed).length,
    undecided: walked(t, "undecided", typed).length,
    "left out": walked(t, "left out", typed).length,
  };
}

// The row of a story, wherever it is in Today.
export function rowOf(t: Today | null, id: string | null): StoryRow | undefined {
  if (!t || !id) return undefined;
  return [...t.in_brief, ...t.undecided, ...t.left_out].find((r) => r.id === id);
}

// The story J or K goes to from id: the next or the one before in the
// rows walked, the first or the last from nothing, and nothing past
// either end.
export function stepTo(rows: StoryRow[], id: string | null, by: 1 | -1): string | null {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.id === id);
  if (at < 0) return (by > 0 ? rows[0] : rows[rows.length - 1]).id;
  return rows[Math.max(0, Math.min(rows.length - 1, at + by))].id;
}

// The keys of Today, see the spec's Keys on Today. Shift is only for Z,
// which redoes. M held dictates into the note, which Today.svelte hears
// itself, since it is held rather than pressed.
export type TodayKey =
  | "next"
  | "previous"
  | "accept"
  | "done"
  | "reject"
  | "up"
  | "down"
  | "note"
  | "edit"
  | "redraft"
  | "variant"
  | "preview"
  | "undo"
  | "redo"
  | "close";

export function todayKey(e: Pick<KeyboardEvent, "key" | "shiftKey" | "metaKey" | "ctrlKey" | "altKey">): TodayKey | null {
  if (e.metaKey || e.ctrlKey || e.altKey) return null;
  if (e.key === "Escape") return "close";
  // The space bar marks the story open done, or takes Done back, as Tim
  // asked, 11 December 2026. Dictation into the note is M held.
  if (e.key === " " && !e.shiftKey) return "done";
  const k = e.key.toLowerCase();
  if (k === "z") return e.shiftKey ? "redo" : "undo";
  if (e.shiftKey) return null;
  const keys: Record<string, TodayKey> = { j: "next", k: "previous", a: "accept", x: "reject", u: "up", d: "down", n: "note", e: "edit", r: "redraft", v: "variant", p: "preview" };
  return keys[k] ?? null;
}

const groups = (t: Today): [Group, StoryRow[]][] => [
  ["brief", t.in_brief],
  ["undecided", t.undecided],
  ["left out", t.left_out],
];

// The group a story is in.
export function groupOf(t: Today, id: string): Group | null {
  for (const [g, rows] of groups(t)) if (rows.some((r) => r.id === id)) return g;
  return null;
}

// after is the story the list goes on to once id left its group: the one
// that took its place, or else the one above it, or id itself when its
// group has nothing else.
export function after(before: Today, now: Today, id: string): string {
  const from = groupOf(before, id);
  if (!from) return id;
  const old = groups(before).find(([g]) => g === from)![1];
  const left = groups(now).find(([g]) => g === from)![1];
  const at = old.findIndex((r) => r.id === id);
  for (const r of old.slice(at + 1)) if (left.some((l) => l.id === r.id)) return r.id;
  for (const r of old.slice(0, at).reverse()) if (left.some((l) => l.id === r.id)) return r.id;
  return id;
}

// dragged is the brief's rows while id is dragged to place to, in the
// order they show meanwhile. The brief has no sections any more, so a
// story goes anywhere in it.
export function dragged(rows: StoryRow[], id: string, to: number): StoryRow[] {
  const from = rows.findIndex((r) => r.id === id);
  if (from < 0) return rows;
  const out = rows.filter((r) => r.id !== id);
  out.splice(Math.max(0, Math.min(out.length, to)), 0, rows[from]);
  return out;
}

// dropBefore is the story id is placed before once let go of in order,
// or "" for the last.
export function dropBefore(order: StoryRow[], id: string): string {
  const at = order.findIndex((r) => r.id === id);
  return order[at + 1]?.id ?? "";
}

// Whether the language model drafts a story now: one Tim asked to draft,
// or one in the brief with no drafts yet while the work after a
// collection runs, which drafts it. Its row's mark says so while it
// lasts, so Tim can move on and see where work goes on, as he asked, 11
// December 2026.
export function drafting(r: StoryRow, asked: string[], running: boolean): boolean {
  return asked.includes(r.id) || (running && r.group === "brief" && !r.drafted);
}

// What a drop on a tab does to a story from another: Brief takes it in,
// not done, since Done is Tim's own mark, Undecided leaves it to be
// decided, Rejected rejects it. A drop on its own tab does nothing.
export function dropAct(from: Group, on: Group): "takeIn" | "undecide" | "reject" | null {
  if (from === on) return null;
  return on === "brief" ? "takeIn" : on === "undecided" ? "undecide" : "reject";
}

// The story pane takes a share of the window that Tim sets by dragging its
// edge, in steps of 5 %, up to half of it, see the spec's Today. The
// least leaves the pane room for its controls.
export const STEP = 0.05;
export const MOST = 0.5;
export const LEAST = 0.3;

export function snapShare(v: number): number {
  const stepped = Math.round(v / STEP) * STEP;
  return Math.round(Math.max(LEAST, Math.min(MOST, stepped)) * 100) / 100;
}

// The line under a row's headline: Update when the story came back with
// something new, and Rejected by you for one rejected by hand rather than
// by the votes. No section, which Tim did not want, 11 December 2026.
export function meta(r: StoryRow): string {
  const parts = [];
  if (r.update) parts.push("Update");
  if (r.rejected) parts.push("Rejected by you");
  return parts.join(" · ");
}

// What an act in a brief before is called in the story's Looking back.
export function actWords(act: string): string {
  switch (act) {
    case "accept":
      return "Done";
    case "reject":
      return "Rejected";
    case "take_in":
      return "Put in the brief";
    case "pull_in":
      return "Pulled in from Rejected";
    case "undecide":
      return "Put in Undecided";
    case "reopen":
      return "Taken back";
    case "main":
      return "Chose the main source";
    case "move":
      return "Moved";
    case "note":
      return "Note";
    case "variant":
      return "Picked a draft";
    case "redraft":
      return "Drafted";
    case "publish":
      return "Published";
    default:
      return act.replaceAll("_", " ").replace(/^./, (c) => c.toUpperCase());
  }
}

// The day of an act, as the title bar says a date: 9 Dec.
export function day(at: string): string {
  const d = new Date(at);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

// A story's sources as its pane links them: each item by the name of its
// source, or the host of its page, and by its author too where the name
// came before, so two posts of one source are told apart. n is the
// item's place in the story, which OpenItem takes.
export function sourceNames(items: StoryItem[]): { n: number; name: string; title: string }[] {
  const seen = new Set<string>();
  return items.map((it, n) => {
    let name = it.source || hostOf(it.url);
    if (seen.has(name)) name = `${name}, ${it.author || n + 1}`;
    seen.add(name);
    return { n, name, title: it.title || it.text.slice(0, 80) || it.url };
  });
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}
