// How adding what was pasted into the field over a table went, on Sources
// and on Tags, see components/AddField.svelte, AddSources in sources.go
// and AddTags in tags.go: how many were added, how many were there
// already, and the links not added, which stay in the field with why.
export interface Added {
  added: number;
  there: number;
  left: string;
  why: string;
}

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
