// How the Searches page says each search, ported from Speaker Trail's
// Searches screen: what it is about on one line, and in a column each its
// kind, when it was asked and what it found, under the head of its group,
// see screens/Searches.svelte.

import type { SearchesPage, SearchRow } from "./api";
import { asked } from "./kindsearch";
import { timeOf, type Column } from "./table";

// What a search is about, its row's one line: the headline of the story it
// was made from, the maker whose site it looks for, or the words asked,
// where those say more, a question, a search of the user's or one the app
// comes with. What it looks for there is its kind. A second line said the
// kind again in more words, and Tim found the rows crowded on 24 December
// 2026.
export function nameOf(r: SearchRow): string {
  return (r.way === "story" || r.way === "like" || r.way === "home") && r.from ? r.from : r.words;
}

// The kind of a search, in a word, which a click on it shows alone. A
// question that asks for a number over time is Data: what the app has no
// source of yet, so a click on one lists all the data wanted.
const kinds: Record<SearchRow["way"], string> = { story: "Origin", gap: "Question", like: "Similar", home: "Home", built: "Built-in", yours: "Yours" };
export const kindOf = (r: SearchRow): string => (r.data ? "Data" : kinds[r.way]);

// Whether r can be paused or resumed: every row of every list but Asked,
// whose searches are over, see groupOf. One list never holds rows with
// Pause and rows without, which read as a fault to Tim.
export const canPause = (r: SearchRow): boolean => groupOf(r) !== "asked";

// Whether the pages of a search's last asking are known.
export const answered = (r: SearchRow): boolean => !!r.asked && !r.failed;

// The columns of every list on Searches. A list starts by when its
// searches were asked, the newest first. Those the next run asks have no
// time of their own there, so they keep the order it takes them in, which
// is what Next says. Every column has a floor of its own rather than that
// of what it holds, fit, so the columns of the lists stand under each
// other in a narrow window too.
export const columns: Column<SearchRow>[] = [
  { key: "words", label: "Search", share: 46, least: 12, words: nameOf },
  { key: "kind", label: "Kind", share: 12, least: 6, words: kindOf },
  { key: "asked", label: "Asked", share: 12, least: 5, given: true, amount: (r) => (r.next ? null : timeOf(r.asked)) },
  { key: "pages", label: "Pages", share: 10, least: 4, n: true, amount: (r) => (answered(r) ? r.pages : null) },
  { key: "found", label: "Found", share: 10, least: 4, n: true, amount: (r) => (r.asked ? r.found : null) },
  { key: "added", label: "Added", share: 10, least: 4, n: true, amount: (r) => (r.asked ? r.added : null) },
];
export const numbersSaid =
  "Origin looks for where a story started, Similar for more news like it and Home for the own site of who made the news. Pages is how many Exa gave the last time. Found is how many sources a search led to, and Added how many of those you added.";

// Whether r is a question research left open. Those stand under the cards
// that count them, see lib/openquestions.ts, and in no list of searches
// for sources, where Tim could not find them on 24 December 2026.
export const isQuestion = (r: SearchRow): boolean => r.way === "gap";

// Whether a search's words are a story's: Find sources made it from the
// words a story started with, from a story the user took in, or from a
// question research on a story could not answer. The row marks them data-private, so the
// log never holds them, see lib/said.ts.
export function ownedByStory(r: SearchRow): boolean {
  return r.way === "story" || r.way === "gap" || r.way === "like";
}

// The label of a button on a search's row, Pause, Resume or Remove, which
// VoiceOver reads out. The log takes the button's data-log, which has no
// words of a search. A story's search is named without its words here
// too, issue 226.
export function actLabel(act: string, r: SearchRow): string {
  return ownedByStory(r) ? `${act} this search` : `${act} ${r.words}`;
}

// The line over the list, as Speaker Trail's: how many searches, how
// many led to a source the user added, how many are paused.
// While a search is typed, the line counts what it holds of all, 0 of
// 11 searches, so it never says 11 over an empty list.
export function summary(p: SearchesPage, typed = "", matched = p.all): string {
  const parts = [typed.trim() ? `${matched} of ${plural(p.all, "search", "searches")}` : plural(p.all, "search", "searches")];
  if (p.added) parts.push(`${p.added} led to sources you added`);
  if (p.paused) parts.push(`${p.paused} paused`);
  return parts.join(", ");
}

// The groups the rows come in: what the next run asks, in its order, then
// those a later run asks, whether for the first time or again, then the
// paused, and last those that were asked and are over, the newest first.
// Each group is a list under its head, so the order says itself, with no
// hover text, as Tim asked on 13 December 2026.
export type Group = "next" | "waiting" | "paused" | "asked";
export const groups: Record<Group, { label: string }> = {
  next: { label: "Next" },
  waiting: { label: "Waiting" },
  paused: { label: "Paused" },
  asked: { label: "Asked" },
};
export function groupOf(r: SearchRow): Group {
  if (r.paused) return "paused";
  if (r.next) return "next";
  return r.again ? "waiting" : "asked";
}

// The rows in their lists, each list a card of its own under its head,
// as Tim asked on 13 December 2026. With
// withNext, Next is there even with no row in it, so it never seems
// gone, as Tim asked the same day: while nothing is typed, and while the
// field offers to add, since what is added goes there first.
export function sections(rows: SearchRow[], withNext: boolean): { group: Group; rows: SearchRow[] }[] {
  // Each row goes to its group's list, keeping its place among the
  // others there, so a row paused this frame, before the page is read
  // again, moves to Paused at once and no list is ever there twice.
  const order: Group[] = ["next", "waiting", "paused", "asked"];
  const by = new Map<Group, SearchRow[]>(order.map((g) => [g, []]));
  for (const r of rows) by.get(groupOf(r))!.push(r);
  return order.filter((g) => by.get(g)!.length > 0 || (g === "next" && withNext)).map((g) => ({ group: g, rows: by.get(g)! }));
}

// The rows whose words or what made them hold what was typed, of the kind
// asked for, kind:yours.
export function shownSearches(rows: SearchRow[], typed: string): SearchRow[] {
  const { kind, words: q } = asked(typed);
  return rows.filter((r) => (!kind || kindOf(r).toLowerCase() === kind) && (!q || r.words.toLowerCase().includes(q) || r.from.toLowerCase().includes(q)));
}

function plural(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`;
}

// What the one field at the top of Searches offers for what is typed, as
// Tim picked on 13 December 2026: the list narrows to what holds it, and
// the rows over it act on it. A site, coindesk.com, is offered first to
// leave out of every search, unless it is left out already. The words
// are offered as a search of the user's, unless a search asks them
// already, which then shows in the list, so a search is never there
// twice. Nothing typed offers nothing, so nothing empty is ever added.
export type Offer = { kind: "leave"; site: string } | { kind: "add"; words: string };
export function offers(rows: SearchRow[], excluded: string[], typed: string): Offer[] {
  const words = typed.split(/\s+/).filter(Boolean).join(" ");
  if (!words || asked(words).kind) return [];
  const out: Offer[] = [];
  const site = siteTyped(words);
  if (site && !excluded.includes(site)) out.push({ kind: "leave", site });
  if (!rows.some((r) => r.words.toLowerCase() === words.toLowerCase())) out.push({ kind: "add", words });
  return out;
}

// The site typed, read as sources.Excluded reads it on the Go side: the
// host of a link or the name of a site, lower case and with no www., and
// "" for words that are no site.
export function siteTyped(typed: string): string {
  let t = typed.trim().toLowerCase();
  if (!t || /\s/.test(t)) return "";
  if (!t.includes("://")) t = `https://${t}`;
  let host: string;
  try {
    const u = new URL(t);
    if (u.username || u.password) return "";
    host = u.hostname;
  } catch {
    return "";
  }
  host = host.replace(/^www\./, "");
  if (!host.includes(".") || host.startsWith(".") || host.endsWith(".") || /[ _]/.test(host)) return "";
  return host;
}
