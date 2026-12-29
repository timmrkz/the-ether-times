// The line of research as the tabs of Today tell it: how many stories of
// a tab are researched now or wait their turn, inside the ring that runs
// beside the tab's name, and how many minutes until the last of them has
// its drafts. Tim asked for it on 28 December 2026, since he had to look
// for the highest number in the list to know how many there are.
import type { Today } from "./api";
import { rowsIn, TABS, type Group } from "./today";

// A story in the line: place is where it waits, 1 for the next, 0 once
// its turn came, and since when its turn runs, 0 while nobody said.
export interface InLine {
  id: string;
  place: number;
  since: number;
}

// What a tab says of the line: how many of its stories are in it, and
// the minutes left, "" while too few researches ran to say.
export interface LineSaid {
  count: number;
  left: string;
}

// The least a research that runs still takes, as a share of the usual,
// so one that runs over its time never counts as done.
const LEAST_LEFT = 0.15;

// readyIn is in how many seconds each story of the line has its drafts,
// as if each took as long as is usual, usual seconds from its turn, and
// room of them ran at once, each turn going to the next in the line.
export function readyIn(line: readonly InLine[], usual: number, room: number, now: number): Map<string, number> {
  const ready = new Map<string, number>();
  for (const s of line) {
    if (s.place > 0) continue;
    const ran = s.since > 0 ? Math.max(now - s.since, 0) / 1000 : 0;
    ready.set(s.id, Math.max(usual - ran, usual * LEAST_LEFT));
  }
  // When each of the places that research at once is free.
  const free = [...ready.values()];
  while (free.length < Math.max(room, 1)) free.push(0);
  for (const s of line.filter((s) => s.place > 0).sort((a, b) => a.place - b.place)) {
    const first = free.indexOf(Math.min(...free));
    free[first] += usual;
    ready.set(s.id, free[first]);
  }
  return ready;
}

// leftIn is the minutes until the last of stories ready in so many seconds
// has its drafts, "" while too few researches ran to say.
const leftIn = (ready: readonly number[], usual: number): string => (ready.length > 0 && usual > 0 ? `${Math.max(1, Math.round(Math.max(...ready) / 60))} min` : "");

// lineLeft is the same for the whole line, whatever tab its stories are on.
export const lineLeft = (line: readonly InLine[], usual: number, room: number, now: number): string => leftIn([...readyIn(line, usual, room, now).values()], usual);

// lineSaid is what each tab of t says of the line. An earlier brief says
// nothing, as with the ring, see workOn in lib/today.ts.
export function lineSaid(t: Today | null, line: readonly InLine[], usual: number, room: number, now: number): Record<Group, LineSaid> {
  const out = {} as Record<Group, LineSaid>;
  const ready = line.length > 0 && !t?.earlier ? readyIn(line, usual, room, now) : new Map<string, number>();
  for (const [g] of TABS) {
    const mine = ready.size > 0 ? rowsIn(t, g).flatMap((r) => ready.get(r.id) ?? []) : [];
    out[g] = { count: mine.length, left: leftIn(mine, usual) };
  }
  return out;
}
