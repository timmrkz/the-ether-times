import { describe, expect, test } from "vitest";

import type { Laboratory, LabOutcome, LabTest } from "./api";
import { columns, labView, together, versions, pressed, shownCases, summary } from "./laboratory";

const now = new Date(2026, 11, 27, 15, 0);
const outcome = (no: number, came: LabOutcome["came"], more: Partial<LabOutcome> = {}): LabOutcome => ({ no, came, headline: "A story", said: "28 of 29 facts", ms: 30_000, ...more });
const one: LabTest = { key: "own", tab: "Own facts only", name: "Better?", does: "Drafts twice.", costs: "Costs nothing.", seconds: 30, cases: 12, came: [], says: { told: "Drafted twice", whole: "Nothing to leave out" }, means: "", head: "Left out" };
const idle: Laboratory = { tests: [one, { ...one, key: "other", cases: 15, seconds: 55 }], running: false, stopping: false, waiting: false, done: 0, total: 27, seconds: 1185, ended: null, error: "" };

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

  test("runs anew after a stop once the build or the model is another, so no run holds two", () => {
    const other = { ...idle, done: 9, anew: true, tests: [{ ...one, came: [outcome(1, "told")] }] };
    expect(labView(other, now)).toMatchObject({ button: "Run again", status: "9 of 27 tried on another build or model, again takes about 20 min" });
    const run = pressed(other, "start");
    expect(run).toMatchObject({ done: 0, tests: [{ came: [] }] });
    expect(labView(run, now).button).toBe("Running");
  });

  test("names which model wrote from which memory, beside what another made of the same", () => {
    const told = outcome(2, "told", { light: { written: "A third.", anewWritten: "" } as LabOutcome["light"] });
    const t = { ...one, came: [told], writer: "Small", others: [{ no: 1, writer: "Large", written: "Else.", anewWritten: "Else." }, { no: 2, writer: "Large", written: "One third.", anewWritten: "New." }] };
    expect(versions(t, told)).toEqual([
      { writer: "Small", anew: "", old: "A third." },
      { writer: "Large", anew: "New.", old: "One third." },
    ]);
    expect(versions(one, told)).toEqual([{ writer: "the writer", anew: "", old: "A third." }]);
  });

  test("says how much of a line stands in one sentence, over all lines by their words", () => {
    const line = (says?: number, near?: number) => ({ line: "", from: [], pages: 0, parts: [], says, near });
    expect(together([line(8, 4), line(2, 2), line()])).toBe(60);
    expect(together([])).toBe(0);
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
