import { describe, expect, test } from "vitest";
import { dashes, HEAD, leave, left, next, reachOf, ring, RING, turn, within, type Ring } from "./ring";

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

  test("go quicker once the work has ended, so none is left behind for long", () => {
    for (const seed of [0, 4, 9, 13]) {
      const r = ring(seed);
      const chance = seeded(seed + 1);
      frames(r, 0, 60 * 7 - 18, chance, () => {});
      // How far the strokes went in the 0.3 s before the end, and in
      // 0.3 s once the hurry is reached, before any has left.
      const from = r.set.strokes.map((k) => k.run);
      frames(r, 60 * 7 - 18, 18, chance, () => {});
      const before = r.set.strokes.reduce((sum, k, i) => sum + k.run - from[i], 0);
      leave(r, 7);
      frames(r, 60 * 7, 24, chance, () => {});
      const mid = r.set.strokes.map((k) => k.run);
      frames(r, 60 * 7 + 24, 18, chance, () => {});
      const after = r.set.strokes.reduce((sum, k, i) => sum + k.run - mid[i], 0);
      expect(after / before, `seed ${seed}`).toBeGreaterThan(1.8);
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

describe("the phases of the mark of a story", () => {
  const at = (busy: boolean, still = false, left = false, ended = false, seen = true) => ({ busy, still, seen, left, ended });

  test("drafting starts the strokes, and its end lets them leave", () => {
    expect(next("rest", at(false))).toBe("rest");
    expect(next("rest", at(true))).toBe("waiting");
    expect(next("waiting", at(true))).toBe("waiting");
    expect(next("waiting", at(false))).toBe("leaving");
  });

  test("the ring fills only once every stroke has left, and rests once the bounce has ended", () => {
    expect(next("leaving", at(false))).toBe("leaving");
    expect(next("leaving", at(false, false, true))).toBe("finishing");
    expect(next("finishing", at(false))).toBe("finishing");
    expect(next("finishing", at(false, false, false, true))).toBe("rest");
  });

  test("drafting again never cuts what has begun: the strokes leave and the bounce ends first", () => {
    expect(next("leaving", at(true))).toBe("leaving");
    expect(next("leaving", at(true, false, true))).toBe("waiting");
    expect(next("finishing", at(true))).toBe("finishing");
    expect(next("finishing", at(true, false, false, true))).toBe("waiting");
  });

  test("under Reduce Motion the mark is back at rest as soon as the work ends", () => {
    expect(next("rest", at(true, true))).toBe("waiting");
    expect(next("waiting", at(false, true))).toBe("rest");
  });

  test("out of sight the work ends at once, and what had begun is done with", () => {
    const unseen = (busy: boolean) => at(busy, false, false, false, false);
    expect(next("rest", unseen(true))).toBe("waiting");
    expect(next("waiting", unseen(true))).toBe("waiting");
    expect(next("waiting", unseen(false))).toBe("rest");
    expect(next("leaving", unseen(false))).toBe("rest");
    expect(next("leaving", unseen(true))).toBe("waiting");
    expect(next("finishing", unseen(false))).toBe("rest");
    expect(next("finishing", unseen(true))).toBe("waiting");
  });
});

// Once how far the turn came is known, the ring fills from the top, a
// little way round from the start, and the strokes run only inside what
// is filled, as Tim chose on 17 December 2026.
describe("the fill of a turn", () => {
  test("starts a little way round and reaches the top again once done", () => {
    expect(reachOf(0)).toBe(HEAD);
    expect(reachOf(-1)).toBe(HEAD);
    expect(reachOf(1)).toBe(RING);
    expect(reachOf(2)).toBe(RING);
    expect(reachOf(0.5)).toBeCloseTo(HEAD + (RING - HEAD) / 2);
  });

  test("cuts the strokes to what is filled", () => {
    expect(within({ from: 10, length: 20 }, 50)).toEqual({ from: 10, length: 20 });
    expect(within({ from: 40, length: 20 }, 50)).toEqual({ from: 40, length: 10 });
    expect(within({ from: 60, length: 20 }, 50)).toBeNull();
    // Over the top, only the part that came round again shows.
    expect(within({ from: 90, length: 20 }, 50)).toEqual({ from: 0, length: 10 });
    expect(within({ from: 90, length: 20 }, 5)).toEqual({ from: 0, length: 5 });
    expect(within(null, 50)).toBeNull();
  });

  // Whatever the strokes do, a stroke cut to the fill never reaches past
  // it, never starts before the top and is never empty.
  test("never draws past the fill", () => {
    const r = ring(7);
    for (let i = 0; i < 400; i++) {
      turn(r, i / 30, () => 0.5);
      const fill = reachOf((i % 100) / 100);
      for (const d of dashes(r).map((d) => within(d, fill))) {
        if (!d) continue;
        expect(d.from).toBeGreaterThanOrEqual(0);
        expect(d.length).toBeGreaterThan(0);
        expect(d.from + d.length).toBeLessThanOrEqual(fill + 1e-9);
      }
    }
  });
});
