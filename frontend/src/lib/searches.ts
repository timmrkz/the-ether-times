// How the Searches page says each search, ported from Speaker Trail's
// Searches screen: the words asked in bold, and under them the line of
// what made it, when it was asked or that the next run asks it, and what
// it found, under the head of its group, see screens/Searches.svelte.

import type { SearchesPage, SearchRow } from "./api";
import { lastCollected } from "./sources";

// What made a search, as its line starts.
export function madeSaid(r: SearchRow): string {
  switch (r.way) {
    case "story":
      return `Where “${r.from}” started`;
    case "like":
      return `Sites like ${r.from}`;
    case "built":
      return `Built in: ${r.from}`;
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
  if (r.asked && !r.failed) parts.push(plural(r.pages, "page"));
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
// While a search is typed, the line counts what it holds of all, 0 of
// 11 searches, so it never says 11 over an empty list.
export function summary(p: SearchesPage, typed = "", matched = p.all): string {
  const parts = [typed.trim() ? `${matched} of ${plural(p.all, "search", "searches")}` : plural(p.all, "search", "searches")];
  if (p.added) parts.push(`${p.added} led to sources you added`);
  if (p.paused) parts.push(`${p.paused} paused`);
  return parts.join(", ");
}

// The groups the rows come in, in the order Go sends them: what the next
// run asks, in its order, then those asked before, the newest first,
// then those no run had room for yet, then the paused. Each group has a
// head over its rows, so the order says itself, and title says more on
// hover.
export type Group = "next" | "asked" | "waiting" | "paused";
export const groups: Record<Group, { label: string; title: string }> = {
  next: { label: "Next run", title: "The next Find sources asks these, in this order: yours, the app's, the stories, then sites like those you read" },
  asked: { label: "Asked", title: "Asked before, the newest first. Yours, the app's and sites like yours are asked again once 20 briefs have gone out" },
  waiting: { label: "Waiting", title: "Not asked yet. A run asks at most 12 searches, so these wait for a run with room" },
  paused: { label: "Paused", title: "Runs leave these out until you resume them" },
};
export function groupOf(r: SearchRow): Group {
  if (r.paused) return "paused";
  if (r.next) return "next";
  return r.asked ? "asked" : "waiting";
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
  if (!words) return [];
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
