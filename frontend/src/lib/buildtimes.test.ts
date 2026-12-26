// The words and places of the tab Builds of Performance, see
// lib/buildtimes.ts. Which times moved is Go's to say, tested in
// internal/timings.
import { describe, expect, it } from "vitest";
import type { BuildChange, BuildPart } from "./api";
import { buildDrawing, buildSaid, buildsSaid, changeSaid, columns, from, heights, partSays } from "./buildtimes";
import { sorted } from "./table";

const noon = new Date(2026, 11, 24, 12).getTime();
const hour = 3_600_000;
const [old, newer] = ["0.4.0-main.4cf3260", "0.4.0-pr582.d853301"];
const change = (more: Partial<BuildChange>): BuildChange => ({ key: "write", run: "a/1", at: noon, from: old, build: newer, before: 20_000, after: 11_600, spread: 3.2, runs_before: 5, runs_after: 6, moved: true, ...more });
// A part whose runs took times, an hour apart, on old before the run at to
// and on newer from there on.
const part = (times: number[], to = times.length, more: Partial<BuildPart> = {}): BuildPart => ({
  key: "write",
  runs: times.length,
  points: times.map((value, i) => ({ at: noon + i * hour, value, run: `a/${i}`, of: 0, far: false, build: i < to ? old : newer })),
  levels: [{ first: 0, usual: 20_000 }, ...(to < times.length ? [{ first: to, usual: 11_000 }] : [])],
  ...more,
});

describe("a build", () => {
  it.each([
    [newer, "PR #582", "d853301"],
    [old, "Branch main", "4cf3260"],
    ["0.4.0-local", "Made with make", ""],
    ["", "Not known", ""],
    ["0.4.0-pr582", "0.4.0-pr582", ""],
  ])("of version %s is %s", (version, name, commit) => {
    expect(buildSaid(version)).toEqual({ name, commit });
  });
});

describe("a change", () => {
  it("says how much faster or slower beside how much the runs before vary", () => {
    expect(changeSaid(change({}))).toBe("42 % faster, ± 3 %");
    expect(changeSaid(change({ after: 50_000, spread: 0.4 }))).toBe("150 % slower, ± 0 %");
    expect(changeSaid(change({ after: 20_040 }))).toBe("0 % slower, ± 3 %");
  });
  it("stands over how the newest build does so far, whichever way the moment is sorted", () => {
    const rows = [change({ key: "read", moved: false, at: noon + hour }), change({}), change({ key: "judge", at: noon - hour })];
    for (const down of [true, false]) expect(sorted(rows, columns, { key: "at", down }).at(-1)!.key).toBe("read");
    expect(rows.map(from)).toEqual(["Newest so far", "24 Dec 12:00", "24 Dec 11:00"]);
  });
});

describe("the table", () => {
  it("names the build before beside the one a time moved with, and finds both", () => {
    const [build] = columns.filter((c) => c.key === "build");
    expect(build.words!(change({}))).toBe("PR #582 d853301 after Branch main 4cf3260");
    expect(build.words!(change({ from: newer }))).toBe("");
  });
  it("tells two builds of one pull request apart by their commits", () => {
    expect(buildsSaid(change({}))).toEqual({ name: "PR #582", commit: "", after: "Branch main" });
    expect(buildsSaid(change({ from: "0.4.0-pr582.1a2b3c4" }))).toEqual({ name: "PR #582", commit: "d853301", after: "1a2b3c4" });
  });
  it("sorts a change by its share, not by its seconds", () => {
    const rows = [change({ key: "read", before: 100_000, after: 80_000 }), change({ key: "judge", before: 1_000, after: 500 }), change({ key: "write", before: 10_000, after: 12_000 })];
    expect(sorted(rows, columns, { key: "change", down: false }).map((c) => c.key)).toEqual(["judge", "read", "write"]);
  });
});

describe("the drawing", () => {
  const moved = part([20_000, 21_000, 19_000, 20_000, 20_500, 11_000, 11_500, 10_500, 11_000, 11_000], 5);
  it("steps where the time moved and names the build that came in there", () => {
    const d = buildDrawing(moved);
    expect(d.moves).toEqual([{ at: 0.5, name: "PR #582", left: false, row: 0 }]);
    expect(d.levels.map((l) => [l.from, l.to])).toEqual([[0, 0.5], [0.5, 1]]);
    expect(d.dots[5].says).toBe("24 Dec 17:00, PR #582 d853301: 11.0 s a story");
  });
  it("says so where a time moved with no new build", () => {
    const same = { ...moved, points: moved.points.map((p) => ({ ...p, build: old })) };
    expect(buildDrawing(same).moves[0].name).toBe("No new build");
  });
  it("keeps the names of moves close together on rows of their own, and one at the right end left of its line", () => {
    const many = part(Array.from({ length: 100 }, () => 10_000), 100, { levels: [0, 50, 55, 95].map((first) => ({ first, usual: 10_000 })) });
    expect(buildDrawing(many).moves.map((m) => [m.row, m.left])).toEqual([[0, false], [1, false], [0, true]]);
  });
  it("uses three rows for names, and keeps one left of its line from the name on its left", () => {
    const at = (...firsts: number[]) => buildDrawing(part(Array(100).fill(10_000), 100, { levels: [0, ...firsts].map((first) => ({ first, usual: 10_000 })) })).moves.map((m) => m.row);
    expect(at(10, 15, 20, 25, 60)).toEqual([0, 1, 2, 0, 0]);
    expect(at(70, 90)).toEqual([0, 1]);
    expect(at(50, 90)).toEqual([0, 0]);
  });
  it("lets one run held up for minutes point out of it, so the others are not pressed flat", () => {
    const d = buildDrawing(part([20_000, 20_000, 400_000]));
    expect(d.dots.map((x) => [x.share < 1, x.beyond])).toEqual([[true, false], [true, false], [false, true]]);
    expect(d.dots[0].share).toBeGreaterThan(0.2);
  });
  it("has the time over each run only while there is room", () => {
    expect(buildDrawing(part([20_000, 950])).dots.map((d) => d.number)).toEqual(["20.0", "0.95"]);
    expect(buildDrawing(part(Array(17).fill(20_000))).dots[0].number).toBe("");
  });
  it("draws its lines at round times", () => {
    expect([90, 1_100, 17_000, 340_000].map((ms) => heights(ms))).toEqual([
      { top: 100, lines: [20, 40, 60, 80, 100] },
      { top: 1_500, lines: [500, 1000, 1500] },
      { top: 20_000, lines: [5000, 10_000, 15_000, 20_000] },
      { top: 400_000, lines: [100_000, 200_000, 300_000, 400_000] },
    ]);
  });
  it("names a day once, where it begins", () => {
    expect(buildDrawing(part(Array(24).fill(20_000))).days).toEqual([{ at: 0, says: "24 Dec" }, { at: 0.5, says: "25 Dec" }]);
  });
  it("leaves out the name of a day too close to the one before", () => {
    const p = part(Array(100).fill(20_000));
    p.points.forEach((x, i) => (x.at = noon + (i < 50 ? 0 : i < 55 ? 1 : 2) * 24 * hour));
    expect(buildDrawing(p).days.map((d) => d.says)).toEqual(["24 Dec", "25 Dec"]);
  });
});

describe("the line over it", () => {
  it("says what a run usually takes now, and how that was before", () => {
    expect(partSays(part([20_000, 20_000, 20_000, 20_000, 20_000, 11_000, 11_000, 11_000, 11_000, 11_000], 5))).toBe("Usually 11.0 s a story since 24 Dec 17:00, 45 % faster than before");
  });
  it("says there is no step only from the runs on one can be found with", () => {
    expect(partSays(part([20_000]))).toBe("20.0 s a story in the one run so far. A step shows from 10 runs on");
    expect(partSays(part(Array(9).fill(20_000)))).toBe("20.0 s a story in the middle of 9 runs. A step shows from 10 on");
    expect(partSays(part(Array(10).fill(20_000)))).toBe("Usually 20.0 s a story, no step found in these days");
    expect(partSays(part([20_000, 20_000], 2, { runs: 12 }))).toBe("Usually 20.0 s a story, no step found in these days");
  });
  it("does not say one number of sources for all runs", () => {
    expect(partSays(part([20_000, 20_000], 2, { key: "read" }))).toBe("20.0 s in the middle of 2 runs. A step shows from 10 on");
  });
});
