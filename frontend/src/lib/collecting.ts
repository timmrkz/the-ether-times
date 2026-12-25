// What Collect shows, worked out from the collection as the Go side tells
// it, see collecting.go. Collect on Today and its line on Sources read
// this.

import type { Collecting } from "./api";
import { stepOf, wholeRun } from "./rule";

export type CollectView = {
  // The words on the button, and what a press does. While a collection
  // runs the button says what it is doing, as every button with work in
  // hand does, and a press stops it, as Tim asked on 14 December 2026.
  // It names the step at work in a word, with no count, Collecting,
  // Grouping, Judging or Writing, as Tim asked on 17 December 2026.
  button: "Collect" | "Collecting" | "Grouping" | "Judging" | "Writing" | "Stopping" | "Continue";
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
// The line on Sources says how far the step came, and the button only
// its word.
const stages: Record<Collecting["stage"], { word: CollectView["button"]; says: (c: Collecting) => string }> = {
  "": { word: "Collecting", says: (c) => (c.total === 0 ? "Collecting" : `${c.done} of ${c.total} sources, ${items(c.found).toLowerCase()}`) },
  group: { word: "Grouping", says: () => "Grouping the stories" },
  judge: { word: "Judging", says: (c) => `Judging${of(c, "story", "stories")}` },
  draft: { word: "Writing", says: (c) => `Writing${of(c, "story", "stories")}` },
};

// The steps of a collection, in the order they run.
const runSteps = ["", "group", "judge", "draft"] as const;

// Whether the app works on the brief now: a collection runs, or Research
// or Write on a story in any list, running or waiting its turn, worked of
// them. Today pulses for it, and Publish waits for it, as Tim asked on 25
// December 2026.
export const works = (c: Collecting | null, worked: number): boolean => worked > 0 || !!c?.running;

// Which pages of the sidebar wear the pulse, `.dot.busy` in app.css,
// for work running out of sight. Sources or Searches pulses while Find
// sources runs, whichever it was pressed on, finding, "" for neither.
// Today pulses while a collection runs, from the press on, since Collect
// is pressed on Today and the stories it brings land there, as Tim
// asked on 17 December 2026, and while Write or Research runs on a
// story: worked is how many stories they run for. It asks less than
// tabWork in lib/today.ts, which marks the rows and tabs: reading the
// sources and grouping name no story yet and are still Today's work,
// and a story judged after Done keeps its tick but is still worked on.
export function pulses(c: Collecting | null, finding: "sources" | "searches" | "", worked: number): { sources: boolean; searches: boolean; today: boolean } {
  return { sources: finding === "sources", searches: finding === "searches", today: works(c, worked) };
}

// at as the clock on the wall says it, 13:02.
export const clock = (at: Date) => `${String(at.getHours()).padStart(2, "0")}:${String(at.getMinutes()).padStart(2, "0")}`;

export function collectView(c: Collecting | null, now: Date = new Date()): CollectView {
  // How far the whole run came, the rule filling once from reading the
  // sources to drafting, each step the share of the time it took the
  // last time, never starting over at each, as Tim asked on 12 December
  // 2026, by its units of work, the sources read and the stories judged
  // and drafted, as he chose on 17 December 2026. Work after an act on
  // Today reads no source, so it has one step fewer. Go names the
  // reading "read" in what it kept.
  const steps = (c: Collecting) => (c.total > 0 || !c.stage ? runSteps : runSteps.slice(1));
  const read = (m?: Record<string, number>) => (m ? { ...m, "": m.read ?? 0 } : undefined);
  const units = (c: Collecting) => ({
    last: read(c.last?.units),
    now: { ...read(c.units), "": c.total, ...(c.stage ? { [c.stage]: c.stage_total } : {}) },
  });
  const fraction = (c: Collecting) =>
    c.stage
      ? wholeRun(steps(c), c.stage, c.stage_done, c.stage_total, read(c.last?.took), units(c))
      : wholeRun(steps(c), "", c.done, c.total, read(c.last?.took), units(c));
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
      button: stages[c.stage].word,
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

// What shows a collection, kept going forward: the rule's share never
// falls while a run goes on, since a step's share grows when its count of
// units comes in, see wholeRun, and a fall would start the rule over,
// see follow in lib/rule.ts. When the share falls, the rule stays where
// it stands, and from there on what the work does shares out only what
// is left of the rule, so it moves on with the next unit and is full
// when the work is. A run that ends, or a new one, which starts at an
// earlier step, starts from what it says.
export function forward(): (c: Collecting | null, view: CollectView) => CollectView {
  let shown = -1;
  let heard = -1;
  let step = -1;
  return (c, view) => {
    const at = c ? runSteps.indexOf(c.stage) : -1;
    const f = view.fraction;
    if (!view.busy || f < 0 || at < step) shown = heard = -1;
    step = view.busy ? at : -1;
    if (!view.busy || f < 0) return view;
    if (shown < 0) shown = f;
    else if (f > heard && heard < 1) shown += ((1 - shown) * (f - heard)) / (1 - heard);
    heard = f;
    return { ...view, fraction: Math.min(shown, 1) };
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

// Why a collection could not read the posts Tim picked, his bookmarks on
// X, said once, as soon as it is known, while he still looks at Collect,
// or null. A failure can be reported, what waits for him cannot.
export function unread(before: Collecting | null, after: Collecting): { why: string; failed: boolean } | null {
  return before?.picks ? null : (after.picks ?? null);
}
