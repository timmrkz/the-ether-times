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
  const place = new Place(untrack(search));
  // Read before the rows change, and put back after.
  $effect.pre(() => {
    const typed = search();
    untrack(() => place.before(typed, of(), () => list()?.scrollTop ?? 0));
  });
  $effect(() => {
    const typed = search();
    untrack(() => {
      const top = place.after(typed, of());
      const el = list();
      if (top !== null && el) el.scrollTop = top;
    });
  });
}

// Where a list stood before a search narrowed it, told of each search
// before the rows change and after.
export class Place {
  #searched: boolean;
  #kept: { of: string; top: number } | null = null;

  constructor(typed: string) {
    this.#searched = !!typed;
  }

  before(typed: string, of: string, top: () => number) {
    if (typed && !this.#searched) this.#kept = { of, top: top() };
    this.#searched = !!typed;
  }

  // Where the list goes back to, or null to stay where it is.
  after(typed: string, of: string): number | null {
    if (typed || !this.#kept) return null;
    const { of: was, top } = this.#kept;
    this.#kept = null;
    return was === of ? top : null;
  }
}
