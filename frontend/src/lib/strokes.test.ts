import { describe, expect, test } from "vitest";
import { advance, LOOP, place, step, strokes, type Strokes } from "./strokes";

// The same chance every run, so a failure is the same failure again.
function seeded(seed: number): () => number {
  let s = seed;
  return () => {
    s = (s * 1664525 + 1013904223) % 2 ** 32;
    return s / 2 ** 32;
  };
}

// Two simulated minutes at 60 frames a second, handing each frame to see.
function run(s: Strokes, see: (t: number, before: { x: number; len: number }[]) => void) {
  const chance = seeded(7);
  for (let f = 1; f <= 60 * 120; f++) {
    const before = s.strokes.map((k) => ({ x: k.x, len: k.len }));
    const t = f / 60;
    advance(s, 1 / 60, t, chance);
    see(t, before);
  }
}

// How far forward a point on the loop went, or how far back as a
// negative number.
const went = (from: number, to: number) => ((((to - from) % LOOP) + LOOP + LOOP / 2) % LOOP) - LOOP / 2;

describe("the strokes on the rule", () => {
  test("never go slower than 18 % of the line a second", () => {
    const s = strokes(0);
    run(s, () => {
      for (const k of s.strokes) expect(k.v).toBeGreaterThanOrEqual(18);
    });
  });

  test("only ever go forward, the tail too, so nothing shakes", () => {
    const s = strokes(17);
    run(s, (_, before) => {
      for (const [i, k] of s.strokes.entries()) {
        expect(went(before[i].x, k.x)).toBeGreaterThan(0);
        expect(went(before[i].x - before[i].len, k.x - k.len)).toBeGreaterThanOrEqual(-1e-9);
      }
    });
  });

  test("ride merged and split again, the front one shooting out", () => {
    const s = strokes(0);
    let splits = 0;
    let shot = 0;
    run(s, () => {
      for (const b of s.bond.values()) if (b === 0) splits++;
      for (const k of s.strokes) if (k.kick > 60) shot++;
    });
    expect(splits).toBeGreaterThan(0);
    expect(shot).toBeGreaterThan(0);
  });

  test("usually show two or three at a time on the rule", () => {
    const s = strokes(0);
    let frames = 0;
    let seen = 0;
    run(s, () => {
      frames++;
      seen += s.strokes.filter((k) => {
        const { left, width } = place(k);
        return left + width > 0 && left < 100;
      }).length;
    });
    const mean = seen / frames;
    expect(mean).toBeGreaterThan(1.5);
    expect(mean).toBeLessThan(3.5);
  });

  test("are as long as fast, within the artboard's 2.5 to 28 %", () => {
    const s = strokes(0);
    run(s, () => {
      for (const k of s.strokes) {
        expect(k.len).toBeGreaterThanOrEqual(2.5);
        expect(k.len).toBeLessThanOrEqual(28);
      }
    });
  });

  test("a slow frame moves them no further than 50 ms would", () => {
    const a = strokes(0);
    const b = strokes(0);
    advance(a, 3, 1, seeded(1));
    for (let n = 0; n < 4; n++) step(b, 0.0125, 1, seeded(1));
    expect(a.strokes.map((k) => k.x)).toEqual(b.strokes.map((k) => k.x));
  });
});
