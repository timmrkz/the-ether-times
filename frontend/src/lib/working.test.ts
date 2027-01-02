import { describe, expect, it } from "vitest";
import { collectView } from "./collecting";
import { findView } from "./finding";
import { atWork, before, inHand, leftOf, long, ringOf, runSaid, runsSaid, type InHand } from "./working";

const run = (name: string, story = "", id = name + story) => ({ id, name, story, by: name === "research" ? "app" : "", began: "2026-12-29T17:00:00Z" });
const rest: InHand = {
  runs: [],
  collecting: null,
  collect: collectView(null),
  finding: null,
  find: findView(null),
  stories: [],
  line: [],
  ready: new Map(),
  stopping: [],
  usual: {},
  now: Date.parse("2026-12-29T17:01:00Z"),
  models: null,
  connecting: false,
  laboratory: null,
  lab: null,
  updating: null,
  held: null,
};
const hand = (h: Partial<InHand>) => inHand({ ...rest, ...h });
const finding = { running: true, stopping: false, step: "exa", done: 1, total: 2, last: null } as const;
const waiting = (id: string, place: number) => ({ id, place, since: 0 });
const onStory = { run: "research", stopping: false, drafting: false, fraction: 0.4 } as const;

// The app never works unseen, whoever knows of the work.
describe("what the app works on", () => {
  it("shows every run Go tells of on a page, the ones the window knows nothing of too", () => {
    for (const name of [...Object.keys(runsSaid), "learn from the brief"]) {
      const [w, ...more] = hand({ runs: [run(name)] });
      expect({ name, page: w?.page, says: w?.says, more }).toEqual({ name, page: runSaid({ name }).page, says: runSaid({ name }).says, more: [] });
    }
    expect(runSaid({ name: "learn from the brief" }).says).toBe("Learn from the brief");
  });

  it("shows a press before Go begins the run, and once with it", () => {
    const pressed = hand({ finding, find: findView(finding) });
    const begun = hand({ finding, find: findView(finding), runs: [run("find sources")] });
    expect(pressed.map((w) => [w.key, w.page, w.stop, w.began])).toEqual([["find", "sources", "find", 0]]);
    expect(begun).toEqual([{ ...pressed[0], began: Date.parse("2026-12-29T17:00:00Z") }]);
  });

  // Review of pull request 724: with the preview closed nothing said that a
  // brief was about to go out.
  it("shows a Publish that waits out its countdown on Today, with a stop", () => {
    const works = hand({ held: { act: "publish", at: 5000 } });
    expect(works).toMatchObject([{ page: "today", says: "Sending the brief in a moment", stop: "publish", began: 5000, waits: 0 }]);
    expect(atWork(works)).toBe(true);
  });

  it("shows a run after Collect on Sources, and one that waits as work to come", () => {
    const [after] = hand({ finding: { ...finding, after: true }, find: findView(finding) });
    expect(after).toMatchObject({ page: "sources", stop: "find", waits: 0, why: "Follows every Collect. Asking Exa, step 2 of 4." });
    const waits = hand({ finding: { ...finding, running: false, waiting: true } });
    expect(waits).toMatchObject([{ page: "sources", waits: 1, stop: "" }]);
    expect(atWork(waits)).toBe(false);
  });

  it("shows each story worked on and each in line, in the order of the line, never twice for the run each has", () => {
    const works = hand({
      stories: [{ ...onStory, id: "a" }, { ...onStory, id: "b", stopping: true }, { ...onStory, id: "c", run: "write" }],
      line: [waiting("e", 2), waiting("d", 1)],
      runs: [run("research", "a"), run("research", "b"), run("polish", "c"), run("research", "d"), run("research", "e")],
    });
    expect(works[0].why).toBe("The app took it into the brief.");
    expect(works.map((w) => [w.says, w.story, w.waits, w.stop])).toEqual([
      ["Researching", "a", 0, "research"],
      ["Stopping", "b", 0, ""],
      ["Polishing", "c", 0, "draft"],
      ["", "d", 1, "line"],
      ["", "e", 2, "line"],
    ]);
  });

  it("shows a story taken out of the line nowhere from the press on, though its run has not ended", () => {
    expect(hand({ runs: [run("research", "d")], stopping: ["d"] })).toEqual([]);
  });

  // Svelte draws no list with a key in it twice, and work nobody foresaw must
  // not take the panel away.
  it("tells every piece of work apart, two on one story too", () => {
    const keys = hand({ runs: [run("research", "a"), run("write", "a"), run("research", "a", "again")] }).map((w) => w.key);
    expect(new Set(keys).size).toBe(3);
  });

  it("shows a model on its way on Settings, and not one that failed or was stopped", () => {
    const model = { kind: "language", name: "Gemma", bytes: 1, remaining: 1, fraction: 0.5 } as const;
    const models = (state: "running" | "failed" | "stopped") => ({ speech: [], language: [], embedding: [], reading: [], memory: 0, hasServer: true, modelsDir: "", home: "", downloads: [{ ...model, state }] });
    expect(hand({ models: models("running"), connecting: true }).map((w) => [w.page, w.says])).toEqual([
      ["settings", "Downloading a model"],
      ["settings", "Connecting X"],
    ]);
    expect(hand({ models: models("failed") })).toEqual([]);
    expect(hand({ models: models("stopped") })).toEqual([]);
  });
});

describe("the ring of a page", () => {
  const stories = (n: number) => Array.from({ length: n }, (_, i) => ({ ...onStory, id: String(i) }));
  it("fills for one piece of work, counts several with those in line, and stands still while all wait", () => {
    expect(ringOf([])).toBeNull();
    expect(ringOf(hand({ stories: stories(1) }))).toEqual({ busy: true, count: 0, fraction: 0.4, waits: false });
    expect(ringOf(hand({ stories: stories(2), line: [waiting("x", 1), waiting("y", 2), waiting("z", 3)] }))).toEqual({ busy: true, count: 5, fraction: -1, waits: false });
    expect(ringOf(hand({ finding: { ...finding, running: false, waiting: true } }))).toEqual({ busy: false, count: 0, fraction: -1, waits: true });
  });
});

// The user asked on 30 December 2026 for one time left that is always there,
// whatever is happening. The work of these tests began a minute ago.
describe("how long the work of a page still takes", () => {
  const usual = { research: 240_000, collect: 100_000, "find sources": 90_000, write: 30_000, polish: 80_000, dictate: 20_000 };
  const ready = new Map([
    ["a", 180],
    ["b", 420],
  ]);
  const line = [waiting("b", 1)];
  const waits = { ...finding, running: false, waiting: true };
  const lab = { tests: [], running: true, stopping: false, waiting: false, done: 1, total: 4, seconds: 500, ended: null, error: "", live: null };
  const left = (h: Partial<InHand>) => leftOf(hand({ usual, ready, ...h }));

  it("is known for a Collect, a Find, a Write, a Polish, a tryout, a model and a build", () => {
    const collecting = { running: true } as InHand["collecting"];
    expect({
      collect: left({ collecting, runs: [run("collect")] }),
      find: left({ finding, runs: [run("find sources")] }),
      write: left({ stories: [{ ...onStory, id: "c", run: "write" }], runs: [run("write", "c")] }),
      polish: left({ stories: [{ ...onStory, id: "c", run: "write" }], runs: [run("polish", "c")] }),
      laboratory: left({ laboratory: lab }),
      updates: left({ updating: { head: "Building", more: "", left: 105 } }),
      "a run the window knows nothing of": left({ runs: [run("learn", "", "1")], usual: { learn: 200_000 } }),
    }).toEqual({ collect: 40, find: 30, write: 4.5, polish: 20, laboratory: 500, updates: 105, "a run the window knows nothing of": 140 });
  });

  it("goes to the last story of the line, and finding sources that waits comes after it", () => {
    expect(left({ stories: [{ ...onStory, id: "a" }], line })).toBe(420);
    expect(left({ finding: waits, line }) - 420).toBe(90);
    expect(left({ laboratory: { ...lab, waiting: true }, line })).toBe(920);
  });

  it("is the whole of it for what was pressed and has not begun", () => {
    expect(left({ finding })).toBe(90);
  });

  it("is not said of work the user ends, nor of a kind that never ran", () => {
    expect(left({ runs: [run("dictate")] })).toBe(-1);
    expect(leftOf(hand({ finding }))).toBe(-1);
    expect(leftOf(hand({ finding: waits }))).toBe(-1);
  });
});

describe("what ran before", () => {
  it("is the page's own, the latest first, six at most", () => {
    const ended = (name: string, id: string) => ({ ...run(name, "", id), took: 1000, outcome: "done" as const });
    const works = { now: [], usual: {}, before: [ended("research", "1"), ended("find sources", "2"), ...["3", "4", "5", "6", "7", "8"].map((id) => ended("write", id))] };
    expect(before(works, "today").map((w) => w.id)).toEqual(["1", "3", "4", "5", "6", "7"]);
    expect(before(works, "sources").map((w) => w.id)).toEqual(["2"]);
  });
  it("says how long in the largest unit that fits", () => {
    expect([400, 12_300, 59_700, 184_000, 3_900_000].map(long)).toEqual(["0 s", "12 s", "1 min", "3 min", "1 h 5 min"]);
  });
});
