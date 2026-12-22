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

import { amountsIn, sameAmount, type Amount } from "./amounts";
import { spans, taken } from "./brief";

// A place in a text, its start and its end.
export type Span = [number, number];

// A word that says something, as a text holds it: k is what it is
// compared by, the same for exploit and exploits. An amount is compared
// as amounts are, see lib/amounts.ts.
type Word = { k: string; start: number; end: number; num: boolean; date: boolean; amount?: Amount };

// turns are the small words that can turn a sentence round, up, down,
// before, and denies whether it says that something is not so.
type Sentence = { start: number; end: number; words: Word[]; turns: Word[]; denies: boolean };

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
const SPAN = new Set(["day", "week", "month", "year"]);
const TURNS = /\b(?:up|down|more|less|most|least|over|under|above|below|before|after|until|since)\b/gi;
const DENIES = /\b(?:no|not|never|nor|neither|cannot|without)\b|n['’]t\b/i;

// stem is a word without its ending, so pauses, paused and pausing are
// one word, as long as enough of it is left to tell it from others.
function stem(word: string): string {
  const one = word.replace(/ies$/, "y").replace(/sses$/, "ss").replace(/([^s])s$/, "$1");
  const [, body, ending] = /^(.*?)(ing|ed|ly|ion|al|e)$/.exec(one) ?? [];
  const least = ending === "ion" || ending === "al" ? 5 : ending === "ly" ? 4 : 3;
  if (!body || body.length < least) return one;
  return ending === "ing" || ending === "ed" ? body.replace(/([bdgmnprt])\1$/, "$1") : body;
}

// wordsOf are the words of a text that say something. The small ones,
// the and of, are left out, and a number and the unit after it are one.
export function wordsOf(text: string): Word[] {
  const raw = [...text.matchAll(/\S+/g)];
  const amounts = amountsIn(text);
  const out: Word[] = [];
  const letters = (i: number) => raw[i]?.[0].replace(/[^\p{L}]/gu, "") ?? "";
  let read = 0;
  raw.forEach(({ 0: said, index }, i) => {
    const start = index + said.length - said.replace(/^[^\p{L}\p{N}$@]+/u, "").length;
    const end = index + said.replace(/[^\p{L}\p{N}%]+$/u, "").length;
    if (end <= start || start < read) return;
    // An amount is marked with all that is written on to it, the day of
    // 45-day.
    const amount = amounts.find((a) => a.start >= index && a.start < end);
    if (amount) {
      read = Math.max(amount.end, end);
      out.push({ k: `#${amount.value}${amount.percent ? "%" : ""}`, start, end: read, num: true, date: false, amount });
      return;
    }
    const bare = said
      .toLowerCase()
      .replace(/’/g, "'")
      .replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}%]+$/gu, "")
      .replace(/'s$/, "");
    if (/^\d+(\.\d+)?$/.test(bare)) {
      // A day and a year stand in half the sentences and say little.
      const date = /^20[2-3]\d$/.test(bare) || MONTH.test(letters(i - 1)) || MONTH.test(letters(i + 1));
      out.push({ k: `#${bare}`, start, end, num: true, date });
    } else if (bare.length > 1 && !SMALL.has(bare)) out.push({ k: stem(bare), start, end, num: false, date: MONTH.test(bare) });
  });
  return out;
}

// holding says which words a list holds, an amount as another may write
// it.
function holding(words: Word[]): (w: Word) => boolean {
  const said = new Set(words.map((w) => w.k));
  const amounts = words.flatMap((w) => w.amount ?? []);
  return (w) => said.has(w.k) || (!!w.amount && amounts.some((a) => sameAmount(a, w.amount!)));
}

// readDraft reads one draft, so a key typed into it reads no other again.
export function readDraft({ headline, blurb }: { headline: string; blurb: string }): Read {
  const words = wordsOf(blurb);
  const saying = spans(blurb).map(({ start, end }) => {
    const said = blurb.slice(start, end);
    const turns = [...said.matchAll(TURNS)].map((m) => ({ k: m[0].toLowerCase(), start: start + m.index, end: start + m.index + m[0].length, num: false, date: false }));
    return { start, end, words: words.filter((w) => w.start >= start && w.start < end), turns, denies: DENIES.test(said) };
  });
  return { headline: wordsOf(headline), blurb: words, text: blurb, saying };
}

// together weighs the words of a story's drafts against each other.
export function together(read: Read[]): Drafts {
  const all = read.flatMap((r) => r.saying);
  const holds = all.map((s) => holding(s.words));
  const counted = new Map<string, number>();
  const held = (w: Word) => {
    const n = counted.get(w.k) ?? holds.filter((has) => has(w)).length;
    counted.set(w.k, n);
    return n;
  };
  return {
    read,
    weight: (w) => {
      if (w.date) return 0.3;
      if (SPAN.has(w.k)) return 0.4;
      return Math.log((all.length + 2) / (held(w) || 1)) * (w.num ? 1.5 : 1);
    },
    common: (w) => held(w) > all.length / 3,
  };
}

// saysSame says whether two sentences tell the same: they share half of
// what the shorter one says, or a third in three words, or a number and
// about a quarter. One that says a thing is not so never tells the same
// as one that says it is.
function saysSame(a: Sentence, b: Sentence, weight: Drafts["weight"]): boolean {
  if (a.denies !== b.denies) return false;
  const once = (words: Word[]) => [...new Map(words.map((w) => [w.k, w])).values()];
  const [left, right] = [once(a.words), once(b.words)];
  const sum = (of: Word[]) => of.reduce((n, w) => n + weight(w), 0);
  const shared = left.filter(holding(right));
  const part = sum(shared) / (Math.min(sum(left), sum(right)) || 1);
  const telling = shared.filter((w) => !w.date && !SPAN.has(w.k));
  return (part >= 0.5 && telling.length >= 2) || (part >= 0.33 && telling.length >= 3) || (part >= 0.22 && telling.some((w) => w.num));
}

// repeated is what of each draft's blurb the picked one says already. In
// a sentence that tells the same as one of the picked draft, every word
// that one does not hold stays bright, since a single word can be the
// news, fell for rose or a number: what is grey is never new. One word
// alone between new ones stays bright with them, unless it is a number.
export function repeated({ read, weight }: Drafts, picked: number): Span[][] {
  const mine = read[picked];
  if (!mine) return read.map(() => []);
  return read.map((r, i) => {
    if (i === picked) return [];
    return r.saying.flatMap((s): Span[] => {
      if (taken(mine.text, r.text.slice(s.start, s.end))) return [[s.start, s.end]];
      const told = mine.saying.filter((m) => saysSame(m, s, weight));
      if (told.length === 0) return [];
      const known = holding(told.flatMap((m) => [...m.words, ...m.turns]));
      const said = [...s.words, ...s.turns].sort((a, b) => a.start - b.start);
      if (said.every(known)) return [[s.start, s.end]];
      return runs(said, known, r.text)
        .filter((run) => run.length > 1 || run[0].num)
        .map((run) => [run[0].start, run.at(-1)!.end]);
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
  const elsewhere = holding(read.flatMap((r, i) => (i === chosen.draft ? [] : [...r.headline, ...r.blurb])));
  const rare = words.filter((w) => elsewhere(w) && !common(w) && weight(w) > 0.5);
  const wanted = holding(words);
  const telling = holding(rare.length > 0 ? rare : words);
  const at = (list: Word[], text?: string) =>
    runs(list, wanted, text)
      .filter((run) => run.some(telling))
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
