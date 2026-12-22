// Which words of a story's drafts say the same, so Tim sees where the
// drafts repeat each other without comparing them by heart, as he asked
// on 21 December 2026, issue 421. The words he selects in one draft are
// marked in the others, found, and what the draft picked says already is
// grey in the others, repeated, both at once, as he chose on 22 December
// 2026.
//
// No model is asked: two sentences say the same when they share enough
// of their numbers, names and rarer words, each weighed by how few of
// the story's sentences hold it. A fact told in entirely other words is
// missed, and "halts" does not find "pauses". Marking less than there is
// costs a look, marking what is not there hides news.

import { spans, taken } from "./brief";

// A place in a text, its start and its end.
export type Span = [number, number];

// A word that says something, as a text holds it: k is what it is
// compared by, the same for exploit and exploits, and for $405k and
// 404,500.
type Word = { k: string; start: number; end: number; num: boolean; name: boolean; date: boolean };

type Sentence = { start: number; end: number; words: Word[] };

// A draft's words, read once. saying is what each sentence of its blurb
// holds, counted from the blurb's start.
export type Read = { headline: Word[]; blurb: Word[]; text: string; saying: Sentence[] };

// The drafts of a story, read together, since how much a word says
// depends on how many of their sentences hold it.
export type Drafts = { read: Read[]; weight: (w: Word) => number; common: (w: Word) => boolean };

// Where the words selected stand: the draft, by its place among them, the
// field and the letters.
export type Chosen = { draft: number; field: Field; start: number; end: number };
export type Field = "headline" | "blurb";

const SMALL = new Set(
  (
    "a an the and or but of to in on at by for from with as is are was were be been being has have had it its this that these those there their they them he she his her will would can could may might not no " +
    "than then so such into over under after before during since while which who whom whose what when where how why also only now more most less very about per through between up down out off onto across along " +
    "all any each both other another same own just still currently"
  ).split(" "),
);
const MONTH = /^(january|february|march|april|may|june|july|august|september|october|november|december)$/i;
const TIMES: Record<string, number> = { k: 1e3, thousand: 1e3, m: 1e6, million: 1e6, b: 1e9, bn: 1e9, billion: 1e9, t: 1e12, trillion: 1e12 };
const SPAN = new Set(["day", "week", "month", "year"]);

// A number with its unit, to three digits once it is large, so 404,500
// is $405k and 22% is 22 percent.
function figure(n: number, unit = ""): string {
  const whole = n * (TIMES[unit] ?? 1);
  return `#${whole >= 1e4 ? Number(whole.toPrecision(3)) : whole}${unit === "%" || unit === "percent" ? "%" : ""}`;
}

// wordsOf are the words of a text that say something. The small ones,
// the and of, are left out, and a number and the unit after it are one.
export function wordsOf(text: string): Word[] {
  const raw = [...text.matchAll(/\S+/g)];
  const out: Word[] = [];
  const letters = (i: number) => raw[i]?.[0].replace(/[^\p{L}]/gu, "") ?? "";
  for (let i = 0; i < raw.length; i++) {
    const at = i;
    const said = raw[at][0];
    const start = raw[at].index + said.length - said.replace(/^[^\p{L}\p{N}$@]+/u, "").length;
    let end = raw[at].index + said.replace(/[^\p{L}\p{N}%]+$/u, "").length;
    const bare = said
      .toLowerCase()
      .replace(/’/g, "'")
      .replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}%]+$/gu, "")
      .replace(/'s$/, "");
    if (end <= start || !bare) continue;
    const num = /^(\d+(?:\.\d+)?)(k|m|b|t|bn|%)?$/.exec(bare.replace(/,/g, ""));
    if (num) {
      let unit = num[2];
      const next = unit ? null : /^(thousand|million|billion|trillion|percent|%)(?![\p{L}\p{N}])/iu.exec(raw[at + 1]?.[0] ?? "");
      if (next) {
        unit = next[1].toLowerCase();
        end = raw[at + 1].index + next[1].length;
        i++;
      }
      // A day and a year stand in half the sentences and say little.
      const date = !unit && !said.includes("$") && (/^20[2-3]\d$/.test(bare) || MONTH.test(letters(at - 1)) || MONTH.test(letters(at + 1)));
      out.push({ k: figure(Number(num[1]), unit), start, end, num: true, name: false, date });
      continue;
    }
    if (bare.length < 2 || SMALL.has(bare)) continue;
    const stem = bare
      .replace(/ies$/, "y")
      .replace(/sses$/, "ss")
      .replace(/([^s])s$/, "$1")
      .replace(/(ing|ed|ly|ion|al|e)$/, "");
    out.push({ k: stem.length > 2 ? stem : bare, start, end, num: false, name: /^[$@]?\p{Lu}/u.test(text.slice(start, end)), date: MONTH.test(bare) });
  }
  return out;
}

// readDraft reads one draft, so a key typed into it reads no other again.
export function readDraft({ headline, blurb }: { headline: string; blurb: string }): Read {
  const words = wordsOf(blurb);
  const saying = spans(blurb).map((s) => ({ start: s.start, end: s.end, words: words.filter((w) => w.start >= s.start && w.start < s.end) }));
  return { headline: wordsOf(headline), blurb: words, text: blurb, saying };
}

// together weighs the words of a story's drafts against each other.
export function together(read: Read[]): Drafts {
  const all = read.flatMap((r) => r.saying);
  const held = new Map<string, number>();
  for (const s of all) for (const k of new Set(s.words.map((w) => w.k))) held.set(k, (held.get(k) ?? 0) + 1);
  return {
    read,
    weight: (w) => {
      if (w.date) return 0.3;
      if (SPAN.has(w.k)) return 0.4;
      return Math.log((all.length + 2) / (held.get(w.k) ?? 1)) * (w.num ? 1.5 : 1);
    },
    common: (w) => (held.get(w.k) ?? 0) > all.length / 3,
  };
}

// saysSame says whether two sentences tell the same: they share half of
// what the shorter one says, or a third in three words, or a number and
// about a quarter.
function saysSame(a: Word[], b: Word[], weight: Drafts["weight"]): boolean {
  const [left, right] = [new Map(a.map((w) => [w.k, w])), new Map(b.map((w) => [w.k, w]))];
  const sum = (of: Iterable<Word>) => [...of].reduce((n, w) => n + weight(w), 0);
  const shared = [...left.values()].filter((w) => right.has(w.k));
  const part = sum(shared) / (Math.min(sum(left.values()), sum(right.values())) || 1);
  const telling = shared.filter((w) => !w.date && !SPAN.has(w.k));
  return (part >= 0.5 && telling.length >= 2) || (part >= 0.33 && telling.length >= 3) || (part >= 0.22 && telling.some((w) => w.num));
}

// repeated is what of each draft's blurb the picked one says already. A
// sentence that also has news in it, a number, a name or several words
// the picked draft does not hold, is marked only where it repeats, so
// the news stays bright.
export function repeated({ read, weight }: Drafts, picked: number): Span[][] {
  const mine = read[picked];
  if (!mine) return read.map(() => []);
  const known = new Set(mine.blurb.map((w) => w.k));
  const sum = (of: Word[]) => of.reduce((n, w) => n + weight(w), 0);
  return read.map((r, i) => {
    if (i === picked) return [];
    return r.saying.flatMap((s): Span[] => {
      if (taken(mine.text, r.text.slice(s.start, s.end))) return [[s.start, s.end]];
      if (!mine.saying.some((m) => saysSame(m.words, s.words, weight))) return [];
      const news = s.words.filter((w) => !known.has(w.k));
      const some = news.length >= 3 || news.some((w) => w.num || (w.name && w.start > s.start));
      if (!some || sum(news) < sum(s.words) * 0.3) return [[s.start, s.end]];
      return runs(s.words, (w) => known.has(w.k), r.text).map((run) => [run[0].start, run.at(-1)!.end]);
    });
  });
}

// found is where the words selected stand in every other draft, in its
// headline and its blurb. Each word counts by itself, so selecting more
// never finds less, and half a word counts as the whole. A word a third
// of the sentences hold, like the story's own name, is marked only
// beside a rarer one of the selection, while it has one that is found.
export function found({ read, weight, common }: Drafts, chosen: Chosen): Record<Field, Span[]>[] {
  const none = read.map(() => ({ headline: [], blurb: [] }));
  if (!read[chosen.draft]) return none;
  const words = read[chosen.draft][chosen.field].filter((w) => w.end > chosen.start && w.start < chosen.end);
  if (words.length === 0) return none;
  const others = new Set(read.flatMap((r, i) => (i === chosen.draft ? [] : [...r.headline, ...r.blurb])).map((w) => w.k));
  const rare = words.filter((w) => others.has(w.k) && !common(w) && weight(w) > 0.5);
  const wanted = new Set(words.map((w) => w.k));
  const telling = new Set((rare.length > 0 ? rare : words).map((w) => w.k));
  const at = (list: Word[], text?: string) =>
    runs(list, (w) => wanted.has(w.k), text)
      .filter((run) => run.some((w) => telling.has(w.k)))
      .map((run): Span => [run[0].start, run.at(-1)!.end]);
  return read.map((r, i) => (i === chosen.draft ? { headline: [], blurb: [] } : { headline: at(r.headline), blurb: at(r.blurb, r.text) }));
}

// runs are the words that count, those next to each other together, over
// the small words between them, never from one sentence into the next.
function runs(words: Word[], counts: (w: Word) => boolean, text = ""): Word[][] {
  const out: Word[][] = [];
  let last = -2;
  words.forEach((w, i) => {
    if (!counts(w)) return;
    const joins = last === i - 1 && !/[.!?…\n]/.test(text.slice(words[i - 1].end, w.start));
    if (joins) out[out.length - 1].push(w);
    else out.push([w]);
    last = i;
  });
  return out;
}
