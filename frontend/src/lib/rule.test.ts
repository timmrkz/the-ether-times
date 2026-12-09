import { describe, expect, test } from "vitest";
import { follow, gone, moving } from "./rule";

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
});
