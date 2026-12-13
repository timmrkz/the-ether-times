// How Find sources says itself on Suggested: its button, the line beside
// it and its title, from the one state the Go side tells, see finding.go.
// It runs only when pressed, as Tim asked on 12 December 2026.

import type { SourceFinding } from "./api";
import { clock } from "./collecting";
import { stepOf, wholeRun } from "./rule";
import { dollars } from "./sources";

// The steps of a run, in the order they run, see discover.Step: Exa,
// GitHub, the sites, and reading what was found.
const steps = ["exa", "github", "sites", "read"] as const;

export type FindView = {
  button: string;
  press: "find" | "stop" | "";
  busy: boolean;
  // How far the run came, -1 while that is not known yet.
  fraction: number;
  status: string;
  title: string;
};

const findTitle = "Look for new sources where the stories of your briefs started. It runs only when pressed";

// What a run is doing, in words, as it goes, and which of its steps that
// is, so the line says how many there are and the rule how far the
// whole run came.
const doings: Record<string, string> = {
  "": "Asking Exa",
  exa: "Asking Exa",
  github: "Asking GitHub",
  sites: "Asking the sites",
  read: "Reading what was found",
};
function doing(f: SourceFinding): string {
  return `${doings[f.step]}, step ${stepOf(steps, f.step)}`;
}

// sources in words, 1 source, 6 sources, none.
const found = (n: number) => (n === 0 ? "None found" : `${n} found`);

export function findView(f: SourceFinding | null, now: Date = new Date()): FindView {
  if (f?.running && f.stopping) {
    return { button: "Stopping", press: "", busy: true, fraction: fraction(f), status: "Stopping", title: "Stopping. What was found is kept" };
  }
  if (f?.running) {
    return { button: "Stop", press: "stop", busy: true, fraction: fraction(f), status: doing(f), title: "Stop. What was found is kept" };
  }
  const last = f?.last;
  if (!last) return { button: "Find sources", press: "find", busy: false, fraction: -1, status: "", title: findTitle };
  // The last run is kept over a restart, so one from another day says
  // its day rather than a time that reads as today.
  const at = new Date(last.at);
  const when = at.toDateString() === now.toDateString() ? `at ${clock(at)}` : `on ${at.toLocaleDateString("en-GB", { day: "numeric", month: "short" })}`;
  // What it cost is the app's count against the price list, said only
  // when it cost something, and Exa not asked is said with why.
  // A way in that failed is said too, with its reason in the title, and
  // is asked again by the next run.
  const failed = last.failed?.length ? `, ${last.failed.join(" and ")} failed` : "";
  const cost = (last.spent ? `, Exa ${dollars(last.spent)}` : last.unasked ? ", Exa not asked" : "") + failed;
  const why =
    (last.unasked === "no key" ? "Exa was not asked: no Exa key is saved in Settings. " : last.unasked === "spent" ? "Exa was not asked: this month's Exa budget is spent. " : "") +
    (failed ? `${last.failed!.join(" and ")} failed: ${last.why || "no reason given"}. The next run asks again. ` : "");
  if (last.error) return { button: "Find sources", press: "find", busy: false, fraction: -1, status: `Failed ${when}`, title: `${last.error}. ${findTitle}` };
  // How many searches the money bought is said with what was found, so
  // a run that cost something and found nothing says what it paid for,
  // as Tim asked on 13 December 2026.
  const bought = last.searched ? ` from ${last.searched === 1 ? "1 search" : `${last.searched} searches`}` : "";
  if (last.stopped) {
    return { button: "Continue", press: "find", busy: false, fraction: -1, status: `Stopped, ${found(last.suggested).toLowerCase()}${bought}${cost}`, title: "Carry on looking. What was asked already is not asked again" };
  }
  // A run with nothing new to ask says so, not None found, which read as
  // a search of the whole web that came back empty, as Tim found on 12
  // December 2026.
  if (last.nothing) {
    return {
      button: "Find sources",
      press: "find",
      busy: false,
      fraction: -1,
      status: `Nothing new to ask ${when}`,
      title: firstHandTitle(last) + "Every story was asked where it started, and every site and team this month. Collect brings new stories to ask",
    };
  }
  return { button: "Find sources", press: "find", busy: false, fraction: -1, status: `${found(last.suggested)}${bought} ${when}${cost}`, title: why + firstHandTitle(last) + findTitle };
}

// How many of the stories whose start their posts show started at a
// source the app read itself, the share of news it reads first-hand,
// which says whether finding sources works, see the record of 12
// December 2026, an engine for primary sources. It is said on hover
// only: on the line, "9 of 9 stories started at your sources" read as
// nothing Tim could place, on 13 December 2026.
function firstHandTitle(last: { traced?: number; yours?: number }): string {
  if (!last.traced) return "";
  const all = last.yours === last.traced;
  return `${all ? `All ${last.traced}` : `${last.yours ?? 0} of the ${last.traced}`} stories you chose in the last 30 days began at a source you read, as far as their posts show. ${all ? "None of them needed a search. " : ""}`;
}

function fraction(f: SourceFinding): number {
  return wholeRun(steps, f.step, f.done, f.total, f.last?.took);
}

// What the window shows the moment Find sources or Stop is pressed,
// before the Go side answers, so the press shows in the frame it lands in.
export function pressed(f: SourceFinding | null, press: FindView["press"]): SourceFinding | null {
  if (press === "stop" && f?.running) return { ...f, stopping: true };
  if (press === "find" && !f?.running) return { running: true, stopping: false, step: "", done: 0, total: 0, last: f?.last ?? null };
  return f;
}

// The words of a run that ended with an error, said once as it ends, or
// "" when nothing went wrong.
export function ended(before: SourceFinding | null, after: SourceFinding): string {
  if (!before?.running || after.running || !after.last?.error) return "";
  return after.last.error;
}
