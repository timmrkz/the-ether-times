// How the Performance page says what internal/timings worked out: the card
// of each part of the app, the lines of what stands out, the runs and the
// steps, as the user asked for a page inside the app that says at a glance how
// it is doing, 25 December 2026. How one run is drawn step by step is
// lib/timeline.ts. See screens/Performance.svelte.

import type { Measure, MeasurePoint, Outlier, PerformancePage, StepSum, TimedRunRow } from "./api";
import type { Column } from "./table";

export type PerformanceTab = "overview" | "briefs" | "runs" | "steps" | "model" | "mac" | "builds";
export const tabs: [PerformanceTab, string][] = [
  ["overview", "Overview"],
  ["briefs", "Briefs"],
  ["runs", "Runs"],
  ["steps", "Steps"],
  ["model", "Model"],
  ["mac", "Mac"],
  ["builds", "Builds"],
];

// The days the page looks at, by the words of its list.
export const periods = [
  { value: "7", label: "Last 7 days" },
  { value: "30", label: "Last 30 days" },
];

const grouped = (n: number, digits: number) => n.toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });

// A time in seconds, always, so any two can be compared: 0.41 s, 6.41 s,
// 24.0 s, 1,045 s.
export function seconds(ms: number): string {
  const s = ms / 1000;
  return `${grouped(s, s < 9.995 ? 2 : s < 99.95 ? 1 : 0)} s`;
}

// The same in a column of its own, whose head says the unit, every number
// of a column with the same decimals.
export const inSeconds = (ms: number, digits = 2): string => grouped(ms / 1000, digits);

const moment = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const date = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short" });

// Memory, always in MB, as the log and a report say it, 1,134 MB.
export const megabytes = (mb: number): string => `${grouped(mb, 0)} MB`;

// A share of one core of the processor, 0.4 %, 28 %.
export const perCore = (percent: number): string => `${grouped(percent, percent < 9.95 ? 1 : 0)} %`;

// When something was, 24 Dec 17:43.
export const at = (ms: number): string => moment.format(ms).replace(",", "");

// The day of a moment, 24 Dec.
export const dayOf = (ms: number): string => date.format(ms);

// The name of a step or a run, which the app writes in small letters. An
// ask is of the language model, which the lines above it say in the log.
export const named = (name: string): string => (name === "ask" ? "Ask the language model" : name.charAt(0).toUpperCase() + name.slice(1));

// What a source is called, or that it is gone.
export const sourceNamed = (names: Record<string, string>, id: number): string => names[id] || "A source since removed";

// Each measure: what its card is called, what one of its numbers is of,
// and the words for a higher and a lower one.
const words: Record<string, { label: string; of: (p: Pick<MeasurePoint, "of">) => string; up: string; down: string }> = {
  read: { label: "Reading the sources", of: (p) => counted(p.of, "source"), up: "slower", down: "faster" },
  group: { label: "Grouping", of: () => "a Collect", up: "slower", down: "faster" },
  judge: { label: "Judging", of: () => "a story", up: "slower", down: "faster" },
  find: { label: "Find sources", of: () => "a press", up: "slower", down: "faster" },
  batch: { label: "Find sources after Collect", of: () => "a batch", up: "slower", down: "faster" },
  research: { label: "Research", of: () => "a story", up: "slower", down: "faster" },
  line: { label: "Waiting in line", of: () => "a story", up: "longer", down: "shorter" },
  write: { label: "Write", of: () => "a story", up: "slower", down: "faster" },
  polish: { label: "Polish", of: () => "a card", up: "slower", down: "faster" },
  dictate: { label: "Dictate", of: () => "from Stop to the words", up: "slower", down: "faster" },
  speed: { label: "Language model", of: () => "tokens a second", up: "faster", down: "slower" },
  slot: { label: "Waiting for the model", of: () => "of the time of its asks", up: "more", down: "less" },
  kept: { label: "Prompts read before", of: () => "of every prompt", up: "more", down: "less" },
  load: { label: "Loading the model", of: () => "a start of it", up: "slower", down: "faster" },
  memory: { label: "Memory", of: () => "the most of a day", up: "more", down: "less" },
  rest: { label: "Processor at rest", of: () => "of a core", up: "more", down: "less" },
};

// What a part of the app is called, and what one of its times is of.
export const partNamed = (key: string): string => words[key].label;
export const partOf = (p: Pick<MeasurePoint, "of">, key: string): string => words[key].of(p);

// The measures of the language model that are told on Model. The first three
// are on Overview too, and loading it is not, since that is seldom.
export const ofTheModel = ["speed", "slot", "kept", "load"];

// Those of the Mac, which are told on Mac as well as on Overview.
export const ofTheMac = ["memory", "rest"];

// A number of a measure, in its unit.
export function valued(m: Measure, value: number): string {
  if (m.unit === "ms") return seconds(value);
  if (m.unit === "mb") return megabytes(value);
  if (m.key === "rest") return perCore(value);
  return m.unit === "percent" ? `${Math.round(value)} %` : grouped(value, 0);
}

// The same, as short as a bar is wide.
function short(m: Measure, value: number): string {
  if (m.unit === "mb") return grouped(value, 0);
  if (m.unit !== "ms") return valued(m, value).replace(" ", "");
  const s = value / 1000;
  return s < 0.995 ? grouped(s, 1) : s < 9.95 ? grouped(s, 1) : grouped(s, 0);
}

// How far a value is from what is usual, 12 % slower, "" before there is
// anything usual. A share of a share says little, so one is told apart by
// its points.
export function change(m: Measure, value: number): string {
  if (!m.usual) return "";
  if (m.unit === "percent") {
    const by = Math.round(value) - Math.round(m.usual);
    return by === 0 ? "as usual" : `${Math.abs(by)} ${Math.abs(by) === 1 ? "point" : "points"} ${by > 0 ? words[m.key].up : words[m.key].down}`;
  }
  const by = Math.round((100 * (value - m.usual)) / m.usual);
  return by === 0 ? "as usual" : `${grouped(Math.abs(by), 0)} % ${by > 0 ? words[m.key].up : words[m.key].down}`;
}

// A card of the page: what it is of, the value of the point shown, how
// far that is from what is usual, and a bar for each point.
export interface Card {
  key: string;
  label: string;
  value: string;
  sub: string;
  change: string;
  far: boolean;
  bars: { run: string; share: number; says: string; label: string; far: boolean }[];
}

// As many bars have room for their number over them.
const numbered = 8;

// The card of a measure with point at shown, the last while that is none
// of them.
export function card(m: Measure, shown: number): Card {
  const { label, of } = words[m.key];
  const i = shown >= 0 && shown < m.points.length ? shown : m.points.length - 1;
  const p = m.points[i];
  if (!p) return { key: m.key, label, value: "None yet", sub: "", change: "", far: false, bars: [] };
  const top = Math.max(...m.points.map((x) => x.value)) || 1;
  const when = (x: MeasurePoint) => (m.daily ? date.format(x.at) : at(x.at));
  return {
    key: m.key,
    label,
    value: valued(m, p.value),
    // The last point says what is usual, and another when it was.
    sub: `${of(p)}, ${i < m.points.length - 1 ? when(p) : m.usual ? `usually ${valued(m, m.usual)}` : when(p)}`,
    change: change(m, p.value),
    far: p.far,
    bars: m.points.map((x) => ({
      run: x.run,
      share: x.value / top,
      says: m.points.length > numbered ? "" : short(m, x.value),
      label: `${label}, ${when(x)}: ${valued(m, x.value)}`,
      far: x.far,
    })),
  };
}

// One thing that stands out, as its line says it: what, how much, when or
// how often, and where a click on it goes.
export interface OutLine {
  what: string;
  amount: string;
  when: string;
  to: OpenAt;
}

// Where a link of the page goes: a run, a step, or a start of the app.
export type OpenAt = { tab: "runs"; run: string } | { tab: "steps"; step: string } | { tab: "mac"; day: string };

const counted = (n: number, one: string, many = `${one}s`): string => `${grouped(n, 0)} ${n === 1 ? one : many}`;

export function outLine(o: Outlier, p: PerformancePage): OutLine {
  const run = { tab: "runs", run: o.run } as const;
  const when = o.times > 1 ? `${o.times} times, the longest ${at(o.at)}` : at(o.at);
  const often = o.times > 1 ? `${o.times} times, the last ${at(o.at)}` : at(o.at);
  switch (o.kind) {
    case "failed":
      return { what: `${named(o.name)} failed`, amount: "", when: often, to: run };
    case "cut":
      return { what: `${named(o.name)} was cut off as the app closed`, amount: "", when: often, to: run };
    case "held":
      return { what: `${sourceNamed(p.sources, o.source)} held up ${o.times > 1 ? `${o.times} Collects` : "a Collect"}`, amount: `${seconds(o.ms)} of ${seconds(o.of)}`, when: at(o.at), to: run };
    case "slowest":
      return { what: `${sourceNamed(p.sources, o.source)} is the slowest source of most Collects`, amount: `up to ${seconds(o.ms)}`, when: `${o.times} of ${o.of} Collects`, to: { tab: "steps", step: "read a source" } };
    case "line":
      return { what: o.times > 1 ? `${o.times} stories waited behind others for longer than they were worked on` : "A story waited behind others for longer than it was worked on", amount: `${seconds(o.ms)} of ${seconds(o.of)}`, when: at(o.at), to: run };
    case "slot":
      return { what: `${o.times > 1 ? `${o.times} asks` : "An ask"} of the language model waited${o.name ? ` behind ${o.name.split(" and ").map(named).join(" and ")}` : ""}`, amount: seconds(o.ms), when: at(o.at), to: run };
    case "far":
      return { what: `${words[o.name].label} took far longer than usual`, amount: `${seconds(o.ms)}, usually ${seconds(o.usual)}`, when, to: run };
    case "keeps":
      return { what: `${named(o.name)} leaves memory behind until the app closes`, amount: `${o.times > 1 ? "up to " : ""}${megabytes(o.mb)}`, when: `in ${o.times} starts of the app`, to: { tab: "mac", day: dayOf(o.at) } };
  }
}

// What a run was of, the second line of its row: the story, what a Collect
// read and judged, or nothing.
export function runOf(r: TimedRunRow, stories: Record<string, string>): string {
  if (r.story) return stories[r.story] ?? "";
  const parts = [r.sources ? counted(r.sources, "source") : "", r.judged ? `${counted(r.judged, "story", "stories")} judged` : ""];
  return parts.filter(Boolean).join(", ");
}

// How a run ended, "" for one that is done.
export const endings: Record<TimedRunRow["end"], string> = { done: "", failed: "Failed", stopped: "Stopped", running: "Running", cut: "Cut off" };

export function shownRuns(p: PerformancePage, typed: string): TimedRunRow[] {
  const want = typed.trim().toLowerCase().split(/\s+/);
  return p.runs.filter((r) => {
    const says = `${r.name} ${at(r.began)} ${runOf(r, p.stories)} ${endings[r.end]}`.toLowerCase();
    return want.every((w) => says.includes(w));
  });
}

// What a run's time was spent on, each part of it, none left out that took
// any: the language model, waiting while the model did nothing for it, and
// everything else.
export function spent(r: TimedRunRow): { key: "model" | "waited" | "rest"; label: string; ms: number }[] {
  const rest = Math.max(0, r.ms - r.model - r.waited);
  return [
    { key: "model" as const, label: "Language model", ms: r.model },
    { key: "waited" as const, label: "Waiting", ms: r.waited },
    { key: "rest" as const, label: "Everything else", ms: rest },
  ].filter((x) => x.ms > 0);
}

// The rows of Steps: every step, or the parts of the one opened.
export function stepRows(p: PerformancePage, open: string, typed: string): StepSum[] {
  const all = open ? (p.steps.find((s) => s.name === open)?.parts ?? []) : p.steps;
  const want = typed.trim().toLowerCase();
  return all.filter((s) => stepNamed(s, p.sources).toLowerCase().includes(want));
}
export const stepNamed = (s: StepSum, sources: Record<string, string>): string => (s.source ? sourceNamed(sources, s.source) : named(s.name));

export const stepColumns = (sources: Record<string, string>): Column<StepSum>[] => [
  { key: "name", label: "Step", share: 34, least: 14, words: (s) => stepNamed(s, sources) },
  { key: "times", label: "Times", share: 9, fit: true, n: true, amount: (s) => s.times },
  { key: "usual", label: "Usually, s", share: 11, fit: true, n: true, amount: (s) => s.usual },
  { key: "high", label: "1 in 10 over, s", share: 13, fit: true, n: true, amount: (s) => s.high },
  { key: "most", label: "Longest, s", share: 11, fit: true, n: true, amount: (s) => s.most },
  { key: "all", label: "Altogether, s", share: 13, fit: true, n: true, amount: (s) => s.all },
  { key: "failed", label: "Failed", share: 9, fit: true, n: true, amount: (s) => s.failed || null },
];

// Rows of bars, the longest first, each with its share of them all, and
// what the one with no name is called.
export function shares(of: StepSum[], unnamed: string): { name: string; ms: number; times: number; part: number; bar: number }[] {
  const all = of.reduce((n, s) => n + s.all, 0) || 1;
  const top = of[0]?.all || 1;
  return of.filter((s) => s.all > 0).map((s) => ({ name: s.name ? named(s.name) : unnamed, ms: s.all, times: s.times, part: Math.round((100 * s.all) / all), bar: s.all / top }));
}
