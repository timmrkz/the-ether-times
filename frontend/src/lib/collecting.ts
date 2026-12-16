// What Collect shows, worked out from the collection as the Go side tells
// it, see collecting.go. Collect on Today and its line on Sources read
// this.

import type { Collecting } from "./api";
import { stepOf, wholeRun } from "./rule";

export type CollectView = {
  // The words on the button, and what a press does. While a collection
  // runs the button says what it is doing, Collecting, as every button
  // with work in hand does, and a press stops it, as Tim asked on 14
  // December 2026.
  button: "Collect" | "Collecting" | "Stopping" | "Continue";
  press: "collect" | "stop" | "";
  // Running work wears the rule along Collect's foot, with how far it
  // came, -1 when not known.
  busy: boolean;
  fraction: number;
  // Where things stand, in a few words beside the button, and what those
  // words cannot say, behind the info mark at their end: why the last
  // collection failed, or what the language model left for next time.
  // Empty for no mark.
  status: string;
  info: string;
  // Sources that failed in the last collection, which Sources lists.
  failed: number;
  // The stories were not judged, since there is no language model, which
  // Settings downloads.
  noModel: boolean;
};

const items = (n: number) => (n === 0 ? "No new items" : n === 1 ? "1 new item" : `${n} new items`);

// " 3 of 12 stories", or "" while how many is not known.
const of = (c: Collecting, one: string, many: string) =>
  c.stage_total > 0 ? ` ${c.stage_done} of ${c.stage_total} ${c.stage_total === 1 ? one : many}` : "";

// Every stage of a run in the words Collect says it in while it runs:
// the sources read, then the work after them, see stories.Editor in the
// Go side.
// Every stage has its words, or the build fails, so no stretch of a run
// is shown with none: drafting once was, for minutes.
const stages: Record<Collecting["stage"], { says: (c: Collecting) => string }> = {
  "": { says: (c) => (c.total === 0 ? "Collecting" : `${c.done} of ${c.total} sources, ${items(c.found).toLowerCase()}`) },
  group: { says: () => "Grouping the stories" },
  judge: { says: (c) => `Judging${of(c, "story", "stories")}` },
  draft: { says: (c) => `Drafting${of(c, "story", "stories")}` },
};

// The steps of a collection, in the order they run.
const runSteps = ["", "group", "judge", "draft"] as const;

// Which pages of the sidebar wear the pulse, `.dot.busy` in app.css,
// for work running out of sight. Sources pulses while Collect reads the
// sources and while Find sources runs. Today pulses while the language
// model groups, judges, drafts or researches the stories, whether a
// collection or a press on Today started it: worked is how many stories
// Draft or Research runs for. A collection moves from Sources to Today
// the moment it leaves the sources for the stories, so the page that
// pulses is the one where the work shows, as Tim asked on 16 December
// 2026. It asks less than tabWork in lib/today.ts, which marks the rows
// and tabs: grouping names no story yet and is still Today's work, and a
// story judged after Done keeps its tick but is still worked on.
export function pulses(c: Collecting | null, finding: boolean, worked: number): { sources: boolean; today: boolean } {
  const run = !!c?.running;
  return { sources: finding || (run && !c?.stage), today: worked > 0 || (run && !!c?.stage) };
}

// at as the clock on the wall says it, 13:02.
export const clock = (at: Date) => `${String(at.getHours()).padStart(2, "0")}:${String(at.getMinutes()).padStart(2, "0")}`;

export function collectView(c: Collecting | null, now: Date = new Date()): CollectView {
  // How far the whole run came, the rule filling once from reading the
  // sources to drafting, each step the share of the time it took the
  // last time, never starting over at each, as Tim asked on 12 December
  // 2026. Work after an act on Today reads no source, so it has one step
  // fewer. Go names the reading "read" in what it kept.
  const steps = (c: Collecting) => (c.total > 0 || !c.stage ? runSteps : runSteps.slice(1));
  const took = (c: Collecting) => (c.last?.took ? { ...c.last.took, "": c.last.took.read ?? 0 } : undefined);
  const fraction = (c: Collecting) =>
    c.stage ? wholeRun(steps(c), c.stage, c.stage_done, c.stage_total, took(c)) : wholeRun(steps(c), "", c.done, c.total, took(c));
  const said = (c: Collecting) => `${stages[c.stage].says(c)}, step ${stepOf(steps(c), c.stage)}`;
  if (c?.running && c.stopping) {
    return {
      button: "Stopping",
      press: "",
      busy: true,
      fraction: fraction(c),
      status: c.stage ? "Stopping" : `Stopping, ${items(c.found).toLowerCase()} so far`,
      info: "",
      failed: 0,
      noModel: false,
    };
  }
  if (c?.running) {
    return {
      button: "Collecting",
      press: "stop",
      busy: true,
      fraction: fraction(c),
      status: said(c),
      info: "",
      failed: 0,
      noModel: false,
    };
  }
  const last = c?.last;
  if (!last) {
    return { button: "Collect", press: "collect", busy: false, fraction: -1, status: "", info: "", failed: 0, noModel: false };
  }
  const failed = last.error ? 0 : last.failed;
  // The last collection is kept over a restart, so one from another day
  // says its day rather than a time that reads as today.
  const at = new Date(last.at);
  const when = at.toDateString() === now.toDateString() ? `at ${clock(at)}` : `on ${at.toLocaleDateString("en-GB", { day: "numeric", month: "short" })}`;
  if (last.stopped) {
    return {
      button: "Continue",
      press: "collect",
      busy: false,
      fraction: -1,
      status: `Stopped, ${items(last.found).toLowerCase()}`,
      info: "",
      failed,
      noModel: false,
    };
  }
  // Answers of the model that did not fit its form twice are said behind
  // the info mark, since the stories they were about are judged at the
  // next collection. So is why it failed, and why the stories were not
  // judged.
  const unfit = last.unfit > 0 ? `${last.unfit === 1 ? "1 answer" : `${last.unfit} answers`} of the language model did not fit, and are asked again next time.` : "";
  const noModel = !last.error && last.no_model;
  return {
    button: "Collect",
    press: "collect",
    busy: false,
    fraction: -1,
    status: last.error ? `Failed ${when}` : `${items(last.found)} ${when}`,
    info: last.error
      ? `${last.error}.`
      : [noModel ? "The stories were grouped and not judged, since there is no language model yet. Not judged opens Settings to download it." : "", unfit]
          .filter(Boolean)
          .join(" "),
    failed,
    noModel,
  };
}

// What the window shows the moment Collect or Collecting is pressed, before the
// Go side answers, so the press shows in the frame it lands in.
export function pressed(c: Collecting | null, press: CollectView["press"]): Collecting | null {
  if (press === "stop" && c?.running) return { ...c, stopping: true };
  if (press === "collect" && !c?.running) {
    // Continue after a stop in the work on the stories carries on with
    // the stories, so it shows their first stage, not the sources.
    const stage = c?.last?.stopped ? (c.last.stopped_in ?? "") : "";
    return { running: true, stopping: false, done: 0, total: 0, found: 0, stage: stage ? "group" : "", stage_done: 0, stage_total: 0, last: c?.last ?? null };
  }
  return c;
}

// The words of a collection that ended with an error, said once as it
// ends, or "" when nothing went wrong that has no place on screen.
export function ended(before: Collecting | null, after: Collecting): string {
  if (!before?.running || after.running || !after.last?.error) return "";
  return after.last.error;
}
