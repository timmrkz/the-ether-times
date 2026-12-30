// The tag and the cashtags of a draft in X's blue, as Tim chose on 20 December 2026: the
// words stay the words of the field Tim types in, and a highlight of
// the CSS Custom Highlight API colours the tag's token over them, so
// no element is put into a field being typed into. One highlight, tag,
// for every element that shows a draft, each with the ranges of its own
// text, see ::highlight(tag) in app.css. A tag that would go out as
// its name, see staysOut in lib/tags.ts, is in the red of what went
// wrong, the highlight tag-out, as Tim asked on 21 December 2026. So is
// a cashtag past the one X takes in a post, which keeps the brief from
// going out, as he asked the same day: the words are his to change.

import { findCashtags, firstTag, type TagSpan } from "./tags";
import type { TagRow } from "./api";

const marked = new Map<Element, { range: Range; out: boolean }[]>();

function paint() {
  if (typeof CSS === "undefined" || !("highlights" in CSS)) return;
  for (const [name, out] of [
    ["tag", false],
    ["tag-out", true],
  ] as const) {
    const all = [...marked.values()].flat().filter((m) => m.out === out).map((m) => m.range);
    if (all.length === 0) CSS.highlights.delete(name);
    else CSS.highlights.set(name, new Highlight(...all));
  }
}

// rangeOf is the range of the text from start to end in el, counted in
// the text of its text nodes in order, as its textContent counts.
export function rangeOf(el: Element, start: number, end: number): Range | null {
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  let at = 0;
  let began = false;
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    const len = n.textContent?.length ?? 0;
    if (!began && start <= at + len) {
      range.setStart(n, start - at);
      began = true;
    }
    if (began && end <= at + len) {
      range.setEnd(n, end - at);
      return range;
    }
    at += len;
  }
  return null;
}

// The tag of el's text, its first, as tags.go reads it, or null.
export function tagIn(el: Element, tags: TagRow[]): TagSpan | null {
  return firstTag(el.textContent ?? "", tags);
}

// What is coloured in an element: the tags kept and whether one would not
// go out, none for a headline, which tags nobody, and of the post it is
// part of, how many cashtags stand before it and how many the post may
// hold, 0 for as many as it likes.
export interface Marks {
  tags: TagRow[];
  out?: (t: TagRow) => boolean;
  before?: number;
  most?: number;
}

// mark colours the tag and the cashtags of el's text, red those that
// would not go out or keep the brief from going out, and again whenever
// it is called, as Tim types, or the text, the tags or the brief change.
export function mark(el: Element, { tags, out = () => false, before = 0, most = 0 }: Marks) {
  const all: { range: Range; out: boolean }[] = [];
  const put = (at: { start: number; end: number }, out: boolean) => {
    const range = rangeOf(el, at.start, at.end);
    if (range) all.push({ range, out });
  };
  const span = tagIn(el, tags);
  if (span) put(span, out(span.tag));
  findCashtags(el.textContent ?? "").forEach((at, i) => put(at, most > 0 && before + i >= most));
  if (all.length > 0) marked.set(el, all);
  else if (!marked.delete(el)) return;
  paint();
}

export function unmark(el: Element) {
  if (marked.delete(el)) paint();
}

// The action, fromAction(tagged, () => ({ text, tags, out })) on an element
// that shows a draft's words. The text is given so the action runs again
// when it changes.
type Tagged = Marks & { text: string };
export function tagged(el: HTMLElement, p: Tagged) {
  queueMicrotask(() => mark(el, p));
  return {
    update(next: Tagged) {
      p = next;
      queueMicrotask(() => mark(el, p));
    },
    destroy() {
      unmark(el);
    },
  };
}
