// What narrows a list to the rows that say one value, kind:forum or
// health:paused on Sources and kind:data on Today, the way Finder's search
// reads kind:pdf, and the words around it. It stands in the search as typed
// words do, so what narrows a list is always read there, and the field's
// cross and Escape take it away. A kind alone could be asked for until Tim
// clicked Paused on Sources on 28 December 2026 and nothing happened: every
// column that holds one of a few values is asked for the same way, two of
// them at once too. A value of several words stands in quotes,
// answer:"not found".

// The columns that can be asked for, by the name each has in the search.
// Any other word with a colon is a word, like the start of a link.
export type Narrows = "kind" | "health" | "answer" | "area" | "headline" | "came";
const names: Record<Narrows, true> = { kind: true, health: true, answer: true, area: true, headline: true, came: true };
const asking = new RegExp(`(?:^|\\s)(${Object.keys(names).join("|")}):("[^"]*"?|\\S*)`, "gi");

// What each column of a table a search can ask for says of a row.
export type Values<R> = Partial<Record<Narrows, (r: R) => string>>;

// The values a search asks for, in small letters, none for one still being
// typed, health:, and the words around them.
//
// Every pill of a table and every row of its list asks what the same
// search says, so the last one read is kept.
export type Asked = Readonly<{ values: Readonly<Partial<Record<Narrows, string>>>; words: string }>;
let last: { typed: string; of: Asked } = { typed: "", of: { values: {}, words: "" } };
export function asked(typed: string): Asked {
  if (typed !== last.typed) last = { typed, of: read(typed) };
  return last.of;
}
function read(typed: string): Asked {
  const values: Partial<Record<Narrows, string>> = {};
  for (const [, name, value] of typed.matchAll(asking)) {
    const said = value.replaceAll('"', "").trim().toLowerCase();
    if (said) values[name.toLowerCase() as Narrows] = said;
  }
  return { values, words: typed.replace(asking, " ").trim().replace(/\s+/g, " ").toLowerCase() };
}

// Whether a search asks for a value of any column.
export const narrowed = (typed: string): boolean => Object.keys(asked(typed).values).length > 0;

// Whether r says every value asked for. A table without the column asked
// for has no such row.
export function says<R>(of: Asked, values: Values<R>, r: R): boolean {
  return Object.entries(of.values).every(([name, value]) => values[name as Narrows]?.(r).toLowerCase() === value);
}

// The search without the values asked for, but for those of the columns
// kept, with the words typed as they are.
export function widened(typed: string, kept: Narrows[] = []): string {
  return typed
    .replace(asking, (all, name: string) => (kept.includes(name.toLowerCase() as Narrows) ? all : " "))
    .trim()
    .replace(/\s+/g, " ");
}

// What a click on a value makes of the search: the rows that say it alone,
// with the words typed and the values of other columns kept, and every
// value of its column again when it is the one asked for already, as Tim
// asked of a kind on 14 December 2026.
export function withOnly(typed: string, name: Narrows, value: string): string {
  const said = value.toLowerCase();
  const others = (Object.keys(names) as Narrows[]).filter((n) => n !== name);
  const rest = widened(typed, others);
  if (asked(typed).values[name] === said) return rest;
  return [`${name}:${/\s/.test(said) ? `"${said}"` : said}`, rest].filter(Boolean).join(" ");
}
