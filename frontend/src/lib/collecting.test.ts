import { describe, expect, test } from "vitest";

import type { Collecting, CollectionEnd } from "./api";
import { collectView, ended, pressed } from "./collecting";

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
  // Collect pressed says Stop in the same frame, pressed again says
  // Stopping, and the collection told as stopped offers Continue, as
  // CLAUDE.md's A click shows at once has it.
  test("shows each press at once, and Continue after a stop", () => {
    let c: Collecting | null = idle(null);
    expect(collectView(c).button).toBe("Collect");
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Stop", busy: true, fraction: -1, status: "Collecting" });
    c = { ...c!, done: 3, total: 12, found: 1 };
    expect(collectView(c)).toMatchObject({ button: "Stop", fraction: 0.25, status: "3 of 12 sources, 1 new item" });
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Stopping", press: "", busy: true, fraction: 0.25 });
    expect(pressed(c, collectView(c).press)).toBe(c);
    c = idle(end({ stopped: true, found: 7 }));
    expect(collectView(c)).toMatchObject({ button: "Continue", press: "collect", busy: false, status: "Stopped, 7 new items" });
  });

  // Stopped while the stories were judged, Continue carries on with the
  // stories and says so at once, and reads no source again.
  test("continues the stories where their work was stopped", () => {
    let c: Collecting | null = idle(end({ stopped: true, stopped_in: "judge", found: 7 }));
    expect(collectView(c)).toMatchObject({ button: "Continue", press: "collect" });
    expect(collectView(c).title).toContain("No source is read again");
    c = pressed(c, collectView(c).press);
    expect(collectView(c)).toMatchObject({ button: "Stop", busy: true, status: "Grouping the stories" });
  });

  // How the last collection ended stays beside Collect, with the sources
  // that failed, until the next one.
  test("says how the last collection ended", () => {
    const today = new Date(2026, 11, 10, 15, 0);
    expect(collectView(idle(end({ found: 12, failed: 2 })), today)).toMatchObject({ button: "Collect", status: "12 new items at 13:02", failed: 2 });
    expect(collectView(idle(end({ found: 1 })), today).status).toBe("1 new item at 13:02");
    expect(collectView(idle(end({})), today).status).toBe("No new items at 13:02");
    expect(collectView(idle(end({ error: "disk full", failed: 2 })), today)).toMatchObject({ status: "Failed at 13:02", failed: 0 });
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

  // After the sources come the stories: grouped, judged, simulated and
  // drafted, each said on Collect with how far it came, the rule filling
  // from the start again for each, see stories.Editor.
  test("says the work on the stories while it runs", () => {
    const run = (stage: Collecting["stage"], done: number, total: number): Collecting => ({ ...idle(null), running: true, stage, stage_done: done, stage_total: total });
    expect(collectView(run("group", 0, 0))).toMatchObject({ button: "Stop", status: "Grouping the stories", fraction: -1 });
    expect(collectView(run("judge", 3, 12))).toMatchObject({ status: "Judging 3 of 12 stories", fraction: 0.25 });
    expect(collectView(run("simulate", 2, 8))).toMatchObject({ status: "Simulation 2 of 8", fraction: 0.25 });
    expect(collectView({ ...run("simulate", 2, 8), stopping: true })).toMatchObject({ button: "Stopping", status: "Stopping", fraction: 0.25 });
    // Drafting ran for minutes with no words beside Stop, only the rule.
    expect(collectView(run("draft", 0, 6))).toMatchObject({ button: "Stop", status: "Drafting 0 of 6 stories", fraction: 0 });
    expect(collectView(run("draft", 3, 6))).toMatchObject({ status: "Drafting 3 of 6 stories", fraction: 0.5 });
    // One story taken into the brief on Today is drafted alone.
    expect(collectView(run("draft", 0, 1)).status).toBe("Drafting 0 of 1 story");
    expect(collectView(run("judge", 1, 1)).status).toBe("Judging 1 of 1 story");
    // Stop and Stopping say what each stretch keeps.
    expect(collectView(run("draft", 3, 6)).title).toBe("Stop. What was judged, simulated and drafted is kept, and Continue carries on");
    expect(collectView({ ...run("draft", 3, 6), stopping: true }).title).toBe("Stopping. What was judged, simulated and drafted is kept");
    expect(collectView({ ...run("", 2, 9), stopping: true }).title).toBe("Stopping. What was read is kept");
    // Last, new sources are found, the sites asked counted once known.
    expect(collectView(run("find", 0, 0))).toMatchObject({ status: "Finding sources", fraction: -1 });
    expect(collectView(run("find", 1, 4))).toMatchObject({ status: "Finding sources, 1 of 4 sites asked", fraction: 0.25 });
    expect(collectView(run("find", 0, 1)).status).toBe("Finding sources, 0 of 1 site asked");
    // The stories are done by then, and a stop ends the run as done, so
    // Stop promises no Continue.
    expect(collectView(run("find", 1, 4)).title).toBe("Stop finding sources. The stories are done, and what was found is kept");
  });

  // No language model means the stories are only grouped, which Collect
  // says beside itself until the next collection, with the way to
  // Settings. An answer that did not fit is in its title.
  test("says the stories were not judged without a model", () => {
    const today = new Date(2026, 11, 10, 15, 0);
    expect(collectView(idle(end({ found: 3, no_model: true })), today)).toMatchObject({ status: "3 new items at 13:02", noModel: true });
    expect(collectView(idle(end({ found: 3 })), today).noModel).toBe(false);
    expect(collectView(idle(end({ unfit: 2 })), today).title).toContain("2 answers of the language model did not fit");
  });
});
