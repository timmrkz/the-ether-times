import { describe, expect, test } from "vitest";
import { dashes, leave, left, ring, RING, turn, type Ring } from "./ring";

// The same chance every run, so a failure is the same failure again.
function seeded(seed: number): () => number {
  let s = seed;
  return () => {
    s = (s * 1664525 + 1013904223) % 2 ** 32;
    return s / 2 ** 32;
  };
}

// Turns the ring frame by frame at 60 frames a second, from frame `from`
// for `frames` frames, handing each frame to see with where every head
// and tail stood before it.
function frames(r: Ring, from: number, count: number, chance: () => number, see: (before: { head: number; tail: number }[]) => void) {
  for (let f = from; f < from + count; f++) {
    const before = r.set.strokes.map((k) => ({ head: k.run, tail: k.run - k.len }));
    turn(r, f / 60, chance);
    see(before);
  }
}

describe("the strokes round the mark of a story", () => {
  test("come in at the top, one after another", () => {
    const r = ring(3);
    const chance = seeded(5);
    turn(r, 0, chance);
    expect(dashes(r).every((d) => d === null)).toBe(true);
    let first = -1;
    frames(r, 1, 120, chance, () => {
      const shown = dashes(r).filter((d) => d !== null);
      if (first < 0 && shown.length > 0) {
        first = shown.length;
        // The first one shows from the top, never somewhere else.
        expect(shown[0]!.from).toBe(0);
      }
    });
    expect(first).toBe(1);
  });

  test("never stop and never run back while the work waits, the tail too", () => {
    const r = ring(0);
    const chance = seeded(7);
    turn(r, 0, chance);
    frames(r, 1, 60 * 120, chance, (before) => {
      for (const [i, k] of r.set.strokes.entries()) {
        expect(k.run).toBeGreaterThan(before[i].head);
        expect(k.run - k.len).toBeGreaterThanOrEqual(before[i].tail - 1e-9);
      }
    });
  });

  test("always show at least one stroke once they have come in", () => {
    const r = ring(11);
    const chance = seeded(2);
    frames(r, 0, 60, chance, () => {});
    frames(r, 60, 60 * 120, chance, () => {
      expect(dashes(r).some((d) => d !== null)).toBe(true);
    });
  });

  test("draw a stroke over the top whole, as one dash", () => {
    const r = ring(0);
    const chance = seeded(9);
    let over = 0;
    frames(r, 0, 60 * 30, chance, () => {
      for (const d of dashes(r)) {
        if (!d) continue;
        expect(d.from).toBeGreaterThanOrEqual(0);
        expect(d.from).toBeLessThan(RING);
        expect(d.length).toBeGreaterThan(0);
        expect(d.length).toBeLessThan(RING);
        if (d.from + d.length > RING) over++;
      }
    });
    expect(over).toBeGreaterThan(0);
  });

  test("once the work has ended, run on to the top and leave there, within 2.5 s", () => {
    for (const seed of [0, 4, 9, 13]) {
      const r = ring(seed);
      const chance = seeded(seed + 1);
      frames(r, 0, 60 * 7, chance, () => {});
      leave(r, 7);
      const ends = r.ends!;
      let gone = -1;
      frames(r, 60 * 7, 60 * 3, chance, (before) => {
        for (const [i, k] of r.set.strokes.entries()) {
          // Still only forward, quicker or not.
          expect(k.run).toBeGreaterThan(before[i].head);
          // Nothing is drawn past the top where a stroke leaves.
          const d = dashes(r)[i];
          if (d) expect(Math.floor(k.run - k.len) + d.length).toBeLessThanOrEqual(ends[i] + 1);
        }
        if (gone < 0 && left(r)) gone = r.last;
      });
      expect(gone, `seed ${seed}`).toBeGreaterThan(0);
      expect(gone - 7, `seed ${seed}`).toBeLessThan(2.5);
      expect(dashes(r).every((d) => d === null)).toBe(true);
    }
  });

  test("never show a stroke that had not come in when the work ended", () => {
    const r = ring(0);
    const chance = seeded(3);
    // Two frames: the first stroke has come in, the others not yet.
    turn(r, 0, chance);
    turn(r, 0.1, chance);
    leave(r, 0.1);
    const late = r.set.strokes.map((k) => k.run <= 0);
    expect(late.some(Boolean)).toBe(true);
    frames(r, 7, 60 * 3, chance, () => {
      for (const [i, d] of dashes(r).entries()) if (late[i]) expect(d).toBeNull();
    });
    expect(left(r)).toBe(true);
  });

  test("a work that ends twice leaves once, from where it first ended", () => {
    const r = ring(0);
    const chance = seeded(4);
    frames(r, 0, 120, chance, () => {});
    leave(r, 2);
    const ends = r.ends;
    leave(r, 3);
    expect(r.ends).toBe(ends);
    expect(r.leftAt).toBe(2);
  });
});
