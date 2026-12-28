// How the Laboratory's tasks say themselves: what each asks, what the app had
// guessed once an answer is in, and what the answers prove so far, from the one
// state the Go side tells, see cmd/ethertimes-app/remembering.go and
// docs/decisions/2026-12-28-a-memory-of-questions.md.

import type { Memory, MemorySaid, MemoryTask } from "./api";

export type MemoryTab = MemoryTask | "doing";

// A tab each, with the one question it asks. Which headline does not belong is
// answered by a press on it, the others by No and Yes.
export const asks: Record<MemoryTask, { tab: string; ask: string }> = {
  storyline: { tab: "Storylines", ask: "Does the later story continue the earlier one?" },
  answer: { tab: "Answers", ask: "Does this story answer the question?" },
  stranger: { tab: "Odd one out", ask: "Which headline does not belong with the others?" },
};
const tasks = Object.keys(asks) as MemoryTask[];

export const memoryTabs: { value: MemoryTab; label: string }[] = [...tasks.map((value) => ({ value, label: asks[value].tab })), { value: "doing", label: "How it is doing" }];

export const YES = 1;
export const NO = 2;

// What the user answered last, and what the app had guessed before it.
export function lastSaid(task: MemoryTask, { you, app, stories }: MemorySaid): string {
  const same = you === app;
  if (task === "stranger") {
    const said = (place: number) => `“${stories[place - 1]?.headline ?? ""}”`;
    return `You picked ${said(you)}. ${same ? "The app had picked it too." : `The app had picked ${said(app)}, and learns from it.`}`;
  }
  const said = (n: number) => (n === YES ? "Yes" : "No");
  return `You said ${said(you)}. The app had guessed ${said(app)}${same ? " too." : ", and learns from it."}`;
}

// Why there is nothing to answer.
export function nothing(m: Memory): { head: string; line: string } {
  if (m.waiting) return { head: "The next ones wait behind research", line: "The app answers each one first, once no research runs." };
  if (m.running) return { head: "The next ones are on their way", line: "The app answers each one first, which takes it a few seconds." };
  return { head: "Nothing to answer right now", line: "New ones come as your briefs tell more stories." };
}

// What the answers prove, in a sentence.
export function proofSaid({ score: { differ, enough, verdict } }: Memory): string {
  switch (verdict) {
    case "better":
      return "It learns: with your answers the app is right more often than without them";
    case "worse":
      return "It gets worse: with your answers the app is right less often than without them";
    case "same":
      return "It does not learn: the app is right as often without your answers";
    default:
      return `Not proven yet: ${differ} of the ${enough} answers that decide`;
  }
}

// A row for each task: how often the app was right in the first answers and in
// the last ones after those, and in those last ones had it known none of what
// the user said.
export function doing(m: Memory): { task: MemoryTask; name: string; said: number; first: string; last: string; alone: string }[] {
  const of = (t: { right: number; of: number }) => (t.of ? `${t.right} of ${t.of}` : "—");
  return m.score.tasks.map((t) => ({ task: t.task, name: asks[t.task].tab, said: t.said, first: of(t.first), last: of(t.last), alone: of(t.alone) }));
}
