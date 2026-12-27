// The numbers of a model's draft that none of its sources states, marked
// in red where the card shows them, so Tim takes the rest of the draft
// and leaves them, as he asked on 20 December 2026, and the sentences the
// sources say otherwise, of his own words too, as he asked on 23
// December 2026. Go finds them, see unstatedRule and the fact check in
// internal/stories, and the card names them as they stand in it.
//
// They are marked as a highlight of the page, CSS.highlights, never as
// elements round the words: the card picked is a field typed into, whose
// text is Tim's to change letter by letter, and an element round a word
// can break the lines of its card elsewhere. A highlight lies over
// whatever text there is and changes none of it, see lib/highlight.ts.

import { highlighter } from "./highlight";

// unstatedAt is where each of marks, a number or a sentence, stands in
// text, a start and an end for each, in the order they come. One counts
// only where it stands alone: 40,000 is not marked inside 140,000 or 40,000.5,
// nor $5 inside $5 billion. The rule is store.MarkStands in Go, and both are
// held to the cases of internal/store/testdata/marks.json.
export function unstatedAt(text: string, marks: readonly string[]): [number, number][] {
  const out: [number, number][] = [];
  for (const n of marks) {
    if (!n) continue;
    for (let at = text.indexOf(n); at >= 0; at = text.indexOf(n, at + n.length)) {
      if (alone(text, at, at + n.length)) out.push([at, at + n.length]);
    }
  }
  return out.sort((a, b) => a[0] - b[0]);
}

const wordy = /[\p{L}\p{N}]/u;
// A unit after a number makes it another number, one after a hyphen only a sum of
// money, as Go reads them.
const unit = /^\s?(?:%|(?:percent|per cent|k|thousand|m|mn|mln|million|b|bn|bln|billion|t|tn|trn|trillion)\b)/i;

function alone(text: string, start: number, end: number): boolean {
  const before = text[start - 1] ?? "";
  const after = text[end] ?? "";
  if (wordy.test(before) || wordy.test(after)) return false;
  // A point or a comma between digits keeps the number going.
  if ((before === "." || before === ",") && /\d/.test(text[start - 2] ?? "")) return false;
  if ((after === "." || after === ",") && /\d/.test(text[end + 1] ?? "")) return false;
  if (!/\d/.test(text[end - 1] ?? "")) return true;
  return !unit.test(text[start] === "$" ? text.slice(end).replace(/^-/, "") : text.slice(end));
}

// unstated is the action that marks them in an element's text.
export const unstated = highlighter("unstated", (text, given: { marks: readonly string[]; text: string }) => unstatedAt(text, given.marks));
