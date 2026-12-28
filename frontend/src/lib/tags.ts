// A tag in the words of a draft, as internal/store's tags.go reads it:
// @ and the handle of a tag Tim keeps, X's where there is one and
// Farcaster's where there is not, where a word starts. One tag a draft,
// the first: any other goes out as the name. And the @ list a draft
// offers while a handle is typed, see
// docs/decisions/2026-12-20-tags-in-the-brief.md.

import type { TagRow } from "./api";
import { asked, says, type Values } from "./narrow";
import { matches } from "./match";
import { timeOf, type Column } from "./table";

// Where a tag's token stands in a text, in UTF-16 units, as the DOM
// counts.
export interface TagSpan {
  tag: TagRow;
  start: number;
  end: number;
}

// An @ and the handle after it, where a word starts, as store.token.
const token = /(^|[^\p{L}\p{N}_@./-])@([A-Za-z0-9_][A-Za-z0-9_.-]*)/gu;

const key = (handle: string) => handle.replace(/^@/, "").toLowerCase();

// The tag whose token handle is, in any case, as Go's Tags.tagOf: no two
// tags kept have the same one.
export function tagOf(tags: TagRow[], handle: string): TagRow | undefined {
  const k = key(handle);
  return tags.find((t) => key(t.handle) === k);
}

// Every token in text of a tag Tim keeps, in order.
export function findTags(text: string, tags: TagRow[]): TagSpan[] {
  const out: TagSpan[] = [];
  for (const m of text.matchAll(token)) {
    const start = (m.index ?? 0) + m[1].length;
    let end = start + 1 + m[2].length;
    while (end > start + 2 && ".-".includes(text[end - 1])) end--;
    const handle = text.slice(start + 1, end);
    const tag = tagOf(tags, handle);
    if (!tag) continue;
    out.push({ tag, start, end });
  }
  return out;
}

// A cashtag, $ETH, which X makes a link of: a $ with a letter right after
// it, after no letter, digit, _ or $, as Go's store.Cashtags.
const cashtag = /(^|[^\p{L}\p{N}_$])(\$[A-Za-z][A-Za-z0-9]*)/gu;

// Where every cashtag of text stands, in order.
export function findCashtags(text: string): { start: number; end: number }[] {
  return [...text.matchAll(cashtag)].map((m) => {
    const start = (m.index ?? 0) + m[1].length;
    return { start, end: start + m[2].length };
  });
}

// The one tag a draft has, its first.
export function firstTag(text: string, tags: TagRow[]): TagSpan | null {
  return findTags(text, tags)[0] ?? null;
}

// The handle at the caret: an @ where a word starts and the letters of
// the handle around the caret, those after it too, so a list opened in
// the middle of @Arbitrum answers Arbitrum, as Tim asked on 21 December
// 2026. start is the @ and end where the handle ends, what a pick puts
// the tag in place of. Null when the caret is in no such word, and past
// a tag of tags, in the full stop its sentence ends on.
export function typing(text: string, caret: number, tags: TagRow[] = []): { start: number; end: number; query: string } | null {
  const before = text.slice(0, caret);
  const m = /(^|[^\p{L}\p{N}_@./-])@([A-Za-z0-9_.-]*)$/u.exec(before);
  if (!m) return null;
  const start = m.index + m[1].length;
  const after = /^[A-Za-z0-9_.-]*/.exec(text.slice(caret))![0];
  if (findTags(text, tags).some((s) => s.start === start && s.end < caret)) return null;
  return { start, end: caret + after.length, query: m[2] + after };
}

// A name or a handle by its letters and digits alone: a name is written
// ether.fi in a draft, EtherFi as the tag and ether_fi as the handle.
const plain = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, "");

// How well a tag answers query, by its name and its handles: 0 when one
// starts with it, 1 when one holds its letters in order, as a list's
// search field matches, see match.ts, with a dot, an underscore or a
// hyphen or without, as Tim asked on 24 December 2026, and -1 when none
// does.
function answers(t: TagRow, query: string): number {
  const q = plain(query);
  const words = [t.name, t.x, t.farcaster].filter((w) => w);
  if (!q) return 1;
  if (words.some((w) => plain(w).startsWith(q) || w.split(/\s+/).some((p) => plain(p).startsWith(q)))) return 0;
  return words.some((w) => matches(w, q)) ? 1 : -1;
}

// The tags the @ list offers for query: those a draft may tag now, free,
// that answer it, those that start with it first, at most most.
export function offered(tags: TagRow[], query: string, most = 6): TagRow[] {
  return tags
    .filter((t) => t.free && answers(t, query) >= 0)
    .sort((a, b) => answers(a, query) - answers(b, query) || a.name.localeCompare(b.name))
    .slice(0, most);
}

// One change to a text: the words put in place of what stood from
// start to end.
export interface Edit {
  start: number;
  end: number;
  words: string;
}

// The edits that put tag in place of what was typed from start to end,
// its token and a space where words go on, and the draft's tag before, if it had one,
// back to its name, since a draft tags one: in the order they are made,
// the later in the text first, so the place of each still holds when it
// is made, and where the caret goes once they are, after the space.
export function tagEdits(text: string, start: number, end: number, tag: TagRow, tags: TagRow[]): { edits: Edit[]; caret: number } {
  const put = `@${tag.handle}`;
  // A space after it, unless one is there, which the caret goes after,
  // or the sentence goes on with a mark, which it stays before.
  const next = text[end] ?? "";
  const space = next === "" || /[\p{L}\p{N}]/u.test(next);
  const edits: Edit[] = [{ start, end, words: put + (space ? " " : "") }];
  let caret = start + put.length + (space || /\s/.test(next) ? 1 : 0);
  const had = findTags(text, tags).find((s) => s.end <= start || s.start >= end);
  if (had) {
    const named = { start: had.start, end: had.end, words: had.tag.name };
    if (had.start >= end) edits.unshift(named);
    else {
      edits.push(named);
      caret += had.tag.name.length - (had.end - had.start);
    }
  }
  return { edits, caret };
}

// edited is text with the edits made, in their order.
export function edited(text: string, edits: Edit[]): string {
  return edits.reduce((t, e) => t.slice(0, e.start) + e.words + t.slice(e.end), text);
}

// text with the tag of span put back to its name, as Remove tag does.
export function withoutTag(text: string, span: TagSpan): string {
  return text.slice(0, span.start) + span.tag.name + text.slice(span.end);
}

// A profile link as Go's store.ParseProfile reads it, which has the last
// word: x.com, twitter.com, farcaster.xyz and warpcast.com, with or
// without https.
const profile = /^(?:https?:\/\/)?(?:www\.|mobile\.)?(x\.com|twitter\.com|farcaster\.xyz|warpcast\.com)\/@?([A-Za-z0-9_.-]+)\/?\S*$/i;

// The columns of a tab of Tags: when a brief last tagged them on Tags,
// and on Suggested how the app met the account and in which story.
export type TagsTab = "tags" | "suggested";
export function columnsOf(tab: TagsTab): Column<TagRow>[] {
  if (tab === "suggested") {
    return [
      { key: "name", label: "Name", share: 22, least: 10, words: (r) => r.name },
      { key: "x", label: "X", share: 16, least: 8, words: (r) => r.x },
      { key: "farcaster", label: "Farcaster", share: 16, least: 8, words: (r) => r.farcaster },
      { key: "kind", label: "Kind", share: 12, fit: true, words: (r) => r.met },
      { key: "from", label: "From the story", share: 34, least: 12, words: (r) => r.from },
    ];
  }
  return [
    { key: "name", label: "Name", share: 34, least: 10, words: (r) => r.name },
    { key: "x", label: "X", share: 22, least: 8, words: (r) => r.x },
    { key: "farcaster", label: "Farcaster", share: 22, least: 8, words: (r) => r.farcaster },
    { key: "tagged", label: "Last tagged", share: 22, fit: true, amount: (r) => timeOf(r.tagged) },
  ];
}

// What a search can ask for of a row, see lib/narrow.ts.
const values: Values<TagRow> = { kind: (r) => r.met };

// The rows what was typed finds: those whose name, account or story
// holds the words, an account with or without its @, of the kind asked
// for, kind:posted, and with links pasted those of the accounts they
// name, so a link says at once whether it is a tag already.
export function shownTags(rows: TagRow[], typed: string): TagRow[] {
  const links = typed.split(/[\s,;]+/).flatMap((p) => {
    const m = profile.exec(p);
    return m ? [{ x: /^(x|twitter)\.com$/i.test(m[1]), handle: m[2].toLowerCase() }] : [];
  });
  if (links.length) return rows.filter((r) => links.some((l) => (l.x ? r.x : r.farcaster).toLowerCase() === l.handle));
  const of = asked(typed);
  const { words } = of;
  return rows.filter(
    (r) => says(of, values, r) && (!words || [r.name, r.x && `@${r.x}`, r.farcaster && `@${r.farcaster}`, r.from].some((w) => w.toLowerCase().includes(words))),
  );
}

// When a brief last tagged them, as the Tags page says it: Never, or
// the day, 18 December.
export function taggedSaid(at: string | null): string {
  if (!at) return "Never";
  return new Date(at).toLocaleDateString("en-GB", { day: "numeric", month: "long", timeZone: "Europe/Berlin" });
}

// A tag's handle on X and on Farcaster, as a row and the menu say them.
export const handleSaid = (h: string) => (h ? `@${h}` : "—");

// Where a draft's story stands among the tags of its brief: whether it
// is in the brief, which is still to go out, the handles the brief's
// other stories tag, as Go's brief.Tagging reads them, how many a brief
// sends, and how many cashtags its post may hold, 0 for as many as it
// likes.
export interface Tagging {
  inBrief: boolean;
  others: string[];
  most: number;
  cashtags: number;
}

// The tagging of the story id as Today tells it.
export function taggingOf(t: { in_brief: { id: string }[]; tagging: Record<string, string>; tags_a_brief: number; cashtags_a_post: number; went: string } | null, id: string): Tagging {
  const inBrief = !!t && !t.went && t.in_brief.some((r) => r.id === id);
  const others = Object.entries(t?.tagging ?? {})
    .filter(([s]) => s !== id)
    .map(([, h]) => h.toLowerCase());
  return { inBrief, others, most: t?.tags_a_brief ?? 2, cashtags: inBrief ? (t?.cashtags_a_post ?? 0) : 0 };
}

// Whether the brief is full of tags for this story: its other stories
// tag as many as a brief sends, so the @ list offers no more names, as
// Tim asked on 21 December 2026.
export function tagsFull(g: Tagging): boolean {
  return g.inBrief && g.others.length >= g.most;
}

// Why the tag tag in a draft of the story would go out as its name, not
// tagged, in the words its menu and the @ list say, or empty when it is
// tagged: a brief tagged them in the last ten days, another story tags
// them, or the brief is full. Red alone told Tim nothing, and the @ list
// left out a name he had just seen on Tags, as he found on 27 December
// 2026. It stands beside the name, so it is as short as it can be, as he
// asked on 28 December. A story outside the brief has only the first
// against it.
export function whyOut(tag: TagRow, g: Tagging): string {
  if (!tag.free) return tag.again ? `Not until ${dayOf(tag.again)}` : "Tagged lately";
  if (g.inBrief && g.others.includes(tag.handle.toLowerCase())) return "In another story";
  return tagsFull(g) ? `${g.most} tagged already` : "";
}

// The day of at in Berlin.
const dayOf = (at: string) => new Date(at).toLocaleDateString("en-GB", { day: "numeric", month: "short", timeZone: "Europe/Berlin" });

// Whether that tag would go out as its name, which Today shows in red. A
// story outside the brief tags as it likes until it is taken in.
export function staysOut(tag: TagRow, g: Tagging): boolean {
  return g.inBrief && whyOut(tag, g) !== "";
}

// What is coloured in a text, from start to end, and out in the red of
// what does not go out as typed.
export interface Mark {
  start: number;
  end: number;
  out: boolean;
}

// marksIn is what is coloured in the headline and the blurb of a story
// as they are typed: the tag of the blurb, its first, and the cashtags of
// both, which are one post, so those of the blurb count on from the
// headline's.
export function marksIn(words: { headline: string; blurb: string }, tags: TagRow[], g: Tagging): { headline: Mark[]; blurb: Mark[] } {
  let n = 0;
  const cash = (text: string) => findCashtags(text).map((at) => ({ ...at, out: g.cashtags > 0 && ++n > g.cashtags }));
  const tag = firstTag(words.blurb, tags);
  const headline = cash(words.headline);
  return { headline, blurb: [...(tag ? [{ start: tag.start, end: tag.end, out: staysOut(tag.tag, g) }] : []), ...cash(words.blurb)] };
}

// The tags the @ list of the story offers for query: none once the
// brief is full, and none another story of the brief tags.
export function offeredIn(tags: TagRow[], query: string, g: Tagging): TagRow[] {
  if (tagsFull(g)) return [];
  return offered(
    tags.filter((t) => !g.inBrief || !g.others.includes(t.handle.toLowerCase())),
    query,
  );
}

// The tags that start with query and that the @ list cannot offer the
// story, each with why, so a name Tim types and knows is on Tags is
// never just missing. Where the list offers nobody, those that answer query
// in any way, as @llama does DefiLlama. None before a letter is typed, nor
// once the brief is full, which the list says once for all of them.
export function refusedIn(tags: TagRow[], query: string, g: Tagging, most = 3): { tag: TagRow; why: string }[] {
  if (!plain(query) || tagsFull(g)) return [];
  const worst = offeredIn(tags, query, g).length === 0 ? 1 : 0;
  return tags
    .filter((t) => answers(t, query) >= 0 && answers(t, query) <= worst)
    .map((tag) => ({ tag, why: whyOut(tag, g) }))
    .filter((r) => r.why !== "")
    .slice(0, most);
}
