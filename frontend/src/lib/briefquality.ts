// How the tab Briefs of Performance says what internal/quality counted of
// the briefs that went out, as the user asked on 25 December 2026: how many
// facts are right and wrong, the mix of news, data and bookmarks, how
// different the stories are, the areas, and the words they changed. The
// numbers are shown and not judged. See components/BriefCounts.svelte.

import type { BriefMeasure, BriefMeasureKey, BriefPoint, BriefQuality, CountedBrief, CountedStory, StoryKind } from "./api";
import { asked, says, type Values } from "./narrow";
import type { Column } from "./table";

const day = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "Europe/Berlin" });
const longDay = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "long", timeZone: "Europe/Berlin" });

// The day of a brief, 24 Dec, and as the head over its stories says it.
export const dayOf = (at: number): string => day.format(at);
export const headOf = (b: CountedBrief): string => `The brief of ${longDay.format(b.at)}`;

const stories = (n: number): string => `${n} ${n === 1 ? "story" : "stories"}`;

// The word most of the stories have, and how many, "" and 0 for none.
function most(of: string[]): [string, number] {
  const times = new Map<string, number>();
  for (const w of of) if (w) times.set(w, (times.get(w) ?? 0) + 1);
  return [...times].reduce<[string, number]>((top, x) => (x[1] > top[1] ? x : top), ["", 0]);
}

// Each measure: what its card is called, what the line under its number
// says of the stories of the brief, what is said behind its mark, and
// whether its bars are drawn against the highest of them rather than
// against all there could be.
const words: Record<BriefMeasureKey, { label: string; sub: (of: CountedStory[]) => string; info?: string; own?: boolean }> = {
  areas: {
    label: "Areas covered",
    sub: (of) => {
      const [area, n] = most(of.map((s) => s.area));
      return n ? `${n} of ${stories(of.length)} in ${area}` : "";
    },
  },
  mix: { label: "News stories", sub: (of) => mixOf(of).map((k) => k.says).join(", ") },
  new: {
    label: "New subjects",
    sub: (of) => {
      const names = [...new Set(of.flatMap((s) => (s.told ? [s.told.name] : [])))];
      return names.length ? `Told of before: ${names.join(", ")}` : "None told of before";
    },
    info: "A subject was told of before when the headline names somebody a story over it or one of the five briefs before named too, or when a story over it is about the same theme, like post-quantum work or stablecoins. A story whose headline is not known to name anybody is not counted.",
  },
  sources: {
    label: "Different sources",
    sub: (of) => {
      const [from, n] = most(of.map((s) => s.from));
      return n > 1 ? `${n} from ${from}` : "None twice";
    },
    info: "The source is the one the headline links to: the author of a post, and else the site.",
  },
  words: {
    label: "Words you changed",
    sub: (of) => {
      const all = of.flatMap((s) => (s.edit ? [s.edit.words] : []));
      return all.length ? `a blurb of ${Math.round(all.reduce((n, w) => n + w, 0) / all.length)} words` : "";
    },
    info: "The words of a blurb that the draft closest to it does not have, whether you typed them or dragged them in from another draft. Stories of your own are left out, and so is a polish you left as it was.",
    own: true,
  },
  headlines: { label: "Headlines kept", sub: () => "as the model wrote them" },
  blurbs: { label: "Blurbs kept whole", sub: () => "as the model wrote them" },
  facts: {
    label: "Sentences put right",
    sub: (of) => {
      const red = of.reduce((n, s) => n + s.red, 0);
      return red ? `${red} went out red` : "None went out red";
    },
    info: "The fact check reads every draft before you see it and puts right the sentences it doubts. The model that writes is the one that checks, so this says how often it doubts, not how often it is right. Claude read 300 sentences against their sources on 26 December 2026, and the check had found about half of the wrong ones.",
    own: true,
  },
};

// How many stories of a brief came from where, the news first.
function mixOf(of: CountedStory[]): { kind: StoryKind; n: number; says: string }[] {
  return (["news", "data", "bookmark"] as const).map((kind) => {
    const n = of.filter((s) => s.kind === kind).length;
    return { kind, n, says: `${n} ${kind === "bookmark" && n !== 1 ? "bookmarks" : kind}` };
  });
}

const number = (key: BriefMeasureKey, value: number): string => (key === "words" ? value.toFixed(1) : String(value));

// A point, 5 of 8, or for the words their average.
const said = (key: BriefMeasureKey, p: BriefPoint): string => (key === "words" ? number(key, p.value) : `${p.value} of ${p.of}`);

// A card of the tab: what it is of, the number of the brief shown, the line
// under it, what is usual or, of an earlier brief, its day, and a bar for
// each brief.
export interface BriefCard {
  key: BriefMeasureKey;
  label: string;
  value: string;
  sub: string;
  corner: string;
  info: string;
  // Of the mix alone, where the stories came from, in their colours.
  legend?: { kind: StoryKind; says: string }[];
  bars: { share: number; says: string; label: string; parts?: { kind: StoryKind; share: number }[] }[];
}

// As many bars have room for their number over them.
const numbered = 8;

// The cards with the brief at at.
export function cards(q: BriefQuality, at: number): BriefCard[] {
  return q.measures.map((m) => cardOf(m, q.briefs, at));
}

// What a brief says that has nothing to count. Its drafts may have been
// checked before the check kept count.
function uncounted(m: BriefMeasure, briefs: CountedBrief[]): string {
  if (m.key === "new") return "No headline to go by";
  if (m.key === "sources") return "No story has a link";
  if (m.key !== "facts") return "No story the model wrote";
  const first = m.points.findIndex((p) => p.of > 0);
  return first < 0 ? "Counted from the next brief on" : `Counted since ${dayOf(briefs[first].at)}`;
}

function cardOf(m: BriefMeasure, briefs: CountedBrief[], at: number): BriefCard {
  const { label, sub, info = "", own } = words[m.key];
  const share = (p: BriefPoint) => (m.key === "words" ? p.value : p.of ? p.value / p.of : 0);
  const top = own ? Math.max(...m.points.map(share)) || 1 : 1;
  const p = m.points[at];
  const last = at === briefs.length - 1;
  return {
    key: m.key,
    label,
    value: p.of ? said(m.key, p) : m.key === "facts" ? "Not counted" : "None",
    sub: p.of ? sub(briefs[at].stories) : uncounted(m, briefs),
    corner: !last ? dayOf(briefs[at].at) : m.usual.of ? `usually ${said(m.key, m.usual)}` : "",
    info,
    legend: m.key === "mix" ? mixOf(briefs[at].stories).map(({ kind, says }) => ({ kind, says })) : undefined,
    bars: m.points.map((p, i) => {
      const bar = { share: share(p) / top, says: p.of && briefs.length <= numbered ? number(m.key, p.value) : "", label: `${label}, ${dayOf(briefs[i].at)}: ${p.of ? said(m.key, p) : "none"}` };
      if (m.key !== "mix") return bar;
      // A bar of the mix is the whole brief, in the parts it is made of.
      const parts = mixOf(briefs[i].stories);
      return { ...bar, share: p.of ? 1 : 0, says: "", label: `${dayOf(briefs[i].at)}: ${parts.map((k) => k.says).join(", ")}`, parts: parts.filter((k) => k.n > 0).map((k) => ({ kind: k.kind, share: k.n / p.of })) };
    }),
  };
}

// The brief kept, by its place: the one picked, or the newest.
export function briefAt(briefs: CountedBrief[], id: string): number {
  const at = briefs.findIndex((b) => b.id === id);
  return at < 0 ? briefs.length - 1 : at;
}

const kinds = { news: "News", data: "Data", bookmark: "Bookmark" };
export const kindSaid = (s: CountedStory): string => kinds[s.kind];

// Whom a story tells of that was told of before, and when, "" for a new
// subject, and that it is not counted where the headline names nobody for
// certain.
export const toldSaid = (s: CountedStory, b: CountedBrief): string => (!s.told ? (s.named ? "" : "Not counted") : s.told.at === b.at ? `${s.told.name}, the same day` : `${s.told.name}, ${dayOf(s.told.at)}`);

// How much of the model's words went out: the headline and the blurb.
export const headlineSaid = (s: CountedStory): string => (!s.edit ? "" : s.edit.headline ? "Kept" : "Changed");

// What a search can ask for of a story, see lib/narrow.ts, and the stories
// that say it and whose headline, area or source holds the words typed.
const values: Values<CountedStory> = { kind: kindSaid, area: (s) => s.area, headline: headlineSaid };
export function shownStories(of: CountedStory[], typed: string): CountedStory[] {
  const want = asked(typed);
  return of.filter((s) => says(want, values, s) && [s.headline, s.area, s.from].some((w) => w.toLowerCase().includes(want.words)));
}

// The table of the stories of the brief kept, which the cards are counted
// from.
export const columns = (b: CountedBrief): Column<CountedStory>[] => [
  { key: "story", label: "Story", share: 27, least: 14, words: (s) => s.headline },
  { key: "kind", label: "Kind", share: 8, fit: true, words: kindSaid },
  { key: "area", label: "Area", share: 19, least: 7, words: (s) => s.area },
  { key: "source", label: "Source", share: 13, least: 7, words: (s) => s.from },
  { key: "told", label: "Told of before", share: 13, least: 8, words: (s) => toldSaid(s, b) },
  { key: "headline", label: "Headline", share: 8, fit: true, words: headlineSaid },
  { key: "changed", label: "Words changed", share: 8, fit: true, n: true, amount: (s) => (s.edit ? s.edit.changed : null) },
  { key: "mended", label: "Put right", share: 8, fit: true, n: true, amount: (s) => (s.checked ? s.mended : null) },
];
