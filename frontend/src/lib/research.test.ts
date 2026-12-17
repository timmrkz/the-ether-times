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
    const rows = history(two, undefined, today);
    expect(rows.map((r) => [r.kind, r.time, r.timed, r.words, r.more, r.up, r.down])).toEqual([
      ["drafted", "13:34", true, "Drafted", "", false, false],
      ["failed", "13:33", true, "example.org/three", "could not be read", false, true],
      ["nothing", "13:32", true, "example.org/two", "nothing new", true, true],
      ["found", "13:31", true, "example.org/one", "3 facts", true, true],
      ["start", "13:31", true, "Research again", "", true, false],
      // A run from before times were kept leaves no column for them.
      ["found", "", false, "old.example", "1 fact", false, true],
      ["start", "", false, "Research", "", true, false],
    ]);
    // Each page opens its link, which the row names.
    expect(rows[1].link).toBe("https://www.example.org/three");
    expect(history(undefined)).toEqual([]);
  });

  // While research runs, its run shows as it goes, the page it reads now
  // on top, as Tim asked on 17 December 2026, and the closed line counts
  // it, through its drafts too.
  test("shows the run going as it goes", () => {
    const live = { run: { n: 3, start: at(14, 0), pages: [{ link: "https://example.org/a/b/new", at: at(14, 1), facts: 2 }] }, reading: "https://example.org/next" };
    const rows = history(two, live, today);
    expect(rows.slice(0, 4).map((r) => [r.kind, r.words, r.up, r.down])).toEqual([
      ["reading", "Reading example.org/next", false, false],
      ["found", "example.org/…/new", false, true],
      ["start", "Research again", true, false],
      ["drafted", "Drafted", false, false],
    ]);
    expect(rows.filter((r) => r.kind === "start")).toHaveLength(3);
    expect([rows[1].link, rows[4].link]).toEqual(["", "https://www.example.org/three"]);
    expect(line(two, { researching: true, place: 0, drafting: false, live })).toEqual(["Research", "run 3", "researching"]);
    expect(line(two, { researching: true, place: 0, drafting: true, live: { ...live, reading: "" } })).toEqual(["Research", "run 3", "drafting"]);
  });

  test("names a page by its site and the last part of its path", () => {
    expect(shortLink("https://www.ethresear.ch/t/state-expiry")).toBe("ethresear.ch/…/state-expiry");
    expect(shortLink("https://ethresear.ch/state-expiry")).toBe("ethresear.ch/state-expiry");
    expect(shortLink("https://ethresear.ch/")).toBe("ethresear.ch");
    expect(shortLink("not a link")).toBe("not a link");
  });
});
