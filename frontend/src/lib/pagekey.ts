// The two keys every page with a search hears, but Today, which has more.
// The slash puts the keyboard in the page's search, as on Today, or
// the key Settings gave Search, see findKey. Escape clears the search with
// the keyboard anywhere, see escapeClears, and in the field it empties it,
// as it does everywhere. It gives what the search says after the key.

import { asleep, findKey, keysElsewhere, pressedAlone } from "./keys";
import { keymap } from "./keymap.svelte";
import { narrowed, widened } from "./narrow";
import { said } from "./said";

// Escape outside the field clears the search, as Tim asked of Today on 29
// December 2026, where he had to click into the field first. The other pages
// do the same, so Escape means one thing everywhere. While only the rows of
// a kind or another value are shown it takes that away and keeps the words
// typed, as he asked on 14 December, and the next Escape takes the words.
export function escapeClears(typed: string, field?: HTMLInputElement): string {
  const left = narrowed(typed) ? widened(typed) : "";
  said(`keys: Escape ${left ? "kept only the words of" : "cleared"} ${field?.getAttribute("aria-label") ?? "a search"}`);
  return left;
}

export function pageKey(e: KeyboardEvent, page: { here?: HTMLElement; field?: HTMLInputElement; typed: string }): string {
  const { here, field, typed } = page;
  if (e.defaultPrevented || keysElsewhere() || asleep(here)) return typed;
  if (e.key === "Escape" && typed && pressedAlone(e)) {
    e.preventDefault();
    return escapeClears(typed, field);
  }
  if (findKey(e, keymap.chosen)) {
    e.preventDefault();
    field?.focus();
    field?.select();
  }
  return typed;
}
