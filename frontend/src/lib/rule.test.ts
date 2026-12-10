import { describe, expect, test } from "vitest";
import { follow, gone, leaving, lineIn, lineOut, moving, reach, strokesIn, strokesOut } from "./rule";

describe("the rule of work in hand", () => {
  test("keeps one lap while work grows, and fills it", () => {
    const see = follow();
    const a = see(0.2);
    const b = see(0.6);
    const c = see(1);
    expect([a.phase, b.phase, c.phase]).toEqual(["working", "working", "full"]);
    expect(new Set([a.lap, b.lap, c.lap]).size).toBe(1);
  });

  test("is gone once its lap drained, and back for the next work", () => {
    const see = follow();
    see(0.5);
    const full = see(1);
    expect(gone(full, full.lap)).toBe(true);
    // Work starting over is a new lap, so the rule is there again.
    const again = see(0.2);
    expect(gone(again, full.lap)).toBe(false);
    expect(again.lap).not.toBe(full.lap);
  });

  test("comes back after waiting, even straight to full", () => {
    const see = follow();
    const first = see(1);
    see(-1);
    const second = see(1);
    expect(second.lap).not.toBe(first.lap);
    expect(gone(second, first.lap)).toBe(false);
  });

  test("moves its strokes only while there is work and motion is welcome", () => {
    const see = follow();
    expect(moving(see(-1), -1, false)).toBe(true);
    expect(moving(see(0.4), -1, false)).toBe(true);
    expect(moving(see(0.4), -1, true)).toBe(false);
    const full = see(1);
    expect(moving(full, -1, false)).toBe(false);
    expect(moving(full, full.lap, false)).toBe(false);
  });

  test("shows begun work at once: the head at the start, all of it at the end", () => {
    // A 20 GB model one percent in was under a pixel of a Cancel button.
    expect(reach(0)).toBe("calc(var(--rule-head) + (100% - var(--rule-head)) * 0)");
    expect(reach(0.5)).toBe("calc(var(--rule-head) + (100% - var(--rule-head)) * 0.5)");
    expect(reach(1)).toBe("calc(var(--rule-head) + (100% - var(--rule-head)) * 1)");
  });

  test("never reaches back past the head or on past the end", () => {
    expect(reach(-1)).toBe(reach(0));
    expect(reach(2)).toBe(reach(1));
  });

  test("lets the waiting strokes leave before what is done comes in", () => {
    const see = follow();
    see(-1);
    const begun = see(0);
    expect(begun.waited).toBe(true);
    expect(leaving(begun, -1, false)).toBe(true);
    // Once they have left, the lap shows what is done.
    expect(leaving(see(0.2), begun.lap, false)).toBe(false);
    // Under Reduce Motion nothing leaves.
    expect(leaving(begun, -1, true)).toBe(false);
  });

  test("has nothing to leave when work never waited", () => {
    const see = follow();
    const begun = see(0.3);
    expect(begun.waited).toBe(false);
    expect(leaving(begun, -1, false)).toBe(false);
    // Work starting over without waiting has nothing to leave either.
    const again = see(0.1);
    expect(again.lap).not.toBe(begun.lap);
    expect(leaving(again, begun.lap, false)).toBe(false);
  });

  test("leaves from waiting straight to full too", () => {
    const see = follow();
    see(-1);
    const full = see(1);
    expect(leaving(full, -1, false)).toBe(true);
  });

  // A Svelte transition calls css with t from 0 to 1 coming in and from 1
  // to 0 going out, and u as 1 - t. Svelte eases by how far through it is:
  // coming in t is easing(p), going out u is, as measured in the preview.
  test("brings the waiting strokes in from the left and sends them out to the right", () => {
    const come = strokesIn(false);
    expect(come.css!(0, 1)).toBe("transform: translateX(-100%)");
    expect(come.css!(1, 0)).toBe("transform: translateX(0%)");
    const go = strokesOut(false, false);
    expect(go.css!(1, 0)).toBe("transform: translateX(0%)");
    expect(go.css!(0, 1)).toBe("transform: translateX(100%)");
  });

  test("eases each way: quick then slowing in, slow then quicker out", () => {
    const { easing } = strokesIn(false);
    // Coming in, most of the way is done in the first third.
    expect(easing!(1 / 3)).toBeGreaterThan(0.6);
    // Going out, the strokes have moved little a third of the way through
    // and most in the last third.
    const out = strokesOut(false, false);
    const moved = (p: number) => out.easing!(p);
    expect(moved(1 / 3)).toBeLessThan(0.1);
    expect(moved(2 / 3)).toBeLessThan(0.4);
  });

  test("fades the line out late, once the strokes are nearly gone", () => {
    const out = lineOut(false);
    const shown = (p: number) => 1 - out.easing!(p);
    expect(shown(1 / 2)).toBeGreaterThan(0.8);
    expect(shown(1)).toBe(0);
    expect(lineIn(false).duration).toBeGreaterThan(0);
  });

  test("takes no time under Reduce Motion, or for strokes that already left", () => {
    for (const m of [strokesIn(true), strokesOut(true, false), strokesOut(false, true), lineIn(true), lineOut(true)]) {
      expect(m.duration).toBe(0);
    }
  });
});
