// The strokes of ink that travel round the 2 px rule of work in hand, see
// Rule.svelte, as the spec's Look and motion and the Controls and motion
// artboard draw them, docs/mockups/motion.py. Every number here is the
// artboard's, in percent of the rule's width, per second.
//
// The rule is a window onto a loop 230 % as long. Five strokes travel
// round it, always forward, so two or three show at a time. Each drifts
// towards a speed of its own that swells and ebbs on slow waves, never
// below 18 % of the line a second. A stroke closing in on the one ahead is
// drawn to it, the two ride merged for half a second to a second and a
// half, then the front one shoots out and the back one falls behind. That
// pair lets go and only feels the pull again over the next 5 s. Every
// change is a force, so speed changes smoothly and nothing shakes. A
// stroke is longer the faster it goes and stretches on a slow beat of its
// own, but it only grows as fast as its head runs ahead, so its tail never
// moves backwards.
//
// Nothing here keeps time or draws: step is handed the time and a source
// of chance, so a test steps it by hand.
//
// The mark of a story on Today runs the same strokes round its ring,
// see lib/ring.ts, fewer of them on a shorter loop. Where two strokes
// pull together and where they merge are shares of the loop, so they
// feel alike on either. How fast a stroke goes and how long it is stay
// as they are, in hundredths of what they run along.

export const LOOP = 230;
// The window shows the part of the loop from 60 to 160.
const WINDOW = 60;

export interface Stroke {
  // Where its head is on the loop, how fast it goes and how long it is.
  x: number;
  // How far its head has gone in all, never wrapped, so the ring knows
  // which lap a stroke is on.
  run: number;
  v: number;
  len: number;
  // The speed it drifts towards, before the waves.
  base: number;
  w: [number, number];
  ph: [number, number];
  crawl: number;
  // A push that dies away, from a split.
  kick: number;
  // How long it has ridden merged with the one ahead, and for how long it
  // will.
  ride: number;
  hold: number;
  a: number;
}

export interface Strokes {
  strokes: Stroke[];
  // How long the loop is, LOOP on the rule.
  loop: number;
  // How far each pair has come back to feeling the pull, 0 right after a
  // split and 1 again after 5 s, by "back:front".
  bond: Map<string, number>;
}

// Five strokes on the rule's loop, unless asked for others, spread evenly
// round it. The waiting rule starts at seed 0, the strokes inside what is
// done at 17, so the two never move alike.
export function strokes(seed: number, count = 5, loop = LOOP): Strokes {
  return {
    loop,
    strokes: Array.from({ length: count }, (_, i) => ({
      x: (seed + (i * loop) / count) % loop,
      run: (seed + (i * loop) / count) % loop,
      v: 40,
      len: 6,
      base: 40 + ((i * 37 + seed) % 5) * 6,
      w: [0.5 + 0.17 * i, 1.3 + 0.23 * i] as [number, number],
      ph: [i * 1.7 + seed, i * 0.9] as [number, number],
      crawl: 2.6 + 0.45 * i,
      kick: 0,
      ride: 0,
      hold: 0,
      a: 0,
    })),
    bond: new Map(),
  };
}

// Moves the strokes on by dt seconds, at t seconds since they started.
// chance gives a number from 0 to 1, Math.random in the app.
export function step(s: Strokes, dt: number, t: number, chance: () => number): void {
  const between = (a: number, b: number) => a + chance() * (b - a);
  const loop = s.loop;
  const pull = (50 * loop) / LOOP;
  const merge = (2.5 * loop) / LOOP;
  for (const [k, b] of s.bond) s.bond.set(k, Math.min(1, b + dt / 5));
  const group = s.strokes;
  for (const [i, me] of group.entries()) {
    // The nearest stroke ahead, and how far.
    let ahead = -1;
    let gap = loop;
    for (const [j, o] of group.entries()) {
      if (j === i) continue;
      const d = (((o.x - me.x) % loop) + loop) % loop;
      if (d < gap) {
        gap = d;
        ahead = j;
      }
    }
    const key = `${i}:${ahead}`;
    const bond = s.bond.get(key) ?? 1;
    const wave = 1 + 0.6 * Math.sin(me.w[0] * t + me.ph[0]) + 0.3 * Math.sin(me.w[1] * t + me.ph[1]);
    const target = 26 + 0.85 * Math.log(1 + Math.exp(me.base * wave - 26));
    let acc = (target - me.v) * 1.4;
    // Drawn to the one ahead, more strongly the closer it is.
    if (gap < pull) acc += 70 * (1 - gap / pull) * bond * bond;
    // Riding merged: the pair holds together, then splits.
    if (gap < merge && bond > 0.9) {
      me.ride += dt;
      if (me.hold === 0) me.hold = between(0.5, 1.4);
      if (me.ride > me.hold) {
        group[ahead].kick = between(70, 120);
        me.kick = -between(25, 45);
        s.bond.set(key, 0);
        me.ride = 0;
        me.hold = 0;
      } else {
        acc += (group[ahead].v - me.v) * 6;
      }
    } else {
      me.ride = 0;
    }
    acc += me.kick * 3;
    me.kick *= Math.exp(-dt / 0.45);
    me.a = acc;
  }
  for (const me of group) {
    me.v = Math.max(18, me.v + me.a * dt);
    me.x = (me.x + me.v * dt) % loop;
    me.run += me.v * dt;
    const want = Math.max(3, Math.min(28, 2 + me.v * 0.16 + 3 * Math.sin(me.crawl * t + me.ph[0])));
    const grow = Math.min((want - me.len) * 3, me.v * 0.7);
    me.len = Math.max(2.5, me.len + grow * dt);
  }
}

// Moves the strokes on by the time between two frames, in four small
// steps so the forces stay smooth even on a slow frame, and never more
// than 50 ms at once, so a frame after a stall does not throw them.
export function advance(s: Strokes, frame: number, t: number, chance: () => number): void {
  const dt = Math.min(0.05, frame) / 4;
  for (let n = 0; n < 4; n++) step(s, dt, t, chance);
}

// Where a stroke is drawn on the rule: its left edge and its width, in
// percent of the rule.
export function place(k: Stroke): { left: number; width: number } {
  return { left: k.x - WINDOW - k.len, width: k.len };
}
