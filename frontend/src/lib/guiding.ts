// Memory, the page where the user guides what the app links by itself, as they
// laid it out on 29 December 2026: "one interface that's always the same", one
// thing and one other, and how near the two are in five steps. Each tab holds
// one kind of question alone, since going from one kind to another is what
// tires. The middle is where every card starts. See internal/memory/guide.go.

import type { Letters, MemoryCard, MemoryKind, MemoryPress, MemorySide } from "./api";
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

// A tab: what every card on it asks, what its two sides are, and what the tab is
// for, which the page says whether or not it has a card. "I don't know what
// background means and the explanation there is sparse", as the user wrote of an
// empty tab the same day.
export interface Guided {
  kind: MemoryKind;
  tab: string;
  asks: string;
  one: string;
  other: string;
  about: string;
  // What Right and Wrong make of the story, as long as its brief can still change.
  right: string;
  wrong: string;
}

export const GUIDED: Guided[] = [
  {
    kind: "answers",
    tab: "Answers",
    asks: "Does this answer the question?",
    one: "Question",
    other: "Possible answer",
    about:
      "Research asks questions about a story and picks the sentence that answers each. You say how near the sentence comes. The surest answers are handed to Write, so a right one can reach the draft. New cards come with every story that is researched.",
    right: "It is the answer now, and Write is handed it.",
    wrong: "It is no answer any more, and research looks on.",
  },
  {
    kind: "goes on",
    tab: "Storylines",
    asks: "Do these two belong to one storyline?",
    one: "One story",
    other: "Another story",
    about:
      "A storyline is the stories of different days that tell one thing as it moves on. You say if these two belong to one. Which came first does not matter, since the app knows the day of each. New cards come with every story that is researched.",
    right: "The two are one storyline now.",
    wrong: "The two are kept apart.",
  },
  {
    kind: "same event",
    tab: "Same news",
    asks: "Do these two posts tell the same news?",
    one: "One post",
    other: "Another post",
    about: "A Collect puts the posts about the same news into one story. It also holds new posts against what the briefs of the last five days told, so old news does not come back. Here are the pairs it was in doubt of, and you say if the two tell the same news. The next Collect goes by what you say, and Closer and Farther change only a pair the app was unsure of. A story you worked on or that is in the brief stays as it is. New cards come with every Collect.",
    right: "Kept. The next Collect goes by it. A story you worked on or that is in the brief stays as it is.",
    wrong: "Kept. The next Collect goes by it. A story you worked on or that is in the brief stays as it is.",
  },
  {
    kind: "known before",
    tab: "Background",
    asks: "Does the reader need this sentence to follow the story?",
    one: "Story",
    other: "Sentence from an earlier brief",
    about:
      "Some news is only clear to a reader who knows what happened before it. For such a story the app picks one sentence from an earlier brief and hands it to Write. You say if the reader needs it. Few stories have one, so this tab is often empty. New cards come as such a story is researched.",
    right: "Write is handed this sentence.",
    wrong: "Write is not handed this sentence.",
  },
];

// What the user says of a question rather than of its answer: "not all questions are
// good questions", as they wrote on 29 December 2026, and no grade of an answer says
// that. It ends every card of the question.
export const BAD = "bad";
export const saidOf = (g: Grade | typeof BAD): string => (g === BAD ? "Bad question" : gradeSaid(g));

// The press answering card so is.
// marked is the words the user marked as the answer, which only a sentence that
// comes close to one has.
export function pressOf(card: MemoryCard, grade: Grade | typeof BAD, marked?: Letters): MemoryPress {
  if (grade === BAD) return { kind: "worth asking", about: card.about.split("?")[0], of: card.about, grade: -2 };
  const shown = card.other.answer;
  return { kind: card.kind, about: card.about, of: card.of, grade, ...(marked && grade > 0 ? { marked } : {}), ...(shown && grade > 0 ? { shown } : {}) };
}

// What a press did, said beside the way to take it back: to the story, and to what
// the app learns. "I'm just doing tasks, and now I don't know what comes of it",
// as the user wrote.
export function did(card: MemoryCard, grade: Grade | typeof BAD): string {
  if (grade === BAD) return card.open ? "Research looks for no answer to it any more, and Write is handed none." : "Its brief went out and stays as it was.";
  if (grade === 0) return "Nothing changed.";
  const g = guidedOf(card.kind);
  const lesson = card.everywhere ? "It counts for what the app finds in all it has kept." : card.teaches ? "One more lesson." : "No lesson, since the app had kept nothing to learn from.";
  // A storyline goes over the briefs, and the rest is over once its brief is out.
  if (!card.open && card.kind !== "goes on") return `Its brief went out and stays as it was. ${lesson}`;
  if (grade === 2) return `${g.right} ${lesson}`;
  if (grade === -2) return `${g.wrong} ${lesson}`;
  return `${grade > 0 ? "A step closer." : "A step farther."} ${lesson}`;
}

export const guidedOf = (kind: MemoryKind): Guided => GUIDED.find((g) => g.kind === kind)!;

// One step to the left or the right, never past an end.
export const stepped = (g: Grade, by: -1 | 1): Grade => Math.max(-2, Math.min(2, g + by)) as Grade;

// What a key pressed does: H and the arrow left go a step to the left, L and the
// arrow right one to the right, as the user asked, and Return takes the one
// chosen and brings the next card. B says the question is a bad one.
export function keyDoes(key: string): -1 | 1 | "take" | typeof BAD | null {
  switch (key) {
    case "b":
    case "B":
      return BAD;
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

// The cards to come once the Go side gave more, in its order, since that puts first
// what teaches most. Only the one on the screen stays where it is, and what was
// answered since it was asked is left out.
export function dealt(shown: MemoryCard | undefined, more: MemoryCard[], answered: Set<string>): MemoryCard[] {
  const next = more.filter((c) => !answered.has(cardKey(c)));
  return shown ? [shown, ...next.filter((c) => cardKey(c) !== cardKey(shown))] : next;
}

// The first tab with something to do, the one shown before every other.
export function tabWithCards(shown: MemoryKind, waiting: Partial<Record<MemoryKind, number>>): MemoryKind {
  if (waiting[shown]) return shown;
  return GUIDED.find((g) => waiting[g.kind])?.kind ?? shown;
}
