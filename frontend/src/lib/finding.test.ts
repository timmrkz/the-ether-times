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
  // Find sources pressed says Finding in the same frame, as Collect does,
  // pressed again says Stopping, and a run told as stopped offers
  // Continue, as CLAUDE.md's A click shows at once has it.
  test("shows each press at once, and Continue after a stop", () => {
    let f: SourceFinding | null = null;
    expect(findView(f, now)).toMatchObject({ button: "Find sources", press: "find", busy: false, status: "" });
    f = pressed(f, findView(f, now).press);
    expect(findView(f, now)).toMatchObject({ button: "Finding", press: "stop", busy: true, fraction: 0, status: "Asking Exa, step 1 of 4" });
    // The rule fills once over the whole run, each of its four steps a
    // quarter, and the line says which step it is at.
    f = { ...f!, step: "exa", done: 6, total: 12 };
    expect(findView(f, now)).toMatchObject({ button: "Finding", fraction: 0.125, status: "Asking Exa, step 1 of 4" });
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
    expect(unasked.info).toBe("Exa was not asked: no Exa key is saved in Settings.");
    expect(findView(idle(end({ suggested: 0, nothing: true })), now).status).toBe("Nothing new to ask at 14:02");
    // A run that paid and found nothing says what it paid for, as Tim
    // asked on 13 December 2026.
    expect(findView(idle(end({ suggested: 0, spent: 60000, searched: 5 })), now).status).toBe("None found from 5 searches at 14:02, Exa $0.06");
    expect(findView(idle(end({ suggested: 1, spent: 12000, searched: 1 })), now).status).toBe("1 found from 1 search at 14:02, Exa $0.01");
    // How many stories started at a source the app reads is not said:
    // Tim could not place it, and wants no hover text, 13 December 2026.
    const counted = findView(idle(end({ suggested: 2, traced: 12, yours: 7 })), now);
    expect(counted.status).toBe("2 found at 14:02");
    expect(counted.info).not.toMatch(/started at your sources|stories you chose/);
    const partly = findView(idle(end({ suggested: 0, failed: ["GitHub"], why: "GitHub did not answer" })), now);
    expect(partly.status).toBe("None found at 14:02, GitHub failed");
    expect(partly.info).toBe("GitHub failed: GitHub did not answer. The next run asks again.");
    // With no language model there the run searched by headlines and
    // says so, and a model that failed is named in words that start a
    // sentence behind the mark.
    const unread = findView(idle(end({ suggested: 1, spent: 12000, searched: 1, unjudged: true })), now);
    expect(unread.status).toBe("1 found from 1 search at 14:02, Exa $0.01, no model");
    expect(unread.info).toMatch(/^No language model was there, so each story was searched by its headline/);
    const lost = findView(idle(end({ suggested: 0, failed: ["the language model"], why: "llama-server is not running" })), now);
    expect(lost.status).toBe("None found at 14:02, the language model failed");
    expect(lost.info).toBe("The language model failed: llama-server is not running. The next run asks again.");
    expect(findView(idle(end({ suggested: 1, at: new Date(2026, 11, 9, 9, 0).toISOString() })), now).status).toBe("1 found on 9 Dec");
    const failed = findView(idle(end({ error: "Exa answered 401" })), now);
    expect(failed).toMatchObject({ button: "Find sources", press: "find", status: expect.stringMatching(/^Failed at /) });
    expect(failed.info).toBe("Exa answered 401.");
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

  // The run that asked stories both ways, the comparison Tim asked for
  // on 13 December 2026, says on Suggested what he added of each search
  // as he adds and removes, and the run itself behind the mark. Where
  // the counts are not at hand the line is the run's as ever.
  test("says what was added of each search after the comparison", () => {
    const last = idle(end({ suggested: 9, spent: 400000, searched: 40, compared: 20 }));
    const compared = { model: { found: 7, added: 5, removed: 1 }, headline: { found: 9, added: 2, removed: 4 } };
    const view = findView(last, now, compared);
    expect(view.status).toBe("Comparison at 14:02: you added 5 of 7 by the model, 2 of 9 by the headline");
    expect(view.info).toMatch(/^This run asked 20 stories twice\./);
    expect(view.info).toMatch(/9 found from 40 searches, Exa \$0\.40\.$/);
    expect(findView(last, now).status).toBe("9 found from 40 searches at 14:02, Exa $0.40");
    expect(findView(idle(end({ suggested: 2 })), now, compared).status).toBe("2 found at 14:02");
  });
});
