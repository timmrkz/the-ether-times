// What Today shows and what its keys do, worked out from Today as the Go
// side tells it, see internal/review/view.go, as plain values with no
// page in them, so each is tested on its own. Today.svelte draws it.

import { actOf, NONE_CHOSEN, numbered, NUMBERED, SHORTCUTS, shortcutOf, type Act } from "./shortcuts";
import type { Collecting, ResearchRun, StoryItem, StoryRow, Today } from "./api";
import { asked, says, type Values } from "./narrow";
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

// The stories a Collect of this brief took out of Queued, which stand at
// the foot of Queued too, under a line that says so, until the next brief,
// as Tim asked on 1 January 2027. They are in Rejected, so its tab counts
// them and Queued's does not. A search narrows them as it does any row.
export const dropped = (t: Today | null, tab: Group, typed = ""): StoryRow[] => (tab === "queued" ? walked(t, "left out", typed).filter((r) => r.dropped) : []);

// The rows the keys walk under a tab: those it lists and those dropped.
export const stepped = (t: Today | null, tab: Group, typed = ""): StoryRow[] => [...walked(t, tab, typed), ...dropped(t, tab, typed)];

// Whether a story answers what was typed in the search: the whole of it
// in what the story says, or else every word typed in one word of it, by
// its letters in order, so rolup finds Rollup and lido v3 finds Lido v3
// vaults. A word at a time, since a story says many words, and letters
// picked out of a whole paragraph would find almost anything.
//
// It runs for every story on every key, so what it works out is kept:
// each story's words, once each, for as long as its row is the one Today
// holds, and whether a word answers a word typed, for the search as it
// stands, since the stories of a brief share most of their words. A
// brief of 400 stories took 118 ms a key without them, see #224.
export function found(r: StoryRow, typed: string): boolean {
  const want = typed.trim().toLowerCase();
  if (!want) return true;
  const { have, words } = wordsOf(r);
  if (have.includes(want)) return true;
  if (want !== answered.typed) answered = { typed: want, by: new Map() };
  const by = answered.by;
  return want.split(/\s+/).every((w) => {
    let known = by.get(w);
    if (!known) by.set(w, (known = new Map()));
    return words.some((h) => {
      let yes = known.get(h);
      if (yes === undefined) known.set(h, (yes = matches(h, w)));
      return yes;
    });
  });
}

// The text a story is searched in and its words, each once, by row. A
// row stands for one text: Today told again comes with rows of its own.
const texts = new WeakMap<StoryRow, { have: string; words: string[] }>();
function wordsOf(r: StoryRow): { have: string; words: string[] } {
  let t = texts.get(r);
  if (!t) {
    const have = (r.find || r.headline).toLowerCase();
    t = { have, words: [...new Set(have.split(/[^\p{L}\p{N}]+/u).filter(Boolean))] };
    texts.set(r, t);
  }
  return t;
}

// Whether each word of the stories answers each word typed, for the
// search as it was last typed.
let answered: { typed: string; by: Map<string, Map<string, boolean>> } = { typed: "", by: new Map() };

// The rows the list shows and the keys walk: those of the tab chosen
// that answer the search, its words and the kind it asks for, kind:data,
// which a click on a row's icon puts there, as Tim asked on 22 December
// 2026.
const values: Values<StoryRow> = { kind: (r) => r.kind };
export function walked(t: Today | null, tab: Group, typed = ""): StoryRow[] {
  const of = asked(typed);
  return rowsIn(t, tab).filter((r) => says(of, values, r) && found(r, of.words));
}

// The rows of every tab that answer the search, each story looked at
// once, for the counts on the tabs and the list shown together.
export function searched(t: Today | null, typed = ""): Record<Group, StoryRow[]> {
  return { brief: walked(t, "brief", typed), queued: walked(t, "queued", typed), "left out": walked(t, "left out", typed) };
}

// The story at the place of id in the list tab of before, searched for
// typed, in the same list of now: the same place, or the last story of a
// shorter list, or null when the list has none or id was not in it.
export function sameRow(before: Today | null, now: Today | null, id: string, tab: Group, typed = ""): string | null {
  const at = stepped(before, tab, typed).findIndex((r) => r.id === id);
  const rows = stepped(now, tab, typed);
  if (at < 0 || rows.length === 0) return null;
  return rows[Math.min(at, rows.length - 1)].id;
}

// How many stories each tab holds of those searched, so the tabs say
// where the rest of what was found is.
export function tally(rows: Record<Group, StoryRow[]>): Record<Group, number> {
  return { brief: rows.brief.length, queued: rows.queued.length, "left out": rows["left out"].length };
}

// What a Today told says of the story id open on the pane: its row,
// which the Go side makes from all the story holds, its items, its
// drafts and its research. The Go side tells Today whole for each story
// judged or drafted, so the pane reads its story again only when its own
// row changed, see #225. What the pane takes from Today itself, like how
// many drafts a round writes, it reads from Today as it is drawn.
export function storyKey(t: Today | null, id: string): string {
  return JSON.stringify(rowOf(t, id) ?? null);
}

// The row of a story, wherever it is in Today.
export function rowOf(t: Today | null, id: string | null): StoryRow | undefined {
  if (!t || !id) return undefined;
  return [...t.in_brief, ...t.queued, ...t.left_out].find((r) => r.id === id);
}

// What the hand is typing into a story of brief and Go has not said back
// yet: the headline its row shows, and how long its words take to read,
// absent where they have none.
export interface Hand {
  brief: string;
  headline: string;
  seconds?: number;
}

// typeOver puts what is typed into the story id over what Go last said of
// it in t: the headline of its row, and the time it and the brief take to
// read. It changes only those, so a key draws again only what shows them.
// The rest of the row stays as Go said it, what the search finds it by
// above all, so no row leaves the list under the hand.
export function typeOver(t: Today | null, id: string, hand: Hand) {
  const row = hand.brief === t?.brief ? rowOf(t, id) : undefined;
  if (!t || !row) return;
  row.headline = hand.headline;
  if (hand.seconds === undefined) return;
  if (row.group === "brief") t.seconds += hand.seconds - row.seconds;
  row.seconds = hand.seconds;
}

// placesTyped says where words typed stand, as a toast names them: the
// subject, or a story by its place in its list, since no text of a story
// goes into a toast, which the log keeps.
const LISTS: Record<Group, string> = { brief: "Brief", queued: "Queued", "left out": "Rejected" };
export function placesTyped(t: Today | null, places: { story: string }[]): string {
  const names = places.map(({ story }) => {
    if (!story) return "the subject";
    const group = t && groupOf(t, story);
    if (!group) return "a story";
    const rows = { brief: t.in_brief, queued: t.queued, "left out": t.left_out }[group];
    return `story ${rows.findIndex((r) => r.id === story) + 1} of ${LISTS[group]}`;
  });
  return [...new Set(names)].join(" and ");
}

// letGoOf says in a toast which words typed last were not kept, since
// what they were typed into takes none any more.
export function letGoOf(t: Today | null, { brief, story }: { brief: string; story: string }): string {
  const before = !!t && t.brief !== brief;
  const why = before ? "the next brief had opened" : t?.went ? "the brief had gone out" : "the story is gone";
  return `What you typed last into ${before && story ? "a story of the brief before" : placesTyped(t, [{ story }])} was not kept, since ${why}.`;
}

// firstLine is what a story of Tim's own is called before Write gives it
// a headline, the first line of its note, as Go's firstLine names it in
// internal/review. Both read internal/review/testdata/typed.json in their
// tests.
const FIRST_LINE_MOST = 120;
export function firstLine(note: string): string {
  const line = oneLine(note.trim().split("\n", 1)[0]);
  const letters = [...line];
  return letters.length > FIRST_LINE_MOST ? `${letters.slice(0, FIRST_LINE_MOST).join("").trim()}…` : line;
}

// oneLine is text on one line, as Go keeps a headline.
export const oneLine = (text: string) => text.replace(/\s+/g, " ").trim();

// The story J or K goes to from id: the next or the one before in the
// rows walked, the first or the last from nothing, and from the last on
// round to the first and back, as Tim asked on 14 December 2026. A
// story open that Done, Research or Write moved up its list, or an act
// took out of it, goes on from where it stood, by stood, the list it
// was in: J to the story that took its place and K to the one above,
// or else the nearest still there the other way, as an act goes on.
export function stepTo(rows: StoryRow[], id: string | null, by: 1 | -1, stood: string[] = []): string | null {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.id === id);
  const was = id ? stood.indexOf(id) : -1;
  // A story that kept its place goes by the list as it is.
  if (at < 0 || (was >= 0 && was !== at)) {
    if (was >= 0) {
      const here = new Set(rows.map((r) => r.id));
      const below = stood.slice(was + 1);
      const above = stood.slice(0, was).reverse();
      const near = (by > 0 ? [...below, ...above] : [...above, ...below]).find((s) => here.has(s));
      if (near) return near;
    }
    return (by > 0 ? rows[0] : rows[rows.length - 1]).id;
  }
  return rows[(at + by + rows.length) % rows.length].id;
}

// The keys of Today: the acts of lib/shortcuts.ts on the keys they have
// now, chosen in Settings or the ones they came with, and Escape, which
// closes the story or the email, as on every Mac. A number key picks the draft of its number,
// which comes first, so a digit kept for an act before digits picked a
// draft does not take one of them away.
export type TodayKey = Act | "close" | "pickDraft";

// The tab each of Cmd+1 to 3 goes to, and the tab of a key's act, or
// undefined for one that goes to none.
export const TAB_OF = { tabBrief: "brief", tabQueued: "queued", tabRejected: "left out" } as const satisfies Partial<Record<Act, Group>>;
export const tabOf = (k: TodayKey | null): Group | undefined => (k ? (TAB_OF as Partial<Record<TodayKey, Group>>)[k] : undefined);

// The acts whose key, once it has Cmd, works while a field is typed in
// too, since Cmd types nothing, and the keys of theirs with Cmd as they
// are now, without it, for the email's frame to pass on, see
// lib/emailframe.ts.
export const typedOver = (k: TodayKey | null) => k === "add" || !!tabOf(k);
export const cmdKeys = (now: Record<Act, string>): string[] =>
  SHORTCUTS.filter((s) => typedOver(s.act) && now[s.act].startsWith("cmd+")).map((s) => now[s.act].slice("cmd+".length));

export function todayKey(e: Pick<KeyboardEvent, "key" | "shiftKey" | "metaKey" | "ctrlKey" | "altKey">, chosen: Record<string, string> = NONE_CHOSEN): TodayKey | null {
  if (e.key === "Escape") return e.metaKey || e.ctrlKey || e.altKey || e.shiftKey ? null : "close";
  if (numbered(e)) return "pickDraft";
  return actOf(e, chosen);
}

// What the app calls the act of a key, as Settings lists it, for the
// app's log.
export function keyActName(k: TodayKey): string {
  return k === "close" ? "Close" : k === "pickDraft" ? NUMBERED.name : shortcutOf(k).name;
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
// group has nothing else. A story dropped and acted on under the tab Queued
// goes on among the rows of that tab, not to one of Rejected out of sight.
export function after(before: Today, now: Today, id: string, tab?: Group): string {
  const from = groupOf(before, id);
  if (!from) return id;
  const there = tab === "queued" && dropped(before, tab).some((r) => r.id === id);
  const old = there ? stepped(before, tab) : rowsIn(before, from);
  const left = there ? stepped(now, tab) : rowsIn(now, from);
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

// cards is the rows of a list as Today lays them out, one after another
// in one keyed list, each on a piece of card. The brief breaks after the
// least and the most stories Settings asks for, so a glance says whether
// it has enough, with no rows to count, as Tim asked on 16 December 2026.
// A break is an entry of its own with the number it stands at, keyed by
// it, and the rows on either side say they end or start a card, top and
// foot. A row a drag moves past a break so stays the same element, and a
// story's ring runs on, see Mark.svelte. A number the brief reaches
// exactly ends the list, and that break says end. Any other list, or one
// searched, has no break, since its rows are not the brief as it goes out.
export type Laid<T> = { key: string; row: T; top: boolean; foot: boolean } | { key: string; at: number; end: boolean };

export function cards<T extends { id: string }>(rows: T[], breaks: number[]): Laid<T>[] {
  const at = new Set(breaks.filter((n) => Number.isInteger(n) && n > 0 && n <= rows.length));
  const out: Laid<T>[] = [];
  for (const [i, row] of rows.entries()) {
    out.push({ key: row.id, row, top: i === 0 || at.has(i), foot: i === rows.length - 1 || at.has(i + 1) });
    if (at.has(i + 1)) out.push({ key: `break ${i + 1}`, at: i + 1, end: i === rows.length - 1 });
  }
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
// names, judging or drafting them. The mark runs while it
// lasts, so Tim can move on and see where work goes on, as he asked on
// 11 and 14 December 2026. busy is the stories the work names, see
// Collecting's working in api.ts. researched is the stories researched
// now, by Research or as they were taken into the brief.
//
// t is the brief Today shows. Work only ever changes the newest brief,
// see ErrEarlier in internal/store, so an earlier one shows none, even
// for a story queued into the next brief, which keeps its id there. Tim
// saw the rings of the newest on an earlier day, 16 December 2026.
export type Work = "" | "Judging" | "Writing" | "Researching";

const doing: Record<Collecting["stage"], Work> = { "": "", group: "", judge: "Judging", draft: "Writing" };

// A story Tim marked done is passed over while it is judged, so its
// check stays: that only ranks it, and his Done stands over any
// rank.
export function workOn(t: Today | null, r: StoryRow, asked: string[], c: Collecting | null, busy: ReadonlySet<string>, researched: string[] = []): Work {
  if (t?.earlier) return "";
  if (researched.includes(r.id)) return "Researching";
  if (asked.includes(r.id)) return "Writing";
  if (!c?.running || !busy.has(r.id)) return "";
  return r.accepted && c.stage !== "draft" ? "" : doing[c.stage];
}

// The stories the work after a collection names now, see workOn.
export function busyIn(c: Collecting | null): Set<string> {
  return new Set(c?.running ? (c.working ?? []) : []);
}

// Whether a story takes Done now: not while it is researched, waits its
// turn of research or is drafted, since its words are still to come, as
// Tim asked on 23 December 2026. Judging only ranks it, so a Collect
// never holds his Done up.
export function takesDone(work: Work): boolean {
  return work !== "Researching" && work !== "Writing";
}

// What a press on the mark of a story in a list does now, as Tim asked
// on 23 December 2026: it starts the story's research, and stops the
// research or the Write that runs on it, or waits its turn, or it does
// nothing of its own, and the press opens the story as anywhere on its
// row. running is Research or Write on the story. stopping is Tim's stop
// of it on its way, when a press does nothing at all.
//
// A story done has its tick there, which only Done puts on and takes
// off. Work the app does after a collection, judging, is no one's to
// stop, so the mark starts research over it as the pane's Research does.
// A story of Tim's own that says nothing yet has nothing to research.
export type MarkAct = "" | "start" | "stop" | "stopping";

export function markAct(r: StoryRow, how: { readOnly: boolean; running: boolean; stopping: boolean }): MarkAct {
  if (how.readOnly) return "";
  if (how.stopping) return "stopping";
  if (how.running) return "stop";
  if (r.accepted || (r.own && !r.headline)) return "";
  return "start";
}

// Whether the language model works on a story of each tab, so the tab
// shows the ring of a story's mark: one the work after a collection
// names, or one Tim asked to draft or research.
export function tabWork(t: Today | null, asked: string[], c: Collecting | null, busy: ReadonlySet<string>, researched: string[] = []): Record<Group, boolean> {
  const out = {} as Record<Group, boolean>;
  for (const [g] of TABS) out[g] = rowsIn(t, g).some((r) => workOn(t, r, asked, c, busy, researched) !== "");
  return out;
}

// What a drop on a tab does to a story from another: Brief takes it in,
// done only if it was, since Done is Tim's own mark, Queued queues it for the next
// brief, Rejected rejects it. A drop on its own tab does nothing.
export function dropAct(from: Group, on: Group): "takeIn" | "queue" | "reject" | null {
  if (from === on) return null;
  return on === "brief" ? "takeIn" : on === "queued" ? "queue" : "reject";
}

// unsent says the story row still takes Queue and Reject, and their take
// back, on the newest brief after it went out, a story it did not send,
// so Tim queues a story he finds in Rejected after Publish for the next
// brief, as he asked on 15 December 2026. The Go side decides it, see
// review.Unsent, and this only reads it. Everything else of a brief that
// went out is only read.
export function unsent(row: StoryRow | undefined): boolean {
  return !!row?.unsent;
}

// merges says the story row takes part in a merge, dragged onto the pane
// of another or taking one in, see review.Merge: never a story of Tim's
// own, which has no sources, and on a brief that went out only a story
// it did not send, which the Go side marks, see unsent, as Tim asked on
// 15 December 2026, so what went out stays as it went. An earlier brief
// takes none.
export function merges(t: Today | null | undefined, row: StoryRow | undefined): boolean {
  if (!t || !row || row.own || t.earlier) return false;
  return !t.went || unsent(row);
}

// UNSENT is the acts unsent lets through.
export const UNSENT: readonly string[] = ["queue", "reject", "reopen"];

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
// source, or the host of its page. Where one source gave two, the second
// is numbered, "mempoolbrief.com 2", as Finder names a copy, and the
// third 3, by the time each came, then by its id, so a source keeps its
// number when another is made the main one. Tim chose the number over
// the time of day and the author on 16 December 2026. nth is that number,
// 0 for the first, and n is the item's place in the story, which
// OpenItem takes.
export function sourceNames(items: StoryItem[]): { n: number; name: string; nth: number }[] {
  const names = items.map((it) => it.source || hostOf(it.url));
  const when = items.map((it) => Date.parse(it.at) || 0);
  return items.map((it, n) => {
    let before = 0;
    for (let m = 0; m < items.length; m++)
      if (m !== n && names[m] === names[n] && (when[m] < when[n] || (when[m] === when[n] && items[m].id < it.id))) before++;
    return { n, name: names[n], nth: before > 0 ? before + 1 : 0 };
  });
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}

// heardDraft is how far each Write running has come once the drafting
// of story says it is at fraction: only forward, never past 1, and only
// for a story whose Write runs, so a word that comes after it ended does
// not bring its rule back.
export function heardDraft(done: Record<string, number>, running: readonly string[], story: string, fraction: number): Record<string, number> {
  if (!running.includes(story)) return done;
  return { ...done, [story]: Math.max(done[story] ?? -1, Math.min(1, fraction)) };
}

// Heard is what the window heard of the research running: the stories
// researched with no press of Research, a story taken into the brief,
// how far each research has come, -1 while it waits its turn, and
// where each waits in the line, 1 for the next, see turn in
// researching.go, and the stories whose research ended and whose drafts
// from it are written.
export interface Heard {
  started: string[];
  done: Record<string, number>;
  places?: Record<string, number>;
  drafting?: string[];
  // The run of research going on a story, as the Go side last told it.
  live?: Record<string, Live>;
}

// A run of research as it goes: its pages the newest first, the step it
// is at since when, empty before its first, and the page it reads now
// while that step is reading.
export interface Live {
  run: ResearchRun;
  step: string;
  since: string;
  reading: string;
}

// A place in the line of research as words: 1st in line, 2nd in line.
export function inLine(place: number): string {
  const tens = place % 100;
  const end = tens >= 11 && tens <= 13 ? "th" : ({ 1: "st", 2: "nd", 3: "rd" } as Record<number, string>)[place % 10] ?? "th";
  return `${place}${end} in line`;
}

// placeAtPress is where a research pressed now on story stands in the
// line before the Go side says so: behind every other research running
// or waiting, room of them running at once, 0 when it has room to run.
// So Research says its place in the frame of the press, never
// Researching first, which Tim saw flicker on 17 December 2026. The Go
// side's word then stands.
export function placeAtPress(researching: readonly string[], story: string, room = 1): number {
  return Math.max(researching.filter((s) => s !== story).length - Math.max(room, 1) + 1, 0);
}

// heardResearch is what the window knows once the research of r.story
// says where it stands. pressed is the stories whose Research runs. A
// research nobody pressed for shows from its first word until it ends.
// How far one has come only moves forward, never past 1, and a word
// that comes after a pressed research ended does not bring its rule
// back.
//
// The place is the last told, since the line only moves up, and the Go
// side tells the places in order. It goes once the turn comes, or the
// research ends.
export function heardResearch(
  h: Heard,
  pressed: readonly string[],
  r: {
    story: string;
    fraction: number;
    done?: boolean;
    place?: number;
    drafting?: boolean;
    run?: ResearchRun;
    step?: string;
    since?: string;
    reading?: string;
  },
): Heard {
  const runs = { ...h.live };
  // The run stays through its drafts, its last step, until it ends.
  if (r.run && !r.done) runs[r.story] = { run: r.run, step: r.step ?? "", since: r.since ?? "", reading: r.reading ?? "" };
  else delete runs[r.story];
  const live = Object.keys(runs).length > 0 ? runs : undefined;
  const ours = pressed.includes(r.story);
  const line = { ...h.places };
  if (r.fraction < 0 && !r.done && (r.place ?? 0) > 0) line[r.story] = r.place!;
  else delete line[r.story];
  const places = Object.keys(line).length > 0 ? line : undefined;
  const others = (h.drafting ?? []).filter((s) => s !== r.story);
  const writing = r.drafting && !r.done ? [...others, r.story] : others;
  const drafting = writing.length > 0 ? writing : undefined;
  if (r.done) {
    if (!h.started.includes(r.story)) return h.places?.[r.story] || h.drafting?.includes(r.story) || h.live?.[r.story] ? { ...h, places, drafting, live } : h;
    const done = { ...h.done };
    if (!ours) delete done[r.story];
    return { started: h.started.filter((s) => s !== r.story), done, places, drafting, live };
  }
  const started = ours || h.started.includes(r.story) ? h.started : [...h.started, r.story];
  return { started, done: { ...h.done, [r.story]: Math.max(h.done[r.story] ?? -1, Math.min(1, r.fraction)) }, places, drafting, live };
}
