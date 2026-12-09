import { describe, expect, test } from "vitest";
import { advance, strokes } from "./strokes";

// The strokes are the artboard's, number for number: the move() of the
// Controls and motion artboard, read from docs/mockups/motion.py as it is,
// and step() run side by side from the same start with the same chance
// must stand in the same places every frame. The tests in strokes.test.ts
// say what the strokes do. This one says they do it the way the artboard
// does, so a force left out or a number changed fails here.
const motion = Object.values(
  import.meta.glob("../../../docs/mockups/motion.py", { query: "?raw", import: "default", eager: true }),
)[0] as string;

// The body of a method or an arrow function in the artboard's script,
// from the brace after its head to the one that closes it.
function body(head: string): string {
  const start = motion.indexOf(head);
  expect(start, head).toBeGreaterThan(-1);
  const open = motion.indexOf("{", start + head.length - 1);
  let depth = 0;
  for (let i = open; i < motion.length; i++) {
    if (motion[i] === "{") depth++;
    if (motion[i] === "}" && --depth === 0) return motion.slice(open + 1, i);
  }
  throw new Error(`no end to ${head}`);
}

function seeded(seed: number): () => number {
  let s = seed;
  return () => {
    s = (s * 1664525 + 1013904223) % 2 ** 32;
    return s / 2 ** 32;
  };
}

type Body = { x: number; v: number; len: number };

// The artboard's own start and its own move, as its script has them.
const system = new Function("seed", `return (${motion.match(/const system = (\(seed\) => [^;]*);/)![1]})(seed);`) as (
  seed: number,
) => Body[];
const move = new Function("dt", "t", body("move(dt, t) {")) as (dt: number, t: number) => void;

describe("the strokes against the artboard", () => {
  test.each([0, 17])("from seed %i, every stroke stands where the artboard's does, every frame", (seed) => {
    const theirs = seeded(11);
    const artboard = { bodies: system(seed), bond: {}, rnd: (a: number, b: number) => a + theirs() * (b - a) };

    const ours = strokes(seed);
    const chance = seeded(11);

    // Two simulated minutes at 60 frames a second, in the artboard's four
    // small steps a frame.
    let splits = 0;
    for (let f = 1; f <= 60 * 120; f++) {
      const t = f / 60;
      for (let n = 0; n < 4; n++) move.call(artboard, 1 / 60 / 4, t);
      const kicks = ours.strokes.filter((k) => k.kick > 60).length;
      advance(ours, 1 / 60, t, chance);
      if (ours.strokes.filter((k) => k.kick > 60).length > kicks) splits++;
      for (const [i, k] of ours.strokes.entries()) {
        const a = artboard.bodies[i];
        expect(k.x, `frame ${f}, stroke ${i}, where`).toBeCloseTo(a.x, 9);
        expect(k.v, `frame ${f}, stroke ${i}, speed`).toBeCloseTo(a.v, 9);
        expect(k.len, `frame ${f}, stroke ${i}, length`).toBeCloseTo(a.len, 9);
      }
    }
    // The run went through the merges and the splits, not only the drift.
    expect(splits).toBeGreaterThan(3);
  });

  // A short, slow stroke wants to grow faster than its head runs ahead,
  // and is held to it, so its tail does not move back. Two minutes of
  // drift seldom come there, so it is set up by hand: every stroke at its
  // shortest and slowest, at the moment the first one's slow beat
  // stretches it most.
  test("a short slow stroke grows only as fast as the artboard lets it", () => {
    const ours = strokes(0);
    for (const k of ours.strokes) Object.assign(k, { len: 2.5, v: 18 });
    const bodies = system(0).map((b) => ({ ...b, len: 2.5, v: 18 }));
    const artboard = { bodies, bond: {}, rnd: () => 0.5 };
    const t = Math.PI / 2 / ours.strokes[0].crawl;
    // One frame, in the artboard's four small steps.
    for (let n = 0; n < 4; n++) move.call(artboard, 1 / 60 / 4, t);
    advance(ours, 1 / 60, t, () => 0.5);
    for (const [i, k] of ours.strokes.entries()) expect(k.len, `stroke ${i}`).toBeCloseTo(artboard.bodies[i].len, 9);
  });
});
