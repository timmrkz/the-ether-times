// How the Laboratory says itself: its button, the line beside it with how
// long a run takes and what it costs, and what came of each test, from the
// one state the Go side tells, see cmd/ethertimes-app/laboratory.go.

import type { LabLine, LabOutcome, Laboratory, LabTest } from "./api";
import { clock } from "./collecting";
import { asked, says, type Values } from "./narrow";
import type { Column } from "./table";

export type LabView = {
  button: string;
  press: "start" | "stop" | "";
  busy: boolean;
  // How far the run came, by its cases.
  fraction: number;
  // The last run was stopped or failed, so its rule does not fill.
  cut?: boolean;
  status: string;
  // What the line cannot say in a few words, behind its info mark.
  info: string;
};

// About how long seconds are: 45 s, 6 min.
export const about = (seconds: number): string => `about ${seconds < 60 ? `${seconds} s` : `${Math.round(seconds / 60)} min`}`;

const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function labView(l: Laboratory, now: Date = new Date()): LabView {
  const fraction = l.total ? l.done / l.total : -1;
  if (l.running) {
    const at = `${l.done} of ${l.total}`;
    if (l.stopping) return { button: "Stopping", press: "", busy: true, fraction, status: "Stopping", info: "" };
    return { button: "Running", press: "stop", busy: true, fraction, status: l.waiting ? `${at}, waiting behind research` : `${at}, ${about(l.seconds)} left`, info: "" };
  }
  const idle = { press: "start", busy: false, fraction: -1, cut: !!l.error || l.done < l.total } as const;
  const costs = [...new Set(l.tests.map((t) => t.costs))].join(" ").replace(/\.$/, "").toLowerCase();
  const info = l.error || sending;
  if (l.error) return { ...idle, button: l.done && l.done < l.total ? "Continue" : "Run the tests", status: "Did not run", info };
  if (l.done === 0) return { ...idle, button: "Run the tests", status: `${upper(about(l.seconds))}, ${costs}`, info };
  if (l.done < l.total) return { ...idle, button: "Continue", status: `${l.done} of ${l.total} tried, ${about(l.seconds)} left, ${costs}`, info };
  const at = l.ended ? new Date(l.ended) : now;
  const when = at.toDateString() === now.toDateString() ? `at ${clock(at)}` : `on ${at.toLocaleDateString("en-GB", { day: "numeric", month: "short" })}`;
  return { ...idle, button: "Run again", status: `Ended ${when}, again takes ${about(l.seconds)}`, info };
}

const sending = "The tests wait behind the research of your stories, and a press while they run stops them and keeps what was tried. They change no story and no brief. Report a Problem, under Bugs, carries what came of them.";

// What the window shows the moment the button is pressed, before the Go
// side answers.
export function pressed(l: Laboratory, press: LabView["press"]): Laboratory {
  if (press === "stop") return { ...l, stopping: true };
  if (press !== "start") return l;
  const anew = l.done === l.total;
  return { ...l, running: true, error: "", done: anew ? 0 : l.done, tests: anew ? l.tests.map((t) => ({ ...t, came: [] })) : l.tests };
}

// What can come of a case, in the order the summary and the column have it.
const order: LabOutcome["came"][] = ["told", "whole", "gone", "failed"];

// What came of a case of t, in the words of the test.
export const cameSaid = (t: LabTest, came: LabOutcome["came"]): string => ({ ...t.says, gone: "Gone", failed: "Failed" })[came] ?? came;

// What came of a test so far.
export function summary(t: LabTest): string {
  if (!t.came.length) return `${t.cases} to try, ${about(t.cases * t.seconds)}`;
  const parts = order.flatMap((came) => {
    const n = t.came.filter((o) => o.came === came).length;
    return n ? [`${n} ${cameSaid(t, came).toLowerCase()}`] : [];
  });
  return `${t.came.length} of ${t.cases} tried: ${parts.join(", ")}`;
}

// The cases of t whose story and what was said of it hold the words typed,
// of what a click on Came of it asks for, came:failed, see lib/narrow.ts.
export function shownCases(t: LabTest, typed: string): LabOutcome[] {
  const want = asked(typed);
  const values: Values<LabOutcome> = { came: (o) => cameSaid(t, o.came) };
  return t.came.filter((o) => says(want, values, o) && [o.headline, o.why ?? "", o.said ?? ""].some((w) => w.toLowerCase().includes(want.words)));
}

export const columns = (t: LabTest): Column<LabOutcome>[] => [
  { key: "story", label: "Story", share: 42, least: 12, words: (o) => o.headline },
  { key: "came", label: "Came of it", share: 14, fit: true, amount: (o) => -order.indexOf(o.came), given: true },
  // What came of it in numbers, or why it went wrong.
  { key: "said", label: t.head, share: 36, least: 12, words: (o) => o.why || o.said || "" },
  { key: "ms", label: "Seconds", share: 8, fit: true, n: true, amount: (o) => o.ms },
];

// A line of a test as the chart draws it: its path in a box w wide and h
// high, the learner and order of chance it is of, and where it stands now.
export type Drawn = { line: string; learner: string; order: number; d: string; last: number };

export type Chart = { lines: Drawn[]; lo: number; hi: number; to: number; of: number };

// The lines of test drawn in a box w wide and h high: across from none done to
// the most any line did so far, of all there are, so the curve fills the box
// from the first point, and up from the lowest tenth any line reached to the
// highest, so a curve that climbs a little still shows.
export function chart(lines: LabLine[], test: string, w: number, h: number): Chart | null {
  const mine = lines.filter((l) => l.test === test && l.x.length);
  if (!mine.length) return null;
  const all = mine.flatMap((l) => l.y);
  let lo = Math.floor(Math.min(...all) * 10) / 10;
  let hi = Math.ceil(Math.max(...all) * 10) / 10;
  if (hi - lo < 0.1) hi = Math.min(1, lo + 0.1);
  if (hi - lo < 0.1) lo = hi - 0.1;
  const of = Math.max(...mine.map((l) => l.of), 1);
  const to = Math.max(...mine.flatMap((l) => l.x), 1);
  const at = (x: number, y: number) => `${Math.round((x / to) * w * 10) / 10},${Math.round((1 - (y - lo) / (hi - lo)) * h * 10) / 10}`;
  return {
    lo,
    hi,
    to,
    of,
    lines: mine.map((l) => {
      const order = /, order (\d+)$/.exec(l.line);
      return {
        line: l.line,
        learner: order ? l.line.slice(0, order.index) : l.line,
        order: order ? Number(order[1]) : 1,
        d: l.x.map((x, i) => `${i ? "L" : "M"}${at(x, l.y[i])}`).join(" "),
        last: l.y[l.y.length - 1],
      };
    }),
  };
}

// A share as the chart says it: 62 %.
export const percent = (share: number): string => `${Math.round(share * 100)} %`;
