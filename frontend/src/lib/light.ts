// How the light of a story goes through a space of the memory, worked out for
// the picture that plays it, components/Light.svelte. What it is made of is in
// internal/lens/picture.go.

import type { LightPicture, LightWay } from "./api";

// A step is one beat of the light: it falls on an act, or a question is asked and
// answered. How long it takes from one to the next, and how long an answer stands
// before the next is asked, in seconds.
export const travels = 0.8;
export const stands = 0.7;

// Where the light is after so many seconds: the step it stands on or comes
// from, and how far it is to the next, from 0 to 1. It starts at the lens,
// stands a moment, and ends on the last step.
export function at(seconds: number, steps: number): { step: number; gone: number } {
  const each = travels + stands;
  const step = Math.floor(seconds / each);
  if (step >= steps) return { step: steps, gone: 0 };
  const gone = (seconds - step * each - stands) / travels;
  return { step, gone: gone < 1e-9 ? 0 : gone }; // a sum of seconds lands a hair off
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

// When light goes over each way of a step, from 0 to 1 of the time it travels:
// it goes on from a word only once it came there.
export function times(ways: LightWay[]): [from: number, to: number][] {
  const deep = new Map<number, number>();
  const at = ways.map((w) => {
    const d = deep.get(w.a) ?? 0;
    if (w.held && !deep.has(w.b)) deep.set(w.b, d + 1);
    return d;
  });
  const all = Math.max(1, ...at.map((d) => d + 1));
  return at.map((d) => [d / all, (d + 1) / all]);
}

// How far over a way the light comes, from 0 to 1: to the end where the
// connection holds, and the less far the less light there was where not.
export const reaches = (w: LightWay): number => (w.held ? 1 : Math.min(0.7, 0.2 + w.light / 25));

// How bright a word is on its way from step to the next, from 0 to 1. It is
// bright once the light came to it, and goes dark as the light leaves.
export function bright(p: LightPicture, step: number, gone: number, i: number): number {
  const was = (p.glow[step]?.[i] ?? 0) / 100;
  const next = (p.glow[step + 1]?.[i] ?? was * 100) / 100;
  const ways = p.ways[step + 1] ?? [];
  const way = ways.findIndex((w) => w.held && w.b === i);
  const from = way < 0 ? 0 : times(ways)[way][1] - 0.1;
  return was + (next - was) * ease(Math.min(1, Math.max(0, (gone - from) / 0.1)));
}

// A question as the window asks it, from what the answer is to the word it is of.
export function question(slot: string, of: string): string {
  const q = asked(slot, of);
  return q.charAt(0).toUpperCase() + q.slice(1);
}

function asked(slot: string, of: string): string {
  const [role, ...by] = slot.split(" ");
  if (by.length) return `${of} ${by.join(" ")} what?`;
  if (["$", "€", "£", "%"].includes(of)) return "How much?";
  if (role === "nummod" || /^(thousand|million|billion|trillion)$/.test(of)) return `How many ${of}?`;
  switch (role) {
    case "nsubj":
      return `Who or what ${of}?`;
    case "obj":
    case "iobj":
    case "ccomp":
      return `${of} what?`;
    case "xcomp":
      return `${of} to do what?`;
    case "obl:tmod":
      return `${of} when?`;
    case "nmod:poss":
      return `Whose ${of}?`;
    case "conj":
      return `${of} and who else?`;
    case "and":
      return "What else did they do?";
    case "who":
    case "which":
      return `What else is known of ${of}?`;
    case "is":
      return `What is ${of}?`;
    case "advmod":
      return `How ${of}?`;
  }
  return role.startsWith("obl") ? `${of} where or when?` : `Which ${of}?`;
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
