// Where the answer stands in its sentence, on Memory: the app marks it, and the user
// marks other words by selecting them, as in any text. "I want the answer to be
// marked in the sentence", as they chose on 30 December 2026.
//
// The Go side counts letters and the page counts as a string does, where a letter
// outside the common ones is two, see store.Letters.

import type { Letters } from "./api";
import type { Span } from "./facts";

// The three pieces of words, the marked one in the middle.
export function cut(words: string, at?: Letters): [string, string, string] {
  const all = [...words];
  if (!at || at.from < 0 || at.to <= at.from || at.to > all.length) return [words, "", ""];
  return [all.slice(0, at.from), all.slice(at.from, at.to), all.slice(at.to)].map((l) => l.join("")) as [string, string, string];
}

const LEADS = /^[\s"“‘'(,;:]+/;
const TRAILS = /[\s"”’'),;:.!?]+$/;

// What a selection in words marks, in whole words and without the marks around them:
// half a word selected means the word. Nothing for a selection of no words.
export function wholeWords(words: string, [start, end]: Span): Letters | null {
  while (start < end && /\s/.test(words[start])) start++;
  while (end > start && /\s/.test(words[end - 1])) end--;
  if (start === end) return null;
  while (start > 0 && !/\s/.test(words[start - 1])) start--;
  while (end < words.length && !/\s/.test(words[end])) end++;
  const said = words.slice(start, end);
  start += LEADS.exec(said)?.[0].length ?? 0;
  end -= TRAILS.exec(said)?.[0].length ?? 0;
  if (end <= start) return null;
  const from = [...words.slice(0, start)].length;
  return { from, to: from + [...words.slice(start, end)].length };
}
