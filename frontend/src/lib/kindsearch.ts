// The kind a search asks for, kind:forum on Sources and kind:data on
// Today, the way Finder's search reads kind:pdf, and the words around it.
// It stands in the search as typed words do, so what narrows a list is
// always read there, and the field's cross and Escape take it away.
const kindWord = /(?:^|\s)kind:(\S*)/i;
const around = (typed: string) => typed.replace(new RegExp(kindWord, "gi"), " ").trim().replace(/\s+/g, " ");
export function asked(typed: string): { kind: string; words: string } {
  return { kind: (typed.match(kindWord)?.[1] ?? "").toLowerCase(), words: around(typed).toLowerCase() };
}

// What a click on a kind makes of the search: the rows of that kind
// alone, with the words typed kept, and all kinds again when it is the
// kind asked for already, as Tim asked on 14 December 2026.
export function withKind(typed: string, kind: string): string {
  const rest = around(typed);
  if (asked(typed).kind === kind.toLowerCase()) return rest;
  return [`kind:${kind.toLowerCase()}`, rest].filter(Boolean).join(" ");
}
