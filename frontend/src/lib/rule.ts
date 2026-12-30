// What the 2 px rule of work in hand shows for each share it is given,
// see Rule.svelte, kept apart from drawing so it can be tested.
//
// A lap is one run of work on the rule: a new lap begins when the share
// falls, which is work starting over, and when work comes out of waiting.
// Each lap has a part of its own that is done, so what is done never
// slides back. A lap that fills runs off once, and then the rule is
// gone, until the next lap or until it waits again.
export type Phase = "waiting" | "working" | "full";

export interface Shown {
  phase: Phase;
  lap: number;
  // Whether this lap came out of waiting, so the strokes that waited are
  // still on show and have to leave before what is done comes in.
  waited: boolean;
  // The share of the work the rule draws: the one given while the rule
  // is on, and the last of those while it runs out, see follow.
  share: number;
}

//
// A rule that is off waits for nothing: a button at rest says -1 because
// no work is known, not because work waits. So what came before a rule
// is turned on is forgotten, and work that starts with its share known
// slides in from nothing at once. Taken for waiting, Collect and Find
// sources started with strokes leaving that had never been drawn, so
// they never left, and the rule showed strokes all through the run and
// never what was done, found by Tim on 14 December 2026.
//
// The same button goes back to -1 the moment its run ends. So a rule
// turned off keeps drawing the last share it was given while on, and
// what is done fades out with the line, and a full rule that began to run off goes on to
// its end, rather than blinking out in one frame.
export function follow(): (fraction: number, on?: boolean) => Shown {
  let last: number | undefined;
  let lap = 0;
  let waited = false;
  let drawn: number | undefined;
  const phase = (share: number): Phase => (share < 0 ? "waiting" : share >= 1 ? "full" : "working");
  return (fraction, on = true) => {
    if (!on) {
      last = undefined;
      const share = drawn ?? fraction;
      return { phase: phase(share), lap, waited, share };
    }
    if (fraction >= 0 && (last === undefined || last < 0 || fraction < last)) {
      lap++;
      waited = last !== undefined && last < 0;
    }
    last = fraction;
    drawn = fraction;
    return { phase: phase(fraction), lap, waited, share: fraction };
  };
}

// Whether the rule is gone: the lap that ran off, for as long as it is
// full.
export function gone(shown: Shown, drained: number): boolean {
  return shown.phase === "full" && shown.lap === drained;
}

// Whether the strokes have anything to do: not while the rule is gone or
// still. On a full one they run off.
export function moving(shown: Shown, drained: number, still: boolean): boolean {
  return !still && !gone(shown, drained);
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

// How far a whole run of several steps came, as one share of the rule,
// so the rule fills once from the first step to the last and never
// starts over at each, as Tim asked on 12 December 2026. Each step of
// steps, in the order they run, takes the share of the run it took the
// last time, took in milliseconds by step, as Tim chose that day, so the
// rule says how long the whole run takes: reading the sources takes
// seconds, and judging minutes. A step the last run did not time still
// takes a twentieth, so it is seen, and with no times at all each step
// takes an equal part. step is the one at work, done of total in it, 0
// of 0 while that is not known yet. A step the run skips is passed over,
// so the rule only moves forward.
//
// With units, a step's share is by its units of work, as Tim chose on 17
// December 2026: the time one unit took last time, units.last, times
// the units it has now, units.now, so judging 60 stories takes twice the
// rule of judging 30. A step either count leaves out takes the time it
// took. The share of a step whose count comes once it starts can grow
// then, so what shows a run keeps it from going back, see forward in
// lib/collecting.ts.
export function wholeRun(
  steps: readonly string[],
  step: string,
  done: number,
  total: number,
  took?: Record<string, number>,
  units?: { last?: Record<string, number>; now?: Record<string, number> },
): number {
  const at = Math.max(steps.indexOf(step), 0);
  const inStep = total > 0 ? Math.min(done / total, 1) : 0;
  const scaled = (s: string, ms: number) => {
    const was = units?.last?.[s] ?? 0;
    const is = units?.now?.[s] ?? 0;
    return was > 0 && is > 0 ? (ms / was) * is : ms;
  };
  const times = steps.map((s) => scaled(s, Math.max(took?.[s] ?? 0, 0)));
  const sum = times.reduce((a, b) => a + b, 0);
  const parts = sum > 0 ? times.map((t) => Math.max(t, sum / 20)) : steps.map(() => 1);
  const whole = parts.reduce((a, b) => a + b, 0);
  return (parts.slice(0, at).reduce((a, b) => a + b, 0) + parts[at] * inStep) / whole;
}

// Where a step stands among the steps of a run, as its line says it:
// 2 of 4.
export function stepOf(steps: readonly string[], step: string): string {
  return `${Math.max(steps.indexOf(step), 0) + 1} of ${steps.length}`;
}
