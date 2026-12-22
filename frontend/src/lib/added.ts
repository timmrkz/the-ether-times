// What the field over a table does with a paste of links, on Sources and
// on Tags, see components/AddField.svelte.
import type { Added } from "./api";

// A paste into the field on one line, its lines parted by a space: a
// text field takes line breaks out and joins the lines, so a list of links
// pasted, as Tim asked to add on 21 December 2026, would run together.
export function oneLine(text: string): string {
  return text.replace(/\s*[\r\n]+\s*/g, " ").trim();
}

// What adding left for the field to say: why the links not added were
// not, or that every link was there already, one for a single link and
// many for several.
export function addedProblem(r: Added, one: string, many: string): string {
  if (r.left) return r.why;
  if (!r.added && r.there) return r.there === 1 ? one : many;
  return "";
}
