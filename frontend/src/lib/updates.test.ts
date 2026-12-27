import { afterEach, describe, expect, test, vi } from "vitest";

import { api, type UpdateState } from "./api";
import { buildName, buildShare, updatesDot, standing, Updates } from "./updates.svelte";

const at = (u: Partial<UpdateState>): UpdateState => ({
  version: "0.3.0-pr400.102dc91",
  commit: "102dc91",
  channel: "pr-400",
  off: "",
  channels: [{ id: "main" }, { id: "pr-400" }] as UpdateState["channels"],
  picked: "",
  follows: "",
  gone: "",
  ended: "",
  building: "",
  failed: "",
  phase: "current",
  mode: "",
  canBuild: false,
  here: false,
  step: "",
  next: "",
  nextName: "",
  nextCommit: "",
  checked: "",
  written: 0,
  total: 0,
  problem: "",
  detail: "",
  ...u,
});

const inConflict = [{ id: "main" }, { id: "pr-400", conflict: true }] as UpdateState["channels"];
const noBuild = [{ id: "main" }, { id: "pr-400", noBuild: true }] as UpdateState["channels"];

// Tim's sidebar showed 0.3.0-pr174.6648c23 beside Updates, and Updates
// lost its last letters to it.
describe("the build named beside Updates in the sidebar", () => {
  test("a pull request's build is named by the pull request, not its whole version", () => {
    expect(buildName(at({ version: "0.3.0-pr174.6648c23", channel: "pr-174" }))).toBe("PR #174");
  });
  test("main's build is named by the branch", () => {
    expect(buildName(at({ version: "0.3.0-main.6648c23", channel: "main" }))).toBe("Branch main");
  });
  test("a build made here of a channel is named the same as GitHub's", () => {
    expect(buildName(at({ version: "0.3.0-pr174.6648c23", channel: "pr-174", here: true }))).toBe("PR #174");
  });
  test("a build made by make, with no channel, keeps its version", () => {
    expect(buildName(at({ version: "0.3.0-local", channel: "" }))).toBe("0.3.0-local");
  });
  test("nothing heard yet names nothing", () => {
    expect(buildName(null)).toBe("");
  });
});

// Tim followed a pull request that closed: the Updates page wore the
// warning and the sidebar nothing. Every mark the page shows
// gives the sidebar a dot in the page's colour, and only all well gives
// none. The page's own dot is the same one, so work running pulses on
// both: Tim saw a newer commit being built pulse in the sidebar and
// stand still in grey on the page.
describe("the dot on Updates, in the sidebar and on the page", () => {
  const cases: [string, Partial<UpdateState>, string, string][] = [
    ["a pull request followed that was merged", { phase: "gone", gone: "pr-400", ended: "merged", channels: [{ id: "main" }] as UpdateState["channels"] }, "warn", "warn"],
    ["a pull request followed that closed", { phase: "gone", gone: "pr-400", ended: "closed", channels: [{ id: "main" }] as UpdateState["channels"] }, "err", "err"],
    ["a pull request followed that the list says nothing of", { phase: "gone", gone: "pr-400", channels: [{ id: "main" }] as UpdateState["channels"] }, "warn", "warn"],
    ["up to date on a pull request in conflict", { channels: inConflict }, "warn", "warn"],
    ["a check that did not get through", { phase: "failed", problem: "No network." }, "err", "err"],
    ["a build that did not start", { phase: "unstarted", next: "0.3.0-pr400.abcdef0" }, "err", "err"],
    ["a newer build ready", { phase: "ready", next: "0.3.0-pr400.abcdef0" }, "new", "ready"],
    ["a newer build ready on a pull request in conflict", { phase: "ready", channels: inConflict }, "new", "ready warn"],
    ["looking for a newer build", { phase: "checking" }, "look", "busy"],
    ["a newer build downloading", { phase: "downloading", total: 100, written: 50 }, "look", "busy"],
    ["a newer commit being built", { building: "abcdef0123" }, "look", "busy"],
    ["a newest commit whose build failed", { failed: "abcdef0123" }, "err", "err"],
    ["downloading on a pull request in conflict", { phase: "downloading", channels: inConflict }, "look", "busy warn"],
    ["up to date", {}, "ok", ""],
    ["built on this Mac", { channel: "", phase: "" }, "idle", ""],
    ["not checked yet", { phase: "" }, "idle", ""],
    ["a build that does not update itself", { off: "Made by make." }, "off", ""],
    ["a commit being built on this Mac", { mode: "build", phase: "building", nextCommit: "abcdef0123", step: "make" }, "look", "busy"],
    ["a build on this Mac that did not finish", { mode: "build", phase: "failed", problem: "abcdef0 did not build." }, "err", "err"],
    ["up to date on this Mac while GitHub builds", { mode: "build", building: "abcdef0123" }, "ok", ""],
    ["up to date on this Mac while GitHub's build failed", { mode: "build", failed: "abcdef0123" }, "ok", ""],
  ];
  for (const [name, u, mark, dot] of cases) {
    test(`${name}: the page marks ${mark}, the sidebar ${dot || "nothing"}`, () => {
      expect(standing(at(u)).mark).toBe(mark);
      expect(updatesDot(at(u))).toBe(dot);
    });
  }

  test("is no dot before anything is known", () => {
    expect(updatesDot(null)).toBe("");
  });
});

// A check that finds nothing is over in a tenth of a second, so looking
// is shown for at least 1.4 s, and the answer after it. On the page's
// fake clock, so the test spends none of it.
describe("a check", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  test("is shown looking for 1.4 s, then what it found", () => {
    vi.useFakeTimers();
    const u = new Updates();
    u.heard(at({ phase: "checking" }));
    vi.advanceTimersByTime(100);
    u.heard(at({ phase: "current", checked: "now" }));
    expect(u.shown?.phase).toBe("checking");
    // What the answer brings besides is shown at once.
    expect(u.shown?.checked).toBe("now");
    vi.advanceTimersByTime(1299);
    expect(u.shown?.phase).toBe("checking");
    vi.advanceTimersByTime(1);
    expect(u.shown?.phase).toBe("current");
  });

  test("that took longer than 1.4 s shows what it found at once", () => {
    vi.useFakeTimers();
    const u = new Updates();
    u.heard(at({ phase: "checking" }));
    vi.advanceTimersByTime(2000);
    u.heard(at({ phase: "current" }));
    expect(u.shown?.phase).toBe("current");
  });

  test("asked again while it looks keeps the time of the first look", () => {
    vi.useFakeTimers();
    const u = new Updates();
    u.heard(at({ phase: "checking" }));
    vi.advanceTimersByTime(1000);
    u.heard(at({ phase: "checking" }));
    vi.advanceTimersByTime(100);
    u.heard(at({ phase: "current" }));
    expect(u.shown?.phase).toBe("checking");
    vi.advanceTimersByTime(300);
    expect(u.shown?.phase).toBe("current");
  });
});

// Issue 572: Updates was an empty page.
test("where the updates stand could not be read is said until something is shown", async () => {
  const asked = vi.spyOn(api, "updates").mockRejectedValue(new Error("no answer"));
  const u = new Updates();
  await u.ask();
  expect(u.problem).toBe("no answer");
  u.heard(at({}));
  expect(u.problem).toBe("");
  await u.ask();
  expect(u.problem).toBe("");
  asked.mockRestore();
});

// The words of the line under the build, one case for each way things
// stand, so a walk of the Updates page reads them once and does not hold
// every wording itself. The time a check was made is given, never read
// from the clock.
describe("the line under the build", () => {
  const now = Date.UTC(2026, 10, 13, 9, 30);
  const justNow = new Date(now - 10_000).toISOString();
  const cases: [string, Partial<UpdateState>, { working?: string }, string, string][] = [
    ["looking", { phase: "checking" }, {}, "Looking for a newer build", "Of PR #400."],
    ["downloading half", { phase: "downloading", next: "0.3.0-pr400.abcdef0", total: 2_000_000, written: 1_000_000 }, {}, "A newer build is downloading", "0.3.0-pr400.abcdef0. 50 % of 2 MB."],
    ["ready", { phase: "ready", next: "0.3.0-pr400.abcdef0" }, {}, "A newer build is ready", "0.3.0-pr400.abcdef0. Relaunch to finish updating, or it goes in when you quit."],
    ["ready while a search runs", { phase: "ready", next: "0.3.0-pr400.abcdef0" }, { working: "the search" }, "A newer build is ready", "0.3.0-pr400.abcdef0. Relaunch once the search is done, or it goes in when you quit."],
    ["ready with a newer commit building", { phase: "ready", next: "0.3.0-pr400.abcdef0", building: "0123456789" }, {}, "A newer build is ready", "0.3.0-pr400.abcdef0. Relaunch to finish updating, or it goes in when you quit. 0123456 is being built."],
    // Of another channel than the build running, it may be the older one.
    ["another channel's downloading", { picked: "main", phase: "downloading", next: "0.3.0-main.abcdef0", total: 2_000_000, written: 1_000_000 }, {}, "The build of Branch main is downloading", "0.3.0-main.abcdef0. 50 % of 2 MB."],
    ["another channel's ready, its newest commit building, on a build made here", { here: true, picked: "main", phase: "ready", next: "0.3.0-main.abcdef0", building: "0123456789" }, {}, "The build of Branch main is ready", "0.3.0-main.abcdef0. Relaunch to finish updating, or it goes in when you quit. 0123456 is being built."],
    ["another channel's ready on this Mac", { mode: "build", picked: "main", phase: "ready", next: "0.3.0-main.0123456" }, {}, "The build of Branch main is ready", "0.3.0-main.0123456, built on this Mac. Relaunch to finish updating, or it goes in when you quit."],
    ["a channel's ready on a build made by make", { channel: "", picked: "main", phase: "ready", next: "0.3.0-main.abcdef0" }, {}, "The build of Branch main is ready", "0.3.0-main.abcdef0. Relaunch to finish updating, or it goes in when you quit."],
    ["failed", { phase: "failed", problem: "No network.", checked: justNow }, {}, "The check did not get through", "No network. Checked just now."],
    ["did not start", { phase: "unstarted", next: "0.3.0-pr400.abcdef0", checked: justNow }, {}, "The newest build did not start", "0.3.0-pr400.abcdef0. The build before it is still the one running. Click Check to try it again, or the next build goes in as usual. Checked just now."],
    ["a newer commit building", { building: "0123456789", checked: justNow }, {}, "A newer commit is being built", "0123456. This is the build before it, the newest of PR #400 so far. Checked just now."],
    ["the newest commit's build failed", { failed: "0123456789", checked: justNow }, {}, "The build of 0123456 failed", "This is the build before it, the newest of PR #400 that was built. Checked just now."],
    ["the newest commit's build failed, in conflict", { failed: "0123456789", channels: inConflict }, {}, "The build of 0123456 failed", "This is the build before it, the newest of PR #400 that was built."],
    ["a newer commit building, with minutes left", { building: "0123456789", left: { seconds: 230, share: 0.36, slow: "" }, checked: justNow }, {}, "A newer commit is being built", "0123456. About 4 minutes left. This is the build before it, the newest of PR #400 so far. Checked just now."],
    ["a newer commit building, with a minute left", { building: "0123456789", left: { seconds: 70, share: 0.8, slow: "" } }, {}, "A newer commit is being built", "0123456. About a minute left. This is the build before it, the newest of PR #400 so far."],
    ["a newer commit building, with seconds left", { building: "0123456789", left: { seconds: 0, share: 0.99, slow: "" } }, {}, "A newer commit is being built", "0123456. Less than a minute left. This is the build before it, the newest of PR #400 so far."],
    ["a newer commit no Mac has begun", { building: "0123456789", left: { seconds: 335, share: 0.07, slow: "waiting" } }, {}, "A newer commit is being built", "0123456. Waiting for a Mac at GitHub, then about 6 minutes. This is the build before it, the newest of PR #400 so far."],
    ["a newer commit building for longer than usual", { building: "0123456789", left: { seconds: 105, share: 0.71, slow: "late" } }, {}, "A newer commit is being built", "0123456. Longer than usual, at least 2 more minutes. This is the build before it, the newest of PR #400 so far."],
    ["a newer commit published for longer than usual", { building: "0123456789", left: { seconds: 0, share: 0.99, slow: "late" } }, {}, "A newer commit is being built", "0123456. Longer than usual. This is the build before it, the newest of PR #400 so far."],
    ["a newer commit waiting for llama-server", { building: "0123456789", left: { seconds: 335, share: 0.07, slow: "llama" } }, {}, "A newer commit is being built", "0123456. llama-server is built first, then about 6 minutes. This is the build before it, the newest of PR #400 so far."],
    ["ready with a newer commit building, with minutes left", { phase: "ready", next: "0.3.0-pr400.abcdef0", building: "0123456789", left: { seconds: 230, share: 0.36, slow: "" } }, {}, "A newer build is ready", "0.3.0-pr400.abcdef0. Relaunch to finish updating, or it goes in when you quit. 0123456 is being built. About 4 minutes left."],
    ["its first build being built, with minutes left", { channels: noBuild, building: "abcdef0123", left: { seconds: 230, share: 0.36, slow: "" } }, {}, "Its first build is being built", "abcdef0. About 4 minutes left. PR #400 has no build yet."],
    ["up to date in conflict", { channels: inConflict }, {}, "Up to date", "This is the newest build of PR #400. It conflicts with main, so CI has not tested it."],
    ["up to date", { follows: "main", channel: "main" }, {}, "Up to date", "This is the newest build of Branch main."],
    ["merged", { phase: "gone", gone: "pr-400", ended: "merged" }, {}, "PR #400 is merged", "Nothing downloads until you choose what to follow next."],
    ["closed", { phase: "gone", gone: "pr-400", ended: "closed" }, {}, "PR #400 is closed", "Nothing downloads until you choose what to follow next."],
    ["not open", { phase: "gone", gone: "pr-400" }, {}, "PR #400 is not open", "Nothing downloads until you choose what to follow next."],
    ["built on this Mac", { channel: "", phase: "" }, {}, "Built on this Mac", "It stays as it is until you choose a channel to follow."],
    ["not checked yet", { phase: "" }, {}, "Not checked yet", "It looks when the app starts and every minute."],
    ["off", { off: "Made by make." }, {}, "This build does not update itself", "Made by make."],
    // Built on this Mac, the mode the icon beside Check picks.
    ["looking on this Mac", { mode: "build", phase: "checking" }, {}, "Looking for a newer commit", "Of PR #400."],
    ["fetching on this Mac", { mode: "build", phase: "building", nextCommit: "0123456789", step: "fetch" }, {}, "Building the newest commit here", "0123456. Fetching it from GitHub."],
    ["running make on this Mac", { mode: "build", phase: "building", nextCommit: "0123456789", step: "make" }, {}, "Building the newest commit here", "0123456. Running make."],
    ["staging on this Mac", { mode: "build", phase: "building", nextCommit: "0123456789", step: "stage" }, {}, "Building the newest commit here", "0123456. Putting it beside the app."],
    ["ready on this Mac", { mode: "build", phase: "ready", next: "0.3.0-pr400.0123456" }, {}, "A newer build is ready", "0.3.0-pr400.0123456, built on this Mac. Relaunch to finish updating, or it goes in when you quit."],
    ["ready on this Mac, a newer commit did not build", { mode: "build", phase: "ready", next: "0.3.0-pr400.0123456", problem: "abcdef0 did not build. Check builds it again." }, {}, "A newer build is ready", "0.3.0-pr400.0123456, built on this Mac. Relaunch to finish updating, or it goes in when you quit. abcdef0 did not build. Check builds it again."],
    // From GitHub, the build of the commit made on this Mac takes its
    // place for the Developer ID, as Tim asked on 19 December 2026. It is
    // not newer.
    ["GitHub's build of the commit made here downloading", { here: true, phase: "downloading", next: "0.3.0-pr400.102dc91", total: 2_000_000, written: 1_000_000 }, {}, "GitHub's build of this commit is downloading", "0.3.0-pr400.102dc91. 50 % of 2 MB."],
    ["GitHub's build of the commit made here ready", { here: true, phase: "ready", next: "0.3.0-pr400.102dc91" }, {}, "GitHub's build of this commit is ready", "0.3.0-pr400.102dc91. Relaunch to finish updating, or it goes in when you quit."],
    ["failed on this Mac", { mode: "build", phase: "failed", problem: "0123456 did not build. Retry builds it again.", checked: justNow }, {}, "Nothing was built", "0123456 did not build. Retry builds it again. Checked just now."],
    ["up to date on this Mac", { mode: "build", building: "abcdef0123", failed: "0123456789", checked: justNow }, {}, "Up to date", "This is the newest commit of PR #400. Checked just now."],
    // From GitHub, a pull request with no build published yet is never
    // called up to date.
    ["no build yet", { channels: noBuild, checked: justNow }, {}, "No build yet", "PR #400 has no build published yet. Its first build comes in once GitHub has made it. Checked just now."],
    ["its first build being built", { channels: noBuild, building: "abcdef0123", checked: justNow }, {}, "Its first build is being built", "abcdef0. PR #400 has no build yet. Checked just now."],
    ["its first build failed", { channels: noBuild, failed: "0123456789", checked: justNow }, {}, "The build of 0123456 failed", "PR #400 has no build yet. Checked just now."],
  ];
  for (const [name, u, how, head, more] of cases) {
    test(`${name}: ${head}`, () => {
      expect(standing(at(u), { ...how, now })).toEqual(expect.objectContaining({ head, more }));
    });
  }

  // On 20 December 2026 GitHub answered 503 for a minute, and Tim saw
  // main alone in the list with nothing saying why.
  test("turns Up to date amber when GitHub is not answering, a short note under any other state", () => {
    const pr = standing(at({ unlisted: true, checked: justNow }), { now });
    expect([pr.mark, pr.head, pr.more, pr.note, pr.warned]).toEqual(["warn", "GitHub not answering", "PR #400 is up to date. Showing the last list.", "", true]);
    const main = standing(at({ unlisted: true, channel: "main", follows: "main", channels: [{ id: "main" }] as UpdateState["channels"] }), { now });
    expect([main.head, main.more]).toEqual(["GitHub not answering", "Branch main is up to date. No pull requests yet."]);
    const gone = standing(at({ unlisted: true, phase: "gone", gone: "pr-400", ended: "merged" }), { now });
    expect([gone.head, gone.note, gone.warned]).toEqual(["PR #400 is merged", "GitHub not answering. Showing the last list.", false]);
    const fine = standing(at({ checked: justNow }), { now });
    expect([fine.mark, fine.head, fine.note, fine.warned]).toEqual(["ok", "Up to date", "", false]);
  });

  // Quit and opened again at once, the app was the old build and nothing
  // said why.
  test("says why the last update did not go in, whatever the line says now", () => {
    const notIn = "the app was opened again, so it was left as it is";
    const said = `The last update did not go in: ${notIn}.`;
    const ready = standing(at({ phase: "ready", next: "0.3.0-pr400.abcdef0", notIn }), { now });
    expect([ready.mark, ready.head, ready.note]).toEqual(["new", "A newer build is ready", said]);
    expect(standing(at({ notIn }), { now }).note).toBe(said);
    expect(standing(at({ phase: "gone", gone: "pr-400", unlisted: true, notIn }), { now }).note).toBe(`GitHub not answering. Showing the last list. ${said}`);
    expect(standing(at({ unlisted: true, notIn }), { now }).note).toBe(said);
  });

  test("says nothing of GitHub's list while it looks", () => {
    expect(standing(at({ unlisted: true, phase: "checking" }), { now }).more).toBe("Of PR #400.");
    expect(standing(at({ unlisted: true, phase: "checking" }), { now }).note).toBe("");
  });

  test("says when it last checked, by the hour and minute", () => {
    const earlier = new Date(2026, 10, 13, 7, 5).toISOString();
    expect(standing(at({ checked: earlier }), { now: Date.parse(earlier) + 3_600_000 }).more).toBe("This is the newest build of PR #400. Checked at 07:05.");
  });
});

// Relaunch waits for the work the Go side says it waits for, and not for
// research, which the app starts again by itself once it opens again.

// The rule along the foot of Check fills as far as GitHub's build is. A
// Check pressed meanwhile leaves it where it is, and a newer build that is
// ready, or builds made on this Mac, have none of it.
describe("how far GitHub's build is, on the rule of Check", () => {
  const building: Partial<UpdateState> = { building: "0123456789", left: { seconds: 230, share: 0.36, slow: "" } };
  const cases: [string, Partial<UpdateState>, number][] = [
    ["while it is built", building, 0.36],
    ["while Check looks", { ...building, phase: "checking" }, 0.36],
    ["with an older build ready", { ...building, phase: "ready" }, -1],
    ["with builds made on this Mac", { ...building, mode: "build" }, -1],
    ["when GitHub does not say when it began", { building: "0123456789", left: null }, -1],
    ["up to date", {}, -1],
  ];
  for (const [name, u, want] of cases) {
    test(`${name}: ${want}`, () => expect(buildShare(at(u))).toBe(want));
  }
  test("before anything is known: none", () => expect(buildShare(null)).toBe(-1));
});
