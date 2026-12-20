// The tag of a draft in X's blue, as Tim chose on 20 December 2026: the
// words stay the words of the field Tim types in, and a highlight of
// the CSS Custom Highlight API colours the tag's token over them, so
// no element is put into a field being typed into. One highlight, tag,
// for every element that shows a draft, each with the ranges of its own
// text, see ::highlight(tag) in app.css.

import { firstTag, type TagSpan } from "./tags";
import type { TagRow } from "./api";

const marked = new Map<Element, Range[]>();

function paint() {
  if (typeof CSS === "undefined" || !("highlights" in CSS)) return;
  const all = [...marked.values()].flat();
  if (all.length === 0) CSS.highlights.delete("tag");
  else CSS.highlights.set("tag", new Highlight(...all));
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

// mark colours the tag of el's text, and again whenever refresh is
// called, as Tim types, or the text or the tags change.
export function mark(el: Element, tags: TagRow[]) {
  const span = tagIn(el, tags);
  const range = span && rangeOf(el, span.start, span.end);
  if (range) marked.set(el, [range]);
  else marked.delete(el);
  paint();
}

export function unmark(el: Element) {
  if (marked.delete(el)) paint();
}

// The action: use:tagged={{ text, tags }} on an element that shows a
// blurb. The text is given so the action runs again when it changes.
export function tagged(el: HTMLElement, p: { text: string; tags: TagRow[] }) {
  queueMicrotask(() => mark(el, p.tags));
  return {
    update(next: { text: string; tags: TagRow[] }) {
      p = next;
      queueMicrotask(() => mark(el, p.tags));
    },
    destroy() {
      unmark(el);
    },
  };
}
