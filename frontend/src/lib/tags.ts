// A tag in the words of a draft, as internal/store's tags.go reads it:
// @ and the handle of a tag Tim keeps, X's where there is one and
// Farcaster's where there is not, where a word starts. One tag a draft,
// the first: any other goes out as the name. And the @ list a draft
// offers while a handle is typed, see
// docs/decisions/2026-12-20-tags-in-the-brief.md.

import type { TagRow } from "./api";
import { matches } from "./match";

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

// The tag whose handle on X or Farcaster is handle, in any case.
export function tagOf(tags: TagRow[], handle: string): TagRow | undefined {
  const k = key(handle);
  if (!k) return undefined;
  return tags.find((t) => key(t.x) === k || key(t.farcaster) === k);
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
    if (!tag || key(tag.handle) !== key(handle)) continue;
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
// the tag in place of. Null when the caret is in no such word.
export function typing(text: string, caret: number): { start: number; end: number; query: string } | null {
  const before = text.slice(0, caret);
  const m = /(^|[^\p{L}\p{N}_@./-])@([A-Za-z0-9_.-]*)$/u.exec(before);
  if (!m) return null;
  const after = /^[A-Za-z0-9_.-]*/.exec(text.slice(caret))![0];
  return { start: m.index + m[1].length, end: caret + after.length, query: m[2] + after };
}

// The tags the @ list offers for query: those a draft may tag now, free,
// whose name or handle answers it as a list's search field does, the
// letters in order, see match.ts. Those whose name or handle starts
// with it come first, at most most.
export function offered(tags: TagRow[], query: string, most = 6): TagRow[] {
  const q = query.toLowerCase();
  const rank = (t: TagRow) => {
    const words = [t.name, t.x, t.farcaster].filter((w) => w);
    if (!q) return 1;
    if (words.some((w) => w.toLowerCase().startsWith(q) || w.toLowerCase().split(/\s+/).some((p) => p.startsWith(q)))) return 0;
    return words.some((w) => matches(w, q)) ? 1 : -1;
  };
  return tags
    .filter((t) => t.free && rank(t) >= 0)
    .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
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

// The profile link a field was given, or null: x.com, twitter.com,
// farcaster.xyz and warpcast.com, with or without https, as Go's
// store.ParseProfile reads it, which has the last word.
export function profileLink(typed: string): string | null {
  const t = typed.trim();
  return /^(https?:\/\/)?(www\.|mobile\.)?(x\.com|twitter\.com|farcaster\.xyz|warpcast\.com)\/@?[A-Za-z0-9_.-]+\/?(\S*)$/i.test(t) ? t : null;
}

// When a brief last tagged them, as the Tags page says it: Never, or
// the day, 18 December.
export function taggedSaid(at: string | null): string {
  if (!at) return "Never";
  return new Date(at).toLocaleDateString("en-GB", { day: "numeric", month: "long", timeZone: "Europe/Berlin" });
}

// Where a suggestion came up, as its row on Tags says it: how, and in
// which story, "Mentioned in Aztec's Alpha goes live".
export function metSaid(r: TagRow): string {
  if (!r.from) return "";
  return r.met ? `${r.met} in ${r.from}` : r.from;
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

// Whether the tag tag in a draft of the story would go out as its name,
// not tagged: the brief is full, another story tags them, or a brief
// tagged them in the last ten days. Today shows it in red. A story
// outside the brief tags as it likes until it is taken in.
export function staysOut(tag: TagRow, g: Tagging): boolean {
  return g.inBrief && (tagsFull(g) || g.others.includes(tag.handle.toLowerCase()) || !tag.free);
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
