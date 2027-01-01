// The tab Runs of Performance, as the user picked it on 29 December 2026 over a day
// drawn and a day told: the kinds of work, a bar for each run of the one picked, and
// of the run picked what happened in words and what its time went into beside what
// that usually is. A list of steps and a table of numbers told them nothing: "I'm not
// sure what I'm looking at here". The numbers are of internal/timings/parts.go. See
// components/TimedRuns.svelte.

import type { LostSource, PerformancePage, TimedCause, TimedPart, TimedRunRow } from "./api";
import { at, counted, dayOf, named, seconds, sourceNamed } from "./performance";

// The kinds in the order of the list, the ones the user presses first, and what one of
// them is of. Every run the app times is here, which cmd/ethertimes-app holds. What a
// build of before timed and none does any more is not on the list: "it also says memory
// failed. What does that mean?", as the user asked of one, 29 December 2026.
const kinds: [key: string, label: string, of: string][] = [
  ["collect", "Collect", "from the press to its end"],
  ["research", "Research", "a story"],
  ["write", "Write", "a story"],
  ["polish", "Polish", "a card"],
  ["batch", "Find after Collect", "a batch"],
  ["find sources", "Find", "a press"],
  ["dictate", "Dictate", "from Stop to the words"],
  ["open the app", "Open the app", "until Today is on the screen"],
  ["check the user's words", "Check your words", "a card you typed in"],
  ["mark the answers", "Mark the answers", "opening Memory"],
  ["follow a story's light", "Follow a story's light", "a story picked on Light of Memory"],
  ["work on the stories", "Work on the stories", "a Collect carried on, or asked for by what you did on Today"],
  ["load the language model", "Load the language model", "a start of the program that runs it"],
  ["load the speech model", "Load the speech model", "a start of it"],
  ["publish", "Publish", "a press, or one of Send a test"],
  ["post the brief", "Post the brief", "a brief, on the social networks"],
  ["ask", "Ask the language model", "an ask outside of any other work"],
  ["laboratory", "Laboratory", "a press of Start there"],
];

export const kindNamed = (key: string): string => kinds.find(([k]) => k === key)?.[1] ?? named(key);

export interface KindRow {
  key: string;
  label: string;
  runs: number;
  usual: string;
  // What the dot beside it says, "" for none: the last one failed, or took far
  // longer than is usual.
  look: string;
}

// open is the kind of the run opened, which is there whatever it is.
export function kindRows(p: PerformancePage, open = ""): KindRow[] {
  const place = (key: string) => (kinds.findIndex(([k]) => k === key) + 1 || kinds.length + 1);
  return p.kinds
    .filter((k) => k.key === open || place(k.key) <= kinds.length)
    .map((k) => {
      const runs = p.runs.filter((r) => r.kind === k.key);
      return { key: k.key, label: kindNamed(k.key), runs: runs.length, usual: k.usual ? `usually ${seconds(k.usual)}` : "no usual time yet", look: runs.some((r) => r.stuck) ? "it failed, and none has gone through since" : runs.find((r) => r.end === "done")?.far ? "the last one took far longer" : "" };
    })
    .sort((a, b) => place(a.key) - place(b.key) || a.label.localeCompare(b.label));
}

// The most bars there is room for.
const drawn = 200;

export interface RunBars {
  head: string;
  of: string;
  // The oldest first, each a share of the longest. One not done to its end is hollow,
  // and one that failed with none gone through since is to be looked at too.
  bars: { key: string; share: number; far: boolean; ended: boolean; stuck: boolean; says: string }[];
  // The time that is usual, as a share of the longest, 0 for none.
  usual: number;
  from: string;
  to: string;
}

// open is the run opened, which is always among them.
export function runBars(p: PerformancePage, kind: string, days: string, open = ""): RunBars {
  const all = p.runs.filter((r) => r.kind === kind);
  const first = Math.max(0, all.findIndex((r) => r.key === open) - drawn + 1);
  const shown = all.slice(first, first + drawn).reverse();
  const usual = p.kinds.find((k) => k.key === kind)?.usual ?? 0;
  const top = Math.max(1, ...shown.map((r) => r.took));
  const label = kindNamed(kind);
  return {
    head: all.length > drawn ? `${label}, ${first ? "" : "the last "}${drawn} of ${all.length}` : `${label}, the last ${days} days`,
    of: `how long each took, ${kinds.find(([k]) => k === kind)?.[2] ?? "a run"}`,
    bars: shown.map((r) => ({ key: r.key, share: r.took / top, far: r.far, ended: r.end === "done" || r.end === "running", stuck: r.stuck, says: `${at(r.began)}, ${r.end === "done" ? "" : `${ended[r.end]} after `}${seconds(r.took)}` })),
    usual: usual <= top ? usual / top : 0,
    from: shown.length ? dayOf(shown[0].began) : "",
    to: shown.length ? dayOf(shown[shown.length - 1].began) : "",
  };
}

const ended: Record<TimedRunRow["end"], string> = { done: "", failed: "failed", stopped: "stopped", running: "running", cut: "cut off" };

// What a part that took longer works on, one and many.
const works: Record<string, [done: string, one: string, many: string]> = {
  "judging the stories": ["Judged", "story", "stories"],
  "reading the sources": ["Read", "source", "sources"],
  "reading pages": ["Read", "page", "pages"],
};

// A time so short is none a person would count.
const none = 100;

// Why a run took longer, a sentence a part: how many more there were of what it works
// on, or how much longer each took.
export function whySaid(why: TimedCause[], behind = ""): string {
  return why
    .map((c) => {
      const w = works[c.part];
      if (c.of && w) return `${w[0]} ${counted(c.of, w[1], w[2])}, usually ${c.usual_of}`;
      const waited = c.part === "waiting for the language model";
      return `${waited ? `Waiting for the language model${behindSaid(behind)}` : named(c.part)} took ${seconds(c.ms)}, usually ${c.usual < none ? "nothing" : seconds(c.usual)}`;
    })
    .join(". ");
}

const behindSaid = (behind: string): string => (behind ? ` behind ${behind.split(" and ").map(kindNamed).join(" and ")}` : "");

const usually = (took: number, usual: number): string => {
  const by = Math.round((100 * (took - usual)) / usual);
  return Math.abs(by) < 10 ? "about as long as usual" : `${Math.abs(by).toLocaleString("en-US")} % ${by > 0 ? "longer" : "shorter"} than usual`;
};

// What happened in a run, in sentences: how long it took against usual, what it did, why
// it took longer, and what the app got over by itself. What went wrong and has gone
// through since says so, since there is nothing to do about it. stuck is one that
// failed with none after it that went through, which the user may report.
export function runSaid(r: TimedRunRow, p: PerformancePage): { words: string; stuck: boolean } {
  const usual = p.kinds.find((k) => k.key === r.kind)?.usual ?? 0;
  const says: string[] = [];
  const took = seconds(r.took);
  const later = p.runs.find((x) => x.kind === r.kind && x.began > r.began && x.end === "done");
  switch (r.end) {
    case "running":
      says.push("It is running.");
      break;
    case "stopped":
      says.push(`Stopped after ${took}.`);
      break;
    case "cut":
      says.push(`The app was closed ${took} into it, so it never came to its end.`);
      break;
    case "failed":
      says.push(`It failed after ${took}. ${later ? `The one of ${at(later.began)} went through.` : "None has gone through since."}`);
      break;
    default:
      says.push(usual ? `${took}, ${usually(r.took, usual)}.` : `${took}.`);
  }
  // What it did, with how many there usually are where that is why.
  const did = (part: string, does: string, n: number, turns = 0): string[] => {
    const [, one, many] = works[part];
    const more = r.why.find((c) => c.part === part && c.of > 0);
    return n ? [`${does} ${counted(n, one, many)}${turns ? ` in ${counted(turns, "turn")}` : ""}${more ? `, usually ${more.usual_of}` : ""}`] : [];
  };
  const all = [...did("reading the sources", "read", r.sources), ...did("judging the stories", "judged", r.judged), ...did("reading pages", "read", r.pages, r.turns)];
  if (all.length > 0) says.push(`It ${all.join(" and ")}.`);
  if (r.updated) says.push("It was the first start after an update.");
  if (r.before && usual) says.push("The story was researched before, and usual is for a first time.");
  const why = r.why.filter((c) => !c.of);
  if (why.length > 0) says.push(`${whySaid(why, r.behind)}.`);
  // Behind is said of a long wait alone, see slotFrom in internal/timings.
  const waited = r.parts.find((x) => x.name === "waiting for the language model")?.ms ?? 0;
  if (r.behind && waited > 0 && !r.why.some((c) => c.part === "waiting for the language model")) says.push(`It waited ${seconds(waited)} for the language model${behindSaid(r.behind)}.`);
  if (r.held) says.push(`${sourceNamed(p.sources, r.held)} kept it waiting ${seconds(r.held_ms)} after the others were read.`);
  if (r.again) says.push(`${r.again === 1 ? "One answer" : counted(r.again, "answer")} of the language model did not fit and ${r.again === 1 ? "was" : "were"} asked for again, which cost ${seconds(r.again_ms)}.`);
  return { words: says.join(" "), stuck: r.stuck };
}

// What fails now, for Overview: the newest of the kinds whose last runs failed with none
// gone through since, and which others there are. One the app got over is told on Runs
// alone.
export function failedSaid(p: PerformancePage): { run: string; head: string; more: string } | undefined {
  const stuck = p.runs.filter((r) => r.stuck && kinds.some(([k]) => k === r.kind));
  const [r] = stuck;
  if (!r) return undefined;
  const times = stuck.filter((x) => x.kind === r.kind).length;
  const others = [...new Set(stuck.map((x) => x.kind))].filter((k) => k !== r.kind).map(kindNamed);
  const says = [times > 1 ? `The last ${times} failed, and none has gone through since.` : "None has gone through since."];
  if (others.length > 0) says.push(`So did ${others.join(" and ")}.`);
  return { run: r.key, head: `${kindNamed(r.kind)} failed on ${at(r.began)}`, more: says.join(" ") };
}

export interface PartRow {
  name: string;
  ms: number;
  usual: number;
  // Shares of the longest of all.
  share: number;
  usually: number;
  waits: boolean;
}

const rest = "everything else";
// A part under one part in seen of the whole, of this run and usually, is not seen, and
// counts to everything else.
const seen = 100;

// What the time of a run went into beside what is usual, in the order of what is usual,
// so the rows stay where they are from run to run. None for a run nobody split.
export function partRows(r: TimedRunRow, p: PerformancePage): PartRow[] {
  const usual = p.kinds.find((k) => k.key === r.kind)?.parts ?? [];
  const of = (parts: TimedPart[], name: string) => parts.find((x) => x.name === name)?.ms ?? 0;
  const names = [...new Set([...usual, ...r.parts].map((x) => x.name))].filter((n) => n !== rest);
  const least = Math.max(r.ms, ...usual.map((x) => x.ms)) / seen;
  const rows = names.map((name) => ({ name, ms: of(r.parts, name), usual: of(usual, name) }));
  const shown = rows.filter((x) => Math.max(x.ms, x.usual) >= least);
  if (shown.length === 0) return [];
  const small = rows.filter((x) => !shown.includes(x));
  const sum = (key: "ms" | "usual", parts: TimedPart[]) => of(parts, rest) + small.reduce((n, x) => n + x[key], 0);
  const last = { name: rest, ms: sum("ms", r.parts), usual: sum("usual", usual) };
  if (Math.max(last.ms, last.usual) >= least) shown.push(last);
  const top = Math.max(1, ...shown.flatMap((x) => [x.ms, x.usual]));
  return shown.map((x) => ({ ...x, name: named(x.name), share: x.ms / top, usually: x.usual / top, waits: x.name.startsWith("waiting") }));
}

// What a source no Collect could read for days says of itself: since when, how often it was
// tried, what it failed with, and what it costs the Collects of the days shown. more is how many others there are.
export function lostSaid(l: LostSource, p: PerformancePage, more: number): { head: string; more: string } {
  const collects = p.runs.filter((r) => r.kind === "collect");
  const held = collects.filter((r) => r.held === l.id);
  const says = [`${l.read ? `${counted(l.times, "Collect")} in a row could not read it. ` : ""}The app goes on trying.`];
  if (held.length > 0) says.push(`It held up ${held.length} of your last ${counted(collects.length, "Collect")}, ${held.length > 1 ? "up to " : ""}${seconds(Math.max(...held.map((r) => r.held_ms)))}.`);
  if (more > 0) says.push(`${more === 1 ? "One more source is" : `${more} more sources are`} like it.`);
  return { head: l.read ? `${l.name} was last read on ${dayOf(l.read)}` : `The last ${counted(l.times, "Collect")} could not read ${l.name}`, more: says.join(" ") };
}
