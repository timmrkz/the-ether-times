// The drawing of a day on the tab Mac of Performance: what the app held of
// the Mac's memory from each reading to the next, over every start of it in
// that day, the runs under it, and how much of the processor it used while none was going. The
// numbers are Go's, see internal/timings/mac.go. Every place is a share of
// the width or the height, so the stylesheet lays it out alone. See
// components/MacTimes.svelte.

import type { MacStart, MacTaken, TimedRunRow } from "./api";
import { dayOf, megabytes, named, perCore, seconds } from "./performance";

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

// One day of the app: the readings of each of its starts in that day, the
// first start first.
export interface MacDay {
  day: string;
  starts: { of: MacStart; taken: MacTaken[] }[];
}

// The days there are readings of, the newest first. A start that ran past
// midnight is in both.
export function macDays(starts: MacStart[]): MacDay[] {
  const days = new Map<string, MacDay>();
  for (const s of starts.toSorted((a, b) => a.taken[0].at - b.taken[0].at)) {
    for (const day of new Set(s.taken.map((t) => dayOf(t.at)))) {
      const starts = days.get(day)?.starts ?? [];
      days.set(day, { day, starts: [...starts, { of: s, taken: s.taken.filter((t) => dayOf(t.at) === day) }] });
    }
  }
  return [...days.values()].reverse();
}

const readings = (d: MacDay): MacTaken[] => d.starts.flatMap((s) => s.taken);

// What a day came to: the most the app held, what it held last, and how
// often it was opened.
export function daySays(d: MacDay): string {
  const all = readings(d);
  const n = d.starts.length;
  return `${megabytes(Math.max(...all.map(held)))} at most, ${megabytes(held(all[all.length - 1]))} at the last reading, ${n} ${n === 1 ? "start" : "starts"} of the app`;
}

// The hours along the foot, or minutes for a short stretch, at most eight of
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

export function macDrawing(d: MacDay, runs: TimedRunRow[]): MacDrawing {
  const all = readings(d);
  const first = all[0].at;
  const last = Math.max(...all.map((t) => t.at), first + minute);
  const x = (t: number) => Math.min(1, Math.max(0, (t - first) / (last - first)));
  const { top, lines } = levels(Math.max(...all.map(held)));
  const stretches = d.starts.flatMap(({ of, taken }) => {
    // What the runs of this start left behind, each from its end on.
    const left = of.kept.map((k) => ({ mb: k.mb, from: of.taken.find((t) => t.run === k.run && t.name === k.name && !t.begins)?.at ?? Infinity }));
    return taken.map((t, i): Stretch => {
      const stays = Math.min(left.reduce((mb, k) => mb + (t.at >= k.from ? k.mb : 0), 0), t.appMB);
      const parts = [`the app ${megabytes(t.appMB)}`, ...(t.windowMB ? [`its page ${megabytes(t.windowMB)}`] : []), ...(stays ? [`${megabytes(stays)} of it left behind`] : [])];
      return { key: `${of.app}/${i}`, from: x(t.at), to: x(taken[i + 1]?.at ?? t.at), app: (t.appMB - stays) / top, kept: stays / top, page: t.windowMB / top, says: `${clock.format(t.at)}, ${t.name} ${t.begins ? "began" : "ended"}: ${parts.join(", ")}` };
    });
  });
  // Over a day many stretches are shorter than a pixel, and what is drawn
  // last covers the rest of its pixel, so the highest are drawn last. The
  // most the app held is then always seen.
  const height = (s: Stretch) => s.app + s.kept + s.page;
  stretches.sort((a, b) => height(a) - height(b));
  const kept = new Map(d.starts.flatMap((s) => s.of.kept.map((k) => [k.run, k.mb])));
  const lanes = new Map<string, MacBar[]>();
  for (const r of runs.filter((r) => dayOf(r.began) === d.day && r.began >= first && r.began <= last).sort((a, b) => a.began - b.began)) {
    const mb = kept.get(r.key);
    const says = `${named(r.name)}, ${clock.format(r.began)}, ${seconds(r.ms)}${mb ? `, left ${megabytes(mb)} behind` : ""}`;
    lanes.set(r.name, [...(lanes.get(r.name) ?? []), { key: r.key, from: x(r.began), to: x(r.began + r.ms), kept: !!mb, says }]);
  }
  const rests = d.starts.flatMap((s) => s.of.rests).filter((r) => r.to > first && r.from < last);
  return {
    stretches,
    lanes: [...lanes].map(([name, bars]) => ({ name: named(name), bars })),
    rests: rests.map((r) => ({ key: `${r.from}`, from: x(r.from), to: x(r.to), share: Math.min(1, r.percent / 100), says: `${clock.format(r.from)} to ${clock.format(r.to)}, nothing ran: ${perCore(r.percent)} of a core` })),
    hours: hours(first, last).map((t) => ({ at: x(t), says: clock.format(t) })),
    levels: lines.map((mb) => ({ at: mb / top, says: megabytes(mb) })),
  };
}
