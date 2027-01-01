// How the light of a story goes through a space of the memory, worked out for
// the picture that plays it, components/Light.svelte. What it is made of is in
// internal/lens/picture.go.

import type { LightPicture } from "./api";

// How long the light takes from one step to the next, and how long what it
// told stands before the next begins, in seconds.
export const travels = 1.1;
export const stands = 1.5;

// Where the light is after so many seconds: the step it stands on or comes
// from, and how far it is to the next, from 0 to 1. It starts at the lens,
// stands a moment, and ends on the last step.
export function at(seconds: number, steps: number): { step: number; gone: number } {
  const each = travels + stands;
  const step = Math.floor(seconds / each);
  if (step >= steps) return { step: steps, gone: 0 };
  return { step, gone: Math.max(0, (seconds - step * each - stands) / travels) };
}

// When the light arrives on a step, in seconds.
export const when = (step: number): number => step * (travels + stands);

// Where a press one step on or back takes the light from and to. What it told
// stands for a while, which looks the same all along, so a press goes at once and
// never waits that out. Pressed on the way, it ends what is under way or turns
// round.
export function stepped(seconds: number, steps: number, by: 1 | -1): { from: number; to: number } {
  const { step, gone } = at(seconds, steps);
  const leaves = (k: number) => Math.min(when(k) + stands, when(steps));
  if (by > 0) return step >= steps ? { from: seconds, to: seconds } : { from: gone > 0 ? seconds : leaves(step), to: when(step + 1) };
  if (gone > 0) return { from: seconds, to: leaves(step) };
  return step === 0 ? { from: 0, to: 0 } : { from: when(step), to: leaves(step - 1) };
}

// The paths light takes to the words the step after step lights anew, each
// from the two nearest it lay on.
export function paths(p: LightPicture, step: number): [from: number, to: number][] {
  const was = p.glow[step];
  const next = p.glow[step + 1];
  if (!was || !next) return [];
  const lit = p.words.flatMap((_, i) => (was[i] >= 40 ? [i] : []));
  const far = (a: number, b: number) => Math.hypot(p.words[a].x - p.words[b].x, p.words[a].y - p.words[b].y);
  return p.words.flatMap((_, i) => {
    if (next[i] < 60 || next[i] <= was[i]) return [];
    return lit
      .filter((j) => j !== i)
      .sort((a, b) => far(a, i) - far(b, i))
      .slice(0, 2)
      .map((j): [number, number] => [j, i]);
  });
}

// How bright a word is on its way from step to the next, from 0 to 1. The
// light arrives before the word is bright.
export function bright(p: LightPicture, step: number, gone: number, i: number): number {
  const was = (p.glow[step]?.[i] ?? 0) / 100;
  const next = (p.glow[step + 1]?.[i] ?? was * 100) / 100;
  return was + (next - was) * ease(Math.max(0, (gone - 0.45) / 0.55));
}

export const ease = (u: number): number => (u < 0.5 ? 2 * u * u : 1 - 2 * (1 - u) ** 2);

// The skin of a bubble round the places it holds: the corners of the tightest
// outline that leaves room round each.
export function skin(of: [x: number, y: number][], room: number): [x: number, y: number][] {
  const turns = (o: number[], a: number[], b: number[]) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const half = (points: typeof of) => {
    const out: typeof of = [];
    for (const p of points) {
      while (out.length > 1 && turns(out[out.length - 2], out[out.length - 1], p) <= 0) out.pop();
      out.push(p);
    }
    return out.slice(0, -1);
  };
  // Each place becomes eight round it, so a bubble of words in one line still has a width.
  const round = (p: [number, number]) =>
    Array.from({ length: 8 }, (_, i): [number, number] => [p[0] + room * Math.cos((i * Math.PI) / 4), p[1] + room * Math.sin((i * Math.PI) / 4)]);
  const all = of.flatMap(round).sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  return [...half(all), ...half([...all].reverse())];
}
