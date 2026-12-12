// What Collect shows, worked out from the collection as the Go side tells
// it, see collecting.go. Collect is on Sources alone, and reads this.

import type { Collecting } from "./api";
import { stepOf, wholeRun } from "./rule";

export type CollectView = {
  // The words on the button, and what a press does.
  button: "Collect" | "Stop" | "Stopping" | "Continue";
  press: "collect" | "stop" | "";
  // Running work wears the rule along Collect's foot, with how far it
  // came, -1 when not known.
  busy: boolean;
  fraction: number;
  // Where things stand, in a few words beside the button.
  status: string;
  title: string;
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

// What a stop of the stories keeps, and how Continue goes on from there.
const storiesKept = {
  stop: "Stop. What was judged, simulated and drafted is kept, and Continue carries on",
  stopping: "Stopping. What was judged, simulated and drafted is kept",
};

// Every stage of a run in the words Collect says it in while it runs,
// with what Stop and Stopping keep in their titles: the sources read,
// then the work after them, see stories.Editor in the Go side.
// Every stage has its words, or the build fails, so no stretch of a run
// is shown with none: drafting once was, for minutes.
const stages: Record<Collecting["stage"], { says: (c: Collecting) => string; stop: string; stopping: string }> = {
  "": {
    says: (c) => (c.total === 0 ? "Collecting" : `${c.done} of ${c.total} sources, ${items(c.found).toLowerCase()}`),
    stop: "Stop collecting. What was read is kept, and Continue reads the rest",
    stopping: "Stopping. What was read is kept",
  },
  group: { says: () => "Grouping the stories", ...storiesKept },
  judge: { says: (c) => `Judging${of(c, "story", "stories")}`, ...storiesKept },
  simulate: { says: (c) => `Simulation${c.stage_total > 0 ? ` ${c.stage_done} of ${c.stage_total}` : ""}`, ...storiesKept },
  draft: { says: (c) => `Drafting${of(c, "story", "stories")}`, ...storiesKept },
};

// The steps of a collection, in the order they run.
const runSteps = ["", "group", "judge", "simulate", "draft"] as const;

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
      title: stages[c.stage].stopping,
      failed: 0,
      noModel: false,
    };
  }
  if (c?.running) {
    return {
      button: "Stop",
      press: "stop",
      busy: true,
      fraction: fraction(c),
      status: said(c),
      title: stages[c.stage].stop,
      failed: 0,
      noModel: false,
    };
  }
  const last = c?.last;
  if (!last) {
    return { button: "Collect", press: "collect", busy: false, fraction: -1, status: "", title: "Read every source for what is new", failed: 0, noModel: false };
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
      title: last.stopped_in
        ? "Carry on with the stories where the stopped work left off. No source is read again"
        : "Carry on where the stopped work left off: the sources not read, then the stories not judged",
      failed,
      noModel: false,
    };
  }
  // Answers of the model that did not fit its form twice are said in the
  // title, since the stories they were about are judged at the next
  // collection.
  const unfit = last.unfit > 0 ? `. ${last.unfit === 1 ? "1 answer" : `${last.unfit} answers`} of the language model did not fit, and are asked again next time` : "";
  return {
    button: "Collect",
    press: "collect",
    busy: false,
    fraction: -1,
    status: last.error ? `Failed ${when}` : `${items(last.found)} ${when}`,
    title: last.error ? `${last.error}. Read every source for what is new` : `Read every source for what is new${unfit}`,
    failed,
    noModel: !last.error && last.no_model,
  };
}

// What the window shows the moment Collect or Stop is pressed, before the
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
