// Memory, the page where the user guides what the app links by itself, as they
// laid it out on 29 December 2026: "one interface that's always the same", one
// thing and one other, and how near the two are in five steps. Each tab holds
// one kind of question alone, since going from one kind to another is what
// tires. The middle is where every card starts. See internal/memory/guide.go.

import type { MemoryCard, MemoryKind, MemorySide } from "./api";
import { dayOfBrief } from "./research";

export type Grade = -2 | -1 | 0 | 1 | 2;

export const GRADES: { grade: Grade; label: string }[] = [
  { grade: -2, label: "Wrong" },
  { grade: -1, label: "Farther" },
  { grade: 0, label: "Leave it" },
  { grade: 1, label: "Closer" },
  { grade: 2, label: "Right" },
];

export const gradeSaid = (g: Grade): string => GRADES.find((x) => x.grade === g)!.label;

// A tab: what every card on it asks, what its two sides are, and what the page
// says once it has none.
export interface Guided {
  kind: MemoryKind;
  tab: string;
  asks: string;
  one: string;
  other: string;
  none: string;
}

export const GUIDED: Guided[] = [
  {
    kind: "answers",
    tab: "Answers",
    asks: "Does this answer the question?",
    one: "Question",
    other: "Possible answer",
    none: "Every question research asks and answers comes here.",
  },
  {
    kind: "goes on",
    tab: "Storylines",
    asks: "Does the later story go on from the earlier one?",
    one: "Later",
    other: "Earlier",
    none: "Every story researched is held against the earlier ones it may go on from, and comes here.",
  },
  {
    kind: "same event",
    tab: "Same news",
    asks: "Do these two posts tell the same news?",
    one: "One post",
    other: "Another post",
    none: "Every two posts a Collect was in doubt of come here.",
  },
  {
    kind: "known before",
    tab: "Background",
    asks: "Does a reader of the story need to know this first?",
    one: "Story",
    other: "From an earlier story",
    none: "What research found for an earlier part of a storyline comes here, once a story goes on from one.",
  },
];

export const guidedOf = (kind: MemoryKind): Guided => GUIDED.find((g) => g.kind === kind)!;

// One step to the left or the right, never past an end.
export const stepped = (g: Grade, by: -1 | 1): Grade => Math.max(-2, Math.min(2, g + by)) as Grade;

// What a key pressed does: H and the arrow left go a step to the left, L and the
// arrow right one to the right, as the user asked, and Return takes the one
// chosen and brings the next card.
export function keyDoes(key: string): -1 | 1 | "take" | null {
  switch (key) {
    case "h":
    case "H":
    case "ArrowLeft":
      return -1;
    case "l":
    case "L":
    case "ArrowRight":
      return 1;
    case "Enter":
      return "take";
  }
  return null;
}

// Where a side is from: the day of the brief that told it, or who wrote it and
// when.
export function fromSaid(s: MemorySide): string {
  if (s.brief) return `Brief of ${dayOfBrief(s.brief)}`;
  return [s.from, s.day ? dayOfBrief(s.day) : ""].filter(Boolean).join(", ");
}

export const cardKey = (c: MemoryCard): string => `${c.kind}\n${c.about}\n${c.of}`;

// The cards to come once the Go side gave more: those here stay in their place,
// and what was answered since it was asked, or is here, is not added again.
export function dealt(here: MemoryCard[], more: MemoryCard[], answered: Set<string>): MemoryCard[] {
  const have = new Set(here.map(cardKey));
  return [...here, ...more.filter((c) => !have.has(cardKey(c)) && !answered.has(cardKey(c)))];
}
