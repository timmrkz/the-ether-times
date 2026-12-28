// How the Laboratory's memory says itself: its button and the line beside it,
// what the answers prove so far, and the columns of its two lists, from the one
// state the Go side tells, see cmd/ethertimes-app/remembering.go and
// docs/decisions/2026-12-28-a-memory-of-questions.md.

import type { Memory, MemoryLeft, MemoryLink, Said } from "./api";
import { about, type LabView } from "./laboratory";
import type { Column } from "./table";

export type MemoryTab = "answer" | "links" | "open";

const stories = (n: number) => `${n} ${n === 1 ? "story" : "stories"}`;

const what = "It holds the stories of your briefs against earlier ones and keeps the question that joins two of them. Once you pressed Grow it goes on after every research, behind your own work. It changes no draft.";

export function memoryView(m: Memory): LabView {
  if (m.running) {
    const fraction = m.total ? m.done / m.total : -1;
    if (m.stopping) return { button: "Stopping", press: "", busy: true, fraction, status: "Stopping", info: "" };
    const at = `${m.done} of ${stories(m.total)}`;
    return { button: "Growing", press: "stop", busy: true, fraction, status: m.waiting ? `${at}, waiting behind research` : `${at}, ${about(m.seconds)} left`, info: "" };
  }
  const idle = { button: "Grow", busy: false, fraction: -1 } as const;
  if (m.error) return { ...idle, press: "start", status: "Did not finish", info: m.error };
  if (m.left === 0) return { ...idle, press: "", status: "Every story of the last week is read", info: what };
  return { ...idle, press: "start", status: `${stories(m.left)} to read, ${about(m.seconds)}, costs nothing`, info: what };
}

// What the window shows the moment the button is pressed, before the Go side
// answers.
export function memoryPressed(m: Memory, press: LabView["press"]): Memory {
  if (press === "stop") return { ...m, stopping: true };
  if (press !== "start") return m;
  return { ...m, running: true, error: "", done: 0, total: m.left };
}

// What the answers prove, in a sentence, and the counts under it.
export function proofSaid(m: Memory): string {
  const { differ, enough, verdict } = m.score;
  switch (verdict) {
    case "better":
      return "It works: what it remembers makes it read the news better";
    case "leaning":
      return "It leans towards working, and more answers tell";
    case "worse":
      return "It does harm: it reads the news worse for what it remembers";
    case "same":
      return "It makes no difference so far";
    default:
      return `Not proven yet: ${differ} of the ${enough} answers that decide`;
  }
}

const found = [
  ["close", "likeness"],
  ["link", "a link"],
  ["question", "an open question"],
] as const;

export function countsSaid(m: Memory): string[] {
  const { said, right, differ, won, found: by } = m.score;
  if (said === 0) return [];
  const ways = found.flatMap(([key, name]) => (by[key] ? [`${name} ${by[key].right} of ${by[key].of}`] : []));
  return [`Read as you do: ${right} of ${said}`, ...(differ ? [`Right where its memory changed the reading: ${won} of ${differ}`] : []), `Went on, found by ${ways.join(", by ")}`];
}

export const foundBy = (l: MemoryLink): string => (l.by === "close" ? "Likeness" : l.by === "link" ? "A link" : "An open question");
export const saidOf = (said: Said): string => (said === "one" ? "Goes on" : said === "apart" ? "Another matter" : "");

export const keyOfLink = (l: MemoryLink): string => `${l.new.story}/${l.old.story}`;
export const keyOfLeft = (q: MemoryLeft): string => `${q.story.story}/${q.question}`;

export const linkColumns: Column<MemoryLink>[] = [
  { key: "question", label: "Question", share: 32, least: 12, words: (l) => l.question },
  { key: "new", label: "Answered by", share: 24, least: 10, words: (l) => l.new.headline },
  { key: "old", label: "Raised by", share: 24, least: 10, words: (l) => l.old.headline },
  { key: "by", label: "Found by", share: 10, fit: true, words: foundBy },
  { key: "said", label: "You said", share: 10, fit: true, words: (l) => saidOf(l.said) },
];

export const leftColumns: Column<MemoryLeft>[] = [
  { key: "question", label: "Question", share: 40, least: 12, words: (q) => q.question },
  { key: "story", label: "Left open by", share: 28, least: 10, words: (q) => q.story.headline },
  { key: "day", label: "On", share: 6, fit: true, words: (q) => q.story.brief, given: true },
  { key: "answered", label: "Answered by", share: 26, least: 10, words: (q) => q.answered?.headline ?? "" },
];
