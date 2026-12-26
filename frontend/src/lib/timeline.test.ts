// One run drawn step by step, see lib/timeline.ts.
import { describe, expect, it } from "vitest";
import type { TimedStep } from "./api";
import { sinceItsTurn, ticks, tickSaid, timeline } from "./timeline";

const step = (id: string, inside: string, name: string, at: number, ms: number, more: Partial<TimedStep> = {}): TimedStep => ({ id, in: inside, name, does: "", at, ms, end: "done", ask: "", source: 0, story: "", ...more });
const root = step("r", "", "collect", 0, 1000);

// A story behind others is drawn from when its turn came, and not as a sliver
// at the end of its queue.
describe("a run that stood in line", () => {
  const turn = (at: number) => [step("t", "r", "a turn", at, 90), step("p", "t", "read a page", at + 10, 20)];
  it("is drawn from its turn on", () => {
    const cut = sinceItsTurn([step("r", "", "research", 0, 1090), step("l", "r", "wait in line", 0, 1000, { does: "wait" }), ...turn(1000)], 1090);
    expect(cut).toEqual({ steps: [step("r", "", "research", 0, 90), ...turn(0)], ms: 90 });
  });

  it("keeps the steps of one that was in line again between its own", () => {
    const steps = [step("r", "", "find sources", 0, 500), step("t", "r", "follow the trails", 0, 400), step("l", "t", "wait in line", 100, 200, { does: "wait" })];
    expect(sinceItsTurn(steps, 500)).toEqual({ steps, ms: 500 });
  });

  it("has nothing to draw when it was stopped there", () => {
    expect(sinceItsTurn([step("r", "", "research", 0, 700), step("l", "r", "wait in line", 0, 700, { does: "wait" })], 700)).toEqual({ steps: [step("r", "", "research", 0, 0)], ms: 1 });
  });
});

describe("the rows of a run", () => {
  it("put steps that ran beside each other in lanes of one row, each in the first that is free", () => {
    const [row] = timeline([root, step("a", "r", "read a source", 0, 500, { source: 1 }), step("b", "r", "read a source", 0, 200, { source: 2 }), step("c", "r", "read a source", 300, 400, { source: 3 })], 1000, { 1: "Lido" });
    expect(row).toMatchObject({ label: "Read a source, 3 times", ms: 700, lanes: 2 });
    expect(row.bars.map((b) => [b.lane, b.says])).toEqual([
      [0, "Lido, 0.50 s"],
      [1, "A source since removed, 0.20 s"],
      [1, "A source since removed, 0.40 s"],
    ]);
  });

  it("tell what an ask waited for apart from its work", () => {
    const [row] = timeline([root, step("n", "r", "note a page", 100, 800), step("q", "n", "ask", 100, 800, { ask: "the notes of a page" }), step("w", "q", "wait for a slot", 100, 300, { does: "wait" }), step("p", "q", "read the prompt", 400, 500, { does: "model" })], 1000, {});
    expect(row.label).toBe("Note a page");
    expect(row.bars[0].parts).toEqual([
      { from: 0.1, to: 0.4, wait: true },
      { from: 0.4, to: 0.9, wait: false },
    ]);
    expect(row.bars[0].says).toBe("Note a page, 0.80 s, 0.30 s of it waiting");
  });

  it("count no wait while the model works on another ask of the same step", () => {
    const [row] = timeline([root, step("n", "r", "note a page", 0, 1000), step("w", "n", "wait for a slot", 0, 600, { does: "wait" }), step("p", "n", "write the answer", 200, 800, { does: "model" })], 1000, {});
    expect(row.bars[0].parts.filter((p) => p.wait)).toEqual([{ from: 0, to: 0.2, wait: true }]);
  });

  it("give each turn a row of its own, with its steps under it", () => {
    const rows = timeline([root, step("t1", "r", "a turn", 0, 400), step("x", "t1", "read a page", 0, 100), step("t2", "r", "a turn", 400, 600), step("y", "t2", "read a page", 400, 100)], 1000, {});
    expect(rows.map((r) => [r.depth, r.label])).toEqual([
      [0, "A turn, 1 of 2"],
      [1, "Read a page"],
      [0, "A turn, 2 of 2"],
      [1, "Read a page"],
    ]);
  });

  it("leave out what is too short to be seen, and keep a step whose own has not ended", () => {
    const rows = timeline([root, step("s", "r", "group", 0, 1), step("lost", "gone", "judge a story", 200, 300)], 1000, {});
    expect(rows.map((r) => r.label)).toEqual(["Judge a story"]);
  });

  it("say a step that failed", () => {
    expect(timeline([root, step("s", "r", "read a source", 0, 500, { source: 1, end: "failed" })], 1000, { 1: "Lido" })[0].bars[0]).toMatchObject({ failed: true, says: "Lido, 0.50 s, failed" });
  });
});

describe("the marks of a run", () => {
  it("are whole seconds, a few of them, none at the very end", () => {
    expect(ticks(45_900).map(tickSaid)).toEqual(["0 s", "10 s", "20 s", "30 s", "40 s"]);
    expect(ticks(10_000).map(tickSaid)).toEqual(["0 s", "2 s", "4 s", "6 s", "8 s"]);
    expect(ticks(0).length).toBeLessThan(7);
  });
});
