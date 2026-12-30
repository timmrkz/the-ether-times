// What the tab Runs of Performance says of the runs, see lib/timedruns.ts. The numbers are
// Go's, tested in internal/timings.
import { describe, expect, it } from "vitest";
import { aPage, aRun } from "./timedmade";
import { failedSaid, kindRows, lostSaid, partRows, runBars, runSaid } from "./timedruns";

const at = (day: number, hour = 12) => new Date(2026, 11, day, hour).getTime();

describe("the kinds of work", () => {
  it("stand in the order of what the user presses, without what the app no longer does, and say when to look at the last one", () => {
    const runs = [aRun({ kind: "batch", far: true, end: "stopped" }), aRun({ kind: "batch" }), aRun({ kind: "laboratory", end: "failed", stuck: true }), aRun({ kind: "collect", far: true }), aRun({ kind: "learn" })];
    const kinds = [{ key: "batch", usual: 90_000, parts: [] }, { key: "collect", usual: 73_200, parts: [] }, { key: "laboratory", usual: 0, parts: [] }, { key: "learn", usual: 0, parts: [] }];
    expect(kindRows(aPage({ runs, kinds })).map((k) => [k.label, k.runs, k.usual, k.look])).toEqual([
      ["Collect", 1, "usually 73.2 s", "the last one took far longer"],
      ["Find after Collect", 2, "usually 90.0 s", ""],
      ["Laboratory", 1, "no usual time yet", "it failed, and none has gone through since"],
    ]);
    expect(kindRows(aPage({ runs, kinds }), "learn").map((k) => k.label)).toContain("Learn");
  });
});

describe("the bars", () => {
  it("are one kind's, the oldest first, against the longest", () => {
    const runs = [aRun({ key: "c", kind: "write", began: at(29), took: 20_000 }), aRun({ key: "x" }), aRun({ key: "a", kind: "write", began: at(26), took: 40_000, far: true, end: "stopped" })];
    const b = runBars(aPage({ runs, kinds: [{ key: "write", usual: 30_000, parts: [] }] }), "write", "7");
    expect(b).toMatchObject({ head: "Write, the last 7 days", of: "how long each took, a story", usual: 0.75, from: "26 Dec", to: "29 Dec" });
    expect(b.bars.map((x) => [x.key, x.share, x.far, x.ended])).toEqual([["a", 1, true, false], ["c", 0.5, false, true]]);
    expect(b.bars[0].says).toBe("26 Dec 12:00, stopped after 40.0 s");
  });
  it("are the newest where there are more than fit, and the head says so", () => {
    const runs = Array.from({ length: 250 }, (_, i) => aRun({ key: `${i}`, kind: "research", began: at(29) - i }));
    const b = runBars(aPage({ runs }), "research", "30");
    expect([b.head, b.bars.length, b.bars[199].key]).toEqual(["Research, the last 200 of 250", 200, "0"]);
    const old = runBars(aPage({ runs }), "research", "30", "230");
    expect([old.head, old.bars.length, old.bars[0].key, old.bars[199].key]).toEqual(["Research, 200 of 250", 200, "230", "31"]);
  });
});

describe("a run in words", () => {
  const kinds = [{ key: "collect", usual: 73_000, parts: [] }, { key: "research", usual: 225_000, parts: [] }];
  const said = (r: Parameters<typeof aRun>[0], ...others: Parameters<typeof aRun>[0][]) => runSaid(aRun(r), aPage({ kinds, runs: [...others, r].map(aRun) }));

  it("says what it did, and why it took longer", () => {
    const slow = { kind: "collect", took: 177_000, sources: 201, judged: 138, why: [{ part: "judging the stories", ms: 127_000, usual: 53_000, of: 138, usual_of: 40 }, { part: "grouping the posts", ms: 21_900, usual: 257, of: 0, usual_of: 0 }] };
    expect(said(slow).words).toBe("177 s, 142 % longer than usual. It read 201 sources and judged 138 stories, usually 40. Grouping the posts took 21.9 s, usually 0.26 s.");
  });
  it("says what it waited behind once, as a cause or by itself", () => {
    const waited = [{ name: "waiting for the language model", ms: 137_000 }];
    const cause = { kind: "research", took: 296_000, behind: "collect", parts: waited, why: [{ part: "waiting for the language model", ms: 137_000, usual: 17_000, of: 0, usual_of: 0 }] };
    expect(said(cause).words).toBe("296 s, 32 % longer than usual. Waiting for the language model behind Collect took 137 s, usually 17.0 s.");
    expect(said({ ...cause, took: 230_000, why: [] }).words).toBe("230 s, about as long as usual. It waited 137 s for the language model behind Collect.");
  });
  it("names the source that held a Collect up, and the answers asked for again", () => {
    expect(said({ kind: "collect", took: 73_000, held: 1, held_ms: 21_800, again: 2, again_ms: 6000 }).words).toBe("73.0 s, about as long as usual. Lido kept it waiting 21.8 s after the others were read. 2 answers of the language model did not fit and were asked for again, which cost 6.00 s.");
  });
  it("says of one that failed whether it has gone through since, and only one that has not is to be reported", () => {
    const failed = { kind: "learn", took: 4270, end: "failed" as const, began: at(29, 11) };
    expect(said({ ...failed, stuck: true })).toEqual({ words: "It failed after 4.27 s. None has gone through since.", stuck: true });
    expect(said(failed, { kind: "learn", began: at(29, 12) })).toEqual({ words: "It failed after 4.27 s. The one of 29 Dec 12:00 went through.", stuck: false });
  });
  it("says of a story researched again that the usual time is for a first one", () => {
    const usual = { kinds: [{ key: "research", usual: 200_000, parts: [] }] };
    expect(runSaid(aRun({ kind: "research", took: 60_000, before: true }), aPage(usual)).words).toBe("60.0 s, 70 % shorter than usual. The story was researched before, and usual is for a first time.");
    expect(runSaid(aRun({ kind: "research", took: 60_000, before: true }), aPage({})).words).toBe("60.0 s.");
  });
  it("never calls one failed that was stopped, that runs, or that the end of the app cut off", () => {
    expect(["stopped", "running", "cut"].map((end) => said({ kind: "learn", took: 2000, end: end as "cut" }))).toEqual([
      { words: "Stopped after 2.00 s.", stuck: false },
      { words: "It is running.", stuck: false },
      { words: "The app was closed 2.00 s into it, so it never came to its end.", stuck: false },
    ]);
  });
});

describe("what its time went into", () => {
  const kinds = [{ key: "research", usual: 100_000, parts: [{ name: "reading pages", ms: 60_000 }, { name: "checking the facts", ms: 39_600 }, { name: "searching the web", ms: 300 }, { name: "everything else", ms: 100 }] }];
  it("keeps the rows where they are from run to run, and counts what is too short to be seen to the rest", () => {
    const run = aRun({ kind: "research", ms: 100_000, parts: [{ name: "waiting for the language model", ms: 77_000 }, { name: "checking the facts", ms: 20_000 }, { name: "searching the web", ms: 400 }, { name: "everything else", ms: 2600 }] });
    expect(partRows(run, aPage({ kinds })).map((p) => [p.name, p.ms, p.usual, p.waits])).toEqual([
      ["Reading pages", 0, 60_000, false],
      ["Checking the facts", 20_000, 39_600, false],
      ["Waiting for the language model", 77_000, 0, true],
      ["Everything else", 3000, 400, false],
    ]);
  });
  it("is nothing where nobody split it", () => {
    expect(partRows(aRun({ kind: "learn", ms: 4000, parts: [{ name: "everything else", ms: 4000 }] }), aPage({ kinds }))).toEqual([]);
  });
});

it("a source that is lost says since when, and what it costs the Collects", () => {
  const lost = { id: 1, name: "Lido", read: at(23), times: 13, why: "no answer" };
  const collect = (held: number, held_ms: number) => aRun({ kind: "collect", held, held_ms });
  expect(lostSaid(lost, aPage({ runs: [collect(1, 21_800), collect(2, 60_000), collect(1, 7000), aRun({ kind: "research" })] }), 0)).toEqual({
    head: "Lido was last read on 23 Dec",
    more: "13 Collects in a row could not read it. The app goes on trying. It held up 2 of your last 3 Collects, up to 21.8 s.",
  });
  expect(lostSaid(lost, aPage({}), 2).more).toBe("13 Collects in a row could not read it. The app goes on trying. 2 more sources are like it.");
  expect(lostSaid({ ...lost, read: 0 }, aPage({}), 0)).toEqual({ head: "The last 13 Collects could not read Lido", more: "The app goes on trying." });
});

it("work that fails now is named with the others that do, and none that went through since or that the app no longer does", () => {
  const failed = (key: string, kind: string, day: number, stuck = true) => aRun({ key, kind, began: at(day), end: "failed", stuck });
  const runs = [failed("m", "memory", 29), failed("c", "collect", 29), failed("b", "collect", 28), failed("w", "write", 27), failed("p", "polish", 26, false)];
  expect(failedSaid(aPage({ runs }))).toEqual({ run: "c", head: "Collect failed on 29 Dec 12:00", more: "The last 2 failed, and none has gone through since. So did Write." });
  expect(failedSaid(aPage({ runs: [runs[0], runs[4]] }))).toBeUndefined();
});
