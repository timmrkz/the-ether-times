// What the 2 px rule of work in hand shows for each share it is given,
// see Rule.svelte, kept apart from drawing so it can be tested.
//
// A lap is one run of work on the rule: a new lap begins when the share
// falls, which is work starting over, and when work comes out of waiting.
// Each lap has a part of its own that is done, so what is done never
// slides back. A lap that fills drains off once, and then the rule is
// gone, until the next lap or until it waits again.
export type Phase = "waiting" | "working" | "full";

export interface Shown {
  phase: Phase;
  lap: number;
  // Whether this lap came out of waiting, so the strokes that waited are
  // still on show and have to leave before what is done comes in.
  waited: boolean;
}

export function follow(): (fraction: number) => Shown {
  let last: number | undefined;
  let lap = 0;
  let waited = false;
  return (fraction) => {
    if (fraction >= 0 && (last === undefined || last < 0 || fraction < last)) {
      lap++;
      waited = last !== undefined && last < 0;
    }
    last = fraction;
    return { phase: fraction < 0 ? "waiting" : fraction >= 1 ? "full" : "working", lap, waited };
  };
}

// Whether the rule is gone: the lap that drained, for as long as it is
// full.
export function gone(shown: Shown, drained: number): boolean {
  return shown.phase === "full" && shown.lap === drained;
}

// Whether the strokes have anything to do: not while the rule is full,
// gone or still.
export function moving(shown: Shown, drained: number, still: boolean): boolean {
  return !still && shown.phase !== "full" && !gone(shown, drained);
}

// Whether the strokes that waited are on their way out to the right: work
// came out of waiting, and they have not left yet. What is done comes in
// only once they have, so the rule never jumps from one to the other,
// found by Tim. Under Reduce Motion nothing leaves, it changes at once.
export function leaving(shown: Shown, left: number, still: boolean): boolean {
  return !still && shown.phase !== "waiting" && shown.waited && left !== shown.lap;
}

// How far along the rule what is done reaches for a share of the work, as
// a width for its style. It starts at the rule's head, --rule-head in
// app.css, and fills the rest, so begun work shows from its first second.
// The head is the stylesheet's, since it depends on the rule's width.
export function reach(share: number): string {
  const s = Math.min(Math.max(share, 0), 1);
  return `calc(var(--rule-head) + (100% - var(--rule-head)) * ${s})`;
}

// How the rule comes and goes, found by Tim: put on the page and taken off
// in one frame, it looked laid over the button and then snatched away.
// The strokes that wait come in from the left, quick and then slowing,
// and run out to the right, slow and then quicker, as the strokes do when
// work comes out of waiting. The line under them fades in, and fades out
// late, once the strokes are nearly gone. Each is a Svelte transition, so
// it plays as the rule comes or goes with what holds it. Under Reduce
// Motion each takes no time.
export interface Motion {
  duration: number;
  easing?: (t: number) => number;
  css?: (t: number, u: number) => string;
}

// Svelte eases a transition by how far through it is: coming in, t is the
// eased share, going out, u is. So settle reads quick then slowing either
// way, and gather slow then quicker.
const settle = (p: number) => 1 - (1 - p) ** 3;
const gather = (p: number) => p ** 3;

export const strokesIn = (still: boolean): Motion =>
  still ? { duration: 0 } : { duration: 360, easing: settle, css: (_, u) => `transform: translateX(${-100 * u}%)` };

// Strokes that already left, as work came out of waiting, have nowhere
// to go.
export const strokesOut = (still: boolean, gone: boolean): Motion =>
  still || gone ? { duration: 0 } : { duration: 320, easing: gather, css: (_, u) => `transform: translateX(${100 * u}%)` };

export const lineIn = (still: boolean): Motion => (still ? { duration: 0 } : { duration: 240, easing: settle, css: (t) => `opacity: ${t}` });

export const lineOut = (still: boolean): Motion => (still ? { duration: 0 } : { duration: 320, easing: gather, css: (t) => `opacity: ${t}` });
