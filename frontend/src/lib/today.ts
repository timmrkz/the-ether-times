// What Today shows and what its keys do, worked out from Today as the Go
// side tells it, see internal/review/view.go, as plain values with no
// page in them, so each is tested on its own. Today.svelte draws it.

import { actOf, NONE_CHOSEN, type Act } from "./shortcuts";
import type { Collecting, StoryItem, StoryRow, Today } from "./api";
import { matches } from "./match";

export type Group = StoryRow["group"];

// The lists of Today, one shown at a time under its tab, the way People
// in Speaker Trail shows one list: the brief, the queued and the
// rejected. Tim chose the tabs on the mockup, 11 December 2026, and
// Queued in place of Undecided on 14 December 2026.
export const TABS: [Group, string][] = [
  ["brief", "Brief"],
  ["queued", "Queued"],
  ["left out", "Rejected"],
];

// The rows of one list, all of them.
export function rowsIn(t: Today | null, tab: Group): StoryRow[] {
  if (!t) return [];
  return tab === "brief" ? t.in_brief : tab === "queued" ? t.queued : t.left_out;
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

// The story at the place of id in the list tab of before, searched for
// typed, in the same list of now: the same place, or the last story of a
// shorter list, or null when the list has none or id was not in it.
export function sameRow(before: Today | null, now: Today | null, id: string, tab: Group, typed = ""): string | null {
  const at = walked(before, tab, typed).findIndex((r) => r.id === id);
  const rows = walked(now, tab, typed);
  if (at < 0 || rows.length === 0) return null;
  return rows[Math.min(at, rows.length - 1)].id;
}

// How many stories each tab holds, or holds of what was searched for, so
// the tabs say where the rest of what was found is.
export function counts(t: Today | null, typed = ""): Record<Group, number> {
  return {
    brief: walked(t, "brief", typed).length,
    queued: walked(t, "queued", typed).length,
    "left out": walked(t, "left out", typed).length,
  };
}

// The row of a story, wherever it is in Today.
export function rowOf(t: Today | null, id: string | null): StoryRow | undefined {
  if (!t || !id) return undefined;
  return [...t.in_brief, ...t.queued, ...t.left_out].find((r) => r.id === id);
}

// The story J or K goes to from id: the next or the one before in the
// rows walked, the first or the last from nothing, and nothing past
// either end. A story open that left the list, drafted into the brief
// from Queued, goes on from where it stood, by stood, the list it
// was in: J to the story that took its place and K to the one above,
// or else the nearest still there the other way, as an act goes on.
export function stepTo(rows: StoryRow[], id: string | null, by: 1 | -1, stood: string[] = []): string | null {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.id === id);
  if (at < 0) {
    const was = id ? stood.indexOf(id) : -1;
    if (was >= 0) {
      const here = new Set(rows.map((r) => r.id));
      const below = stood.slice(was + 1);
      const above = stood.slice(0, was).reverse();
      const near = (by > 0 ? [...below, ...above] : [...above, ...below]).find((s) => here.has(s));
      if (near) return near;
    }
    return (by > 0 ? rows[0] : rows[rows.length - 1]).id;
  }
  return rows[Math.max(0, Math.min(rows.length - 1, at + by))].id;
}

// The keys of Today: the acts of lib/shortcuts.ts on the keys they have
// now, chosen in Settings or the ones they came with, and Escape, which
// closes the story or the email, as on every Mac. M held dictates into
// the note and the slash puts the keyboard in the search, which
// Today.svelte does itself.
export type TodayKey = Act | "close";

export function todayKey(e: Pick<KeyboardEvent, "key" | "shiftKey" | "metaKey" | "ctrlKey" | "altKey">, chosen: Record<string, string> = NONE_CHOSEN): TodayKey | null {
  if (e.key === "Escape") return e.metaKey || e.ctrlKey || e.altKey || e.shiftKey ? null : "close";
  return actOf(e, chosen);
}

const groups = (t: Today): [Group, StoryRow[]][] => [
  ["brief", t.in_brief],
  ["queued", t.queued],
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

// What the language model does with a story now, in the word its row's
// mark says it with, or "" for nothing: drafting one Tim asked to draft,
// or whatever the work after a collection does with the stories it
// names, judging, simulating or drafting them. The mark runs while it
// lasts, so Tim can move on and see where work goes on, as he asked on
// 11 and 14 December 2026. busy is the stories the work names, see
// Collecting's working in api.ts.
export type Work = "" | "Judging" | "Simulating" | "Drafting";

const doing: Record<Collecting["stage"], Work> = { "": "", group: "", judge: "Judging", simulate: "Simulating", draft: "Drafting" };

// A story Tim marked done is passed over while it is judged or
// simulated, so its green tick stays: those only rank it, and his Done
// stands over any rank.
export function workOn(r: StoryRow, asked: string[], c: Collecting | null, busy: ReadonlySet<string>): Work {
  if (asked.includes(r.id)) return "Drafting";
  if (!c?.running || !busy.has(r.id)) return "";
  return r.accepted && c.stage !== "draft" ? "" : doing[c.stage];
}

// The stories the work after a collection names now, see workOn.
export function busyIn(c: Collecting | null): Set<string> {
  return new Set(c?.running ? (c.working ?? []) : []);
}

// What each tab shows of the work on its stories: the rule along its
// foot while the language model works on a story in it, filled as far as
// the whole run came, as Collect's is, or waiting while only a draft Tim
// asked for runs there, which says no share. -1 is waiting, as Rule
// takes it, and off is a tab with nothing worked on.
export function tabWork(t: Today | null, asked: string[], c: Collecting | null, busy: ReadonlySet<string>, fraction: number): Record<Group, { on: boolean; fraction: number }> {
  const out = {} as Record<Group, { on: boolean; fraction: number }>;
  for (const [g] of TABS) {
    const rows = rowsIn(t, g);
    const run = rows.some((r) => workOn(r, [], c, busy) !== "");
    const own = rows.some((r) => asked.includes(r.id));
    out[g] = { on: run || own, fraction: run ? fraction : -1 };
  }
  return out;
}

// What a drop on a tab does to a story from another: Brief takes it in,
// not done, since Done is Tim's own mark, Queued queues it for the next
// brief, Rejected rejects it. A drop on its own tab does nothing.
export function dropAct(from: Group, on: Group): "takeIn" | "queue" | "reject" | null {
  if (from === on) return null;
  return on === "brief" ? "takeIn" : on === "queued" ? "queue" : "reject";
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

// A story's sources as its pane links them: each item by the name of its
// source, or the host of its page, and by its author too where the name
// came before, so two posts of one source are told apart. n is the
// item's place in the story, which OpenItem takes.
export function sourceNames(items: StoryItem[]): { n: number; name: string }[] {
  const seen = new Set<string>();
  return items.map((it, n) => {
    let name = it.source || hostOf(it.url);
    if (seen.has(name)) name = `${name}, ${it.author || n + 1}`;
    seen.add(name);
    return { n, name };
  });
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}
