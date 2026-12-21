// The tag of a draft in X's blue, as Tim chose on 20 December 2026: the
// words stay the words of the field Tim types in, and a highlight of
// the CSS Custom Highlight API colours the tag's token over them, so
// no element is put into a field being typed into. One highlight, tag,
// for every element that shows a draft, each with the ranges of its own
// text, see ::highlight(tag) in app.css. A tag that would go out as
// its name, see staysOut in lib/tags.ts, is in the red of what went
// wrong, the highlight tag-out, as Tim asked on 21 December 2026.

import { firstTag, type TagSpan } from "./tags";
import type { TagRow } from "./api";

const marked = new Map<Element, { range: Range; out: boolean }>();

function paint() {
  if (typeof CSS === "undefined" || !("highlights" in CSS)) return;
  for (const [name, out] of [
    ["tag", false],
    ["tag-out", true],
  ] as const) {
    const all = [...marked.values()].filter((m) => m.out === out).map((m) => m.range);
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

// mark colours the tag of el's text, red when out says it would not go
// out, and again whenever it is called, as Tim types, or the text, the
// tags or the brief change.
export function mark(el: Element, tags: TagRow[], out: (t: TagRow) => boolean = () => false) {
  const span = tagIn(el, tags);
  const range = span && rangeOf(el, span.start, span.end);
  if (range) marked.set(el, { range, out: out(span.tag) });
  else marked.delete(el);
  paint();
}

export function unmark(el: Element) {
  if (marked.delete(el)) paint();
}

// The action: use:tagged={{ text, tags, out }} on an element that
// shows a blurb. The text is given so the action runs again when it
// changes.
type Tagged = { text: string; tags: TagRow[]; out?: (t: TagRow) => boolean };
export function tagged(el: HTMLElement, p: Tagged) {
  queueMicrotask(() => mark(el, p.tags, p.out));
  return {
    update(next: Tagged) {
      p = next;
      queueMicrotask(() => mark(el, p.tags, p.out));
    },
    destroy() {
      unmark(el);
    },
  };
}
