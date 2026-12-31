// The one drag of the app: a story's row, a source's pill and a sentence
// or the title of a draft are all held, carried and let go of by this. It
// knows what they share, and what each means by it is handed over in Does:
//
// - A press that does not move is a click. It is a drag once it moved
//   4 px from where it went down.
// - What is held takes the pointer once it moves and not before, so the
//   drag is kept wherever the pointer goes, and a press that stays a
//   click is still the click of what was pressed.
// - The hand is followed on the window, from the press to the let go. A
//   row held moves in the list as the others make room, which lets go of
//   the pointer it took, and a press near an edge that leaves it at once
//   is still a drag. So is the let go: one beside what was pressed ends
//   the press, and nothing is left in a hand that is empty.
// - The let go of a drag sends a click too, which is none of the hand's,
//   see dropped.
// - Escape calls a drag off with nothing changed, as it does on the Mac,
//   before Today reads the key, which would close the story. So does the
//   system taking the pointer away.
//
// Made in a component, which it ends with.

import type { Group } from "./today";

// lifted says whether a press has moved far enough to be a drag.
function lifted(x: number, y: number, e: { clientX: number; clientY: number }): boolean {
  return Math.hypot(e.clientX - x, e.clientY - y) >= 4;
}

// What the hand holds: the element, where the hand is, where in the
// element it took it and how large that was, and whether it has moved.
export type Hand = { el: HTMLElement; x: number; y: number; dx: number; dy: number; width: number; height: number; moved: boolean };

type Does<T> = {
  // Whether what is held can be dragged at all, asked until it moves. A
  // press on what cannot is a click, however far it goes.
  lifts?: (held: T & Hand) => boolean;
  // Each move of a drag, its first one too, with held.x and y the hand.
  follow: (held: T & Hand, e: PointerEvent) => void;
  // Let go of after a drag.
  drop: (held: T & Hand) => void;
  // Let go of without one.
  click?: (held: T & Hand, e: PointerEvent) => void;
  // Called off, by Escape or by the system.
  off?: () => void;
};

// tabAt is the tab of a list under a point of the window, for what is let go
// of over it, see Tabs.svelte, null for none.
export function tabAt(x: number, y: number): Group | null {
  return (document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-tab]")?.dataset.tab as Group | undefined) ?? null;
}

export class Drag<T extends object> {
  // What is held, from the press on, null with the hand empty.
  held = $state<(T & Hand) | null>(null);
  // Whether a drag has just ended, for the click its let go sends.
  dropped = false;
  #does: Does<T>;
  #heard: AbortController | null = null;

  constructor(does: Does<T>) {
    this.#does = does;
    $effect(() => () => this.#end());
  }

  // start is the press, with what it is on. Only the main button holds.
  start(e: PointerEvent, what: T) {
    if (e.button !== 0) return;
    this.#end();
    this.dropped = false;
    const el = e.currentTarget as HTMLElement;
    const box = el.getBoundingClientRect();
    this.held = {
      ...what,
      el,
      x: e.clientX,
      y: e.clientY,
      dx: e.clientX - box.left,
      dy: e.clientY - box.top,
      width: box.width,
      height: box.height,
      moved: false,
    };
    this.#heard = new AbortController();
    const { signal } = this.#heard;
    window.addEventListener("pointermove", (e) => this.#move(e), { signal });
    window.addEventListener("pointerup", (e) => this.#letGo(e), { signal });
    window.addEventListener("pointercancel", () => this.#cancel(), { signal });
    window.addEventListener("keydown", (e) => this.#key(e), { signal, capture: true });
  }

  #move(e: PointerEvent) {
    const held = this.held;
    if (!held) return;
    if (!held.moved) {
      if (!lifted(held.x, held.y, e) || this.#does.lifts?.(held) === false) return;
      held.el.setPointerCapture?.(e.pointerId);
      held.moved = true;
    }
    held.x = e.clientX;
    held.y = e.clientY;
    this.#does.follow(held, e);
  }

  #letGo(e: PointerEvent) {
    const held = this.held;
    this.#end();
    if (held && !held.moved) return this.#does.click?.(held, e);
    // Of a drag, or of one called off before. The click comes right
    // after it, before the next frame.
    this.dropped = true;
    requestAnimationFrame(() => (this.dropped = false));
    if (held) this.#does.drop(held);
  }

  // The button is still down, so the let go is waited for.
  #key(e: KeyboardEvent) {
    if (e.key !== "Escape" || !this.held?.moved) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    this.held = null;
    this.#does.off?.();
  }

  #cancel() {
    this.#end();
    this.#does.off?.();
  }

  #end() {
    this.held = null;
    this.#heard?.abort();
    this.#heard = null;
  }
}
