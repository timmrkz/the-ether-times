// How the Laboratory's memory says itself: its button and the line beside it,
// what the answers prove so far, and the columns of its two lists, from the one
// state the Go side tells, see cmd/ethertimes-app/remembering.go and
// docs/decisions/2026-12-28-a-memory-of-questions.md.

import type { Memory, MemoryLeft, MemoryLink, Said } from "./api";
import { about, type LabView } from "./laboratory";
import { asked as askedFor, says, type Values } from "./narrow";
import type { Column } from "./table";

export type MemoryTab = "answer" | "links" | "open";

const stories = (n: number) => `${n} ${n === 1 ? "story" : "stories"}`;

const what =
  "It holds the stories of your briefs against earlier ones and keeps the question that joins two of them. It grows after every research, only while no other research runs, and takes the language model about a minute a story, until you press Stop growing. An answer changes no draft. Where it connects two stories, or takes apart two that are connected with nothing else, Today shows it too.";

export function memoryView(m: Memory): LabView {
  if (m.running) {
    const fraction = m.total ? m.done / m.total : -1;
    if (m.stopping) return { button: "Stopping", press: "", busy: true, fraction, status: "Stopping", info: "" };
    const at = `${m.done} of ${stories(m.total)}`;
    return { button: "Growing", press: "stop", busy: true, fraction, status: m.waiting ? `${at}, waiting behind research` : `${at}, ${about(m.seconds)} left`, info: "" };
  }
  const grow = { button: "Grow", press: "start", busy: false, fraction: -1 } as const;
  if (m.error) return { ...grow, status: "Did not finish", info: m.error };
  if (m.left > 0) return { ...grow, status: `${stories(m.left)} to read, ${about(m.seconds)}, costs nothing`, info: what };
  // With every story read the press is only about those to come.
  if (m.begun) return { ...grow, button: "Stop growing", press: "stop", status: "Every story is read, and it goes on after each research", info: what };
  return { ...grow, status: "Every story is read, and it does not grow by itself", info: what };
}

// What the window shows the moment the button is pressed, before the Go side
// answers.
export function memoryPressed(m: Memory, press: LabView["press"]): Memory {
  if (press === "stop") return m.running ? { ...m, stopping: true } : { ...m, begun: false };
  if (press !== "start") return m;
  return { ...m, running: true, error: "", done: 0, total: m.left };
}

// What the answers prove, in a sentence, and the counts under it, which only
// come with it: one that moved with each answer would tell how the app had read
// the pair.
export function proofSaid(m: Memory): string {
  const { differ, enough, verdict } = m.score;
  switch (verdict) {
    case "better":
      return "It works: with its memory the app reads the news better than without";
    case "worse":
      return "It does harm: with its memory the app reads the news worse than without";
    case "same":
      return "It makes no difference: the app reads the news as well without its memory";
    default:
      return `Not proven yet: ${differ} of the ${enough} answers that decide`;
  }
}

const found = [
  ["close", "likeness"],
  ["next", "less likeness"],
  ["link", "a link"],
  ["question", "an open question"],
] as const;

export function countsSaid(m: Memory): string[] {
  const { said, differ, verdict, won, early, late, found: by } = m.score;
  const answered = said === 0 ? [] : [`${said} ${said === 1 ? "pair" : "pairs"} answered`];
  if (!verdict) return answered;
  const ways = found.flatMap(([key, name]) => (by[key] ? [`${name} ${by[key].right} of ${by[key].of}`] : []));
  return [
    ...answered,
    `Right with the memory where the two ways differ: ${won} of ${differ}, at first ${early.right} of ${early.of} and since then ${late.right} of ${late.of}`,
    `Pairs that go on, found by ${ways.join(", by ")}`,
  ];
}

// What the page asks of a pair, whose answers are Yes and No.
export const asked = "Is the later story the next chapter of the earlier one?";

export const saidOf = (said: Said): string => (said === "one" ? "Yes" : "No");

export const keyOfLink = (l: MemoryLink): string => `${l.new.story}/${l.old.story}`;
export const keyOfLeft = (q: MemoryLeft): string => `${q.story.story}/${q.question}`;

const values: Values<MemoryLink> = { answer: (l) => saidOf(l.said) };

// The rows of the two lists a search shows.
export function shownLinks(links: MemoryLink[], typed: string): MemoryLink[] {
  const want = askedFor(typed);
  return links.filter((l) => says(want, values, l) && [l.question, l.new.headline, l.old.headline].some((w) => w.toLowerCase().includes(want.words)));
}
export function shownLeft(open: MemoryLeft[], typed: string): MemoryLeft[] {
  const want = askedFor(typed);
  return open.filter((q) => says(want, {}, q) && [q.question, q.story.headline, q.answered?.headline ?? ""].some((w) => w.toLowerCase().includes(want.words)));
}

export const linkColumns: Column<MemoryLink>[] = [
  { key: "question", label: "Question", share: 34, least: 12, words: (l) => l.question },
  { key: "new", label: "Answered by", share: 27, least: 10, words: (l) => l.new.headline },
  { key: "old", label: "Raised by", share: 27, least: 10, words: (l) => l.old.headline },
  { key: "said", label: "Next chapter", share: 12, fit: true, words: (l) => saidOf(l.said) },
];

export const leftColumns: Column<MemoryLeft>[] = [
  { key: "question", label: "Question", share: 40, least: 12, words: (q) => q.question },
  { key: "story", label: "Left open by", share: 28, least: 10, words: (q) => q.story.headline },
  { key: "day", label: "On", share: 6, fit: true, words: (q) => q.story.brief, given: true },
  { key: "answered", label: "Answered by", share: 26, least: 10, words: (q) => q.answered?.headline ?? "" },
];
