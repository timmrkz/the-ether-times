// How the Searches tab of Sources says each search, ported from Speaker
// Trail's Searches screen: the words asked in bold, and under them the
// line of what made it, when it was asked or that the next run asks it,
// and what it found, see Searches.svelte.

import type { SearchesPage, SearchRow } from "./api";
import { lastCollected } from "./sources";

// What made a search, as its line starts.
export function madeSaid(r: SearchRow): string {
  switch (r.way) {
    case "story":
      return `Where “${r.from}” started`;
    case "like":
      return `Sites like ${r.from}`;
    default:
      return "Yours";
  }
}

// The line under a search's words: what made it, then the next run or
// when it was last asked, then the pages Exa gave and the sources it
// found. How many of those the user added leads the line on its own, in
// green, as Speaker Trail says a search's connections, see added.
export function searchLine(r: SearchRow, now: Date): string {
  const parts = [madeSaid(r)];
  if (r.paused) parts.push("Paused");
  else if (r.next) parts.push("Next run");
  if (r.asked) parts.push(`asked ${lastCollected(r.asked, now)}`);
  else if (!r.next && !r.paused) parts.push("Not asked yet");
  if (r.failed) parts.push("Failed");
  else if (r.asked) parts.push(plural(r.pages, "page"));
  if (r.found) parts.push(`${r.found} found`);
  return parts.join(" · ");
}

// The green words before the line, empty for a search none of whose
// finds the user added.
export function added(r: SearchRow): string {
  return r.added ? `${r.added} added` : "";
}

// The line over the list, as Speaker Trail's: how many searches, how
// many led to a source the user added, how many are paused.
export function summary(p: SearchesPage): string {
  const parts = [plural(p.all, "search", "searches")];
  if (p.added) parts.push(`${p.added} led to sources you added`);
  if (p.paused) parts.push(`${p.paused} paused`);
  return parts.join(", ");
}

// The rows whose words or what made them hold what was typed.
export function shownSearches(rows: SearchRow[], typed: string): SearchRow[] {
  const q = typed.trim().toLowerCase();
  if (!q) return rows;
  return rows.filter((r) => r.words.toLowerCase().includes(q) || r.from.toLowerCase().includes(q));
}

function plural(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`;
}
