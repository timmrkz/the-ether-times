// What Today shows and what its keys do, worked out from Today as the Go
// side tells it, see internal/review/view.go, as plain values with no
// page in them, so each is tested on its own. Today.svelte draws it.

import type { StoryItem, StoryRow, Today } from "./api";

export type Group = StoryRow["group"];

// The rows the keys walk, in the order the list shows them: the brief,
// then the undecided, then the left out while that group is unfolded.
export function walked(t: Today | null, leftOpen: boolean): StoryRow[] {
  if (!t) return [];
  return [...t.in_brief, ...t.undecided, ...(leftOpen ? t.left_out : [])];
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
// which redoes.
export type TodayKey =
  | "next"
  | "previous"
  | "accept"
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
  const k = e.key.toLowerCase();
  if (k === "z") return e.shiftKey ? "redo" : "undo";
  if (e.shiftKey) return null;
  const keys: Record<string, TodayKey> = { j: "next", k: "previous", a: "accept", x: "reject", u: "up", d: "down", n: "note", e: "edit", r: "redraft", v: "variant", p: "preview" };
  return keys[k] ?? null;
}

// A row that left its group by an act, kept in the place it had for a
// moment and saying where it went, see CLAUDE.md's What is taken away is
// seen going. act counts the acts, so only the last can be taken back
// from its row.
export type Gone = { row: StoryRow; group: Group; at: number; went: Group; act: number };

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

// gone is the row an act on id took out of its group, where it stood,
// or null when the act kept it in its group, as a move does.
export function gone(before: Today, after: Today, id: string, act: number): Gone | null {
  const from = groupOf(before, id);
  const to = groupOf(after, id);
  if (!from || !to || from === to) return null;
  const rows = groups(before).find(([g]) => g === from)![1];
  const at = rows.findIndex((r) => r.id === id);
  return { row: rows[at], group: from, at, went: to, act };
}

// moved is every row a new vote took out of its group, where it stood,
// so a story the user did not touch is seen going too. Not one an act
// moved: an act keeps the vote as it was. act is never the number of an
// act, so the row offers no Undo.
export function moved(before: Today | null, after: Today): Gone[] {
  if (!before || before.brief !== after.brief || before.voted === after.voted || !before.voted) return [];
  const out: Gone[] = [];
  for (const [g, rows] of groups(before)) {
    rows.forEach((row, at) => {
      const to = groupOf(after, row.id);
      if (to && to !== g) out.push({ row, group: g, at, went: to, act: -1 });
    });
  }
  return out;
}

// still keeps the rows gone whose story is still out of the group it
// left: Undo, or an act on it, brings it back, and then its place is its
// own again.
export function still(t: Today, gone: Gone[]): Gone[] {
  return gone.filter((g) => groupOf(t, g.row.id) !== g.group);
}

// A row of a group as the list draws it: a story, or one gone.
export type Shown = { kind: "row"; row: StoryRow } | { kind: "gone"; gone: Gone };

// shown is a group's rows with those gone back in the places they had,
// the oldest first.
export function shown(rows: StoryRow[], group: Group, gone: Gone[]): Shown[] {
  const out: Shown[] = rows.map((row) => ({ kind: "row", row }));
  for (const g of gone.filter((g) => g.group === group).sort((a, b) => a.act - b.act)) {
    out.splice(Math.min(g.at, out.length), 0, { kind: "gone", gone: g });
  }
  return out;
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
// order they show meanwhile. A story stays in its own section, since the
// brief runs its sections in their order, so it goes no further than the
// first and the last row of it.
export function dragged(rows: StoryRow[], id: string, to: number): StoryRow[] {
  const from = rows.findIndex((r) => r.id === id);
  if (from < 0) return rows;
  const section = rows[from].section;
  const first = rows.findIndex((r) => r.section === section);
  const last = rows.findLastIndex((r) => r.section === section);
  const at = Math.max(first, Math.min(last, to));
  const out = rows.filter((r) => r.id !== id);
  out.splice(at, 0, rows[from]);
  return out;
}

// dropBefore is the story id is placed before once let go of in order,
// the next of its own section, or "" for the last of it: the brief keeps
// its order whatever the sections, and sorts them in at the end, so the
// last of a section is the last of the brief's order.
export function dropBefore(order: StoryRow[], id: string): string {
  const at = order.findIndex((r) => r.id === id);
  const next = order[at + 1];
  return next && next.section === order[at].section ? next.id : "";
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

// The line under a row's headline: its section, and Update when it came
// back with something new. Empty for a story not judged yet, which then
// has no line.
export function meta(r: StoryRow): string {
  const parts = [];
  if (r.section) parts.push(r.section);
  if (r.update) parts.push("Update");
  return parts.join(" · ");
}

// What a row says where it went.
export function wentTo(g: Group): string {
  return g === "brief" ? "In the brief" : g === "undecided" ? "Undecided" : "Left out";
}

// What an act in a brief before is called in the story's Looking back.
export function actWords(act: string): string {
  switch (act) {
    case "accept":
      return "Taken in";
    case "reject":
      return "Left out";
    case "pull_in":
      return "Pulled in from Left out";
    case "move":
      return "Moved";
    case "note":
      return "Note";
    case "variant":
      return "Picked a draft";
    case "redraft":
      return "Redrafted";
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
