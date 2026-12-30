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
// the minutes left, "" while no research ran that says it.
export interface LineSaid {
  count: number;
  left: string;
}

// The least work that runs still takes, as a share of the usual, so work
// that runs over its time never counts as done.
const LEAST_LEFT = 0.15;

// stillTakes is how many seconds work still takes that usually takes usual
// of them and runs since since, 0 while nobody said when it began.
export const stillTakes = (usual: number, since: number, now: number): number => Math.max(usual - (since > 0 ? Math.max(now - since, 0) / 1000 : 0), usual * LEAST_LEFT);

// minutes is how the time left is said, the same wherever it is: 1 min at
// the least, "" for less than 0, which is not known.
export const minutes = (seconds: number): string => (seconds < 0 ? "" : `${Math.max(1, Math.round(seconds / 60))} min`);

// readyIn is in how many seconds each story of the line has its drafts,
// as if each took as long as is usual, usual seconds from its turn, and
// room of them ran at once, each turn going to the next in the line.
export function readyIn(line: readonly InLine[], usual: number, room: number, now: number): Map<string, number> {
  const ready = new Map<string, number>();
  for (const s of line) {
    if (s.place > 0) continue;
    ready.set(s.id, stillTakes(usual, s.since, now));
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

// lineSaid is what each tab of t says of the line. An earlier brief says
// nothing, as with the ring, see workOn in lib/today.ts.
export function lineSaid(t: Today | null, line: readonly InLine[], usual: number, room: number, now: number): Record<Group, LineSaid> {
  const out = {} as Record<Group, LineSaid>;
  const ready = line.length > 0 && !t?.earlier ? readyIn(line, usual, room, now) : new Map<string, number>();
  for (const [g] of TABS) {
    const mine = ready.size > 0 ? rowsIn(t, g).flatMap((r) => ready.get(r.id) ?? []) : [];
    out[g] = { count: mine.length, left: mine.length > 0 && usual > 0 ? minutes(Math.max(...mine)) : "" };
  }
  return out;
}
