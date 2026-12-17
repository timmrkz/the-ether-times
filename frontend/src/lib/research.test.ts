import { describe, expect, test } from "vitest";
import type { ResearchLine } from "./api";
import { history, line, shortLink } from "./research";

// Times on the clock of the machine the test runs on, so they read back
// as written.
const at = (h: number, m: number, day = 17) => new Date(2026, 11, day, h, m).toISOString();
const today = new Date(2026, 11, 17, 15, 0);
const rest = { researching: false, place: 0, drafting: false };

const two: ResearchLine = {
  at: at(13, 34),
  runs: [
    {
      n: 2,
      start: at(13, 31),
      drafted: at(13, 34),
      pages: [
        { link: "https://www.example.org/three", at: at(13, 33), facts: 0, failed: true },
        { link: "https://example.org/two", at: at(13, 32), facts: 0 },
        { link: "https://example.org/one", at: at(13, 31), facts: 3 },
      ],
    },
    { n: 1, pages: [{ link: "https://old.example/", facts: 1 }] },
  ],
};

describe("the research at the foot of the pane", () => {
  // One line, closed, as Tim chose on 17 December 2026: how many runs and
  // when the last ended, its place while it waits, or what it does now,
  // and nothing on a story never researched.
  test("says where research stands in one line", () => {
    expect(line(undefined, rest)).toEqual([]);
    expect(line({ at: at(13, 9), runs: [{ n: 1, pages: [] }] }, rest, today)).toEqual(["Research", "1 run", "13:09"]);
    expect(line(two, rest, today)).toEqual(["Research", "2 runs", "last 13:34"]);
    expect(line(two, rest, new Date(2026, 11, 18, 9, 0))).toEqual(["Research", "2 runs", "last 17 Dec 13:34"]);
    expect(line(two, { researching: true, place: 2, drafting: false })).toEqual(["Research", "2nd in line"]);
    expect(line(two, { researching: true, place: 0, drafting: false })).toEqual(["Research", "run 3", "researching"]);
    expect(line(undefined, { researching: true, place: 0, drafting: true })).toEqual(["Research", "run 1", "drafting"]);
  });

  // Open, each run the newest first: its drafts in words, its pages each
  // with the dot of what it gave, its start with the bigger dot at its
  // foot, a line joining the dots of one run only.
  test("lists what each run did, the newest first", () => {
    const rows = history(two, today);
    expect(rows.map((r) => [r.kind, r.time, r.words, r.more, r.up, r.down])).toEqual([
      ["drafted", "13:34", "Drafted", "", false, false],
      ["failed", "13:33", "example.org/three", "could not be read", false, true],
      ["nothing", "13:32", "example.org/two", "nothing new", true, true],
      ["found", "13:31", "example.org/one", "3 facts", true, true],
      ["start", "13:31", "Research again", "", true, false],
      ["found", "", "old.example", "1 fact", false, true],
      ["start", "", "Research", "", true, false],
    ]);
    expect(history(undefined)).toEqual([]);
  });

  test("names a page by its site and path", () => {
    expect(shortLink("https://www.ethresear.ch/t/state-expiry")).toBe("ethresear.ch/t/state-expiry");
    expect(shortLink("not a link")).toBe("not a link");
  });
});
