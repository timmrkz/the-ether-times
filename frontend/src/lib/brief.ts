// What the drafts, the preview and Publish say, worked
// out from what the Go side tells, see internal/review and
// internal/brief, as plain values with no page in them, so each is
// tested on its own.

import type { DraftCard, Finding, Preview, PreviewTest, PreviewThread, Step } from "./api";

// The reading time of the brief against its cap, as the bar over the
// list says it, see the spec's Today: the words, and how much of the
// cap the brief fills, from 0 to 1.
export function meter(seconds: number, cap: number): { words: string; fill: number; over: boolean } {
  const fill = cap > 0 ? Math.min(1, seconds / cap) : 0;
  return { words: `${seconds} s of ${cap} s`, fill, over: cap > 0 && seconds > cap };
}

// seconds is how long a headline and its blurb take to read, counted as
// Go's brief.Seconds counts it, so the time follows the words as they are
// typed. Both read internal/review/testdata/typed.json in their tests.
const WORDS_A_MINUTE = 230;
export function seconds(headline: string, blurb: string): number {
  const words = `${headline} ${blurb}`.match(/\S+/g)?.length ?? 0;
  return Math.floor((words * 60 + WORDS_A_MINUTE / 2) / WORDS_A_MINUTE);
}

// What a card says it is: Yours for Tim's own wording, and the model's
// drafts numbered from 1 in the order they are shown.
export function cardNames(cards: DraftCard[]): string[] {
  let n = 0;
  return cards.map((c) => {
    if (c.at >= 0) n++;
    if (c.n === -1) return "Yours";
    return c.edited ? "Original" : `Draft ${n}`;
  });
}

// numberedCard is the card a number key picks: the one at that place
// among the drafts, the number its name says, Draft 2 for 2. Where Tim
// typed into a draft, the card at its place is his, Yours, or the
// model's again, Original, whichever it shows. His wording on a card of
// its own has no number, and a number with no card is null.
export function numberedCard(cards: DraftCard[], n: number): DraftCard | null {
  let at = 0;
  for (const c of cards) if (c.at >= 0 && ++at === n) return c;
  return null;
}

// live is the card that is typed into, by the draft it stands for: the
// one being edited while that lasts, and the picked one otherwise.
export function live(cards: DraftCard[], editing: number | null): number | null {
  if (editing !== null && cards.some((c) => c.at === editing)) return editing;
  return cards.find((c) => c.picked)?.at ?? null;
}

// sentences cuts a blurb into its sentences, each with the space after
// it, so they put together again are the blurb as it was: a sentence of
// another draft is dragged onto the picked card, see Drafts. A sentence
// ends at a full stop, a question or an exclamation mark, or an
// ellipsis, with what closes a quote or a bracket after it, where the
// next word starts with a capital, a figure, an opening quote or an @,
// or has a capital in it, as stETH and zkSync do, and at a line typed.
// Before a small word one ends there too, right after its mark: Tim put a
// full stop between two sentences on 26 December 2026, left the small
// letter after it, and could only drag them as one. A mark in a quote,
// “is it?” he asked, or an ellipsis goes on there. A full stop after an
// initial or a short form the news uses, U.S., Inc. or Sen., ends no
// sentence.
export function sentences(text: string): string[] {
  const out: string[] = [];
  let start = 0;
  for (const m of text.matchAll(/([.!?…]["”'’)\]]*)(\s+)|\n+/g)) {
    const cut = m.index + m[0].length;
    if (m[1] && !m[2].includes("\n")) {
      const next = /^\S*/.exec(text.slice(cut))?.[0] ?? "";
      const before = text.slice(start, m.index);
      if (next && !/^[\p{Lu}\d"“'‘($€£@]|\p{Lu}/u.test(next) && (!/^[.!?]$/.test(m[1]) || !/^\p{L}/u.test(next) || SHORTER.test(before))) continue;
      if (m[1].startsWith(".") && SHORT.test(before)) continue;
    }
    out.push(text.slice(start, cut));
    start = cut;
  }
  if (start < text.length) out.push(text.slice(start));
  return out;
}

// spans are the sentences of a text as sentences cuts them, each with
// where its words start and end, the spaces around it left out, and
// none for a sentence of spaces alone.
export function spans(text: string): { words: string; start: number; end: number }[] {
  const out: { words: string; start: number; end: number }[] = [];
  let at = 0;
  for (const s of sentences(text)) {
    const words = s.trim();
    if (words) {
      const start = at + s.indexOf(words);
      out.push({ words, start, end: start + words.length });
    }
    at += s.length;
  }
  return out;
}

// The words before a full stop that ends no sentence: an initial, and
// the short forms of countries, companies, months, titles and numbers.
const SHORT = /(?:^|[\s(“"])(?:\p{Lu}|(?:\p{Lu}\.)+\p{Lu}|Inc|Ltd|Corp|Jan|Feb|Mar|Apr|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec|Mr|Mrs|Ms|Dr|Prof|Sen|Rep|Gov|Gen|Jr|Sr|St|No|[Aa]pprox|vs|e\.g|i\.e)$/u;

// Those that may end a sentence too, so they end none only before a small
// word: "at 5 p.m. on Friday", "Lido, Aave, etc. and".
const SHORTER = /(?:^|[\s(“"])(?:(?:\p{L}\.)+\p{L}|\p{L}|etc|al|cf|ca|est|incl|excl|max|min|avg|Co|Bros)$/u;

// joined is the picked card's blurb with a sentence of another draft
// put at its end, one space between them, see Drafts.
export function joined(blurb: string, sentence: string): string {
  const before = blurb.trimEnd();
  return before ? `${before} ${sentence.trim()}` : sentence.trim();
}

// slots is where a sentence can go into a blurb: before each of its
// sentences and after the last, as offsets into it, see Drafts.
export function slots(blurb: string): number[] {
  const out: number[] = [];
  let at = 0;
  for (const s of sentences(blurb)) {
    if (s.trim()) out.push(at);
    at += s.length;
  }
  out.push(blurb.trimEnd().length);
  return out;
}

// place puts a sentence into a blurb at a slot, with one space between
// it and the sentences on either side, and the line a slot starts kept
// where it was. A sentence the blurb holds already moves there from
// where it stood. It gives the blurb and where the sentence starts in
// it, see Drafts.
export function place(blurb: string, at: number, sentence: string, from?: number): { text: string; start: number } {
  const s = sentence.trim();
  const cut = cutOf(blurb, s, from);
  if (cut) {
    const shift = at > cut.from ? Math.min(at, cut.end) - cut.from : 0;
    return insert(blurb.slice(0, cut.from) + blurb.slice(cut.end), at - shift, s);
  }
  return insert(blurb, at, s);
}

// insert puts the sentence s into the blurb at a place, with one space
// on either side of it, see place.
function insert(blurb: string, at: number, s: string): { text: string; start: number } {
  const head = blurb.slice(0, at);
  const tail = blurb.slice(at).trimEnd();
  if (!tail.trim()) {
    const before = head.trimEnd();
    return before ? { text: `${before} ${s}`, start: before.length + 1 } : { text: s, start: 0 };
  }
  if (!head.trim()) return { text: `${s} ${tail.trimStart()}`, start: 0 };
  const lead = /\s$/.test(head) ? head : `${head} `;
  return { text: `${lead}${s} ${tail}`, start: lead.length };
}

// without is the blurb with the sentence taken out, as a sentence of
// the card written in, dragged out of the card, leaves it, see Drafts.
// A blurb that does not hold the sentence stays as it is.
export function without(blurb: string, sentence: string, from?: number): string {
  const cut = cutOf(blurb, sentence.trim(), from);
  return cut ? blurb.slice(0, cut.from) + blurb.slice(cut.end) : blurb;
}

// cutOf is where the sentence sits in the blurb with the spaces that go
// with it: those after it, or those before it where a line or the blurb
// ends after it, so what is left reads with one space between
// sentences. null where the blurb does not hold it. It sits at held,
// where the sentence was held, when its words still stand there, and
// otherwise at the first sentence of the blurb with its words, however
// the spaces between them run, never inside another sentence: the same
// words may end another, "Staked ETH rose 4%." before "ETH rose 4%.".
function cutOf(blurb: string, s: string, held?: number): { from: number; end: number } | null {
  if (!s) return null;
  const words = (t: string) => t.replace(/\s+/g, " ");
  const at = held !== undefined && blurb.startsWith(s, held) ? { start: held, end: held + s.length } : spans(blurb).find((p) => words(p.words) === words(s));
  if (!at) return null;
  const space = (c: string | undefined) => c === " " || c === "\t";
  let from = at.start;
  let end = at.end;
  while (space(blurb[end])) end++;
  if (end === blurb.length || blurb[end] === "\n") while (space(blurb[from - 1])) from--;
  return { from, end };
}

// taken says the blurb holds the sentence already, however the spaces
// between its words run, so the draft it came from shows it faded and
// it is not taken twice, see Drafts.
export function taken(blurb: string, sentence: string): boolean {
  const words = (s: string) => s.replace(/\s+/g, " ").trim();
  const s = words(sentence);
  return s !== "" && words(blurb).includes(s);
}

// What a step of publishing is called, on Publish and over the preview.
export function stepWords(step: Step): string {
  switch (step) {
    case "creating":
    case "draft":
      return "Draft in Ghost";
    case "sending":
      return "Sending";
    case "scheduled":
      return "Scheduled";
    case "sent":
      return "Sent";
    case "email copied":
      return "Email copied";
  }
  return "Not sent";
}

// Places are the places Publish sends the brief to, as Settings switches
// them.
type Places = { ghost: boolean; substack: boolean; x?: boolean; farcaster?: boolean };

// placeWords names the places switched on, in the order of their tiles
// in Settings, as the box Publish asks in says them: "Ghost", "Ghost and
// X", "Ghost, Substack, X and Farcaster".
export function placeWords(places: Places): string {
  return listed([places.ghost && "Ghost", places.substack && "Substack", places.x && "X", places.farcaster && "Farcaster"]);
}

// socialWords names the social networks switched on, which the brief is
// posted on once its email went out, or alone with no email: "X", "X
// and Farcaster", "" for none.
export function socialWords(places: Places): string {
  return listed([places.x && "X", places.farcaster && "Farcaster"]);
}

// listed says the names given in a sentence, "a", "a and b", "a, b and c".
function listed(names: (string | false | undefined)[]): string {
  const on = names.filter((p): p is string => !!p);
  return on.length > 1 ? `${on.slice(0, -1).join(", ")} and ${on.at(-1)}` : (on[0] ?? "");
}

// postWords is what the box Post the rest asks in says of the threads left
// to post: each network, the account on X when it is known, and how many
// posts, or casts on Farcaster, are left of its thread.
export function postWords(threads: PreviewThread[], xAccount: string): { title: string; text: string } {
  const left = threads.filter((t) => t.posts.some((p) => !p.posted));
  const names = listed(left.map((t) => t.network));
  const each = left.map((t) => {
    const n = t.posts.filter((p) => !p.posted).length;
    const what = t.network === "Farcaster" ? (n === 1 ? "cast" : "casts") : n === 1 ? "post" : "posts";
    const as = t.network === "X" && xAccount ? ` as @${xAccount}` : "";
    // A thread partly out says only what is left of it.
    return n < t.posts.length ? `on ${t.network}${as}, the last ${n} ${what} of its thread` : `on ${t.network}${as}, a thread of ${n} ${what}`;
  });
  const goes = each.length > 1 ? `${each.slice(0, -1).join(", ")}, and ${each.at(-1)}` : (each[0] ?? "");
  return { title: `Post the brief on ${names}?`, text: `The brief goes ${goes}. It cannot be taken back.` };
}

// out says the brief went out or is on its way, so it is never sent
// again, see store.Brief.Out.
export function out(step: Step, link: string): boolean {
  return step === "sending" || step === "scheduled" || step === "sent" || link !== "";
}

// A place the brief went out to with a page on the web, as the panel
// under the time it went out lists them, to open in the browser, as Tim
// asked on 19 December 2026: its own page, Ghost's or Substack's, or both
// where it went out on both, then the first post of each thread that is
// out. network names the thread, "" for the brief's own page and SUBSTACK
// for the one beside Ghost's, and site is where the page is.
export type Place = { words: string; site: string; network: string };

export const SUBSTACK = "Substack";

export function places(p: Preview | null): Place[] {
  if (!p || !out(p.step, p.link)) return [];
  const list: Place[] = [];
  if (p.link) list.push({ words: "The brief on the web", site: siteOf(p.link), network: "" });
  if (p.substack) list.push({ words: "The brief on Substack", site: siteOf(p.substack), network: SUBSTACK });
  for (const t of p.threads ?? []) {
    if (t.link) list.push({ words: `Its thread on ${t.network}`, site: siteOf(t.link), network: t.network });
  }
  return list;
}

// siteOf is the site of a link, without www., as the panel names it.
function siteOf(link: string): string {
  try {
    return new URL(link).hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
}

// What Publish says: Publish while the brief can go out, then how far it
// went, or that its email was stopped.
export function publishWords(step: Step, link: string, busy: boolean, stopped = false): string {
  if (busy) return "Publishing";
  if (stopped) return "Stopped";
  return out(step, link) ? stepWords(step === "" ? "sent" : step) : "Publish";
}

// When the brief goes out, in words, in the Mac's own time: today or
// tomorrow at a time, or the day and date, see the spec's send time.
// Short, for a button, a day within the week is only its name, Monday
// at 13:00, since the whole date made the box's buttons wider than the
// box, Tim saw on 11 December 2026. What the box says has the date.
export function sendWords(at: string, now: Date, short = false): string {
  const when = new Date(at);
  if (Number.isNaN(when.getTime()) || when.getFullYear() < 2000) return "";
  const time = when.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  const day = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(when) - day(now)) / 86_400_000);
  if (days === 0) return `today at ${time}`;
  if (days === 1) return `tomorrow at ${time}`;
  if (short && days > 0 && days < 7) return `${when.toLocaleDateString("en-GB", { weekday: "long" })} at ${time}`;
  return `${when.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" })} at ${time}`;
}

// wentWords says how the brief went out: Sent at a time, Sending, or
// Scheduled for when it goes, see sendWords, in the head of the
// preview, and Publish says only Sent. Its time
// on the button made it wider than the bar had room for and squeezed
// the search, Tim found on 12 December 2026.
export function wentWords(step: Step, at: string | undefined, now: Date): string {
  const when = at ? sendWords(at, now) : "";
  switch (step) {
    case "scheduled":
      return when ? `Scheduled ${when}` : "Scheduled";
    case "sending":
      return "Sending";
  }
  return when ? `Sent ${when}` : "Sent";
}

// testWords is the last test in the head of the preview: which it was, by
// its time, what became of it, never more than Ghost has heard, and the
// address, so the user knows which inbox to look in.
export function testWords(test: PreviewTest): string {
  const at = new Date(test.at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  const became = { underway: "on its way to", delivered: "delivered to", refused: "refused by", unheard: "went out, nothing heard from" }[test.status];
  return `Test of ${at} ${became} ${test.to}`;
}

// later says the time to send at is still ahead, so Publish can offer to
// schedule it.
export function later(at: string, now: Date): boolean {
  const when = new Date(at).getTime();
  return !Number.isNaN(when) && when > now.getTime() + 60_000;
}

// What a check that failed found, said as what is wrong, since a name of
// the check read as a mystery in red, Tim said on 11 December 2026.
const kinds: Record<Finding["kind"], string> = {
  drafts: "No wording yet",
  words: "Words missing",
  links: "A link does not work",
  length: "Length",
  credits: "No source to link",
  cashtags: "Too many cashtags",
};

// paneChecks are the checks a story's pane lists: only what was found
// wrong. That a story has no wording yet is said by the cards waiting
// for its drafts, and a check still running says nothing, since it
// flashed under the cards for a moment each time the main source changed:
// Tim found both of no use in red, 14 December 2026. A story of Tim's
// own leaves out too that it has no source to link yet: he is writing
// it, and the links of its note give it, 13 December 2026. Publish still
// asks. Cashtags too many are red in the cards themselves.
export function paneChecks(checks: Finding[], own: boolean): Finding[] {
  return checks.filter((f) => !f.waiting && f.kind !== "drafts" && f.kind !== "cashtags" && !(own && f.kind === "credits"));
}

export function kindWords(k: Finding["kind"]): string {
  return kinds[k] ?? k;
}

// A finding in words: what is wrong, and what it found where there is
// more to say.
export function findingWords(f: Finding): string {
  return f.waiting ? `${kindWords(f.kind)}: checking` : f.says ? `${kindWords(f.kind)}: ${f.says}` : kindWords(f.kind);
}

// The checks that failed, one line for each story, as the box Publish
// asks in lists them: the story's headline and what is wrong with it,
// in a few words. A check of the whole brief, its length, has a line of
// its own named The brief, as internal/brief's Says names it, with what
// it found, since that is short and is the point. What a check of a
// story found in full, a link and its answer, is in the story's pane.
// Listed in full in the box, every check ran to a wall of red. There is
// no check of a repeat: Tim had it taken out on 14 December 2026, as
// wrong both ways.
export function failedStories(failed: Finding[]): { headline: string; wrong: string }[] {
  const lines: { headline: string; wrong: string }[] = [];
  const by = new Map<string, Finding[]>();
  for (const f of failed) {
    if (!f.story) {
      lines.push({ headline: "The brief", wrong: f.says || kindWords(f.kind) });
      continue;
    }
    by.set(f.story, [...(by.get(f.story) ?? []), f]);
  }
  for (const fs of by.values()) {
    const wrong = [...new Set(fs.map((f) => kindWords(f.kind)))].join(", ");
    lines.push({ headline: fs[0].headline ?? "", wrong });
  }
  return lines;
}

// Whether a story of the brief holds more cashtags than X takes in a
// post, so nothing is published until Tim took the $ off
// those the preview shows in red, as he asked on 21 December 2026. A
// brief whose email was copied goes out as it was copied, which held
// none.
export function cashtagsHold(p: Preview | null): boolean {
  return !!p && p.step !== "email copied" && p.findings.some((f) => f.kind === "cashtags");
}

// The checks that failed, and those still running, of a preview.
export function failing(p: Preview | null): { failed: Finding[]; waiting: Finding[] } {
  const all = p?.findings ?? [];
  return { failed: all.filter((f) => !f.waiting), waiting: all.filter((f) => f.waiting) };
}

// How the brief's thread on a network stands, said after the time it
// went out in the head of the preview, and nothing while every post is
// out, as Tim chose on 17 December 2026, see the mockup "When X stops".
// posting, the thread posting now, Post the rest just pressed too. stopped
// is a thread posting stopped on, said in the colour of what failed, and
// waiting one never posted by itself, a brief scheduled, which waits
// for Post the rest: both open the panel of its posts. posted and total
// count its posts.
export type ThreadOne = {
  network: string;
  words: string;
  posting: boolean;
  stopped: boolean;
  posted: number;
  total: number;
  thread: PreviewThread;
};

// ThreadState is every thread left together, its words each one's, its
// counts over all of them, and each one in each, the first's network
// and thread first.
export type ThreadState = ThreadOne & { each: ThreadOne[] };

export function threadState(threads: PreviewThread[] | undefined, pressed = false): ThreadState | null {
  const each = (threads ?? []).filter((t) => t.posts.some((p) => !p.posted)).map((t) => threadOne(t, pressed));
  if (each.length === 0) return null;
  // Every network left says how it stands, so one that stopped is never
  // hidden behind another, and the rule fills over every post left.
  return {
    ...each[0],
    words: each.map((e) => e.words).join(" · "),
    posting: each.some((e) => e.posting),
    stopped: each.some((e) => e.stopped),
    posted: each.reduce((n, e) => n + e.posted, 0),
    total: each.reduce((n, e) => n + e.total, 0),
    each,
  };
}

// threadOne is how one network's thread stands, t one with a post left.
function threadOne(t: PreviewThread, pressed: boolean): ThreadOne {
  const total = t.posts.length;
  const posted = t.posts.filter((p) => p.posted).length;
  const at = Math.min(posted + 1, total);
  if (t.posting || pressed) {
    return { network: t.network, words: `Posting on ${t.network}, ${at} of ${total}`, posting: true, stopped: false, posted, total, thread: t };
  }
  if (posted === 0 && !t.failed) {
    return { network: t.network, words: `Not on ${t.network} yet`, posting: false, stopped: false, posted, total, thread: t };
  }
  return { network: t.network, words: `${t.network} stopped at ${at} of ${total}`, posting: false, stopped: true, posted, total, thread: t };
}
