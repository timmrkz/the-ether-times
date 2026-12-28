// How the memory in the Laboratory says itself: what it asks, what an answer
// did and what the app had guessed before it, what it knows, and what the
// answers prove so far, from the one state the Go side tells, see
// cmd/ethertimes-app/remembering.go and
// docs/decisions/2026-12-28-a-memory-of-links.md.

import type { Memory, MemorySaid, MemoryWay } from "./api";

export type MemoryTab = "storyline" | "learned";

export const memoryTabs: { value: MemoryTab; label: string }[] = [
  { value: "storyline", label: "Storylines" },
  { value: "learned", label: "What it learned" },
];

export const YES = 1;
export const NO = 2;

const word = (n: number) => (n === YES ? "Yes" : "No");
const many = (n: number, one: string, more = one + "s") => `${n} ${n === 1 ? one : more}`;

// What the answer given last did, and what the app had guessed before it, with
// what led it there where that was not the two stories themselves. The page
// shows the guess green where the two agree and red where they do not, as the
// user asked on 28 December 2026.
export function lastSaid({ you, app, by, kept_out }: MemorySaid): { did: string; guessed: string; same: boolean } {
  const did = you === YES ? "so the two are linked" : "so a story more like the later one is kept out";
  const why = kept_out ? `, since it is closer to “${kept_out}”, which you kept out` : by ? `, by way of “${by}”` : "";
  const same = you === app;
  return { did: `You said ${word(you)}, ${did}.`, guessed: `The app had guessed ${word(app)}${same ? " too" : ""}${why}.`, same };
}

// Why there is nothing to answer, or nothing known yet.
export function nothing(m: Memory): { head: string; line: string } {
  if (m.running || !m.read) return { head: "The app reads your briefs", line: "It places every story you told, which takes a few seconds the first time." };
  return { head: "Nothing to answer right now", line: "New ones come as your briefs tell more stories." };
}

// What it knows, and who made its links.
export function knows({ lines, stories, own, new: unseen, yours }: Memory): string {
  if (!lines) return "It knows no storyline yet. Links come from the pages research reads for your stories, and from your answers.";
  return `It knows ${many(lines, "storyline")} of ${many(stories, "story", "stories")}. ${many(own, "link")} came from the pages research read for your stories, ${unseen} of them new to Today, and ${yours} from you.`;
}

// What the answers prove, in a sentence.
export function proofSaid({ score: { differ, won, verdict } }: Memory): string {
  const on = many(differ, "storyline");
  switch (verdict) {
    case "better":
      return `It learns: what it learned changed the guess on ${on}, ${won} of them for the better`;
    case "worse":
      return `It gets worse: what it learned changed the guess on ${on}, only ${won} of them for the better`;
    case "same":
      return `It does not learn: what it learned changed the guess on ${on}, only ${won} of them for the better`;
    default:
      return `Not proven yet: what it learned changed the guess on ${on}, ${won} of them for the better, and it takes 10 at least`;
  }
}

// A row for each way of guessing: how often it was right, how many of the
// stories that go on it found, and how many of the others it let in.
export type Way = { key: string; name: string; right: number; found: number; let_in: number };

export function ways({ score }: Memory): Way[] {
  const way = (key: string, name: string, w: MemoryWay): Way => ({ key, name, ...w });
  return [way("today", "As Today does it now", score.today), way("own", "With the links from your briefs", score.own), way("taught", "With your answers too", score.taught)];
}

// n of how many, a dash for none to count.
export const share = (n: number, of: number) => (of ? `${n} of ${of}` : "—");
