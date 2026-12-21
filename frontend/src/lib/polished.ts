// What a polish changed on its card, washed in the blue a sentence wears
// where it landed, so Tim sees what it did without comparing by heart, as
// he asked on 21 December 2026, issue 417. It stays until he changes the
// card or leaves the story, since a polish takes seconds and he may look
// elsewhere meanwhile, see today.polished.

import type { DraftCard } from "./api";
import { highlighter } from "./highlight";

// Words is a card as it read before its polish: the draft it stands for,
// its headline and its blurb.
export type Words = { at: number; headline: string; blurb: string };

// before is what card c read before the polish on it, null when what it
// shows is no polish: another card, or its Original.
export function before(c: DraftCard, was: Words | undefined): Words | null {
  return was && c.at === was.at && c.n === -1 ? was : null;
}

// Kept words fewer than this between two changes are marked with them,
// so a sentence written anew is one mark and not a mark round every "the"
// it shares with the one before.
const ISLAND = 3;

// changedAt is where the words of now differ from those of was, a start
// and an end for each run of them, in order. Words are compared as they
// are written, with their full stops and capitals, since a changed one is
// where two sentences were joined. Where words were only taken out, the
// word the cut follows is marked, or the first.
export function changedAt(was: string, now: string): [number, number][] {
  const a = was.match(/\S+/g) ?? [];
  const b = [...now.matchAll(/\S+/g)].map((m) => ({ word: m[0], start: m.index, end: m.index + m[0].length }));
  if (b.length === 0) return [];
  // How many words a from i and b from j keep in common, at most.
  const common = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      common[i][j] = a[i] === b[j].word ? common[i + 1][j + 1] + 1 : Math.max(common[i + 1][j], common[i][j + 1]);
    }
  }
  const changed = new Array<boolean>(b.length).fill(false);
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j].word) {
      i++;
      j++;
    } else if (j < b.length && (i === a.length || common[i][j + 1] >= common[i + 1][j])) changed[j++] = true;
    else {
      changed[Math.max(0, j - 1)] = true;
      i++;
    }
  }
  const out: [number, number][] = [];
  let last = -1;
  for (let k = 0; k < b.length; k++) {
    if (!changed[k]) continue;
    if (last >= 0 && k - last - 1 < ISLAND) out[out.length - 1][1] = b[k].end;
    else out.push([b[k].start, b[k].end]);
    last = k;
  }
  return out;
}

// polished is the action that marks what a polish changed in an element's
// text, was the text before, null for none.
export const polished = highlighter("polished", (text, given: { was: string | null; text: string }) => (given.was === null ? [] : changedAt(given.was, text)));
