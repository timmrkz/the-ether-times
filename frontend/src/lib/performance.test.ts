// The words of Performance: what a card says, see lib/performance.ts. What a run
// says is in timedruns.test.ts. The numbers are Go's, tested in internal/timings.
import { describe, expect, it } from "vitest";
import type { Measure } from "./api";
import { beside, card, change, inSeconds, named, onOverview, partNamed, seconds, shares } from "./performance";

const measure = (more: Partial<Measure>): Measure => ({ key: "judge", unit: "ms", usual: 1000, daily: false, more: true, points: [], ...more });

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
  it("says why the one shown took longer in the place of what is usual", () => {
    const m = measure({ points: [{ run: "a/1", at: 0, value: 1000, of: 26, far: false }, { run: "a/2", at: 1, value: 5000, of: 26, far: true }] });
    const why = (p: { run: string }) => (p.run === "a/2" ? "Judged 90 stories, usually 26" : "");
    expect(card(m, -1, why).sub).toBe("Judged 90 stories, usually 26");
    expect(card(m, 0, why).sub).toMatch(/^a story, /);
  });
  it("has no numbers over bars too many for them", () => {
    const points = Array.from({ length: 9 }, (_, i) => ({ run: `a/${i}`, at: i, value: 1, of: 1, far: false }));
    expect(card(measure({ points }), -1).bars.every((b) => b.says === "")).toBe(true);
  });
});

describe("what the language model did", () => {
  it("share their time, and one that took none is left out", () => {
    expect(shares([{ name: "the fact check", times: 1, all: 300 }, { name: "", times: 1, all: 100 }, { name: "none", times: 1, all: 0 }], "Nobody")).toEqual([
      { name: "The fact check", ms: 300, times: 1, part: 75, bar: 1 },
      { name: "Nobody", ms: 100, times: 1, part: 25, bar: 1 / 3 },
    ]);
  });
});

it("every tile of Overview is a measure with words", () => {
  expect(onOverview.map(partNamed)).toEqual(["Collect", "Research", "Dictate", "Find after Collect", "Language model", "Open the app"]);
  expect([1, 2].map((n) => beside(n).map(partNamed))).toEqual([
    ["Collect", "Research", "Dictate", "Language model", "Open the app"],
    ["Collect", "Research", "Dictate", "Open the app"],
  ]);
});

it("a run is called what the app calls it on the screen, on every page alike", () => {
  expect(["check the user's words", "find sources", "open the app"].map(named)).toEqual(["Check your words", "Find", "Open the app"]);
});
