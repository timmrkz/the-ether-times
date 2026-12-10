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
}

export function follow(): (fraction: number) => Shown {
  let last = -1;
  let lap = 0;
  return (fraction) => {
    if (fraction >= 0 && (fraction < last || last < 0)) lap++;
    last = fraction;
    return { phase: fraction < 0 ? "waiting" : fraction >= 1 ? "full" : "working", lap };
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

// How far along the rule what is done reaches for a share of the work, as
// a width for its style. It starts at the rule's head, --rule-head in
// app.css, and fills the rest, so begun work shows from its first second.
// The head is the stylesheet's, since it depends on the rule's width.
export function reach(share: number): string {
  const s = Math.min(Math.max(share, 0), 1);
  return `calc(var(--rule-head) + (100% - var(--rule-head)) * ${s})`;
}
