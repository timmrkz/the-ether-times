// The two keys every page with a table hears, Sources, Searches and
// Tags. The slash puts the keyboard in the page's search, as on Today, or
// the key Settings gave Search, see findKey. Escape outside the field
// shows every row again while only those of a kind or another value are
// shown, and keeps the words typed, as Tim asked on 14 December 2026. In
// the field Escape empties it, as it does everywhere. It gives what the
// search says after the key.

import { asleep, findKey, keysElsewhere, pressedAlone } from "./keys";
import { keymap } from "./keymap.svelte";
import { narrowed, widened } from "./narrow";

export function pageKey(e: KeyboardEvent, page: { here?: HTMLElement; field?: HTMLInputElement; typed: string }): string {
  const { here, field, typed } = page;
  if (e.defaultPrevented || keysElsewhere() || asleep(here)) return typed;
  if (e.key === "Escape" && narrowed(typed) && pressedAlone(e)) {
    e.preventDefault();
    return widened(typed);
  }
  if (findKey(e, keymap.chosen)) {
    e.preventDefault();
    field?.focus();
    field?.select();
  }
  return typed;
}
