// How the Laboratory says itself: its button, the line beside it with how
// long a run takes and what it costs, and what came of each test, from the
// one state the Go side tells, see cmd/ethertimes-app/laboratory.go.

import type { LabCurve, LabLive, LabOutcome, Laboratory, LabPoint, LabTest } from "./api";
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
    const at = poured(l.live) ?? `${l.done} of ${l.total}`;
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

// How far the memories of a run came, by the texts poured into them all:
// 12,345 of 98,760 texts. None before they start.
export function poured(live: LabLive | null | undefined): string | undefined {
  const curves = live?.curves ?? [];
  const of = curves.reduce((n, c) => n + c.of, 0);
  if (!of) return undefined;
  const texts = curves.reduce((n, c) => n + c.texts, 0);
  return `${texts.toLocaleString("en-GB")} of ${of.toLocaleString("en-GB")} texts`;
}

// A memory as the chart draws it: the path of what it found just before each
// text went in, the points of what it found on texts it never learns from,
// and where both stand now.
export type Drawn = {
  key: string;
  name: string;
  order: number;
  asked: string;
  held: { x: number; y: number }[];
  last?: number;
  heldLast?: number;
  size: string;
  done: boolean;
};

export type Chart = { lines: Drawn[]; lo: number; hi: number; to: number; of: number };

const found = (ps: LabPoint[] | null) => (ps ?? []).map((p) => p.found);
const lastOf = (ps: LabPoint[] | null) => (ps?.length ? ps[ps.length - 1].found : undefined);

// The memories of live drawn in a box w wide and h high: across from none
// poured to the most any memory poured so far, so the curves fill the box
// from the first point, and up from the lowest tenth any reached to the
// highest, so a curve that climbs a little still shows.
export function chart(live: LabLive | null | undefined, w: number, h: number): Chart | null {
  const curves = (live?.curves ?? []).filter((c: LabCurve) => c.asked?.length || c.held?.length);
  if (!curves.length) return null;
  const all = curves.flatMap((c) => [...found(c.asked), ...found(c.held)]);
  let lo = Math.floor(Math.min(...all) / 10) * 10;
  let hi = Math.ceil(Math.max(...all) / 10) * 10;
  if (hi - lo < 10) hi = Math.min(100, lo + 10);
  if (hi - lo < 10) lo = hi - 10;
  const of = Math.max(...curves.map((c) => c.of), 1);
  const to = Math.max(...curves.flatMap((c) => [...(c.asked ?? []), ...(c.held ?? [])].map((p) => p.texts)), 1);
  const x = (t: number) => Math.round((t / to) * w * 10) / 10;
  const y = (f: number) => Math.round((1 - (f - lo) / (hi - lo)) * h * 10) / 10;
  return {
    lo,
    hi,
    to,
    of,
    lines: curves.map((c) => ({
      key: c.key,
      name: c.name,
      order: c.order,
      asked: (c.asked ?? []).map((p, i) => `${i ? "L" : "M"}${x(p.texts)},${y(p.found)}`).join(" "),
      held: (c.held ?? []).map((p) => ({ x: x(p.texts), y: y(p.found) })),
      last: lastOf(c.asked),
      heldLast: lastOf(c.held),
      size: c.size,
      done: c.done,
    })),
  };
}

// A share in percent as the chart says it: 62 %.
export const percent = (share: number | undefined): string => (share === undefined ? "–" : `${Math.round(share)} %`);

// The curves a test shows: the run's while it runs, else those its last case
// kept.
export const liveOf = (l: Laboratory, t: LabTest): LabLive | null | undefined => (l.running && l.live ? l.live : [...t.came].reverse().find((o) => o.live)?.live);

// What each memory of live stood at once texts were poured, as the pointer
// on the chart reads it: the last point of each of its curves up to there,
// none where it had not come so far.
export type At = { key: string; name: string; order: number; asked?: number; held?: number };

export function valuesAt(live: LabLive | null | undefined, texts: number): At[] {
  const upTo = (ps: LabPoint[] | null) => {
    let found: number | undefined;
    for (const p of ps ?? []) {
      if (p.texts > texts) break;
      found = p.found;
    }
    return found;
  };
  return (live?.curves ?? []).map((c) => ({ key: c.key, name: c.name, order: c.order, asked: upTo(c.asked), held: upTo(c.held) }));
}
