// The words Tim selects in a draft, so the other drafts can mark them,
// see lib/facts.ts. They are read off the page's own selection, which he
// makes as in any text: with the pointer, a double click or Shift and
// the arrows.

import type { Field, Span } from "./facts";

// The field, a headline or a blurb, that holds a node of the page.
export function fieldOf(n: Node | null | undefined): HTMLElement | null {
  const el = n instanceof Element ? n : n?.parentElement;
  return el?.closest<HTMLElement>(".headline, .blurb") ?? null;
}

// chosenIn is the field under root the selection began in and which of
// its letters are selected, counted as its textContent counts, or null.
// One that ran out of its field counts as far as the field goes.
export function chosenIn(root: HTMLElement): { el: HTMLElement; field: Field; start: number; end: number } | null {
  const el = fieldOf(getSelection()?.anchorNode);
  const at = el && root.contains(el) ? selectedIn(el) : null;
  return el && at && { el, field: el.classList.contains("headline") ? "headline" : "blurb", start: at[0], end: at[1] };
}

// selectedIn is which letters of el are selected, where the selection began in it,
// counted as its textContent counts, or null. One that ran out of it counts as far
// as it goes.
export function selectedIn(el: HTMLElement): Span | null {
  const sel = getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0 || !el.contains(sel.anchorNode)) return null;
  const all = document.createRange();
  all.selectNodeContents(el);
  const said = sel.getRangeAt(0);
  const before = all.cloneRange();
  if (said.compareBoundaryPoints(Range.START_TO_START, all) > 0) before.setEnd(said.startContainer, said.startOffset);
  else before.collapse(true);
  const upTo = all.cloneRange();
  if (said.compareBoundaryPoints(Range.END_TO_END, all) < 0) upTo.setEnd(said.endContainer, said.endOffset);
  const [start, end] = [before.toString().length, upTo.toString().length];
  return end > start ? [start, end] : null;
}

// keepIn cuts a selection let go of outside the field it began in back to
// that field, so the drafts it ran over are not selected with it.
export function keepIn(root: HTMLElement) {
  const sel = getSelection();
  const chosen = chosenIn(root);
  if (!sel || !chosen || chosen.el.contains(sel.focusNode)) return;
  const back = sel.getRangeAt(0).compareBoundaryPoints(Range.START_TO_START, wholeOf(chosen.el)) < 0;
  sel.extend(chosen.el, back ? 0 : chosen.el.childNodes.length);
}

function wholeOf(el: HTMLElement): Range {
  const r = document.createRange();
  r.selectNodeContents(el);
  return r;
}
