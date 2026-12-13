import { describe, expect, test } from "vitest";

import type { SourceFinding, SourceFindingEnd } from "./api";
import { ended, findView, pressed } from "./finding";

const now = new Date(2026, 11, 12, 15, 0);
const end = (e: Partial<SourceFindingEnd>): SourceFindingEnd => ({
  at: new Date(2026, 11, 12, 14, 2).toISOString(),
  suggested: 0,
  error: "",
  ...e,
});
const idle = (last: SourceFindingEnd | null): SourceFinding => ({ running: false, stopping: false, step: "", done: 0, total: 0, last });

describe("Find sources", () => {
  // Find sources pressed says Stop in the same frame, as Collect does,
  // pressed again says Stopping, and a run told as stopped offers
  // Continue, as CLAUDE.md's A click shows at once has it.
  test("shows each press at once, and Continue after a stop", () => {
    let f: SourceFinding | null = null;
    expect(findView(f, now)).toMatchObject({ button: "Find sources", press: "find", busy: false, status: "" });
    f = pressed(f, findView(f, now).press);
    expect(findView(f, now)).toMatchObject({ button: "Stop", press: "stop", busy: true, fraction: 0, status: "Asking Exa, step 1 of 4" });
    // The rule fills once over the whole run, each of its four steps a
    // quarter, and the line says which step it is at.
    f = { ...f!, step: "exa", done: 6, total: 12 };
    expect(findView(f, now)).toMatchObject({ button: "Stop", fraction: 0.125, status: "Asking Exa, step 1 of 4" });
    f = { ...f!, step: "github", done: 0, total: 0 };
    expect(findView(f, now)).toMatchObject({ fraction: 0.25, status: "Asking GitHub, step 2 of 4" });
    f = { ...f!, step: "sites", done: 2, total: 4 };
    expect(findView(f, now)).toMatchObject({ fraction: 0.625, status: "Asking the sites, step 3 of 4" });
    f = { ...f!, step: "read", done: 9, total: 9 };
    expect(findView(f, now)).toMatchObject({ fraction: 1, status: "Reading what was found, step 4 of 4" });
    f = { ...f!, step: "sites", done: 2, total: 4 };
    f = pressed(f, findView(f, now).press);
    expect(findView(f, now)).toMatchObject({ button: "Stopping", press: "", busy: true, fraction: 0.625 });
    expect(pressed(f, findView(f, now).press)).toBe(f);
    f = idle(end({ stopped: true, suggested: 3 }));
    expect(findView(f, now)).toMatchObject({ button: "Continue", press: "find", busy: false, status: "Stopped, 3 found" });
  });

  // How the last run ended stays beside the button, after a restart
  // too: what it found and when, what Exa cost by the app's count, and
  // a run from another day says its day.
  test("says how the last run ended, and what it cost only when it cost something", () => {
    expect(findView(idle(end({ suggested: 6, spent: 60000 })), now).status).toBe("6 found at 14:02, Exa $0.06");
    expect(findView(idle(end({ suggested: 0 })), now).status).toMatch(/^None found at /);
    const unasked = findView(idle(end({ suggested: 1, unasked: "no key" })), now);
    expect(unasked.status).toBe("1 found at 14:02, Exa not asked");
    expect(unasked.title).toMatch(/^Exa was not asked: no Exa key is saved in Settings\. /);
    expect(findView(idle(end({ suggested: 0, nothing: true })), now).status).toBe("Nothing new to ask at 14:02");
    // A run that paid and found nothing says what it paid for, as Tim
    // asked on 13 December 2026.
    expect(findView(idle(end({ suggested: 0, spent: 60000, searched: 5 })), now).status).toBe("None found from 5 searches at 14:02, Exa $0.06");
    expect(findView(idle(end({ suggested: 1, spent: 12000, searched: 1 })), now).status).toBe("1 found from 1 search at 14:02, Exa $0.01");
    // How many stories started at a source the app reads is said on
    // hover only, in words that say what it means.
    const counted = findView(idle(end({ suggested: 2, traced: 12, yours: 7 })), now);
    expect(counted.status).toBe("2 found at 14:02");
    expect(counted.title).toMatch(/^7 of the 12 stories you chose in the last 30 days began at a source you read, as far as their posts show\. /);
    const all = findView(idle(end({ suggested: 0, nothing: true, traced: 9, yours: 9 })), now);
    expect(all.status).toBe("Nothing new to ask at 14:02");
    expect(all.title).toMatch(/^All 9 stories you chose in the last 30 days began at a source you read, as far as their posts show\. None of them needed a search\. /);
    const partly = findView(idle(end({ suggested: 0, failed: ["GitHub"], why: "GitHub did not answer" })), now);
    expect(partly.status).toBe("None found at 14:02, GitHub failed");
    expect(partly.title).toMatch(/^GitHub failed: GitHub did not answer\. The next run asks again\. /);
    expect(findView(idle(end({ suggested: 1, at: new Date(2026, 11, 9, 9, 0).toISOString() })), now).status).toBe("1 found on 9 Dec");
    const failed = findView(idle(end({ error: "Exa answered 401" })), now);
    expect(failed).toMatchObject({ button: "Find sources", press: "find", status: expect.stringMatching(/^Failed at /) });
    expect(failed.title).toMatch(/^Exa answered 401\. /);
  });

  // A run that fails says why once, as it ends, in a toast with Report,
  // and nothing for a run that ended well or one that was not running.
  test("says a failure once, as the run ends", () => {
    const running: SourceFinding = { ...idle(null), running: true };
    expect(ended(running, idle(end({ error: "Exa answered 401" })))).toBe("Exa answered 401");
    expect(ended(running, idle(end({ suggested: 2 })))).toBe("");
    expect(ended(idle(end({ error: "Exa answered 401" })), idle(end({ error: "Exa answered 401" })))).toBe("");
    expect(ended(null, idle(end({ error: "x" })))).toBe("");
  });
});
