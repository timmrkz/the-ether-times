import { untrack } from "svelte";

// keepScroll has a list that a search narrows stand where it stood once
// the search is empty again, however it was emptied. The shorter list
// pulls the scroll up, and WebKit leaves it there when the rows come
// back, so a click on a row's kind far down Rejected and Escape after it
// lost the place. Chromium finds the place again by itself.
//
// search is what narrows the list, list the element that scrolls, and of
// which list it shows: another tab or another brief keeps the place the
// person gave it. Called as the component is made.
export function keepScroll(search: () => string, list: () => HTMLElement | null | undefined, of: () => string) {
  let narrowed = untrack(() => !!search());
  let kept: { of: string; top: number } | null = null;
  // Read before the rows change, and put back after.
  $effect.pre(() => {
    const now = !!search();
    if (now && !narrowed) untrack(() => (kept = { of: of(), top: list()?.scrollTop ?? 0 }));
    narrowed = now;
  });
  $effect(() => {
    if (search() || !kept) return;
    const { top, of: was } = kept;
    kept = null;
    untrack(() => {
      const el = list();
      if (el && of() === was) el.scrollTop = top;
    });
  });
}
