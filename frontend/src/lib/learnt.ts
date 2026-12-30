// How the tab Memory of Performance says what came of the user's presses on the page
// Memory, as they asked on 29 December 2026: "I don't see on the memory page how I'm
// doing or how the app is doing". A card for each kind, with a bar for each brief, and
// two that sum them up on Overview. No number is called good or bad. See
// internal/memory/learnt.go for the numbers.

import type { MemoryLearnt } from "./api";
import { guidedOf } from "./guiding";
import { dayOfBrief } from "./research";

export interface LearntCard {
  kind: string;
  label: string;
  value: string;
  sub: string;
  corner: string;
  bars: { share: number; says: string; label: string }[];
  about: string;
}

// The briefs any kind has a bar for, the oldest first, the newest eight.
export const briefsOf = (all: MemoryLearnt[]): string[] => [...new Set(all.flatMap((l) => l.judged.map((j) => j.brief)))].sort().slice(-8);

const presses = (n: number): string => `${n} ${n === 1 ? "press" : "presses"}`;

// How far the lessons are, in a word or two, and in a sentence.
export function lessonsSaid(l: MemoryLearnt): string {
  if (l.used) return "Lessons in use";
  return l.lessons < l.needs ? `${l.lessons} of ${l.needs} lessons` : `${l.lessons} lessons`;
}

function lessonsTold(l: MemoryLearnt): string {
  const beside = `On picks it had not seen it is right ${l.right} of ${l.tried} times with them, and ${l.start} without.`;
  if (l.used) return `What it learned is in use. ${beside}`;
  if (l.kind === "marks" && l.tried === 0) return `It needs ${l.needs} lessons before it tries what it learned. In a trial it took about 160 to do better.`;
  if (l.tried > 0) return `What it learned is not in use, since it has to win by more than luck. ${beside}`;
  return l.lessons < l.needs ? `It needs ${l.needs} lessons before it tries what it learned.` : "It tries what it learned once the lessons are of more briefs.";
}

const intro = (l: MemoryLearnt): string =>
  l.kind === "worth asking"
    ? "Each story raises more questions than research asks, and the app picks. Of those it asked and has an answer or your word on, how many were worth it: the answer was new to the story. One the story answered already was not. One nobody had an answer to is left out, since that makes it no bad question. Your Bad question and your presses on its answer count most."
    : l.kind === "marks"
    ? "An answer is marked in its sentence on Answers. Words you mark instead teach where answers stand, and so does Right with the mark left as it is. Of those, how many the app had marked by itself."
    : l.kind === "asks"
    ? "To answer a question, research also looks a chain, an app or an address up itself, with tools. Your presses on what they said, on Answers, teach which tool to go by. Of those questions, how many the app had right by itself."
    : "Of what you said something of, how much the app had right by itself. It asks you first what it doubts most, so of all its picks more are right.";

const modelsToo: Partial<Record<MemoryLearnt["kind"], string>> = {
  "same event": " Here the language model's answers are lessons too, and yours count for more.",
  asks: " Here the language model's answers are lessons too, and yours stand over them.",
};

const tabOf = (kind: MemoryLearnt["kind"]): string => (kind === "asks" ? "Tools" : kind === "marks" ? "Marked words" : kind === "worth asking" ? "Questions" : guidedOf(kind).tab);

// What the number of a card counts, and of a bar of it.
const counted = (kind: MemoryLearnt["kind"]): { card: string; bar: string } => (kind === "worth asking" ? { card: "worth asking", bar: "worth asking" } : { card: "right by itself", bar: "right" });

// The tile of Overview for how often the app was right by itself, over every kind. A
// press on what a tool said is one on Answers too, and so is a mark, so both are left
// out, and what came of a question is nobody's word on a pick. The number over a bar is
// a share in percent, since 23 of 30 is wider than a bar.
export function rightTile(all: MemoryLearnt[]): { value: string; sub: string; bars: { share: number; says: string; label: string }[] } {
  const asked = all.filter((l) => l.kind !== "asks" && l.kind !== "marks" && l.kind !== "worth asking");
  const briefs = briefsOf(asked);
  const sum = (of: { of: number; same: number }[]) => of.reduce((n, j) => ({ of: n.of + j.of, same: n.same + j.same }), { of: 0, same: 0 });
  const whole = sum(asked.flatMap((l) => l.judged));
  if (!whole.of) return { value: "None yet", sub: "Counts what you say of the cards on Memory", bars: [] };
  return {
    value: `${whole.same} of ${whole.of}`,
    sub: `of what you judged, ${Math.round((100 * whole.same) / whole.of)} %`,
    bars: briefs.map((brief) => {
      const j = sum(asked.flatMap((l) => l.judged.filter((x) => x.brief === brief)));
      return { share: j.same / j.of, says: `${Math.round((100 * j.same) / j.of)}`, label: `Memory, brief of ${dayOfBrief(brief)}: ${j.same} of ${j.of} right` };
    }),
  };
}

// The tile of Overview for how far the lessons are, a row a kind. Marked words are the
// user's to give or not, so no row waits for them there.
export function lessonsTile(all: MemoryLearnt[]): { value: string; rows: { label: string; says: string; share: number }[] } {
  const kinds = all.filter((l) => l.kind !== "marks");
  return {
    value: `${kinds.filter((l) => l.used).length} of ${kinds.length}`,
    rows: kinds.map((l) => ({ label: tabOf(l.kind), says: l.used ? "in use" : l.lessons < l.needs ? `${l.lessons} of ${l.needs}` : `${l.lessons}`, share: l.used ? 1 : Math.min(1, l.lessons / (l.needs || 1)) })),
  };
}

// The cards, all of them of the brief at, -1 for every brief together.
export function learntCards(all: MemoryLearnt[], briefs: string[], at: number): LearntCard[] {
  return all.map((l) => {
    const of = at < 0 ? l.judged : l.judged.filter((j) => j.brief === briefs[at]);
    const [n, same] = of.reduce(([n, same], j) => [n + j.of, same + j.same], [0, 0]);
    const none = at >= 0 ? "none of that brief" : l.pressed ? `${presses(l.pressed)}, all from before it kept its picks` : "no press yet";
    const tab = tabOf(l.kind);
    return {
      kind: l.kind,
      label: tab,
      value: n ? `${same} of ${n}` : "None",
      sub: n ? counted(l.kind).card : l.kind === "worth asking" ? "counted once a story raised some" : none,
      corner: lessonsSaid(l),
      bars: briefs.map((brief) => {
        const j = l.judged.find((j) => j.brief === brief);
        return { share: j ? j.same / j.of : 0, says: j ? `${j.same}/${j.of}` : "", label: `${tab}, brief of ${dayOfBrief(brief)}: ${j ? `${j.same} of ${j.of} ${counted(l.kind).bar}` : "none"}` };
      }),
      about: `${intro(l)} ${lessonsTold(l)}${modelsToo[l.kind] ?? ""}`,
    };
  });
}
