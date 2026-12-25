// A link dragged onto the app and let go of outside a field would open in
// place of the app: that is what a web view does with one nothing takes,
// see issue 569. So a drop outside a field does nothing, and the pointer
// says so while it is held. In a field the drop is the field's own, and a
// file is Wails', which keeps it from opening too, see bugs.go. The email's
// frame hears its own drags, so it keeps the same rule, see emailframe.ts.

// The kinds of input that hold no words. A drop on one is taken by nobody.
const NO_WORDS = ["button", "checkbox", "color", "file", "image", "radio", "range", "reset", "submit"];

// takesWords says at is a field words may be dropped into now.
export function takesWords(at: EventTarget | null): boolean {
  const el = at as (Partial<HTMLInputElement> & { parentElement?: HTMLElement | null }) | null;
  if (!el) return false;
  // Over words the drag is on their text, which stands in an element.
  if (!el.tagName) return takesWords(el.parentElement ?? null);
  if (el.tagName === "INPUT" || el.tagName === "TEXTAREA") return !el.readOnly && !el.disabled && !NO_WORDS.includes(el.type ?? "");
  return !!el.isContentEditable;
}

export function dropStays(e: DragEvent) {
  if (takesWords(e.target)) return;
  e.preventDefault();
  if (e.dataTransfer && !e.dataTransfer.types.includes("Files")) e.dataTransfer.dropEffect = "none";
}
