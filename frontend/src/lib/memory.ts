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

// What the answer given last did, what the app had guessed before it, and what
// led it there where that was not the two stories themselves.
export function lastSaid({ you, app, by, kept_out }: MemorySaid): string {
  const did = you === YES ? "so the two are linked" : "so a story like the later one is held back";
  const why = kept_out ? `, since it is like “${kept_out}”, which you kept out` : by ? `, by way of “${by}”` : "";
  return `You said ${word(you)}, ${did}. The app had guessed ${word(app)}${you === app ? " too" : ""}${why}.`;
}

// Why there is nothing to answer.
export function nothing(m: Memory): { head: string; line: string } {
  if (m.running) return { head: "The app reads your briefs", line: "It places every story you told, which takes a few seconds the first time." };
  return { head: "Nothing to answer right now", line: "New ones come as your briefs tell more stories." };
}

// What it knows, and who made its links.
export function knows({ lines, stories, own, yours }: Memory): string {
  if (!lines) return "It knows no storyline yet. Links come from the pages research reads for your stories, and from your answers.";
  return `It knows ${many(lines, "storyline")} of ${many(stories, "story", "stories")}. ${many(own, "link")} came from the pages research read for your stories, and ${yours} from you.`;
}

// What the answers prove, in a sentence.
export function proofSaid({ score: { differ, won, verdict } }: Memory): string {
  switch (verdict) {
    case "better":
      return `It learns: what it learned changed ${differ} guesses, ${won} of them for the better`;
    case "worse":
      return `It gets worse: what it learned changed ${differ} guesses, only ${won} of them for the better`;
    case "same":
      return `It does not learn: of ${differ} guesses changed by what it learned, only ${won} got better`;
    default:
      return `Not proven yet: what it learned changed ${many(differ, "guess", "guesses")}, ${won} of them for the better, and it takes 20 at least`;
  }
}

// A row for each way of guessing: how often it was right, how many of the
// stories that go on it found, and how many of the others it let in.
export type Way = { key: string; name: string; right: number; found: number; let_in: number };

export function ways({ score }: Memory): Way[] {
  const way = (key: string, name: string, w: MemoryWay): Way => ({ key, name, ...w });
  return [way("alone", "By the two stories alone", score.alone), way("own", "With the links from your briefs", score.own), way("taught", "With your answers too", score.taught)];
}

// n of how many, a dash for none to count.
export const share = (n: number, of: number) => (of ? `${n} of ${of}` : "—");
