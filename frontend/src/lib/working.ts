// What the app works on now, in words. Go tells every run as it begins
// and ends, see cmd/ethertimes-app/working.go, so nothing works unseen, the
// hard rule the user made on 29 December 2026. A run is said here by its
// name in the timings, and TestEveryRunIsSaidOnTheScreen fails on one that
// is not. One that slipped through all the same is said by that name, since
// a plain word is better than none.

import type { Working } from "./api";
import { named } from "./performance";

export type RunSaid = {
  // What it is doing, and why, for whoever wonders what the Mac works on.
  says: string;
  why: string;
};

export const runsSaid: Record<string, RunSaid> = {
  collect: { says: "Collecting", why: "You pressed Collect." },
  "work on the stories": { says: "Working on the stories", why: "Groups and judges what a Collect brought." },
  research: { says: "Researching a story", why: "You pressed Research, or the story came into the brief with no drafts." },
  write: { says: "Writing drafts", why: "You pressed Write." },
  polish: { says: "Polishing a draft", why: "You pressed Polish." },
  "check the user's words": { says: "Checking your words", why: "You changed a draft. Looks for what the sources contradict." },
  "find sources": { says: "Finding sources", why: "Follows every Collect. Reads the sites your stories came from." },
  dictate: { says: "Listening", why: "You pressed Dictate." },
  laboratory: { says: "Running a test", why: "You started it in the Laboratory." },
  "load the language model": { says: "Loading the language model", why: "The app opened, or the model in Settings changed." },
  "load the speech model": { says: "Loading the speech model", why: "Dictate then hears at once." },
  "open the app": { says: "Opening", why: "The app starts." },
  ask: { says: "Asking the language model", why: "Outside of any other work." },
};

export const runSaid = (w: Pick<Working, "name">): RunSaid => runsSaid[w.name] ?? { says: named(w.name), why: "" };
