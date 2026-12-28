import { describe, expect, test } from "vitest";

import type { Memory, MemoryLink } from "./api";
import { countsSaid, foundBy, linkColumns, memoryPressed, memoryView, proofSaid } from "./memory";
import { sorted } from "./table";

const score: Memory["score"] = { said: 0, right: 0, differ: 0, won: 0, enough: 20, verdict: "", found: {} };
const fresh: Memory = { ask: [], links: [], open: [], stories: 0, left: 12, score, begun: false, running: false, stopping: false, waiting: false, done: 0, total: 0, seconds: 420, error: "" };

describe("the memory in the Laboratory", () => {
  test("says how much there is to read before the first press, and shows each press at once", () => {
    expect(memoryView(fresh)).toMatchObject({ button: "Grow", press: "start", busy: false, status: "12 stories to read, about 7 min, costs nothing" });
    const run = memoryPressed(fresh, "start");
    expect(memoryView(run)).toMatchObject({ button: "Growing", press: "stop", busy: true, fraction: 0, status: "0 of 12 stories, about 7 min left" });
    expect(memoryView({ ...run, waiting: true }).status).toBe("0 of 12 stories, waiting behind research");
    expect(memoryView(memoryPressed({ ...run, done: 3 }, "stop"))).toMatchObject({ button: "Stopping", press: "", fraction: 1 / 4 });
  });

  test("has nothing to press once every story is read, and says why it did not finish", () => {
    expect(memoryView({ ...fresh, left: 0, stories: 12 })).toMatchObject({ press: "", status: "Every story of the last week is read" });
    expect(memoryView({ ...fresh, left: 1, error: "It needs the language model." })).toMatchObject({ press: "start", status: "Did not finish", info: "It needs the language model." });
  });

  test("proves nothing before enough answers, and then one way or the other", () => {
    expect(proofSaid(fresh)).toBe("Not proven yet: 0 of the 20 answers that decide");
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "better" } })).toMatch(/^It works/);
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "worse" } })).toMatch(/^It does harm/);
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "same" } })).toMatch(/no difference/);
  });

  test("counts the answers by how the pairs were found", () => {
    expect(countsSaid(fresh)).toEqual([]);
    const found = { question: { right: 2, of: 2 }, close: { right: 3, of: 5 } };
    expect(countsSaid({ ...fresh, score: { ...score, said: 7, right: 6, differ: 4, won: 3, found } })).toEqual([
      "Read as you do: 6 of 7",
      "Right where its memory changed the reading: 3 of 4",
      "Went on, found by likeness 3 of 5, by an open question 2 of 2",
    ]);
  });

  test("lists the links nothing was said of last", () => {
    const at = (story: string) => ({ brief: "2026-12-28", story, headline: story });
    const link = (said: MemoryLink["said"], question: string): MemoryLink => ({ new: at("n"), old: at("o"), question, raised: { words: "" }, answer: { words: "" }, by: "question", foreseen: true, said });
    const rows = sorted([link("", "a"), link("one", "b")], linkColumns, { key: "said", down: false });
    expect(rows.map((l) => l.question)).toEqual(["b", "a"]);
    expect(foundBy(rows[0])).toBe("An open question");
  });
});
