// The words of Performance: what a card, a line of what stands out, a run
// and a step say, see lib/performance.ts. The numbers are Go's, tested in
// internal/timings.
import { describe, expect, it } from "vitest";
import type { Measure, Outlier, PerformancePage, StepSum, TimedRunRow } from "./api";
import { card, change, inSeconds, outLine, runOf, seconds, shares, shownRuns, spent, stepRows } from "./performance";

const measure = (more: Partial<Measure>): Measure => ({ key: "judge", unit: "ms", usual: 1000, daily: false, more: true, points: [], ...more });
const run = (more: Partial<TimedRunRow>): TimedRunRow => ({ key: "a/1", name: "collect", began: 0, ms: 1000, end: "done", build: "", story: "", sources: 0, found: 0, judged: 0, updated: false, model: 0, waited: 0, behind: 0, ...more });
const step = (more: Partial<StepSum>): StepSum => ({ name: "read a source", source: 0, times: 1, usual: 1, high: 1, most: 1, all: 1, failed: 0, parts: [], ...more });
const page = (more: Partial<PerformancePage>): PerformancePage => ({ runs: [], measures: [], out: [], steps: [], asks: [], work: [], behind: [], starts: [], builds: { build: "", parts: [], changes: [] }, sources: { 1: "Lido", 2: "Aave" }, stories: { s1: "Fork is live" }, ...more });

describe("a time", () => {
  it("is always seconds, with three figures", () => {
    expect([412, 9994, 9996, 99_940, 99_960, 1_045_000].map(seconds)).toEqual(["0.41 s", "9.99 s", "10.0 s", "99.9 s", "100 s", "1,045 s"]);
  });
  it("has the same decimals all down a column", () => {
    expect([412, 1_045_000].map((ms) => inSeconds(ms))).toEqual(["0.41", "1,045.00"]);
  });
});

describe("a card", () => {
  it("says which way a number went, faster where more is better", () => {
    expect(change(measure({}), 1120)).toBe("12 % slower");
    expect(change(measure({ key: "speed", unit: "tokens", usual: 20 }), 22)).toBe("10 % faster");
    expect(change(measure({}), 1001)).toBe("as usual");
    expect(change(measure({ usual: 0 }), 1001)).toBe("");
  });
  it("tells a share apart by its points", () => {
    expect(change(measure({ key: "kept", unit: "percent", usual: 70 }), 64)).toBe("6 points less");
    expect(change(measure({ key: "kept", unit: "percent", usual: 70.2 }), 71)).toBe("1 point more");
  });
  it("shows the last, and the one the pointer is on with when it was", () => {
    const m = measure({ points: [{ run: "a/1", at: Date.UTC(2026, 11, 23, 12), value: 5000, of: 26, far: true }, { run: "a/2", at: Date.UTC(2026, 11, 24, 12), value: 1000, of: 26, far: false }] });
    expect(card(m, -1)).toMatchObject({ value: "1.00 s", sub: "a story, usually 1.00 s", far: false });
    expect(card(m, 0)).toMatchObject({ value: "5.00 s", change: "400 % slower", far: true });
    expect(card(m, 0).sub).toMatch(/^a story, 23 Dec \d\d:00$/);
    expect(card(m, -1).bars.map((b) => [b.run, b.share, b.says])).toEqual([["a/1", 1, "5.0"], ["a/2", 0.2, "1.0"]]);
  });
  it("has no numbers over bars too many for them", () => {
    const points = Array.from({ length: 9 }, (_, i) => ({ run: `a/${i}`, at: i, value: 1, of: 1, far: false }));
    expect(card(measure({ points }), -1).bars.every((b) => b.says === "")).toBe(true);
  });
});

describe("what stands out", () => {
  const line = (more: Partial<Outlier>) => outLine({ kind: "far", name: "judge", source: 0, ms: 5000, mb: 0, of: 9000, usual: 1000, times: 1, run: "a/7", at: 0, ...more }, page({}));
  it("says what it was and goes to its run", () => {
    expect(line({})).toMatchObject({ what: "Judging took far longer than usual", amount: "5.00 s, usually 1.00 s", to: { tab: "runs", run: "a/7" } });
    expect(line({ kind: "held", source: 1 })).toMatchObject({ what: "Lido held up a Collect", amount: "5.00 s of 9.00 s" });
    expect(line({ kind: "slot", name: "find sources and research" })).toMatchObject({ what: "An ask of the language model waited behind Find sources and Research" });
    expect(line({ kind: "failed", name: "research", times: 3 }).when).toMatch(/^3 times, the last /);
  });
  it("goes to its day on Mac for what leaves memory behind", () => {
    expect(line({ kind: "keeps", name: "dictate", mb: 1061.4, times: 5, at: Date.UTC(2026, 11, 24, 12) })).toMatchObject({ what: "Dictate leaves memory behind until the app closes", amount: "up to 1,061 MB", when: "in 5 starts of the app", to: { tab: "mac", day: "24 Dec" } });
  });
  it("goes to the sources for one that is slow every time", () => {
    expect(line({ kind: "slowest", source: 9, times: 6, of: 7 })).toMatchObject({ what: "A source since removed is the slowest source of most Collects", when: "6 of 7 Collects", to: { tab: "steps", step: "read a source" } });
  });
});

describe("the runs", () => {
  const collect = run({ sources: 214, judged: 1 });
  const research = run({ key: "a/2", name: "research", story: "s1", end: "failed" });
  it("say what they were of", () => {
    expect(runOf(collect, {})).toBe("214 sources, 1 story judged");
    expect(runOf(research, { s1: "Fork is live" })).toBe("Fork is live");
    expect(runOf(research, {})).toBe("");
    expect(runOf(run({ name: "open the app", updated: true }), {})).toBe("after an update");
  });
  it("are found by every word of what a row says", () => {
    const p = page({ runs: [collect, research] });
    expect(shownRuns(p, "FORK failed").map((r) => r.key)).toEqual(["a/2"]);
    expect(shownRuns(p, " ").length).toBe(2);
    expect(shownRuns(p, "fork collect")).toEqual([]);
  });
  it("say what their time was spent on, all of it", () => {
    expect(spent(run({ ms: 1000, model: 600, waited: 100 })).map((s) => [s.key, s.ms])).toEqual([["model", 600], ["waited", 100], ["rest", 300]]);
    expect(spent(run({ ms: 1000, model: 1000 })).map((s) => s.key)).toEqual(["model"]);
  });
});

describe("the steps", () => {
  const p = page({ steps: [step({ parts: [step({ source: 1 }), step({ source: 2 })] }), step({ name: "ask" })] });
  it("open on their parts, by name", () => {
    expect(stepRows(p, "", "language").map((s) => s.name)).toEqual(["ask"]);
    expect(stepRows(p, "read a source", "aav").map((s) => s.source)).toEqual([2]);
    expect(stepRows(p, "gone", "")).toEqual([]);
  });
  it("share their time, and one that took none is left out", () => {
    expect(shares([step({ name: "the fact check", all: 300 }), step({ name: "", all: 100 }), step({ name: "none", all: 0 })], "Nobody")).toEqual([
      { name: "The fact check", ms: 300, times: 1, part: 75, bar: 1 },
      { name: "Nobody", ms: 100, times: 1, part: 25, bar: 1 / 3 },
    ]);
  });
});
