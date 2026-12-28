import { describe, expect, test } from "vitest";

import type { Memory, MemoryLink } from "./api";
import { countsSaid, linkColumns, memoryPressed, memoryView, proofSaid, shownLeft, shownLinks } from "./memory";
import { sorted } from "./table";

const score: Memory["score"] = { said: 0, differ: 0, enough: 20, verdict: "", won: 0, early: { right: 0, of: 0 }, late: { right: 0, of: 0 }, found: {} };
const fresh: Memory = { ask: [], links: [], open: [], stories: 0, left: 12, score, begun: false, running: false, stopping: false, waiting: false, done: 0, total: 0, seconds: 420, error: "" };

describe("the memory in the Laboratory", () => {
  test("says how much there is to read before the first press, and shows each press at once", () => {
    expect(memoryView(fresh)).toMatchObject({ button: "Grow", press: "start", busy: false, status: "12 stories to read, about 7 min, costs nothing" });
    const run = memoryPressed(fresh, "start");
    expect(memoryView(run)).toMatchObject({ button: "Growing", press: "stop", busy: true, fraction: 0, status: "0 of 12 stories, about 7 min left" });
    expect(memoryView({ ...run, waiting: true }).status).toBe("0 of 12 stories, waiting behind research");
    expect(memoryView(memoryPressed({ ...run, done: 3 }, "stop"))).toMatchObject({ button: "Stopping", press: "", fraction: 1 / 4 });
  });

  test("grows by itself from Grow on, and one press ends that with every story read too", () => {
    const read = { ...fresh, left: 0, stories: 12 };
    expect(memoryView({ ...read, begun: true })).toMatchObject({ button: "Stop growing", press: "stop", busy: false, status: "Every story is read, and it goes on after each research" });
    expect(memoryPressed({ ...read, begun: true }, "stop")).toMatchObject({ begun: false, stopping: false });
    expect(memoryView(read)).toMatchObject({ button: "Grow", press: "start", status: "Every story is read, and it does not grow by itself" });
    expect(memoryView({ ...fresh, left: 1, error: "It needs the language model." })).toMatchObject({ press: "start", status: "Did not finish", info: "It needs the language model." });
  });

  test("proves nothing before enough answers, and then one way or the other", () => {
    expect(proofSaid(fresh)).toBe("Not proven yet: 0 of the 20 answers that decide");
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "better" } })).toMatch(/^It works/);
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "worse" } })).toMatch(/^It does harm/);
    expect(proofSaid({ ...fresh, score: { ...score, verdict: "same" } })).toMatch(/no difference/);
  });

  test("tells no count that would give a reading away before the answers decide", () => {
    expect(countsSaid(fresh)).toEqual([]);
    const some = { ...score, said: 27, differ: 19, won: 12 };
    expect(countsSaid({ ...fresh, score: some })).toEqual(["27 pairs answered"]);
    const found = { question: { right: 2, of: 2 }, close: { right: 3, of: 5 } };
    const all = { ...some, differ: 20, won: 15, verdict: "better", early: { right: 6, of: 10 }, late: { right: 9, of: 10 }, found };
    expect(countsSaid({ ...fresh, score: all })).toEqual([
      "27 pairs answered",
      "Right with the memory where the two ways differ: 15 of 20, at first 6 of 10 and since then 9 of 10",
      "Pairs that go on, found by likeness 3 of 5, by an open question 2 of 2",
    ]);
  });

  test("lists what the search asks for", () => {
    const at = (story: string) => ({ brief: "2026-12-28", story, headline: `The ${story}` });
    const link = (said: MemoryLink["said"], question: string): MemoryLink => ({ new: at("bridge"), old: at("vote"), question, raised: { words: "" }, answer: { words: "" }, by: "question", foreseen: true, said });
    const links = [link("apart", "Who pays?"), link("one", "Does it pass?")];
    expect(sorted(links, linkColumns, { key: "said", down: false }).map((l) => l.said)).toEqual(["apart", "one"]);
    expect(shownLinks(links, 'came:"goes on"').map((l) => l.question)).toEqual(["Does it pass?"]);
    expect(shownLinks(links, "bridge").length).toBe(2);
    expect(shownLinks(links, "who").length).toBe(1);
    const open = [{ story: at("vote"), question: "Does it pass?", fact: { words: "" }, yours: false, answered: at("bridge") }];
    expect(shownLeft(open, "BRIDGE").length).toBe(1);
    expect(shownLeft(open, "hack").length).toBe(0);
  });
});
