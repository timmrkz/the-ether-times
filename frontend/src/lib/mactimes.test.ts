// The drawing of a start of the app on the tab Mac of Performance, see
// lib/mactimes.ts. What was left behind is Go's to say, tested in
// internal/timings.
import { describe, expect, it } from "vitest";
import type { MacStart, MacTaken, TimedRunRow } from "./api";
import { hours, levels, macDrawing, startNamed, startSays } from "./mactimes";

const noon = new Date(2026, 11, 24, 12).getTime();
const minute = 60_000;
const taken = (after: number, appMB: number, more: Partial<MacTaken> = {}): MacTaken => ({ at: noon + after * minute, appMB, windowMB: 200, name: "dictate", begins: false, run: "a/1", ...more });
const start = (more: Partial<MacStart>): MacStart => ({ app: "a", build: "", taken: [], rests: [], kept: [], ...more });
const run = (key: string, name: string, after: number): TimedRunRow => ({ key, name, began: noon + after * minute, ms: minute, end: "done", build: "", story: "", sources: 0, found: 0, judged: 0, model: 0, waited: 0 });

describe("a start of the app", () => {
  it("is named by its first and last reading, the day once where it is one", () => {
    expect(startNamed(start({ taken: [taken(0, 800), taken(125, 800)] }))).toBe("24 Dec 12:00 to 14:05");
    expect(startNamed(start({ taken: [taken(0, 800), taken(24 * 60, 800)] }))).toBe("24 Dec 12:00 to 25 Dec 12:00");
  });
  it("says the most it held and what it held last, the page with it", () => {
    expect(startSays(start({ taken: [taken(0, 800), taken(1, 1900), taken(2, 1300)] }))).toBe("2,100 MB at most, 1,500 MB at the last reading");
  });
});

describe("its drawing", () => {
  const left = start({
    taken: [taken(0, 800, { begins: true }), taken(1, 1300), taken(9, 1300, { begins: true, run: "a/2", name: "write" }), taken(10, 1300, { run: "a/2", name: "write" })],
    kept: [{ run: "a/1", name: "dictate", at: noon + minute, mb: 500 }],
    rests: [{ from: noon + minute, to: noon + 9 * minute, percent: 250 }],
  });
  it("holds what a run left behind apart from there on, and marks the run", () => {
    const d = macDrawing(left, [run("a/2", "write", 9), run("a/1", "dictate", 0), run("b/1", "collect", 0)]);
    const after = d.stretches.find((s) => s.key === "1")!;
    expect([after.from, after.to, after.app, after.kept, after.page]).toEqual([0.1, 0.9, 800 / 1500, 500 / 1500, 200 / 1500]);
    expect(after.says).toMatch(/dictate ended: the app 1,300 MB, its page 200 MB, 500 MB of it left behind$/i);
    expect(d.stretches.find((s) => s.key === "0")!.kept).toBe(0);
    expect(d.lanes.map((l) => [l.name, l.bars.map((b) => b.kept)])).toEqual([["Dictate", [true]], ["Write", [false]]]);
  });
  it("fills a rest with more than one core whole, never over its edge", () => {
    expect(macDrawing(left, []).rests.map((r) => r.share)).toEqual([1]);
  });
  // Two readings of the same moment lie on one pixel, and so do many of a
  // day, where the last drawn hid the most the line over it names.
  it("draws the highest last, so no lower one hides it", () => {
    const d = macDrawing(start({ taken: [taken(0, 800), taken(5, 1900), taken(5, 900), taken(600, 900)] }), []);
    expect(d.stretches.map((s) => s.key)).toEqual(["0", "2", "1"]);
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
