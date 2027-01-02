// What the Laboratory says of words hidden in real text: what memory expected
// there before it practised and after, see internal/lab/hidden.go.
import type { LabGap, LabHidden } from "./api";

// n of so many as a share with its count, and nothing where nobody can say.
export const share = (n: number, of: number): string => (n < 0 || !of ? "—" : `${Math.round((100 * n) / of)} % (${n.toLocaleString("en-US")} of ${of.toLocaleString("en-US")})`);

// The sentence of g before its gap and behind it, as it is written: no space
// before a mark that ends something, none behind one that opens it.
export function around(g: LabGap): [string, string] {
  const write = (words: string[]) => words.join(" ").replace(/ ([.,:;!?%)\]’”]|'s\b|n't\b)/g, "$1").replace(/([($[“]) /g, "$1");
  return [write(g.words.slice(0, g.at)), write(g.words.slice(g.at + 1))];
}

// What the verdict means, in a sentence.
export const means: Record<LabHidden["verdict"], string> = {
  Held: "Held: memory brought together by itself what can stand in for each other.",
  Failed: "Failed: memory expects the hidden word no more often than one neighbour of the gap alone does.",
  Open: "Open: memory learned something, but not all that was asked for before the run.",
};

export const asked = "Held is when it expects the hidden word at least a fifth more often than the better of the two words beside it alone and more often than both together, at least 80 % of what it expects is a number where one is hidden and 10 % at the most elsewhere, and at least 60 % of what is nearest to a month or a weekday is one. Failed is when it is no better than the neighbour. This was written down before the first run.";
