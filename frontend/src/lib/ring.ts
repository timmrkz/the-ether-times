import { advance, strokes, type Strokes } from "./strokes";

// The strokes that run round the mark of a story on Today while the
// language model works on it, see Mark.svelte. They are the strokes of the
// rule, lib/strokes.ts, three of them on a loop as long as the ring, as
// Tim picked them on the canvas of the story rows, 12 December 2026.
//
// The ring is counted in hundredths from the top, clockwise. While the
// work waits, the strokes come in one after another at the top and run
// round the whole ring. They never stop and never run back. When the
// work has ended, each runs on to the top, where its lap ends, and
// leaves there, a little quicker every frame, so none is left behind
// for long. Only then does the ring fill, see Mark.svelte: waiting and
// what is done are never drawn together.
//
// Nothing here keeps time or draws. turn is handed the time and a source
// of chance, so a test turns it by hand.

export const RING = 100;

// How far apart the strokes come in, and how much quicker they go once
// the work has ended, reached over the first 0.4 s of leaving.
const APART = 22;
const HURRY = 2.5;

export interface Ring {
  set: Strokes;
  // The strokes' own clock, which runs quicker while they leave, and the
  // time of the frame before, both in seconds. -1 before the first frame.
  t: number;
  last: number;
  // Where each stroke leaves the ring, from when the work ended, and when
  // that was. Null while the work goes on.
  ends: number[] | null;
  leftAt: number;
}

export function ring(seed: number): Ring {
  const set = strokes(seed, 3, RING);
  // Every stroke starts just behind the top, the next a little further
  // back, so they come in one after another.
  for (const [i, k] of set.strokes.entries()) {
    k.run = -i * APART - 2;
    k.x = (k.run + RING * 2) % RING;
  }
  return { set, t: 0, last: -1, ends: null, leftAt: -1 };
}

// Moves the strokes on to now, in seconds.
export function turn(r: Ring, now: number, chance: () => number): void {
  if (r.last < 0) r.last = now;
  let frame = Math.max(0, now - r.last);
  r.last = now;
  if (r.ends) frame *= 1 + (HURRY - 1) * Math.min(1, (now - r.leftAt) / 0.4);
  r.t += frame;
  advance(r.set, frame, r.t, chance);
}

// The work has ended: each stroke leaves at the end of the lap its head
// is on. One whose head has not come in yet never shows.
export function leave(r: Ring, now: number): void {
  if (r.ends) return;
  r.leftAt = now;
  r.ends = r.set.strokes.map((k) => (k.run <= 0 ? -Infinity : Math.ceil(k.run / RING) * RING));
}

// Whether every stroke has left.
export function left(r: Ring): boolean {
  const ends = r.ends;
  return !!ends && r.set.strokes.every((k, i) => k.run - k.len >= ends[i]);
}

// Each stroke as the dash an SVG circle with pathLength 100 draws: where
// it starts, from the top, and how long it is. Null for one that does not
// show. The pattern of a dash is exactly the ring long, so a dash over
// the top is drawn whole, never cut.
export function dashes(r: Ring): ({ from: number; length: number } | null)[] {
  return r.set.strokes.map((k, i) => {
    const a = Math.max(0, k.run - k.len);
    const b = Math.min(k.run, r.ends ? r.ends[i] : Infinity);
    if (!(b > a)) return null;
    return { from: a % RING, length: Math.min(RING - 0.1, b - a) };
  });
}

// How far round the ring the fill of a turn reaches, in hundredths from
// the top, once how far the turn came is known: it starts a little way
// round, as the rule starts at its head, so begun work shows from its
// first second, see reach in lib/rule.ts.
export const HEAD = 6;
export function reachOf(fraction: number): number {
  return HEAD + (RING - HEAD) * Math.min(Math.max(fraction, 0), 1);
}

// A stroke cut to the part of the ring that is filled, from the top to
// fill, so the strokes run inside what is done, as they do inside the
// rule, as Tim chose on 17 December 2026: the fill says how far, the
// strokes that the work goes on. A stroke over the top shows the part
// that came round again. Null for one wholly ahead of the fill.
export function within(d: { from: number; length: number } | null, fill: number): { from: number; length: number } | null {
  if (!d) return null;
  const end = d.from + d.length;
  if (d.from < fill) return { from: d.from, length: Math.min(end, fill) - d.from };
  const over = Math.min(end - RING, fill);
  return over > 0 ? { from: 0, length: over } : null;
}

// Where the mark of a story stands, see Mark.svelte: at rest, waiting
// while the model works on the story, leaving as the strokes run off at the top, and
// finishing as the ring fills and the mark bounces.
export type Phase = "rest" | "waiting" | "leaving" | "finishing";

// What the mark knows when it asks where to go next: whether the model
// works on the story now, whether Reduce Motion is on, whether the mark
// is on screen, whether every stroke has left, and whether the bounce has
// ended.
export interface Now {
  busy: boolean;
  still: boolean;
  seen: boolean;
  left: boolean;
  ended: boolean;
}

// The phase that follows. What has begun is always seen to its end, so
// nothing vanishes in one frame: drafting again while the strokes leave
// lets them leave and new ones come in at the top behind them, and
// drafting again while the ring fills lets the bounce end first, since
// the drafts before did land. Under Reduce Motion nothing leaves or
// bounces: the mark is back at rest as soon as the work ends. A mark out
// of sight moves nothing, since Today builds every row and the work can
// name a hundred stories at once: its work ends at once too, and one
// that goes out of sight while its strokes leave or it bounces is done
// with that, so nothing waits for a frame that never comes.
export function next(phase: Phase, now: Now): Phase {
  const after = now.busy ? "waiting" : "rest";
  switch (phase) {
    case "rest":
      return after;
    case "waiting":
      return now.busy ? "waiting" : now.still || !now.seen ? "rest" : "leaving";
    case "leaving":
      return !now.seen ? after : !now.left ? "leaving" : now.busy ? "waiting" : "finishing";
    case "finishing":
      return !now.seen ? after : !now.ended ? "finishing" : after;
  }
}
