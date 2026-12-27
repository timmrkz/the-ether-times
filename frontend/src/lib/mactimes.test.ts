// The drawing of a day on the tab Mac of Performance, see
// lib/mactimes.ts. What was left behind is Go's to say, tested in
// internal/timings.
import { describe, expect, it } from "vitest";
import type { MacStart, MacTaken, TimedRunRow } from "./api";
import { daySays, hours, levels, macDays, macDrawing } from "./mactimes";

const noon = new Date(2026, 11, 24, 12).getTime();
const minute = 60_000;
const taken = (after: number, appMB: number, more: Partial<MacTaken> = {}): MacTaken => ({ at: noon + after * minute, appMB, windowMB: 200, name: "dictate", begins: false, run: "a/1", ...more });
const start = (more: Partial<MacStart>): MacStart => ({ app: "a", build: "", taken: [], rests: [], kept: [], ...more });
const run = (key: string, name: string, after: number): TimedRunRow => ({ key, name, began: noon + after * minute, ms: minute, end: "done", build: "", story: "", sources: 0, found: 0, judged: 0, updated: false, model: 0, waited: 0, behind: 0 });

describe("a day", () => {
  const night = start({ app: "b", taken: [taken(11 * 60, 700), taken(13 * 60, 900)] });
  it("holds every start of the app in it, the newest day first, and one past midnight in both", () => {
    const days = macDays([night, start({ taken: [taken(0, 800)] })]);
    expect(days.map((d) => [d.day, d.starts.map((s) => [s.of.app, s.taken.length])])).toEqual([["25 Dec", [["b", 1]]], ["24 Dec", [["a", 1], ["b", 1]]]]);
  });
  it("says the most the app held, what it held last and how often it was opened", () => {
    const days = macDays([night, start({ taken: [taken(0, 800), taken(1, 1900), taken(2, 1300)] })]);
    expect(days.map(daySays)).toEqual(["1,100 MB at most, 1,100 MB at the last reading, 1 start of the app", "2,100 MB at most, 900 MB at the last reading, 2 starts of the app"]);
  });
});

describe("its drawing", () => {
  const one = (s: MacStart) => macDays([s])[0];
  const left = start({
    taken: [taken(0, 800, { begins: true }), taken(1, 1300), taken(9, 1300, { begins: true, run: "a/2", name: "write" }), taken(10, 1300, { run: "a/2", name: "write" })],
    kept: [{ run: "a/1", name: "dictate", at: noon + minute, mb: 500 }],
    rests: [{ from: noon + minute, to: noon + 9 * minute, percent: 250 }],
  });
  it("holds what a run left behind apart from there on, and marks the run", () => {
    const d = macDrawing(one(left), [run("a/2", "write", 9), run("a/1", "dictate", 0), run("b/1", "collect", -24 * 60)]);
    const after = d.stretches.find((s) => s.key === "a/1")!;
    expect([after.from, after.to, after.app, after.kept, after.page]).toEqual([0.1, 0.9, 800 / 1500, 500 / 1500, 200 / 1500]);
    expect(after.says).toMatch(/dictate ended: the app 1,300 MB, its page 200 MB, 500 MB of it left behind$/i);
    expect(d.stretches.find((s) => s.key === "a/0")!.kept).toBe(0);
    expect(d.lanes.map((l) => [l.name, l.bars.map((b) => b.kept)])).toEqual([["Dictate", [true]], ["Write", [false]]]);
  });
  it("starts anew with the app, with nothing left behind by the start before", () => {
    const next = start({ app: "b", taken: [taken(20, 800, { run: "b/1" })] });
    const drawn = macDrawing(macDays([next, left])[0], []).stretches;
    // The start before is drawn to its last reading and no further.
    expect(drawn.find((s) => s.key === "a/3")).toMatchObject({ from: 0.5, to: 0.5 });
    expect(drawn.find((s) => s.key === "b/0")).toMatchObject({ from: 1, kept: 0 });
  });
  it("fills a rest with more than one core whole, never over its edge", () => {
    expect(macDrawing(one(left), []).rests.map((r) => r.share)).toEqual([1]);
  });
  // Two readings of the same moment lie on one pixel, and so do many of a
  // day, where the last drawn hid the most the line over it names.
  it("draws the highest last, so no lower one hides it", () => {
    const d = macDrawing(one(start({ taken: [taken(0, 800), taken(5, 1900), taken(5, 850), taken(600, 900)] })), []);
    expect(d.stretches.map((s) => s.key)).toEqual(["a/0", "a/2", "a/3", "a/1"]);
  });
});

describe("its marks", () => {
  it("has the hours on the clock's own marks, at most eight and one more", () => {
    expect(hours(noon + 10 * minute, noon + 185 * minute).map((t) => (t - noon) / minute)).toEqual([30, 60, 90, 120, 150, 180]);
    expect(hours(noon, noon + 24 * 60 * minute)).toHaveLength(9);
  });
  it("has a few round levels, the top one over the most", () => {
    expect(levels(2039)).toEqual({ top: 2500, lines: [500, 1000, 1500, 2000, 2500] });
    expect(levels(0).top).toBe(50);
  });
});
