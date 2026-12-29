// How the Performance page says what internal/timings worked out: the card
// of each part of the app and what the language model did, as the user asked for
// a page inside the app that says at a glance how it is doing, 25 December 2026.
// How a run is told is lib/timedruns.ts. See screens/Performance.svelte.

import type { Measure, MeasurePoint, ModelSum } from "./api";

export type PerformanceTab = "overview" | "memory" | "briefs" | "runs" | "model" | "mac" | "builds";
export const tabs: [PerformanceTab, string][] = [
  ["overview", "Overview"],
  ["memory", "Memory"],
  ["briefs", "Briefs"],
  ["runs", "Runs"],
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

// The name of a run, a part of one or an ask, which the app writes in small letters. An
// ask is of the language model, which the lines above it say in the log, Find is
// what its button is called, and the user is called you on the screen.
const called: Record<string, string> = { ask: "Ask the language model", "find sources": "Find", "check the user's words": "Check your words" };
export const named = (name: string): string => called[name] ?? name.charAt(0).toUpperCase() + name.slice(1);

// What a source is called, or that it is gone.
export const sourceNamed = (names: Record<string, string>, id: number): string => names[id] || "A source since removed";

// Each measure: what its card is called, what one of its numbers is of,
// and the words for a higher and a lower one.
const words: Record<string, { label: string; of: (p: Pick<MeasurePoint, "of">) => string; up: string; down: string }> = {
  collect: { label: "Collect", of: () => "from the press to its end", up: "slower", down: "faster" },
  read: { label: "Reading the sources", of: (p) => counted(p.of, "source"), up: "slower", down: "faster" },
  group: { label: "Grouping", of: () => "a Collect", up: "slower", down: "faster" },
  judge: { label: "Judging", of: () => "a story", up: "slower", down: "faster" },
  find: { label: "Find", of: () => "a press", up: "slower", down: "faster" },
  batch: { label: "Find after Collect", of: () => "a batch", up: "slower", down: "faster" },
  research: { label: "Research", of: () => "a story", up: "slower", down: "faster" },
  write: { label: "Write", of: () => "a story", up: "slower", down: "faster" },
  polish: { label: "Polish", of: () => "a card", up: "slower", down: "faster" },
  dictate: { label: "Dictate", of: () => "from Stop to the words", up: "slower", down: "faster" },
  window: { label: "Open the app", of: () => "until Today is on the screen", up: "slower", down: "faster" },
  speed: { label: "Language model", of: () => "tokens a second", up: "faster", down: "slower" },
  slot: { label: "Waiting for the model", of: () => "of the time of its asks", up: "more", down: "less" },
  kept: { label: "Prompts read before", of: () => "of every prompt", up: "more", down: "less" },
  load: { label: "Load the language model", of: () => "a start of it", up: "slower", down: "faster" },
  memory: { label: "Memory", of: () => "the most of a day", up: "more", down: "less" },
  rest: { label: "Processor at rest", of: () => "of a core", up: "more", down: "less" },
};

// What a part of the app is called, and what one of its times is of.
export const partNamed = (key: string): string => words[key].label;
export const partOf = (p: Pick<MeasurePoint, "of">, key: string): string => words[key].of(p);

// What the user waits for, on Overview, in the order of its tiles. The rest is told
// on the tab it is of. The last ones give their place to what needs the user, see
// inPlace.
export const onOverview = ["collect", "research", "dictate", "batch", "speed", "window"];

// Those left beside so many tiles of what needs the user, so there are eight at most.
export const beside = (needs: number): string[] => onOverview.filter((key) => !["batch", "speed"].slice(0, needs).includes(key));

// The measures of the language model that are told on Model.
export const ofTheModel = ["speed", "slot", "kept", "load"];

// Those of the Mac, which are told on Mac.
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
// of them. why is what a point took longer for, "" where nothing is to say.
export function card(m: Measure, shown: number, why: (p: MeasurePoint) => string = () => ""): Card {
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
    sub: why(p) || `${of(p)}, ${i < m.points.length - 1 ? when(p) : m.usual ? `usually ${valued(m, m.usual)}` : when(p)}`,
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

// Where a link of the page goes: a run, or a start of the app.
export type OpenAt = { tab: "runs"; run: string } | { tab: "mac"; day: string };

export const counted = (n: number, one: string, many = `${one}s`): string => `${grouped(n, 0)} ${n === 1 ? one : many}`;

// Rows of bars, the longest first, each with its share of them all, and
// what the one with no name is called.
export function shares(of: ModelSum[], unnamed: string): { name: string; ms: number; times: number; part: number; bar: number }[] {
  const all = of.reduce((n, s) => n + s.all, 0) || 1;
  const top = of[0]?.all || 1;
  return of.filter((s) => s.all > 0).map((s) => ({ name: s.name ? named(s.name) : unnamed, ms: s.all, times: s.times, part: Math.round((100 * s.all) / all), bar: s.all / top }));
}
