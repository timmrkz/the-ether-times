// The tab Builds of Performance: every run of one part of the app in a row,
// with the levels its time stayed on and the builds it moved with, and the
// table of what each took before and after. Which times moved is worked out
// in internal/timings/builds.go, and here they get their words and places.
// See components/BuildTimes.svelte.

import type { BuildChange, BuildPart } from "./api";
import { at as moment, dayOf, inSeconds, partNamed, partOf, seconds } from "./performance";
import type { Column } from "./table";
import { channelName } from "./updates.svelte";

// A build by its version as Updates and the sidebar name it, PR #174, with
// its commit, and Branch main for one of main. A build made by make has neither.
export function buildSaid(version: string): { name: string; commit: string } {
  const [, tag, commit] = /^[\d.]+-(main|pr\d+)\.([0-9a-f]+)$/.exec(version) ?? [];
  if (!tag) return { name: version.endsWith("-local") ? "Made with make" : version || "Not known", commit: "" };
  return { name: channelName(tag.replace(/^pr/, "pr-")), commit };
}

const whole = (b: string): string => Object.values(buildSaid(b)).filter(Boolean).join(" ");

// The build a time moved with and the one before, with their commits only
// where both are of one pull request or of main: PR #427 after PR #424, and
// PR #440 4bc29d2 after d853301.
export function buildsSaid(c: BuildChange): { name: string; commit: string; after: string } {
  const [is, was] = [buildSaid(c.build), buildSaid(c.from)];
  if (is.name !== was.name) return { name: is.name, commit: "", after: was.name };
  return { name: is.name, commit: is.commit, after: was.commit || was.name };
}

const shareOf = (before: number, after: number): string => {
  const by = before ? Math.round((100 * (after - before)) / before) : 0;
  return by === 0 ? "0 % slower" : `${Math.abs(by).toLocaleString("en-US")} % ${by > 0 ? "slower" : "faster"}`;
};

// How much faster or slower, beside how far nine in ten of the runs before
// lie from their middle, so a change that is only that can be told: 42 %
// faster, ± 8 %.
export const changeSaid = (c: BuildChange): string => `${shareOf(c.before, c.after)}, ± ${Math.round(c.spread)} %`;

export const runsSaid = (c: BuildChange): string => `${c.runs_before} and ${c.runs_after}`;

export const columns: Column<BuildChange>[] = [
  { key: "part", label: "Part", share: 22, least: 14, words: (c) => partNamed(c.key) },
  { key: "build", label: "Build", share: 24, least: 18, words: (c) => (c.from === c.build ? "" : `${whole(c.build)} after ${whole(c.from)}`) },
  { key: "at", label: "From", share: 13, fit: true, amount: (c) => (c.moved ? c.at : null) },
  { key: "before", label: "Before, s", share: 9, fit: true, n: true, amount: (c) => c.before },
  { key: "after", label: "After, s", share: 9, fit: true, n: true, amount: (c) => c.after },
  { key: "change", label: "Change", share: 17, fit: true, n: true, amount: (c) => c.after / (c.before || 1) },
  { key: "runs", label: "Runs", share: 10, fit: true, n: true, amount: (c) => c.runs_after },
];
export const before = (c: BuildChange): string => inSeconds(c.before);
export const after = (c: BuildChange): string => inSeconds(c.after);
// When it moved. How the newest build does so far has no moment, so it
// stands under every move, whichever way the column is sorted.
export const from = (c: BuildChange): string => (c.moved ? moment(c.at) : "Newest so far");

// The heights a line is drawn at, in ms, and the top of the drawing.
export function heights(most: number): { top: number; lines: number[] } {
  let step = 10;
  for (const by = [2, 2.5, 2]; most / step > 5; by.push(by.shift()!)) step *= by[0];
  const top = Math.max(1, Math.ceil(most / step)) * step;
  return { top, lines: Array.from({ length: Math.round(top / step) }, (_, i) => (i + 1) * step) };
}

// A run is drawn at the top edge from so many times the highest level on,
// or one Collect held up for minutes would press all others flat.
const beyondFrom = 3;
// As many runs have room for their time over them.
const numbered = 16;
// How wide the name of a build beside its line may be, as a share of the
// drawing, and how near the right end it stands on the line's left.
const nameWide = 0.16;

// What one of the times is of, a story, but for reading the sources, whose
// runs say how many they read.
const each = (key: string): string => (key === "read" ? "" : ` ${partOf({ of: 0 }, key)}`);

export interface BuildDrawing {
  dots: { run: string; share: number; beyond: boolean; far: boolean; number: string; says: string }[];
  // Each level from the first of its runs to after its last, as shares of
  // the width.
  levels: { from: number; to: number; share: number }[];
  // Where the time moved, with the build that came in there, on a row of its
  // own where names would lie over each other.
  moves: { at: number; name: string; left: boolean; row: number }[];
  heights: { at: number; says: string }[];
  days: { at: number; says: string }[];
}

export function buildDrawing(p: BuildPart): BuildDrawing {
  const n = p.points.length;
  const highest = Math.max(...p.levels.map((l) => l.usual)) * beyondFrom;
  const { top, lines } = heights(Math.min(Math.max(...p.points.map((x) => x.value)), highest));
  const moves: BuildDrawing["moves"] = [];
  for (const { first } of p.levels.slice(1)) {
    const [was, is] = [p.points[first - 1], p.points[first]];
    const at = first / n;
    const left = at > 1 - nameWide;
    const near = moves.findLast((m) => at - m.at < (left || m.left ? 2 : 1) * nameWide);
    moves.push({ at, name: was?.build === is.build ? "No new build" : buildSaid(is.build ?? "").name, left, row: near ? (near.row + 1) % 3 : 0 });
  }
  const days: BuildDrawing["days"] = [];
  p.points.forEach((x, i) => {
    const says = dayOf(x.at);
    if (i > 0 && says === dayOf(p.points[i - 1].at)) return;
    if (days.length === 0 || i / n - days[days.length - 1].at >= 0.08) days.push({ at: i / n, says });
  });
  return {
    dots: p.points.map((x) => ({
      run: x.run,
      share: Math.min(1, x.value / top),
      beyond: x.value > top,
      far: x.far,
      number: n > numbered ? "" : inSeconds(x.value, x.value < 9995 ? 2 : 1),
      says: `${moment(x.at)}, ${whole(x.build ?? "")}: ${seconds(x.value)}${each(p.key) || `, ${partOf(x, p.key)}`}`,
    })),
    levels: p.levels.map((l, i) => ({ from: l.first / n, to: (p.levels[i + 1]?.first ?? n) / n, share: Math.min(1, l.usual / top) })),
    moves,
    heights: lines.map((ms) => ({ at: ms / top, says: `${(ms / 1000).toLocaleString("en-US")} s` })),
    days,
  };
}

// As many runs a part has before a step can be found, twice movedRuns in
// builds.go.
const stepFrom = 10;

// What the line over the drawing says while the pointer is on no run: the
// time a run usually takes now, and since when. That no step was found is
// not that there is none, and with too few runs nothing can be said of it.
export function partSays(p: BuildPart): string {
  const now = p.levels[p.levels.length - 1];
  const time = `${seconds(now.usual)}${each(p.key)}`;
  if (p.runs < stepFrom) return p.runs < 2 ? `${time} in the one run so far. A step shows from ${stepFrom} runs on` : `${time} in the middle of ${p.runs} runs. A step shows from ${stepFrom} on`;
  const usually = `Usually ${time}`;
  if (p.levels.length < 2) return `${usually}, no step found in these days`;
  return `${usually} since ${moment(p.points[now.first].at)}, ${shareOf(p.levels[p.levels.length - 2].usual, now.usual)} than before`;
}
