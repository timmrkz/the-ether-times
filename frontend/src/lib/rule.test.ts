import { describe, expect, test } from "vitest";
import { follow, gone, leaving, moving, reach, stepOf, wholeRun } from "./rule";

const ruleSource = Object.values(
  import.meta.glob("../components/Rule.svelte", { query: "?raw", import: "default", eager: true }),
)[0] as string;

describe("the rule of work in hand", () => {
  test("keeps one lap while work grows, and fills it", () => {
    const see = follow();
    const a = see(0.2);
    const b = see(0.6);
    const c = see(1);
    expect([a.phase, b.phase, c.phase]).toEqual(["working", "working", "full"]);
    expect(new Set([a.lap, b.lap, c.lap]).size).toBe(1);
  });

  test("is gone once its lap ran off, and back for the next work", () => {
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
    // Full, those still on their way run off, and only then it is still.
    const full = see(1);
    expect(moving(full, -1, false)).toBe(true);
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

  // Collect and Find rest at -1 with their rule off, and start
  // with their share known. Taken for waiting, the rule waited for
  // strokes to leave that were never drawn, and showed strokes for the
  // whole run, found by Tim on 14 December 2026.
  test("starts with what is done when it is turned on with the share known", () => {
    const see = follow();
    see(-1, false);
    const begun = see(0, true);
    expect(begun.phase).toBe("working");
    expect(begun.waited).toBe(false);
    expect(leaving(begun, -1, false)).toBe(false);
    // The next run after one that ended starts the same way.
    see(0.4, true);
    see(-1, false);
    const next = see(0, true);
    expect(next.lap).not.toBe(begun.lap);
    expect(leaving(next, begun.lap, false)).toBe(false);
  });

  test("forgets strokes that waited before it was turned off", () => {
    const see = follow();
    see(-1, true);
    see(-1, false);
    const begun = see(0.3, true);
    expect(begun.waited).toBe(false);
    expect(leaving(begun, -1, false)).toBe(false);
  });

  // Collect goes back to -1 the moment its run ends, as the rule is
  // turned off. What is done stays where it stood and fades with the
  // line, and a full rule runs off to its end, never gone in one frame.
  test("keeps what is done as it runs out", () => {
    const see = follow();
    see(-1, false);
    const working = see(0.83, true);
    const ending = see(-1, false);
    expect(ending).toMatchObject({ phase: "working", share: 0.83, lap: working.lap });
    expect(leaving(ending, -1, false)).toBe(false);
    const full = see(1, true);
    expect(see(-1, false)).toMatchObject({ phase: "full", share: 1, lap: full.lap });
  });

  test("still lets strokes leave that waited while it was on", () => {
    const see = follow();
    see(-1, false);
    see(-1, true);
    const begun = see(0.1, true);
    expect(leaving(begun, -1, false)).toBe(true);
  });

  test("leaves from waiting straight to full too", () => {
    const see = follow();
    see(-1);
    const full = see(1);
    expect(leaving(full, -1, false)).toBe(true);
  });

  // A Svelte transition on the rule that played as its button went kept
  // the button on screen beside the one that replaced it, Starting beside
  // Cancel, found by Tim. The rule comes and goes by CSS and its own on,
  // so nothing in it can hold what holds it.
  test("never holds the button it is in once the button goes", () => {
    expect(ruleSource).not.toMatch(/\b(transition|in|out):[A-Za-z]/);
    expect(ruleSource).toMatch(/@starting-style/);
  });

  // A setting read once left Publish on Sending for good, with Reduce
  // Motion turned on as its line ran off: every transition stops, and the
  // rule waited for the end of one.
  test("follows Reduce Motion while it is on the page", () => {
    expect(ruleSource).toMatch(/const still = \$derived\(prefersReducedMotion\.current\)/);
  });

  // Strokes sent off in the frame they came began where they were going,
  // so nothing moved, nothing ended and the rule showed strokes for good.
  test("strokes sent off in the frame they came still cross the rule", () => {
    const [leave, start] = [/\n  \.ahead\.going,/, /@starting-style \{\s*\.ahead\.going \{\s*transform: translateX\(-100%\)/].map((r) => ruleSource.search(r));
    expect(leave).toBeGreaterThan(0);
    // The start only counts after the rule it starts, both being as strong.
    expect(start).toBeGreaterThan(leave);
  });

  // Full, it turned white and slid off whole, which looked wrong to Tim on
  // 31 December 2026. A rule ends one way, full or not: its strokes run
  // off to the right and the line fades.
  test("ends one way, full or not", () => {
    expect(ruleSource).toMatch(/\.ahead\.going,\s*\.inside\.going \{\s*transform: translateX\(100%\)/);
    expect(ruleSource).toMatch(/ending: ending \|\| draining/);
    expect(ruleSource.match(/background: var\(--text\)/g)).toHaveLength(1);
  });

  // What is done slid in past where the work stood and came back, which
  // read as work going backwards, found by Tim. An easing curve whose
  // points stay between 0 and 1 never goes past where it ends.
  test("moves only forward: no easing on the rule goes past its end", () => {
    const curves = [...ruleSource.matchAll(/cubic-bezier\(([^)]*)\)/g)].map((m) => m[1].split(",").map(Number));
    expect(curves.length).toBeGreaterThan(0);
    for (const [, y1, , y2] of curves) {
      expect([y1, y2].every((y) => y >= 0 && y <= 1)).toBe(true);
    }
  });
});

// The rule fills once over a whole run of several steps, each an equal
// part, so it never starts over at the next step, and a step skipped is
// passed over.
describe("a whole run on the rule", () => {
  const steps = ["a", "b", "c", "d"];
  test("fills once from the first step to the last", () => {
    expect(wholeRun(steps, "a", 0, 0)).toBe(0);
    expect(wholeRun(steps, "a", 1, 2)).toBe(0.125);
    expect(wholeRun(steps, "b", 0, 0)).toBe(0.25);
    expect(wholeRun(steps, "d", 3, 3)).toBe(1);
    expect(wholeRun(steps, "c", 5, 4)).toBe(0.75);
    expect(stepOf(steps, "c")).toBe("3 of 4");
  });

  // Each step takes the share of the time it took the last run, so a
  // step of seconds before one of minutes passes in a sliver, and a step
  // the last run did not time still takes a twentieth.
  test("gives each step the share of the time it took the last run", () => {
    const took = { a: 1_000, b: 9_000, c: 0, d: 10_000 };
    expect(wholeRun(steps, "b", 0, 0, took)).toBeCloseTo(1_000 / 21_000);
    expect(wholeRun(steps, "b", 1, 2, took)).toBeCloseTo(5_500 / 21_000);
    expect(wholeRun(steps, "d", 0, 0, took)).toBeCloseTo(11_000 / 21_000);
    expect(wholeRun(steps, "d", 1, 1, took)).toBeCloseTo(1);
    expect(wholeRun(steps, "b", 0, 0, {})).toBe(0.25);
  });

  // By units of work, a step takes the time one unit took last time,
  // times the units it has now: judging 60 stories at 1 s each is twice
  // the rule of last time's 30, and a step with no count keeps its time.
  test("shares a run by its units of work", () => {
    const steps = ["read", "judge"];
    const took = { read: 30_000, judge: 30_000 };
    expect(wholeRun(steps, "judge", 0, 60, took)).toBeCloseTo(0.5);
    expect(wholeRun(steps, "judge", 0, 60, took, { last: { judge: 30 }, now: { judge: 60 } })).toBeCloseTo(1 / 3);
    expect(wholeRun(steps, "judge", 0, 60, took, { last: { judge: 30 } })).toBeCloseTo(0.5);
    expect(wholeRun(steps, "judge", 60, 60, took, { last: { judge: 30 }, now: { judge: 60 } })).toBeCloseTo(1);
  });
});
