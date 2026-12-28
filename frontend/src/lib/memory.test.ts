import { describe, expect, test } from "vitest";

import type { Memory, MemorySaid } from "./api";
import { doing, lastSaid, memoryTabs, NO, nothing, proofSaid, YES } from "./memory";

const none = { right: 0, of: 0 };
const fresh: Memory = {
  ready: { storyline: [], answer: [], stranger: [] },
  last: { storyline: null, answer: null, stranger: null },
  score: { tasks: [], differ: 0, won: 0, enough: 20, verdict: "" },
  running: false,
  waiting: false,
  error: "",
};

describe("the tasks in the Laboratory", () => {
  test("have a tab each, and one for how the app does", () => {
    expect(memoryTabs.map((t) => t.label)).toEqual(["Storylines", "Answers", "Odd one out", "How it is doing"]);
  });

  test("say what the app had guessed once an answer is in", () => {
    const four = ["One", "Two", "Three", "Four"].map((headline) => ({ brief: "2026-12-28", story: headline, headline, blurb: "" }));
    const said = (you: number, app: number): MemorySaid => ({ key: "k", question: "", stories: four, you, app });
    expect(lastSaid("answer", said(NO, YES))).toBe("You said No. The app had guessed Yes, and learns from it.");
    expect(lastSaid("storyline", said(YES, YES))).toBe("You said Yes. The app had guessed Yes too.");
    expect(lastSaid("stranger", said(3, 1))).toBe("You picked “Three”. The app had picked “One”, and learns from it.");
    expect(lastSaid("stranger", said(4, 4))).toBe("You picked “Four”. The app had picked it too.");
  });

  test("say why there is nothing to answer", () => {
    expect(nothing(fresh).head).toBe("Nothing to answer right now");
    expect(nothing({ ...fresh, running: true }).head).toBe("The next ones are on their way");
    expect(nothing({ ...fresh, running: true, waiting: true }).head).toBe("The next ones wait behind research");
  });

  test("prove nothing before enough answers, and then one way or the other", () => {
    const says = (verdict: string) => proofSaid({ ...fresh, score: { ...fresh.score, differ: 7, verdict } });
    expect(says("")).toBe("Not proven yet: 7 of the 20 answers that decide");
    expect(says("better")).toMatch(/^It learns:/);
    expect(says("worse")).toMatch(/^It gets worse:/);
    expect(says("same")).toMatch(/^It does not learn:/);
  });

  test("count the first answers beside the last, and none as a dash", () => {
    const tasks: Memory["score"]["tasks"] = [
      { task: "storyline", said: 27, first: { right: 11, of: 20 }, last: { right: 6, of: 7 }, alone: { right: 4, of: 7 } },
      { task: "stranger", said: 0, first: none, last: none, alone: none },
    ];
    expect(doing({ ...fresh, score: { ...fresh.score, tasks } })).toEqual([
      { task: "storyline", name: "Storylines", said: 27, first: "11 of 20", last: "6 of 7", alone: "4 of 7" },
      { task: "stranger", name: "Odd one out", said: 0, first: "—", last: "—", alone: "—" },
    ]);
  });
});
