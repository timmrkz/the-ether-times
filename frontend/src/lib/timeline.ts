// How one run is drawn step by step on Performance: a row for each kind of
// step, a bar for each time it ran, where the run was when it did. What a
// step waited for is told apart from its work, since that is what the
// drawing is read for, as the user asked on 25 December 2026.
//
// Steps of one name in the same step stand in one row, those that ran
// beside each other in lanes under each other, so the 214 sources of a
// Collect are 214 hairs and not 214 rows. The turns of a research are the
// exception: each is a row, with its own steps under it.

import type { TimedStep } from "./api";
import { named, seconds, sourceNamed } from "./performance";

// A stretch of a row, from and to as shares of the run. wait says that it
// waited and did not work.
export interface Stretch {
  from: number;
  to: number;
  wait: boolean;
}

export interface Bar {
  id: string;
  lane: number;
  parts: Stretch[];
  // What it is and how long it took, shown when it is chosen.
  says: string;
  failed: boolean;
}

export interface Row {
  key: string;
  label: string;
  depth: number;
  // How long the row's steps ran, counted once where they ran together.
  ms: number;
  lanes: number;
  bars: Bar[];
}

const isWait = (s: TimedStep) => s.does === "wait";
const isModel = (s: TimedStep) => s.does === "model";
const labelOf = (s: TimedStep) => (s.name === "ask" && s.ask ? s.ask : s.name);

type Span = [number, number];

// The spans joined where they touch, in order.
function joined(spans: Span[]): Span[] {
  const out: Span[] = [];
  for (const [from, to] of [...spans].sort((a, b) => a[0] - b[0])) {
    const last = out[out.length - 1];
    if (last && from <= last[1]) last[1] = Math.max(last[1], to);
    else out.push([from, to]);
  }
  return out;
}
const length = (spans: Span[]) => joined(spans).reduce((n, [a, b]) => n + b - a, 0);

// What is left of the spans outside of holes, both joined.
function without(spans: Span[], holes: Span[]): Span[] {
  let left = joined(spans);
  for (const [a, b] of joined(holes)) left = left.flatMap(([x, y]): Span[] => [[x, Math.min(y, a)] as Span, [Math.max(x, b), y] as Span].filter(([p, q]) => q > p));
  return left;
}

const span = (s: TimedStep): Span => [s.at, s.at + s.ms];

// The steps of a run of ms as they went once its turn came: a wait in line
// before anything else began is no part of the drawing, or it would press
// the work it waited for into the edge.
export function sinceItsTurn(steps: TimedStep[], ms: number): { steps: TimedStep[]; ms: number } {
  const inLine = (s: TimedStep) => s.name === "wait in line";
  const began = Math.min(...steps.filter((s) => s.in && !inLine(s)).map((s) => s.at));
  const waits = steps.filter((s) => inLine(s) && s.at + s.ms <= began);
  if (!waits.length) return { steps, ms };
  const by = Math.max(...waits.map((s) => s.at + s.ms));
  const left = steps.filter((s) => !waits.includes(s)).map((s) => (s.in ? { ...s, at: s.at - by } : { ...s, ms: Math.max(0, s.ms - by) }));
  return { steps: left, ms: Math.max(1, ms - by) };
}

// The rows of a run of ms. A step so short that it could not be seen is
// left out, with what is in it: hardly is how short, a share of the run.
export const hardly = 0.002;

export function timeline(steps: TimedStep[], ms: number, sources: Record<string, string>): Row[] {
  const whole = Math.max(ms, 1);
  const known = new Set(steps.map((s) => s.id));
  const inside = new Map<string, TimedStep[]>();
  let root = "";
  for (const s of steps) {
    if (!s.in) root = s.id;
  }
  for (const s of steps) {
    if (!s.in) continue;
    // A step whose own is still going, or was cut off, stands on its own.
    const at = known.has(s.in) ? s.in : root;
    inside.set(at, [...(inside.get(at) ?? []), s]);
  }
  const under = (s: TimedStep): TimedStep[] => (inside.get(s.id) ?? []).flatMap((c) => [c, ...under(c)]);
  // Whether the steps in s are worth rows of their own: an ask's are not,
  // they are the parts of its bar, nor is one ask the whole of its step.
  const opens = (s: TimedStep) => s.name !== "ask" && (inside.get(s.id) ?? []).some((c) => c.name !== "ask" && !isWait(c) && !isModel(c));

  const rows: Row[] = [];
  function bar(s: TimedStep, lane: number): Bar {
    const all = under(s);
    const waits = isWait(s) ? [span(s)] : without(all.filter(isWait).map(span), all.filter(isModel).map(span));
    const work = isWait(s) ? [] : without([span(s)], waits);
    const share = (n: number) => Math.min(1, Math.max(0, n / whole));
    const stretch = (wait: boolean) => ([a, b]: Span): Stretch => ({ from: share(a), to: share(b), wait });
    const waited = isWait(s) ? 0 : length(waits);
    const what = s.source ? sourceNamed(sources, s.source) : named(labelOf(s));
    return {
      id: s.id,
      lane,
      parts: [...work.map(stretch(false)), ...waits.map(stretch(true))].sort((a, b) => a.from - b.from),
      says: `${what}, ${seconds(s.ms)}${waited ? `, ${seconds(waited)} of it waiting` : ""}${s.end === "failed" ? ", failed" : s.end === "stopped" ? ", stopped" : ""}`,
      failed: s.end === "failed",
    };
  }
  function row(key: string, label: string, depth: number, of: TimedStep[]) {
    // Each step in the first lane that is free as it begins.
    const free: number[] = [];
    const bars = of.map((s) => {
      let lane = free.findIndex((to) => to <= s.at);
      if (lane < 0) lane = free.length;
      free[lane] = s.at + s.ms;
      return bar(s, lane);
    });
    rows.push({ key, label, depth, ms: length(of.map(span)), lanes: free.length, bars });
  }
  function fill(id: string, depth: number) {
    const groups = new Map<string, TimedStep[]>();
    for (const s of [...(inside.get(id) ?? [])].sort((a, b) => a.at - b.at)) {
      const label = labelOf(s);
      groups.set(label, [...(groups.get(label) ?? []), s]);
    }
    for (const [label, of] of groups) {
      if (length(of.map(span)) < hardly * whole) continue;
      if (of.some(opens)) {
        of.forEach((s, i) => {
          row(`${id} ${s.id}`, of.length > 1 ? `${named(label)}, ${i + 1} of ${of.length}` : named(label), depth, [s]);
          fill(s.id, depth + 1);
        });
      } else row(`${id} ${label}`, of.length > 1 ? `${named(label)}, ${of.length} times` : named(label), depth, of);
    }
  }
  fill(root, 0);
  return rows;
}

// The marks along the head of a run of ms, whole seconds that are easy to
// read, about five of them, none so near the end that its words run out
// of the drawing.
export function ticks(ms: number): number[] {
  const s = Math.max(ms, 1) / 1000;
  const raw = s / 5;
  const ten = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((n) => n * ten).find((n) => n >= raw) ?? raw;
  const out: number[] = [];
  for (let i = 0; i * step <= 0.95 * s; i++) out.push(i * step * 1000);
  return out;
}
export const tickSaid = (ms: number): string => `${(ms / 1000).toLocaleString("en-US", { maximumFractionDigits: 3 })} s`;
