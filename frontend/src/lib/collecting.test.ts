import { describe, expect, test } from "vitest";

import type { Collecting, CollectionEnd } from "./api";
import { collectView, ended, pressed } from "./collecting";

const end = (e: Partial<CollectionEnd>): CollectionEnd => ({
  at: new Date(2026, 11, 10, 13, 2).toISOString(),
  sources: 12,
  found: 0,
  failed: 0,
  stopped: false,
  error: "",
  ...e,
});
const idle = (last: CollectionEnd | null): Collecting => ({ running: false, stopping: false, done: 0, total: 0, found: 0, last });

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

  // How the last collection ended stays beside Collect, with the sources
  // that failed, until the next one.
  test("says how the last collection ended", () => {
    const today = new Date(2026, 11, 10, 15, 0);
    expect(collectView(idle(end({ found: 12, failed: 2 })), today)).toMatchObject({ button: "Collect", status: "12 new items at 13:02", failed: 2 });
    expect(collectView(idle(end({ found: 1 })), today).status).toBe("1 new item at 13:02");
    expect(collectView(idle(end({})), today).status).toBe("No new items at 13:02");
    expect(collectView(idle(end({ error: "disk full", failed: 2 })), today)).toMatchObject({ status: "Not saved at 13:02", failed: 0 });
  });

  // The last collection is kept over a restart, and the app does not
  // collect again within the hour, so one from yesterday says its day.
  test("names the day of a collection from another day", () => {
    const tomorrow = new Date(2026, 11, 11, 9, 0);
    expect(collectView(idle(end({ found: 12 })), tomorrow).status).toBe("12 new items on 10 Dec");
  });

  // A collection that could not write what it read says why once, as it
  // ends, and never again for the same end.
  test("says a failure once, as the collection ends", () => {
    const running: Collecting = { ...idle(null), running: true };
    const broken = idle(end({ error: "disk full" }));
    expect(ended(running, broken)).toBe("What was collected could not be saved. disk full");
    expect(ended(broken, broken)).toBe("");
    expect(ended(running, idle(end({})))).toBe("");
  });
});
