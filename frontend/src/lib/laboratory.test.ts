import { describe, expect, test } from "vitest";

import type { Laboratory, LabOutcome, LabTest } from "./api";
import { answerOf, labView, pressed, summary } from "./laboratory";

const now = new Date(2026, 11, 27, 15, 0);
const outcome = (no: number, came: LabOutcome["came"], more: Partial<LabOutcome> = {}): LabOutcome => ({ no, came, headline: "A story", question: "How much?", ms: 30_000, answer: [], ...more });
const had: LabTest = { key: "had", tab: "Already had", name: "Found?", does: "Asks again.", costs: "Costs nothing.", seconds: 30, cases: 12, came: [] };
const idle: Laboratory = { tests: [had, { ...had, key: "github", cases: 15, seconds: 55 }], running: false, stopping: false, waiting: false, done: 0, total: 27, seconds: 1185, ended: null, error: "" };

describe("the Laboratory", () => {
  test("says how long a run takes and what it costs before the first press", () => {
    expect(labView(idle, now)).toMatchObject({ button: "Run the tests", press: "start", status: "About 20 min, costs nothing" });
    expect(summary(had)).toBe("12 questions, about 6 min");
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
    const ended = { ...idle, done: 27, ended: new Date(2026, 11, 27, 14, 5).toISOString(), tests: [{ ...had, came: [outcome(1, "right")] }] };
    expect(labView(ended, now)).toMatchObject({ button: "Run again", status: "Ended at 14:05, again takes about 20 min" });
    expect(pressed(ended, "start")).toMatchObject({ done: 0, running: true, tests: [{ came: [] }] });
  });

  test("says why it did not run", () => {
    expect(labView({ ...idle, error: "The tests need your GitHub key." }, now)).toMatchObject({ press: "start", status: "Did not run", info: "The tests need your GitHub key." });
  });

  test("counts what came of a test, and says why where there is no answer", () => {
    expect(summary({ ...had, came: [outcome(1, "open"), outcome(2, "right"), outcome(3, "right"), outcome(4, "guess"), outcome(5, "aside"), outcome(6, "had")] })).toBe(
      "6 of 12 tried: 2 found, 1 found here only, 1 had it already, 1 not found, 1 not checked",
    );
    expect(answerOf(outcome(1, "right", { answer: [{ words: "1.8 TB", page: "https://example.org" }] }))).toBe("1.8 TB");
    expect(answerOf(outcome(1, "failed", { why: "the page burst" }))).toBe("the page burst");
  });
});
