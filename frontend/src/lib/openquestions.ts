// What searching the web for the questions research left open brings and
// costs, as the four cards on the tab Questions of Searches say it, the look Tim
// picked on 24 December 2026: the numbers of one week, large, and under
// them a bar for each week, its number on top, and under the cards the
// questions themselves, see components/OpenQuestions.svelte.

import type { OpenQuestions, OpenWeek, SearchRow } from "./api";
import type { Values } from "./narrow";
import { isQuestion, kindOf, shownSearches } from "./searches";
import { dollars } from "./sources";
import { placeIn, timeOf, type Column } from "./table";

// A card: its label, the number of the week shown, the line under it, in
// the colour of a warning when warn, and its bars, one a week.
export interface Card {
  label: string;
  value: string;
  sub: string;
  warn: boolean;
  bars: Bar[];
}

// A bar: its share of the highest, from 0 to 1, and its number, short
// enough to stand on it, "" for a week with none.
export interface Bar {
  share: number;
  says: string;
}

const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short" });

// The days of a week, 11 Dec to 17 Dec.
export const daysOf = (w: OpenWeek): string => `${day(w.from)} to ${day(w.to)}`;

// What an answer cost, in millionths of a dollar, none in a week without
// one.
const each = (w: OpenWeek): number | null => (w.answered > 0 ? w.micros / w.answered : null);
const cents = (micros: number | null) => (micros === null ? "—" : `${(micros / 10_000).toFixed(1)} cents`);

// A sum as short as a bar is wide, 39¢ or $1.2.
const short = (micros: number) => (micros < 995_000 ? `${Math.round(micros / 10_000)}¢` : `$${(micros / 1_000_000).toFixed(1)}`);

// The four cards for week at, the last of which is the seven days up to
// today. Before the first search they say when it comes: they were hidden
// until then, and Tim looked for them on 24 December 2026.
export function cards(o: OpenQuestions, at: number): Card[] {
  const weeks = o.weeks;
  const w = weeks[at];
  const none = weeks.every((x) => x.searched === 0);
  const now = at === weeks.length - 1;
  const when = now ? "last 7 days" : daysOf(w);
  const few = now && o.few > 0;
  const card = (label: string, value: string, of: (w: OpenWeek) => number, says: (n: number) => string, sub = when, warn = false): Card => {
    const top = Math.max(...weeks.map(of));
    return { label, value, sub, warn, bars: weeks.map((x) => (of(x) > 0 ? { share: of(x) / top, says: says(of(x)) } : { share: 0, says: "" })) };
  };
  return [
    card("Questions answered", none ? "None yet" : `${w.answered} of ${w.searched}`, (x) => x.answered, String, none ? "Starts with the next research" : few ? `Few were, so ${o.few} a day are searched` : when, few),
    card("Reached a draft", String(w.drafted), (x) => x.drafted, String),
    card("Cost of the searches", dollars(w.micros), (x) => x.micros, short, now ? `${dollars(o.spent)} of ${dollars(o.budget).replace(/\.00$/, "")} this month` : when),
    card("Cost of an answer", cents(each(w)), (x) => each(x) ?? 0, (n) => `${(n / 10_000).toFixed(1)}¢`),
  ];
}

// The place of the week shown: the one picked by its first day, since the
// weeks move on at midnight, and the last seven days while none is.
export function weekAt(weeks: OpenWeek[], picked: string): number {
  const i = weeks.findIndex((w) => w.from === picked);
  return i < 0 ? weeks.length - 1 : i;
}

// What a search can ask for of a question, see lib/narrow.ts.
const values: Values<SearchRow> = { kind: kindOf, answer: answerOf };

// The questions searched for in week w, or, while something is typed in
// the field of Searches, those of every week that hold it.
export function questionsOf(rows: SearchRow[], w: OpenWeek | undefined, typed: string): SearchRow[] {
  const all = rows.filter(isQuestion);
  return typed.trim() || !w ? shownSearches(all, typed, values) : all.filter((r) => r.day >= w.from && r.day <= w.to);
}

// What became of a question, so the rows say which the cards count: a
// page of its search answered it, and a draft tells the answer. One that
// research answered from another page is found all the same: who got the
// $42 million of 26 December 2026 was, and said Not found.
export function answerOf(r: SearchRow): string {
  return r.failed ? "Failed" : r.told ? "In a draft" : r.answered ? "Answered" : r.elsewhere ? "Found elsewhere" : "Not found";
}

// What can become of a question, the best last, so Answer sorted from the
// most puts those a draft tells on top and those whose search failed at
// the foot, each together.
const answers = ["Failed", "Not found", "Found elsewhere", "Answered", "In a draft"];

// The columns of the questions, a row's story beside its question, since
// a question alone seldom says what it is about.
export const columns: Column<SearchRow>[] = [
  { key: "question", label: "Question", share: 46, least: 14, words: (r) => r.words },
  { key: "story", label: "Story", share: 24, least: 8, words: (r) => r.from },
  { key: "kind", label: "Kind", share: 10, least: 6, words: kindOf },
  { key: "asked", label: "Asked", share: 8, least: 5, amount: (r) => timeOf(r.asked) },
  { key: "answer", label: "Answer", share: 12, least: 6, amount: placeIn(answers, answerOf) },
];
export const answersSaid =
  "Answered is a question a page of its search answered, and In a draft one whose answer a draft tells. Found elsewhere is one research answered from another page, which the cards do not count. Data is a question that asks for a number over time.";
