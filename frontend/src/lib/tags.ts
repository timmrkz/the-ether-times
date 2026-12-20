// A tag in the words of a draft, as internal/store's tags.go reads it:
// @ and the handle of a tag Tim keeps, X's where there is one and
// Farcaster's where there is not, where a word starts. One tag a draft,
// the first: any other goes out as the name. And the @ list a draft
// offers while a handle is typed, see
// docs/decisions/2026-12-20-tags-in-the-brief.md.

import type { TagRow } from "./api";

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

// The one tag a draft has, its first.
export function firstTag(text: string, tags: TagRow[]): TagSpan | null {
  return findTags(text, tags)[0] ?? null;
}

// The handle being typed at the caret: an @ where a word starts and the
// letters after it up to the caret, or null when the caret is in no
// such word.
export function typing(text: string, caret: number): { start: number; query: string } | null {
  const before = text.slice(0, caret);
  const m = /(^|[^\p{L}\p{N}_@./-])@([A-Za-z0-9_.-]*)$/u.exec(before);
  if (!m) return null;
  return { start: m.index + m[1].length, query: m[2] };
}

// The tags the @ list offers for query: those a draft may tag now, free,
// whose name or handle holds what was typed, those whose name or handle
// starts with it first, at most most.
export function offered(tags: TagRow[], query: string, most = 6): TagRow[] {
  const q = query.toLowerCase();
  const rank = (t: TagRow) => {
    const words = [t.name, t.x, t.farcaster].map((w) => w.toLowerCase());
    if (!q) return 1;
    if (words.some((w) => w.startsWith(q) || w.split(/\s+/).some((p) => p.startsWith(q)))) return 0;
    return words.some((w) => w.includes(q)) ? 1 : -1;
  };
  return tags
    .filter((t) => t.free && rank(t) >= 0)
    .sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
    .slice(0, most);
}

// text with the tag put in place of what was typed from start to end,
// its token and a space, and the draft's tag before, if it had one,
// put back to its name, since a draft tags one: the text, and where the
// caret goes, after the space.
export function withTag(text: string, start: number, end: number, tag: TagRow, tags: TagRow[]): { text: string; caret: number } {
  const put = `@${tag.handle}`;
  let next = text.slice(0, start) + put + (text[end] === " " ? "" : " ") + text.slice(end);
  let caret = start + put.length + 1;
  const had = findTags(next, tags).find((s) => s.start !== start);
  if (had) {
    next = next.slice(0, had.start) + had.tag.name + next.slice(had.end);
    if (had.start < start) caret += had.tag.name.length - (had.end - had.start);
  }
  return { text: next, caret };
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

// A tag's handle on X and on Farcaster, as a row and the menu say them.
export const handleSaid = (h: string) => (h ? `@${h}` : "—");
