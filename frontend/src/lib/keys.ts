import { said } from "./said";
import { actOf, NONE_CHOSEN } from "./shortcuts";

// Who a key belongs to. The workspace takes keys of its own, D, J
// and K, Undo from the menu, but only when nothing else has them: a
// field being typed in has its own keys for its text, and the box over
// the workspace asking something takes every key until it is answered.
// Each place asks it here, so none forgets the box and changes the brief
// behind a box asking whether to remove something.

// A field being typed in holds the keyboard.
export function typing(): boolean {
  const on = document.activeElement as HTMLElement | null;
  const tag = on?.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || !!on?.isContentEditable;
}

// The box over the workspace is asking something, see Confirm.svelte.
export function asking(): boolean {
  return !!document.querySelector("dialog[open]");
}

// The key is not the workspace's.
export function keysElsewhere(): boolean {
  return typing() || asking();
}

// A workspace that is not the one in front of the person takes no keys:
// one out of the page, or inside something inert, takes none, though its
// listeners are still there.
export function asleep(here: Element | null | undefined): boolean {
  return !here || !here.isConnected || !!here.closest("[inert]");
}

// A key pressed alone: no Cmd, Ctrl or Alt, and not a key held down
// repeating. Shift only where withShift says so: a French or Belgian
// keyboard gives its digits only with shift, and a MacBook has no number pad.
export function pressedAlone(
  event: Pick<KeyboardEvent, "metaKey" | "ctrlKey" | "altKey" | "shiftKey" | "repeat">,
  withShift = false,
): boolean {
  if (event.metaKey || event.ctrlKey || event.altKey || event.repeat) return false;
  return withShift || !event.shiftKey;
}

// Escape lets go of the field being typed in, the way it closes a list,
// so the ring goes and the workspace has its keys again. What is typed
// stays, as it does when the field is clicked away from: a report was
// once lost to an Escape. Heard last, so a field or a layer
// that takes Escape for itself, a word being corrected, a list, a pop-up,
// the report while it listens, says so with preventDefault and keeps it.
// It says so itself, since the page may hear the key after it, with nobody
// typing any more, and would clear its search with the same press.
export function escapeLetsGo(e: KeyboardEvent) {
  if (e.key !== "Escape" || e.defaultPrevented || e.isComposing || !typing()) return;
  e.preventDefault();
  const field = document.activeElement as HTMLElement;
  field.blur();
  said(`keys: Escape let go of ${field.getAttribute("aria-label") || field.id || field.tagName.toLowerCase()}`);
}

// caretLeaves takes the caret out of the words with the keyboard, for the
// drafts and the email, which are typed into where they stand. WebKit
// leaves it blinking there when a script lets go of them, and a key that
// is nobody's then types into them and takes the keyboard back: Tim pressed
// Escape on 28 December 2026, saw the caret and pressed it again, which
// closed the story. The app going to the back keeps the caret, as the
// words keep the keyboard. The email's frame runs it as text, see
// lib/emailframe.ts, so it uses nothing of this file.
export function caretLeaves() {
  document.addEventListener("focusout", (e) => {
    const words = e.target as HTMLElement;
    if (!words.isContentEditable || document.activeElement === words) return;
    const sel = getSelection();
    if (sel?.focusNode && words.contains(sel.focusNode)) sel.removeAllRanges();
  });
}

// Escape in a search field with words in it clears it and keeps the
// keyboard there, and the next Escape, on an empty field, lets go of it
// through escapeLetsGo, the way a search field on the Mac does, as Tim
// asked on 11 December 2026.
export function escapeEmpties(e: KeyboardEvent) {
  const field = e.currentTarget as HTMLInputElement | null;
  if (e.key !== "Escape" || e.defaultPrevented || e.isComposing || !field?.value) return;
  e.preventDefault();
  clearSearch(field);
  said(`keys: Escape cleared ${field.getAttribute("aria-label") || field.id || "a search"}`);
}

// Clears a search field the way typing it empty would: the field hears
// it as typed, so what reads it, a list it narrows, a problem said under
// it, follows. Escape does it, and so does the cross at the field's end,
// see SearchField.svelte.
export function clearSearch(field: HTMLInputElement) {
  field.value = "";
  field.dispatchEvent(new Event("input", { bubbles: true }));
}

// A key that moves the focus shows where it went. Where macOS would not
// move it, Tab to a button or an arrow along a row of them, the page moves
// it itself, and WebKit draws no ring on a focus a script moved when the
// focus before it came from a click, see Element::focus in WebKit. Tim
// clicked into the report, pressed Tab, and Report had the focus with no
// ring to show it. Chromium, which the walks drive, rings it anyway, so
// the move asks for the ring and does not leave it to the engine's guess.
export function keyFocus(to: HTMLElement) {
  to.focus({ focusVisible: true });
}

// The slash puts the keyboard in the page's search, as it does in Mail's
// and GitHub's, Tim asked for it on Today and Sources, 11 December 2026,
// or the key chosen for Search in Settings, see lib/shortcuts.ts. Shift
// is let through, since a German keyboard gives the slash with it.
export function findKey(
  event: Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey" | "repeat">,
  chosen: Record<string, string> = NONE_CHOSEN,
): boolean {
  return !event.repeat && actOf(event, chosen) === "search";
}
