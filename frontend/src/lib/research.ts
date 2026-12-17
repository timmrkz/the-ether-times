// What the line at the foot of a story's pane says of its research, see
// ResearchLine.svelte, as Tim chose on the canvas of the work queue, 17
// December 2026: one line closed, and open, what each run did, the
// newest first. Kept apart from drawing so it can be tested.

import type { ResearchLine } from "./api";
import type { Live } from "./today";
import { clock } from "./collecting";
import { inLine } from "./today";

// Where the research of a story stands now: waiting in line at place,
// researching, with the run as it goes, or writing the drafts from what
// it found.
export interface Now {
  researching: boolean;
  place: number;
  drafting: boolean;
  live?: Live;
}

// A time as the line says it: 13:09 today, and the day before it on
// another day, 16 Dec 13:09.
export function when(at: string, now: Date): string {
  const t = new Date(at);
  const day = t.toDateString() === now.toDateString() ? "" : `${t.toLocaleDateString("en-GB", { day: "numeric", month: "short" })} `;
  return `${day}${clock(t)}`;
}

// The closed line, its parts joined by middle dots: Research · 1 run ·
// 13:09, Research · 2 runs · last 13:34, Research · 2nd in line,
// Research · run 3 · researching, and nothing for a story never
// researched, so the pane says nothing of research it never had.
export function line(r: ResearchLine | undefined, s: Now, now: Date = new Date()): string[] {
  const runs = r?.runs.length ?? 0;
  if (s.researching && s.place > 0) return ["Research", inLine(s.place)];
  if (s.researching) return ["Research", `run ${s.live?.run.n ?? runs + 1}`, s.drafting ? "drafting" : "researching"];
  if (!r || runs === 0) return [];
  const at = r.at && Date.parse(r.at) > 0 ? when(r.at, now) : "";
  if (runs === 1) return ["Research", "1 run", ...(at ? [at] : [])];
  return ["Research", `${runs} runs`, ...(at ? [`last ${at}`] : [])];
}

// One row of the history: a run's start, with the bigger dot, a page
// read, with a dot that says what it gave, the page being read now, or
// the drafts landing, in words alone. Found something is a filled dot,
// nothing new a hollow one, and a page that could not be read the one
// in colour, red, as Tim chose on 17 December 2026.
export interface Row {
  kind: "start" | "found" | "nothing" | "failed" | "reading" | "drafted";
  time: string;
  // Whether its run kept any time, so a run from before times were kept
  // leaves no empty column, found by Tim.
  timed: boolean;
  words: string;
  // The page the row names, which a click opens, empty for none.
  link: string;
  // What the row adds after its words, the facts or why it gave none.
  more: string;
  // The run it belongs to, from 1, and whether the line joining the
  // run's dots runs above and below its dot.
  run: number;
  up: boolean;
  down: boolean;
}

// The page as the history names it: its site, and the last part of its
// path when it has one, the parts between left out, so pages of one
// site tell apart at a glance.
export function shortLink(link: string): string {
  try {
    const u = new URL(link);
    const host = u.hostname.replace(/^www\./, "");
    const parts = u.pathname.split("/").filter(Boolean);
    if (parts.length === 0) return host;
    if (parts.length === 1) return `${host}/${parts[0]}`;
    return `${host}/…/${parts.at(-1)}`;
  } catch {
    return link;
  }
}

// Every row of the history, each run the newest first: its drafts
// landing, its pages, then its start at its foot, the line joining the
// dots of one run and never two. The run going, live, comes first, with
// the page it reads now on top.
export function history(r: ResearchLine | undefined, live?: Live, now: Date = new Date()): Row[] {
  const out: Row[] = [];
  const at = (t?: string) => (t && Date.parse(t) > 0 ? when(t, now) : "");
  const runs = live ? [live.run, ...(r?.runs ?? []).filter((x) => x.n !== live.run.n)] : (r?.runs ?? []);
  for (const run of runs) {
    const rows: Row[] = [];
    const row = (kind: Row["kind"], time: string, words: string, link = "", more = "") =>
      rows.push({ kind, time, timed: false, words, link, more, run: run.n, up: false, down: false });
    if (live && run === live.run && live.reading) row("reading", "", `Reading ${shortLink(live.reading)}`);
    if (run.drafted) row("drafted", at(run.drafted), "Drafted");
    for (const p of run.pages) {
      const kind = p.failed ? "failed" : p.facts > 0 ? "found" : "nothing";
      const more = p.failed ? "could not be read" : p.facts > 0 ? (p.facts === 1 ? "1 fact" : `${p.facts} facts`) : "nothing new";
      // A page of the run going is kept only once the run is, and
      // opens from then on, see review.ReadLink.
      row(kind, at(p.at), shortLink(p.link), live && run === live.run ? "" : p.link, more);
    }
    row("start", at(run.start), run.n === 1 ? "Research" : "Research again");
    const timed = rows.some((x) => x.time !== "");
    for (const x of rows) x.timed = timed;
    const dots = rows.flatMap((x, i) => (dotless(x) ? [] : [i]));
    const first = dots[0] ?? 0;
    const last = dots.at(-1) ?? 0;
    for (const i of dots) {
      rows[i].up = i > first;
      rows[i].down = i < last;
    }
    // A row with no dot between two dots carries the line through.
    for (let i = first + 1; i < last; i++) if (dotless(rows[i])) rows[i].up = rows[i].down = true;
    out.push(...rows);
  }
  return out;
}

// Whether a row has no dot of its own: the drafts landing and the page
// being read are said in words alone.
export function dotless(r: Row): boolean {
  return r.kind === "drafted" || r.kind === "reading";
}
