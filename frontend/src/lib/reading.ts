// How the reading time in the head of the preview looks, while Tim tries
// the two, as he asked on 15 December 2026: the numbers alone, or a pill
// whose foot is the bar. The look picked is kept between runs, and the
// numbers are where it starts. See ReadingTime.svelte.

export type Look = "numbers" | "pill";

const KEY = "reading-look";

export function readLook(store: Pick<Storage, "getItem"> | null = storage()): Look {
  try {
    return store?.getItem(KEY) === "pill" ? "pill" : "numbers";
  } catch {
    return "numbers";
  }
}

export function keepLook(look: Look, store: Pick<Storage, "setItem"> | null = storage()) {
  try {
    store?.setItem(KEY, look);
  } catch {
    // A webview without storage simply forgets the look.
  }
}

function storage(): Storage | null {
  return typeof localStorage === "undefined" ? null : localStorage;
}
