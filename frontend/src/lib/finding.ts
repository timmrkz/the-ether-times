// How Find sources says itself on Suggested: its button, the line beside
// it and what is behind the info mark at the line's end, from the one
// state the Go side tells, see finding.go.
// It runs when pressed, and a smaller batch by itself after each
// Collect, as Tim chose on 21 December 2026.

import type { SourceFinding } from "./api";
import { clock } from "./collecting";
import { stepOf, wholeRun } from "./rule";
import { dollars } from "./sources";

// The steps of a run, in the order they run, see discover.Step: the
// trails behind the wires' items, Exa, the sites, and reading what was
// found.
const steps = ["trail", "exa", "sites", "read"] as const;

export type FindView = {
  button: string;
  press: "find" | "stop" | "";
  busy: boolean;
  // How far the run came, -1 while that is not known yet.
  fraction: number;
  status: string;
  // What the line cannot say in a few words, behind its info mark: why
  // Exa was not asked, why a way in failed, what the count of stories
  // means. Empty for no mark.
  info: string;
};

// What a run is doing, in words, as it goes, and which of its steps that
// is, so the line says how many there are and the rule how far the
// whole run came.
const doings: Record<string, string> = {
  "": "Following your wires' links",
  trail: "Following your wires' links",
  exa: "Asking Exa",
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
    return { button: "Stopping", press: "", busy: true, fraction: fraction(f), status: "Stopping", info: "" };
  }
  if (f?.running) {
    return { button: "Finding", press: "stop", busy: true, fraction: fraction(f), status: doing(f), info: "" };
  }
  const last = f?.last;
  if (!last) return { button: "Find sources", press: "find", busy: false, fraction: -1, status: "", info: "" };
  // The last run is kept over a restart, so one from another day says
  // its day rather than a time that reads as today.
  const at = new Date(last.at);
  // A run the app started after a collection says so, since nobody
  // pressed Find sources for it.
  const when =
    (last.after ? "after Collect " : "") +
    (at.toDateString() === now.toDateString() ? `at ${clock(at)}` : `on ${at.toLocaleDateString("en-GB", { day: "numeric", month: "short" })}`);
  // What it cost is the app's count against the price list, said only
  // when it cost something, and Exa not asked is said with why.
  // A way in that failed is said too, with its reason behind the info
  // mark, and is asked again by the next run.
  const failed = last.failed?.length ? `, ${last.failed.join(" and ")} failed` : "";
  const cost = (last.spent ? `, Exa ${dollars(last.spent)}` : last.unasked ? ", Exa not asked" : "") + failed;
  const fails = last.failed?.join(" and ") ?? "";
  const why =
    (last.unasked === "no key"
      ? "Exa was not asked: no Exa key is saved in Settings. "
      : last.unasked === "spent"
        ? "Exa was not asked: this month's Exa budget is spent. "
        : last.unasked === "today"
          ? "Exa was not asked: today's share of the Exa budget is spent. "
          : "") +
    (failed ? `${fails.charAt(0).toUpperCase()}${fails.slice(1)} failed: ${last.why || "no reason given"}. The next run asks again. ` : "");
  // A run with no language model there asked nothing, since every site
  // is read by the model before it is suggested, and says why.
  if (last.unjudged) {
    return {
      button: "Find sources",
      press: "find",
      busy: false,
      fraction: -1,
      status: `No language model ${when}`,
      info: "Find sources has the language model read every site before it suggests one, so with none it asks nothing. Settings fetches the model.",
    };
  }
  if (last.error) return { button: "Find sources", press: "find", busy: false, fraction: -1, status: `Failed ${when}`, info: `${last.error}.` };
  // How many searches the money bought is said with what was found, so
  // a run that cost something and found nothing says what it paid for,
  // as Tim asked on 13 December 2026.
  const bought = last.searched ? ` from ${last.searched === 1 ? "1 search" : `${last.searched} searches`}` : "";
  if (last.stopped) {
    return { button: "Continue", press: "find", busy: false, fraction: -1, status: `Stopped, ${found(last.suggested).toLowerCase()}${bought}${cost}`, info: "" };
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
      info: "Every story was asked where it started, and every site and team this month. Collect brings new stories to ask.",
    };
  }
  // How many stories started at a source the app read is not said, as
  // Tim did not find it clear on 13 December 2026. The count stays in
  // the run's end, FindEnd.Traced and FindEnd.Yours, for the engine's
  // measures.
  return { button: "Find sources", press: "find", busy: false, fraction: -1, status: `${found(last.suggested)}${bought} ${when}${cost}`, info: why.trim() };
}

// The button of view on Searches, where what it finds needs no saying.
export const short = (view: FindView): FindView => (view.button === "Find sources" ? { ...view, button: "Find" } : view);

function fraction(f: SourceFinding): number {
  return wholeRun(steps, f.step, f.done, f.total, f.last?.took);
}

// What the window shows the moment Find sources or Finding is pressed,
// before the Go side answers, so the press shows in the frame it lands in.
export function pressed(f: SourceFinding | null, press: FindView["press"]): SourceFinding | null {
  if (press === "stop" && f?.running) return { ...f, stopping: true };
  // Continue after a batch stopped by hand carries on the batch, so the
  // press shows as one, see findShows.
  if (press === "find" && !f?.running) return { running: true, stopping: false, after: !!(f?.last?.stopped && f.last.after), step: "", done: 0, total: 0, last: f?.last ?? null };
  return f;
}

// The words of a run that ended with an error, said once as it ends, or
// "" when nothing went wrong.
export function ended(before: SourceFinding | null, after: SourceFinding): string {
  if (!before?.running || after.running || !after.last?.error) return "";
  return after.last.error;
}

// Whether Find sources shows on Sources as its own work: the sidebar's
// pulse and the line under the bar. A batch the app started after a
// Collect is the Collect's work, so Sources neither pulses for it nor
// hides how the collection went behind it, as Tim asked on 17 December
// 2026 that only Today pulses for a Collect.
export function findShows(f: SourceFinding | null): boolean {
  return !!f?.running && !f.after;
}
