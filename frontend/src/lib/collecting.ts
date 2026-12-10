// What Collect shows, worked out from the collection as the Go side tells
// it, see collecting.go. Today and Sources both show Collect, and both
// read this, so the two never say different things.

import type { Collecting } from "./api";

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
};

const items = (n: number) => (n === 0 ? "No new items" : n === 1 ? "1 new item" : `${n} new items`);

// at as the clock on the wall says it, 13:02.
export const clock = (at: Date) => `${String(at.getHours()).padStart(2, "0")}:${String(at.getMinutes()).padStart(2, "0")}`;

export function collectView(c: Collecting | null, now: Date = new Date()): CollectView {
  if (c?.running && c.stopping) {
    return {
      button: "Stopping",
      press: "",
      busy: true,
      fraction: c.total > 0 ? c.done / c.total : -1,
      status: `Stopping, ${items(c.found).toLowerCase()} so far`,
      title: "Stopping. What was read is kept",
      failed: 0,
    };
  }
  if (c?.running) {
    return {
      button: "Stop",
      press: "stop",
      busy: true,
      fraction: c.total > 0 ? c.done / c.total : -1,
      status: c.total === 0 ? "Collecting" : `${c.done} of ${c.total} sources, ${items(c.found).toLowerCase()}`,
      title: "Stop collecting. What was read is kept, and Continue reads the rest",
      failed: 0,
    };
  }
  const last = c?.last;
  if (!last) {
    return { button: "Collect", press: "collect", busy: false, fraction: -1, status: "", title: "Read every source for what is new", failed: 0 };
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
      title: "Collect what the stopped collection did not read",
      failed,
    };
  }
  return {
    button: "Collect",
    press: "collect",
    busy: false,
    fraction: -1,
    status: last.error ? `Not saved ${when}` : `${items(last.found)} ${when}`,
    title: "Read every source for what is new",
    failed,
  };
}

// What the window shows the moment Collect or Stop is pressed, before the
// Go side answers, so the press shows in the frame it lands in.
export function pressed(c: Collecting | null, press: CollectView["press"]): Collecting | null {
  if (press === "stop" && c?.running) return { ...c, stopping: true };
  if (press === "collect" && !c?.running) return { running: true, stopping: false, done: 0, total: 0, found: 0, last: c?.last ?? null };
  return c;
}

// The words of a collection that ended with an error, said once as it
// ends, or "" when nothing went wrong that has no place on screen.
export function ended(before: Collecting | null, after: Collecting): string {
  if (!before?.running || after.running || !after.last?.error) return "";
  return `What was collected could not be saved. ${after.last.error}`;
}
