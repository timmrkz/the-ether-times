import { describe, expect, test } from "vitest";

import type { Collecting, CollectionEnd } from "./api";
import { collectView, ended, forward, pressed, pulses, works } from "./collecting";
import { collecting } from "./collecting.svelte";
import { toasts } from "./toast.svelte";

const end = (e: Partial<CollectionEnd>): CollectionEnd => ({
  at: new Date(2026, 11, 10, 13, 2).toISOString(),
  sources: 12,
  found: 0,
  failed: 0,
  stopped: false,
  stopped_in: "",
  error: "",
  no_model: false,
  unfit: 0,
  ...e,
});
const idle = (last: CollectionEnd | null): Collecting => ({ running: false, stopping: false, done: 0, total: 0, found: 0, stage: "", stage_done: 0, stage_total: 0, last });

describe("Collect", () => {
  // Collect pressed says Collecting in the same frame, pressed again says
  // Stopping, and the collection told as stopped offers Continue, as
  // CLAUDE.md's A click shows at once has it.
  test("shows each press at once, and Continue after a stop", () => {
    let c: Collecting | null = idle(null);
    expect(collectView(c).button).toBe("Collect");
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Collecting", busy: true, fraction: 0, status: "Collecting, step 1 of 4" });
    c = { ...c!, done: 3, total: 12, found: 1 };
    expect(collectView(c)).toMatchObject({ button: "Collecting", fraction: 0.0625, status: "3 of 12 sources, 1 new item, step 1 of 4" });
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Stopping", press: "", busy: true, fraction: 0.0625 });
    expect(pressed(c, collectView(c).press)).toBe(c);
    c = idle(end({ stopped: true, found: 7 }));
    expect(collectView(c)).toMatchObject({ button: "Continue", press: "collect", busy: false, status: "Stopped, 7 new items" });
  });

  // Stopped while the stories were judged, Continue carries on with the
  // stories and says so at once, and reads no source again.
  test("continues the stories where their work was stopped", () => {
    let c: Collecting | null = idle(end({ stopped: true, stopped_in: "judge", found: 7 }));
    expect(collectView(c)).toMatchObject({ button: "Continue", press: "collect" });
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Grouping", busy: true, status: "Grouping the stories, step 1 of 3" });
  });

  // How the last collection ended stays beside Collect, with the sources
  // that failed, until the next one.
  test("says how the last collection ended", () => {
    const today = new Date(2026, 11, 10, 15, 0);
    expect(collectView(idle(end({ found: 12, failed: 2 })), today)).toMatchObject({ button: "Collect", status: "12 new items at 13:02", failed: 2 });
    expect(collectView(idle(end({ found: 1 })), today).status).toBe("1 new item at 13:02");
    expect(collectView(idle(end({})), today).status).toBe("No new items at 13:02");
    expect(collectView(idle(end({ error: "disk full", failed: 2 })), today)).toMatchObject({ status: "Failed at 13:02", info: "disk full.", failed: 0 });
  });

  // The last collection is kept over a restart, and the app collects
  // only when Collect is pressed, so one from yesterday says its day.
  test("names the day of a collection from another day", () => {
    const tomorrow = new Date(2026, 11, 11, 9, 0);
    expect(collectView(idle(end({ found: 12 })), tomorrow).status).toBe("12 new items on 10 Dec");
  });

  // A collection that could not write what it read says why once, as it
  // ends, and never again for the same end.
  test("says a failure once, as the collection ends", () => {
    const running: Collecting = { ...idle(null), running: true };
    const broken = idle(end({ error: "What was collected could not be saved. disk full" }));
    expect(ended(running, broken)).toBe("What was collected could not be saved. disk full");
    expect(ended(broken, broken)).toBe("");
    expect(ended(running, idle(end({})))).toBe("");
  });

  // Bookmarks on X that could not be read are a toast once, while the
  // collection still runs, and again by the next collection that cannot.
  // One that waits for Connect offers no Report, one that failed does.
  test("says bookmarks it could not read once a collection", () => {
    const picks = { why: "Your bookmarks on X were not read. Press Connect", failed: false };
    const running: Collecting = { ...idle(null), running: true };
    const toast = () => toasts.list.filter((t) => t.from === "collect").map((t) => [t.text, t.report]);
    collecting.told({ ...running, done: 1 });
    expect(toast()).toEqual([]);
    collecting.told({ ...running, done: 2, picks });
    expect(toast()).toEqual([[picks.why, false]]);
    toasts.clear("collect");
    collecting.told({ ...running, done: 3, picks: { ...picks } });
    collecting.told(idle(end({})));
    expect(toast()).toEqual([]);
    collecting.told({ ...running, picks: { ...picks, failed: true } });
    expect(toast()).toEqual([[picks.why, true]]);
    toasts.clear("collect");
  });

  // After the sources come the stories: grouped, judged and drafted,
  // each named on Collect in a word with no count, as Tim asked on 17
  // December 2026, and said on Sources with how far it came and which
  // step of the run it is, the rule filling once over the whole run,
  // each of its four steps a quarter until a run was timed, see
  // stories.Editor.
  test("says the work on the stories while it runs", () => {
    const run = (stage: Collecting["stage"], done: number, total: number): Collecting => ({ ...idle(null), running: true, done: 12, total: 12, stage, stage_done: done, stage_total: total });
    expect(collectView(run("group", 0, 0))).toMatchObject({ button: "Grouping", status: "Grouping the stories, step 2 of 4", fraction: 0.25 });
    expect(collectView(run("judge", 3, 12))).toMatchObject({ button: "Judging", status: "Judging 3 of 12 stories, step 3 of 4", fraction: 0.5625 });
    expect(collectView({ ...run("judge", 3, 12), stopping: true })).toMatchObject({ button: "Stopping", status: "Stopping", fraction: 0.5625 });
    // Drafting ran for minutes with no words beside the button, only the rule.
    expect(collectView(run("draft", 0, 6))).toMatchObject({ button: "Writing", status: "Writing 0 of 6 stories, step 4 of 4", fraction: 0.75 });
    expect(collectView(run("draft", 6, 6))).toMatchObject({ fraction: 1 });
    // The work after an act on Today reads no source: three steps.
    const after = (stage: Collecting["stage"], done: number, total: number): Collecting => ({ ...run(stage, done, total), done: 0, total: 0 });
    expect(collectView(after("draft", 0, 1)).status).toBe("Writing 0 of 1 story, step 3 of 3");
    expect(collectView(after("draft", 0, 1)).fraction).toBeCloseTo(2 / 3);
    expect(collectView(after("judge", 1, 1)).status).toBe("Judging 1 of 1 story, step 2 of 3");
    // With the last run's times, each step takes its share of the time:
    // reading 10 s, grouping 10 s, judging 60 s and drafting 20 s, so
    // judging starts a fifth of the way along.
    const took = { read: 10_000, group: 10_000, judge: 60_000, draft: 20_000 };
    const timed = (stage: Collecting["stage"], done: number, total: number): Collecting => ({ ...run(stage, done, total), last: end({ took }) });
    expect(collectView(timed("judge", 0, 12)).fraction).toBeCloseTo(0.2);
    expect(collectView(timed("draft", 0, 6)).fraction).toBeCloseTo(0.8);
    expect(collectView({ ...timed("", 0, 0), done: 6, total: 12 }).fraction).toBeCloseTo(0.05);
    // By units: last time 12 sources and 30 stories judged, this time
    // 60 stories, so judging takes 120 s of the run's 160 s.
    const counted = (stage: Collecting["stage"], done: number, total: number): Collecting => ({
      ...run(stage, done, total),
      units: { read: 12 },
      last: end({ took, units: { read: 12, judge: 30 } }),
    });
    expect(collectView(counted("judge", 0, 60)).fraction).toBeCloseTo(20 / 160);
    expect(collectView(counted("judge", 30, 60)).fraction).toBeCloseTo(80 / 160);
  });

  // The rule never falls while a run goes on, even when a step's count
  // comes in and makes its share grow: it holds until the work passes
  // it. A new run, or the end, starts it from what it says.
  test("keeps the rule going forward through a run", () => {
    const shown = forward();
    const took = { read: 10_000, group: 10_000, judge: 60_000, draft: 20_000 };
    const at = (stage: Collecting["stage"], done: number, total: number, units?: Record<string, number>): Collecting => ({
      ...idle(end({ took, units: { read: 12, judge: 10 } })),
      running: true,
      done: 12,
      total: 12,
      stage,
      stage_done: done,
      stage_total: total,
      units,
    });
    const see = (c: Collecting) => shown(c, collectView(c)).fraction;
    expect(see(at("judge", 5, 10, { read: 12 }))).toBeCloseTo(0.5);
    // Forty stories to judge, not ten: judging grows, and the rule
    // stays where it stands, then moves on with the very next story,
    // sharing out what is left, and is full when the work is.
    expect(collectView(at("judge", 5, 40, { read: 12 })).fraction).toBeLessThan(0.5);
    expect(see(at("judge", 5, 40, { read: 12 }))).toBeCloseTo(0.5);
    const next = see(at("judge", 6, 40, { read: 12 }));
    expect(next).toBeGreaterThan(0.5);
    expect(see(at("judge", 39, 40, { read: 12 }))).toBeGreaterThan(next);
    expect(see(at("draft", 2, 2, { read: 12, judge: 40 }))).toBeCloseTo(1);
    // The run ends, and a new one starts from where it is.
    expect(see(idle(end({ took })))).toBe(-1);
    expect(see(at("group", 0, 0))).toBeCloseTo(0.1);
    // A run after an act on Today starts at an earlier step than the
    // last one stood at, with no end heard between: it starts over.
    shown(at("draft", 1, 2), collectView(at("draft", 1, 2)));
    expect(see({ ...at("group", 0, 0), done: 0, total: 0 })).toBeCloseTo(0);
  });

  // No language model means the stories are only grouped, which Collect
  // says beside itself until the next collection, with the way to
  // Settings, and why behind its info mark. An answer that did not fit
  // is behind it too.
  test("says the stories were not judged without a model", () => {
    const today = new Date(2026, 11, 10, 15, 0);
    expect(collectView(idle(end({ found: 3, no_model: true })), today)).toMatchObject({ status: "3 new items at 13:02", noModel: true });
    expect(collectView(idle(end({ found: 3, no_model: true })), today).info).toMatch(/^The stories were grouped and not judged/);
    expect(collectView(idle(end({ found: 3 })), today)).toMatchObject({ noModel: false, info: "" });
    expect(collectView(idle(end({ unfit: 2 })), today).info).toBe("2 answers of the language model did not fit, and are asked again next time.");
  });
});

// Publish waits while the app works on the brief, as Tim asked on 25
// December 2026.
test("the app works from the press of Collect to the end of its last step, and while a story is researched or written", () => {
  const run = pressed(idle(null), "collect")!;
  expect(works(run, 0)).toBe(true);
  expect(works({ ...run, stage: "draft", stopping: true }, 0)).toBe(true);
  expect(works(idle(null), 1)).toBe(true);
  expect(works(idle(end({})), 0)).toBe(false);
  expect(works(null, 0)).toBe(false);
});

describe("the pulse in the sidebar", () => {
  // A collection is Today's work from the press to its end, reading the
  // sources too, and Sources never pulses for it, as Tim asked on 17
  // December 2026. Write and Research pressed on Today pulse Today too.
  test("a collection pulses Today alone, from the press on", () => {
    const run = pressed(idle(null), "collect")!;
    expect(pulses(run, "", 0)).toEqual({ sources: false, searches: false, today: true });
    expect(pulses({ ...run, done: 3, total: 84, found: 2 }, "", 0)).toEqual({ sources: false, searches: false, today: true });
    expect(pulses({ ...run, stopping: true }, "", 0)).toEqual({ sources: false, searches: false, today: true });
    for (const stage of ["group", "judge", "draft"] as const) {
      expect(pulses({ ...run, stage }, "", 0), stage).toEqual({ sources: false, searches: false, today: true });
    }
    expect(pulses({ ...run, stage: "judge", stopping: true }, "", 0)).toEqual({ sources: false, searches: false, today: true });
    expect(pulses(idle(null), "", 0)).toEqual({ sources: false, searches: false, today: false });
    expect(pulses(null, "", 0)).toEqual({ sources: false, searches: false, today: false });
  });

  test("Continue in the stories' stage pulses Today from the press", () => {
    const stopped = idle(end({ stopped: true, stopped_in: "judge" }));
    expect(pulses(pressed(stopped, "collect"), "", 0)).toEqual({ sources: false, searches: false, today: true });
  });

  // Pressed on Searches it pulsed Sources, which Tim found odd on 24
  // December 2026.
  test("Find sources pulses the page it was pressed on, Write and Research pulse Today", () => {
    expect(pulses(idle(null), "sources", 0)).toEqual({ sources: true, searches: false, today: false });
    expect(pulses(idle(null), "searches", 0)).toEqual({ sources: false, searches: true, today: false });
    expect(pulses(idle(null), "", 1)).toEqual({ sources: false, searches: false, today: true });
    expect(pulses(pressed(idle(null), "collect"), "sources", 2)).toEqual({ sources: true, searches: false, today: true });
  });
});
