// The drawing of one start of the app on the tab Mac of Performance: what
// it held of the Mac's memory from each reading to the next, the runs under
// it, and how much of the processor it used while none was going. The
// numbers are Go's, see internal/timings/mac.go. Every place is a share of
// the width or the height, so the stylesheet lays it out alone. See
// components/MacTimes.svelte.

import type { MacStart, MacTaken, TimedRunRow } from "./api";
import { at, megabytes, named, perCore, seconds } from "./performance";

// A stretch from one reading to the next: the memory of the app itself, the
// part of it a run left behind, and that of its page, each its share of
// the height.
export interface Stretch {
  key: string;
  from: number;
  to: number;
  app: number;
  kept: number;
  page: number;
  says: string;
}

export interface MacBar {
  key: string;
  run: string;
  from: number;
  to: number;
  // The run left memory behind.
  kept: boolean;
  says: string;
}

export interface MacDrawing {
  stretches: Stretch[];
  lanes: { name: string; bars: MacBar[] }[];
  rests: { key: string; from: number; to: number; share: number; says: string }[];
  hours: { at: number; says: string }[];
  levels: { at: number; says: string }[];
}

const clock = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit" });
const minute = 60_000;

// What the app held at a reading, both parts of it.
const held = (t: MacTaken): number => t.appMB + t.windowMB;

// When a start was, from its first reading to its last: 24 Dec 15:00 to
// 19:05.
export function startNamed(s: MacStart): string {
  const [first, last] = [s.taken[0].at, s.taken[s.taken.length - 1].at];
  const end = at(last);
  return `${at(first)} to ${end.startsWith(at(first).slice(0, -5)) ? clock.format(last) : end}`;
}

// What a start came to: the most it held and what it held last.
export function startSays(s: MacStart): string {
  const last = s.taken[s.taken.length - 1];
  return `${megabytes(Math.max(...s.taken.map(held)))} at most, ${megabytes(held(last))} at the last reading`;
}

// The start a run belongs to, which its key begins with.
export const startOf = (run: string): string => run.split("/")[0];

// The hours along the foot, or minutes for a short start, at most eight of
// them on the clock's own marks.
export function hours(from: number, to: number): number[] {
  const step = [1, 5, 10, 30, 60, 120, 180, 360, 720, 1440].map((n) => n * minute).find((n) => (to - from) / n <= 8) ?? 1440 * minute;
  const midnight = new Date(from).setHours(0, 0, 0, 0);
  const out: number[] = [];
  for (let t = midnight + Math.ceil((from - midnight) / step) * step; t <= to; t += step) out.push(t);
  return out;
}

// The levels of memory a line is drawn at, and the top of the drawing.
export function levels(most: number): { top: number; lines: number[] } {
  const step = [50, 100, 200, 250, 500, 1000, 2000, 5000].find((n) => most / n <= 5) ?? 10_000;
  const top = Math.max(1, Math.ceil(most / step)) * step;
  return { top, lines: Array.from({ length: top / step }, (_, i) => (i + 1) * step) };
}

export function macDrawing(s: MacStart, runs: TimedRunRow[]): MacDrawing {
  const first = s.taken[0].at;
  const last = Math.max(s.taken[s.taken.length - 1].at, first + minute);
  const x = (t: number) => Math.min(1, Math.max(0, (t - first) / (last - first)));
  const { top, lines } = levels(Math.max(...s.taken.map(held)));
  const kept = new Map(s.kept.map((k) => [k.run, k]));
  const ended = new Map(s.taken.filter((t) => !t.begins && kept.has(t.run)).map((t) => [t.run, t.at]));
  const left = (t: number) => s.kept.reduce((mb, k) => mb + (t >= (ended.get(k.run) ?? Infinity) ? k.mb : 0), 0);
  const stretches = s.taken.slice(0, -1).map((t, i): Stretch => {
    const to = s.taken[i + 1].at;
    const stays = Math.min(left(t.at), t.appMB);
    const parts = [`the app ${megabytes(t.appMB)}`, ...(t.windowMB ? [`its page ${megabytes(t.windowMB)}`] : []), ...(stays ? [`${megabytes(stays)} of it left behind`] : [])];
    return { key: `${i}`, from: x(t.at), to: x(to), app: (t.appMB - stays) / top, kept: stays / top, page: t.windowMB / top, says: `${clock.format(t.at)}, ${t.name} ${t.begins ? "began" : "ended"}: ${parts.join(", ")}` };
  });
  // Over a day many stretches are shorter than a pixel, and what is drawn
  // last covers the rest of its pixel, so the highest are drawn last. The
  // most the app held is then always seen.
  const height = (s: Stretch) => s.app + s.kept + s.page;
  stretches.sort((a, b) => height(a) - height(b));
  const lanes = new Map<string, MacBar[]>();
  for (const r of runs.filter((r) => startOf(r.key) === s.app).sort((a, b) => a.began - b.began)) {
    const of = kept.get(r.key);
    const says = `${named(r.name)}, ${clock.format(r.began)}, ${seconds(r.ms)}${of ? `, left ${megabytes(of.mb)} behind` : ""}`;
    lanes.set(r.name, [...(lanes.get(r.name) ?? []), { key: r.key, run: r.key, from: x(r.began), to: x(r.began + r.ms), kept: !!of, says }]);
  }
  return {
    stretches,
    lanes: [...lanes].map(([name, bars]) => ({ name: named(name), bars })),
    rests: s.rests.map((r) => ({ key: `${r.from}`, from: x(r.from), to: x(r.to), share: Math.min(1, r.percent / 100), says: `${clock.format(r.from)} to ${clock.format(r.to)}, nothing ran: ${perCore(r.percent)} of a core` })),
    hours: hours(first, last).map((t) => ({ at: x(t), says: clock.format(t) })),
    levels: lines.map((mb) => ({ at: mb / top, says: megabytes(mb) })),
  };
}
