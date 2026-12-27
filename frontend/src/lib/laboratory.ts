// How the Laboratory says itself: its button, the line beside it with how
// long a run takes and what it costs, and what came of each test, from the
// one state the Go side tells, see cmd/ethertimes-app/laboratory.go.

import type { LabOutcome, Laboratory, LabTest } from "./api";
import { clock } from "./collecting";
import type { Column } from "./table";

export type LabView = {
  button: string;
  press: "start" | "stop" | "";
  busy: boolean;
  // How far the run came, by its cases.
  fraction: number;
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
  const idle = { press: "start", busy: false, fraction: -1 } as const;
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

// What came of a case, in words.
export const cameSaid: Record<LabOutcome["came"], string> = {
  right: "Found",
  aside: "Found here only",
  had: "Had it already",
  other: "Another answer",
  open: "Not found",
  guess: "Not checked",
  told: "Drafted twice",
  gone: "Gone",
  failed: "Failed",
};

// What came of a test so far, in the order the words above stand.
export function summary(t: LabTest): string {
  if (!t.came.length) return `${t.cases} to try, ${about(t.cases * t.seconds)}`;
  const parts = Object.entries(cameSaid).flatMap(([came, says]) => {
    const n = t.came.filter((o) => o.came === came).length;
    return n ? [`${n} ${says.toLowerCase()}`] : [];
  });
  return `${t.came.length} of ${t.cases} tried: ${parts.join(", ")}`;
}

// What came of a case first, in the order the summary has it.
const order = Object.keys(cameSaid);
export const columns: Column<LabOutcome>[] = [
  { key: "question", label: "Question", share: 34, least: 12, words: (o) => o.question },
  { key: "story", label: "Story", share: 20, least: 8, words: (o) => o.headline },
  { key: "came", label: "Came of it", share: 11, fit: true, amount: (o) => -order.indexOf(o.came), given: true },
  { key: "answer", label: "Answer", share: 28, least: 12, words: answerOf },
  { key: "ms", label: "Seconds", share: 7, fit: true, n: true, amount: (o) => o.ms },
];

// The first sentence of the answer, or why there is none.
export function answerOf(o: LabOutcome): string {
  return o.answer[0]?.words ?? o.why ?? "";
}
