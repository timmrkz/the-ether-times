// How the Searches page says each search, ported from Speaker Trail's
// Searches screen: what it is about on one line, and in a column each its
// kind, when it was asked and what it found, on the tab of its list, see
// screens/Searches.svelte.

import type { ExcludedSite, SearchesPage, SearchRow } from "./api";
import { asked, narrowed, says, type Values } from "./narrow";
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

// Whether r can be paused or resumed: every row of every tab but Asked,
// whose searches are over, see groupOf. One tab never holds rows with
// Pause and rows without, which read as a fault to Tim.
export const canPause = (r: SearchRow): boolean => groupOf(r) !== "asked";

// Whether the pages of a search's last asking are known.
export const answered = (r: SearchRow): boolean => !!r.asked && !r.failed;

// The columns of every list of searches. A list starts by when its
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

// Whether r is a question research left open. Those stand on a tab
// of their own, see lib/openquestions.ts, and in no list of searches for
// sources, where Tim could not find them on 24 December 2026.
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

// The tabs of Searches, one list on each, as on Sources and Tags: what
// the next run asks, in its order, what a later run asks, whether for the
// first time or again, what was asked and is over, what is paused, the
// questions research searched for, under the cards that count them, and
// the sites the searches leave out. They stood under each other on one
// long page before, and Tim asked for a tab each on 24 December 2026.
export type Group = "next" | "waiting" | "asked" | "paused";
export type SearchesTab = Group | "questions" | "sites";
export const tabs: [SearchesTab, string][] = [
  ["next", "Next"],
  ["waiting", "Waiting"],
  ["asked", "Asked"],
  ["paused", "Paused"],
  ["questions", "Questions"],
  ["sites", "Sites left out"],
];
export function groupOf(r: SearchRow): Group {
  if (r.paused) return "paused";
  if (r.next) return "next";
  return r.again ? "waiting" : "asked";
}

// The searches for sources a tab lists, none on the other two.
export const listOf = (rows: SearchRow[], tab: SearchesTab): SearchRow[] => rows.filter((r) => !isQuestion(r) && groupOf(r) === tab);

// What each tab holds, asked questions of the week the cards show.
export function counts(p: SearchesPage, questions: number): Record<SearchesTab, number> {
  const n = (tab: Group) => listOf(p.searches, tab).length;
  return { next: n("next"), waiting: n("waiting"), asked: n("asked"), paused: n("paused"), questions, sites: p.excluded.length };
}

// What a tab with nothing on it says, and how something gets there.
export const nothing: Record<Exclude<SearchesTab, "questions">, { head: string; line: string }> = {
  next: { head: "Nothing is due", line: "The next story you take in writes a search. Type words into the field above and press Return to add one of your own." },
  waiting: { head: "Nothing waits", line: "Searches a later run asks, for the first time or again, show here." },
  asked: { head: "Nothing was asked yet", line: "Searches that were asked and are over show here for a month." },
  paused: { head: "Nothing is paused", line: "A search you pause is left out of every run until you resume it here." },
  sites: { head: "No site is left out", line: "Type one like coindesk.com into the field above and press Return, and no search finds it." },
};

// What a search can ask for of a row of the searches for sources, see
// lib/narrow.ts. The questions add what became of them.
const values: Values<SearchRow> = { kind: kindOf };

// The rows whose words or what made them hold what was typed, of the kind
// asked for, kind:yours.
export function shownSearches(rows: SearchRow[], typed: string, of: Values<SearchRow> = values): SearchRow[] {
  const want = asked(typed);
  const q = want.words;
  return rows.filter((r) => says(want, of, r) && (!q || r.words.toLowerCase().includes(q) || r.from.toLowerCase().includes(q)));
}

// The sites left out as the last tab lists them, those that hold what was
// typed, and their one column.
export const shownSites = (sites: ExcludedSite[], typed: string): ExcludedSite[] => {
  const q = asked(typed).words;
  return sites.filter((s) => !narrowed(typed) && (s.site.includes(q) || s.site === siteTyped(q)));
};
export const siteColumns: Column<ExcludedSite>[] = [{ key: "site", label: "Site", share: 100, least: 12, words: (s) => s.site }];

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
  if (!words || narrowed(words)) return [];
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
