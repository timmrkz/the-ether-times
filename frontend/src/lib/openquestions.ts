// What searching the web for the questions research left open brings and
// costs, as the four cards at the top of Searches say it, the look Tim
// picked on 24 December 2026: the numbers of one week, large, and under
// them a bar for each week, see components/OpenQuestions.svelte.

import type { OpenQuestions, OpenWeek } from "./api";
import { dollars } from "./sources";

// A card: its label, the number of the week shown, the line under it, in
// the colour of a warning when warn, and the share of the highest bar each
// week's has, from 0 to 1.
export interface Card {
  label: string;
  value: string;
  sub: string;
  warn: boolean;
  shares: number[];
}

// The weeks with a bar, from the first that searched, so the first days
// show no row of nothing, and none before anything was searched.
export function weeksShown(o: OpenQuestions): OpenWeek[] {
  const first = o.weeks.findIndex((w) => w.searched > 0);
  return first < 0 ? [] : o.weeks.slice(first);
}

const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short" });

// The days of a week, 11 Dec to 17 Dec.
export const daysOf = (w: OpenWeek): string => `${day(w.from)} to ${day(w.to)}`;

// What an answer cost, in millionths of a dollar, none in a week without
// one.
const each = (w: OpenWeek): number | null => (w.answered > 0 ? w.micros / w.answered : null);
const cents = (micros: number | null) => (micros === null ? "—" : `${(micros / 10_000).toFixed(1)} cents`);

// The four cards for week at of weeks, the last of which is the seven days
// up to today.
export function cards(o: OpenQuestions, weeks: OpenWeek[], at: number): Card[] {
  const w = weeks[at];
  const now = at === weeks.length - 1;
  const when = now ? "last 7 days" : daysOf(w);
  const few = now && o.few > 0;
  const card = (label: string, value: string, of: (w: OpenWeek) => number, sub = when, warn = false): Card => {
    const top = Math.max(...weeks.map(of));
    return { label, value, sub, warn, shares: weeks.map((x) => (top > 0 ? of(x) / top : 0)) };
  };
  return [
    card("Questions answered", `${w.answered} of ${w.searched}`, (x) => x.answered, few ? `Few were, so ${o.few} a day are searched` : when, few),
    card("Reached a draft", String(w.drafted), (x) => x.drafted),
    card("Cost of the searches", dollars(w.micros), (x) => x.micros, now ? `${dollars(o.spent)} of ${dollars(o.budget).replace(/\.00$/, "")} this month` : when),
    card("Cost of an answer", cents(each(w)), (x) => each(x) ?? 0),
  ];
}
