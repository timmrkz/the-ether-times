import { describe, expect, test } from "vitest";

import type { LabCurve, Laboratory, LabOutcome, LabTest } from "./api";
import { chart, columns, labView, liveOf, percent, poured, pressed, shownCases, summary, valuesAt } from "./laboratory";

const now = new Date(2026, 11, 27, 15, 0);
const outcome = (no: number, came: LabOutcome["came"], more: Partial<LabOutcome> = {}): LabOutcome => ({ no, came, headline: "A story", said: "28 of 29 facts", ms: 30_000, ...more });
const one: LabTest = { key: "own", tab: "Own facts only", name: "Better?", does: "Drafts twice.", costs: "Costs nothing.", seconds: 30, cases: 12, came: [], says: { told: "Drafted twice", whole: "Nothing to leave out" }, means: "", head: "Left out" };
const idle: Laboratory = { tests: [one, { ...one, key: "other", cases: 15, seconds: 55 }], running: false, stopping: false, waiting: false, done: 0, total: 27, seconds: 1185, ended: null, error: "", live: null };

describe("the Laboratory", () => {
  test("says how long a run takes and what it costs before the first press", () => {
    expect(labView(idle, now)).toMatchObject({ button: "Run the tests", press: "start", status: "About 20 min, costs nothing" });
    expect(summary(one)).toBe("12 to try, about 6 min");
  });

  test("shows each press at once, goes on after a stop and runs anew after the end", () => {
    const run = pressed(idle, "start");
    expect(labView(run, now)).toMatchObject({ button: "Running", press: "stop", busy: true, fraction: 0, status: "0 of 27, about 20 min left" });
    expect(labView({ ...run, waiting: true }, now).status).toBe("0 of 27, waiting behind research");
    const stopping = pressed({ ...run, done: 9 }, "stop");
    expect(labView(stopping, now)).toMatchObject({ button: "Stopping", press: "", busy: true, fraction: 1 / 3 });
    const stopped = { ...idle, done: 9, seconds: 915 };
    expect(labView(stopped, now)).toMatchObject({ button: "Continue", press: "start", status: "9 of 27 tried, about 15 min left, costs nothing" });
    expect(pressed(stopped, "start").done).toBe(9);
    const ended = { ...idle, done: 27, ended: new Date(2026, 11, 27, 14, 5).toISOString(), tests: [{ ...one, came: [outcome(1, "told")] }] };
    expect(labView(ended, now)).toMatchObject({ button: "Run again", status: "Ended at 14:05, again takes about 20 min" });
    expect(pressed(ended, "start")).toMatchObject({ done: 0, running: true, tests: [{ came: [] }] });
  });

  test("says why it did not run", () => {
    expect(labView({ ...idle, error: "The tests need the language model." }, now)).toMatchObject({ press: "start", status: "Did not run", info: "The tests need the language model." });
  });

  test("shows the cases that came to what was clicked, and those that hold the words typed", () => {
    const t = { ...one, came: [outcome(1, "whole"), outcome(2, "told"), outcome(3, "failed", { why: "the server is gone" }), outcome(4, "told", { headline: "Fork is live" })] };
    const nos = (typed: string) => shownCases(t, typed).map((o) => o.no);
    expect(nos("")).toEqual([1, 2, 3, 4]);
    expect(nos('came:"drafted twice"')).toEqual([2, 4]);
    expect(nos("came:failed")).toEqual([3]);
    expect(nos('came:"drafted twice" fork')).toEqual([4]);
    expect(nos("server")).toEqual([3]);
  });

  test("counts what came of a test, and says why where it failed", () => {
    expect(summary({ ...one, came: [outcome(1, "whole"), outcome(2, "told"), outcome(3, "told"), outcome(4, "failed")] })).toBe("4 of 12 tried: 2 drafted twice, 1 nothing to leave out, 1 failed");
    expect(summary({ ...one, says: { told: "Answered" }, came: [outcome(1, "gone"), outcome(2, "told")] })).toBe("2 of 12 tried: 1 answered, 1 gone");
    const said = columns(one).find((c) => c.key === "said")?.words;
    expect(said?.(outcome(1, "told"))).toBe("28 of 29 facts");
    expect(said?.(outcome(1, "failed", { why: "the server is gone" }))).toBe("the server is gone");
  });
});

describe("the curves of the memories", () => {
  const curve = (key: string, order: number, asked: number[], held: number[] = []): LabCurve => ({
    name: key,
    key,
    order,
    texts: asked.length * 250,
    of: 1000,
    size: "one word",
    asked: asked.map((found, i) => ({ texts: (i + 1) * 250, found })),
    held: held.map((found, i) => ({ texts: (i + 1) * 500, found })),
    done: false,
  });

  test("draw every memory from none poured to the most poured, between the tens they reach", () => {
    const c = chart({ curves: [curve("counting", 1, [42, 55, 61], [50]), curve("counting", 2, [40, 58])] }, 1000, 100);
    expect(c?.lines.map((l) => [l.key, l.order, percent(l.last), percent(l.heldLast)])).toEqual([
      ["counting", 1, "61 %", "50 %"],
      ["counting", 2, "58 %", "–"],
    ]);
    expect([c?.lo, c?.hi, c?.to, c?.of]).toEqual([40, 70, 750, 1000]);
    expect(c?.lines[0].asked).toBe("M333.3,93.3 L666.7,50 L1000,30");
    expect(c?.lines[0].held).toEqual([{ x: 666.7, y: 66.7 }]);
  });

  test("draw nothing before a memory has a point, and keep ten between low and high", () => {
    expect(chart(null, 10, 10)).toBeNull();
    expect(chart({ curves: [curve("none", 1, [])] }, 10, 10)).toBeNull();
    const c = chart({ curves: [curve("none", 1, [50, 50])] }, 10, 10);
    expect([c?.lo, c?.hi]).toEqual([50, 60]);
  });

  test("say how far the run came by the texts poured, and show the run's curves while it runs, else the last case's", () => {
    const live = { curves: [curve("none", 1, [10, 20]), curve("none", 2, [10])] };
    expect(poured(live)).toBe("750 of 2,000 texts");
    expect(poured(null)).toBeUndefined();
    const running = { ...pressed(idle, "start"), live };
    expect(labView(running, now).status).toBe("750 of 2,000 texts, about 20 min left");
    const kept = { ...one, came: [outcome(1, "told", { live: { curves: [] } })] };
    expect(liveOf(running, kept)).toBe(live);
    expect(liveOf(idle, kept)).toEqual({ curves: [] });
  });

  test("read what each memory stood at where the pointer is, and nothing where it had not come so far", () => {
    const live = { curves: [curve("counting", 1, [42, 55, 61], [50]), curve("counting", 2, [40])] };
    expect(valuesAt(live, 600)).toEqual([
      { key: "counting", name: "counting", order: 1, asked: 55, held: 50 },
      { key: "counting", name: "counting", order: 2, asked: 40, held: undefined },
    ]);
    expect(valuesAt(live, 100)[0]).toMatchObject({ asked: undefined, held: undefined });
  });
});
