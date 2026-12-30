// What the line at the foot of a story's pane says of its research, see
// ResearchLine.svelte, as Tim chose on the canvas of the work queue, 17
// December 2026: one line closed, and open, what each run did, the
// newest first. Kept apart from drawing so it can be tested.

import type { Continued, ReadPage, ResearchLine } from "./api";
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
  // The story has drafts.
  written?: boolean;
  live?: Live;
}

// The stories of other days one with this, the newest first, as Go has them.
export interface Running {
  later?: Continued[];
  earlier?: Continued[];
}

// A time as the line says it: 13:09 today, and the day before it on
// another day, 16 Dec 13:09.
export function when(at: string, now: Date): string {
  const t = new Date(at);
  return `${t.toDateString() === now.toDateString() ? "" : `${dayOf(t)} `}${clock(t)}`;
}
export const dayOfBrief = (id: string): string => dayOf(new Date(`${id.slice(0, 10)}T12:00`));
const dayOf = (t: Date): string => t.toLocaleDateString("en-GB", { day: "numeric", month: "short" });

// The closed line, its parts joined by middle dots: Research · 1 run ·
// 13:09, Research · 2 runs · last 13:34, Research · 2nd in line,
// Research · run 3 · Reading example.org/…/page, the step at work as the
// history's top row says it, as Tim asked on 17 December 2026, and
// nothing for a story never researched, so the pane says nothing of
// research it never had. Old news says so in place of the runs, Research ·
// 8 January 2026, old news · 13:09, since the app moved it to Rejected and
// this is why, and so does a run that wrote no drafts, since it found neither
// who moved the number nor why, as Tim chose on 27 December 2026, until Write
// wrote them. A story in a running story says the day it was told last,
// continues 25 Dec, and the day it was told next, goes on 27 Dec. One with
// words and no research says No runs, since a story is connected from here.
export function line(r: ResearchLine | undefined, s: Now, now: Date = new Date(), of: Running = {}, worded = false): string[] {
  const runs = r?.runs.length ?? 0;
  if (s.researching && s.place > 0) return ["Research", inLine(s.place)];
  if (s.researching) return ["Research", `run ${s.live?.run.n ?? runs + 1}`, doing(s.live) || (s.drafting ? "Writing" : "Starting")];
  const goesOn = [
    ...(of.earlier?.length ? [`continues ${dayOfBrief(of.earlier[0].brief)}`] : []),
    ...(of.later?.length ? [`goes on ${dayOfBrief(of.later.at(-1)!.brief)}`] : []),
  ];
  if (!r || runs === 0) return worded || goesOn.length > 0 ? ["Research", "no runs", ...goesOn] : [];
  const at = r.at && Date.parse(r.at) > 0 ? when(r.at, now) : "";
  const old = r.runs.flatMap((run) => run.steps ?? []).find((s) => s.what === "when" && s.found)?.short;
  if (old) return ["Research", old, ...(at ? [at] : []), ...goesOn];
  if (!s.written && r.runs[0]?.steps?.some((s) => s.what === "story")) return ["Research", noStory, ...(at ? [at] : []), ...goesOn];
  if (runs === 1) return ["Research", "1 run", ...(at ? [at] : []), ...goesOn];
  return ["Research", `${runs} runs`, ...(at ? [`last ${at}`] : []), ...goesOn];
}

const noStory = "No story yet";

// What the run going does now, in words: the page it reads, the facts
// it found sorted into what it knows, the next pages planned, the web
// searched for a question left open, the drafts written, or nothing before
// its first step.
export function doing(live: Live | undefined): string {
  switch (live?.step) {
    case "reading":
      return live.reading ? `Reading ${shortLink(live.reading)}` : "Reading";
    case "sorting":
      return "Sorting the facts";
    case "planning":
      return "Planning the next pages";
    case "searching":
      return "Searching the web";
    case "drafting":
      return "Writing";
    default:
      return "";
  }
}

// One row of the history: a run's start, Research run 2, with the
// bigger dot, as Tim asked on 17 December 2026, a page
// read, with a dot that says what it gave, the drafts landing, and on
// top of the run going, the step it is at now, its dot pulsing. Found
// something is a filled dot, nothing new a hollow one, and a page that
// could not be read the one in colour, red, as Tim chose on 17 December
// 2026. A step that is no page has the same two dots, filled for one that
// found what it looked for. Told is a story of another day one with this, with
// the paper plane for its dot and its day for the time, as Tim chose on 27
// December 2026: the later days on top of every run and the earlier ones under
// the oldest, and after it not sent where its brief never went out, or not sent
// yet for the one being made.
export interface Row {
  // What a step that is no page looked for is a row of its own, asked, and
  // what it came to the row under it, answer: found, Not found, or that the
  // look itself failed. One question one line, one answer one line, as Tim
  // asked on 25 December 2026.
  kind: "start" | "asked" | "found" | "nothing" | "failed" | "now" | "drafted" | "told";
  answer: boolean;
  // What the row opens on, for an answer that was found and for a sentence
  // of the drafts no source says: the sentence whole,
  // with the question where its line has it in brief, and for a question of
  // the note the whole of it, with note, the words of the user it was made
  // from, so they can see that it asks what they did. Empty for every other
  // row.
  whole: string;
  question: string;
  note: string;
  time: string;
  // Whether its run kept any time, so a run from before times were kept
  // leaves no empty column, found by Tim.
  timed: boolean;
  words: string;
  // The page the row names, which a click opens, empty for none.
  link: string;
  // What the row adds after its words, the facts or why it gave none, and
  // the day where it is another than the row before it was on: the start of
  // a run says it for the whole run, so the time stays as wide as a clock.
  more: string;
  // The run it belongs to, from 1, and whether the line joining the
  // run's dots runs above and below its dot.
  run: number;
  up: boolean;
  down: boolean;
  // The story of a row told, null for every other.
  told: Continued | null;
}

// The page as the history names it: its site, and the last part of its
// path when it has one, the parts between left out, so pages of one
// site tell apart at a glance. The part is read as words, %2B as +, and
// a long one, an address or a hash, keeps its ends, so the row has room
// for what the page gave. A story of an earlier brief is no page of the web
// and is named by its brief.
export function shortLink(link: string): string {
  const told = earlier(link);
  if (told) return `Brief of ${dayOfBrief(told.brief)}`;
  try {
    const u = new URL(link);
    const host = u.hostname.replace(/^www\./, "");
    const parts = u.pathname.split("/").filter(Boolean);
    if (parts.length === 0) return host;
    const last = short(decoded(parts.at(-1)!));
    return parts.length === 1 ? `${host}/${last}` : `${host}/…/${last}`;
  } catch {
    return link;
  }
}

// The brief and the story of a link research keeps an earlier brief's story
// under, brief:2026-12-18/0f94f3f08105806a, null for any other. The second
// brief of a day is 2026-12-14-2. Earlier.link in internal/research writes
// it, and both read internal/research/testdata/earlier.json in their tests.
export function earlier(link: string): { brief: string; story: string } | null {
  const [, brief, story] = /^brief:(\d{4}-\d\d-\d\d(?:-\d+)?)\/(\w+)$/.exec(link) ?? [];
  return story ? { brief, story } : null;
}

function decoded(part: string): string {
  try {
    return decodeURIComponent(part);
  } catch {
    return part;
  }
}

// A part of a path over 24 characters keeps its first 10 and last 6.
function short(part: string): string {
  const chars = [...part];
  return chars.length > 24 ? `${chars.slice(0, 10).join("")}…${chars.slice(-6).join("")}` : part;
}

// What a page gave: its facts, and how many it had of other news that
// were left out, since nothing on it joined them to the story, here and
// nowhere else on screen, as the user asked on 25 December 2026.
function gave(p: ReadPage): string {
  if (p.failed) return "could not be read";
  const facts = p.facts === 1 ? "1 fact" : `${p.facts} facts`;
  const strayed = p.strayed ?? 0;
  if (strayed === 0) return p.facts > 0 ? facts : p.taken ? "read" : "nothing new";
  return p.facts > 0 ? `${facts}, ${strayed} of other news left out` : `${strayed} of other news left out`;
}

// Every row of the history, each run the newest first: its drafts
// landing, its steps that are no page, its pages, then its start at its foot, the line joining the
// dots of one run and never two, but for the stories of other days, whose line
// runs into the newest run and on from the oldest. The run going, live, comes first, the
// step it is at on top, with the time it began.
export function history(r: ResearchLine | undefined, live?: Live, now: Date = new Date(), of: Running = {}): Row[] {
  const out: Row[] = [];
  const at = (t?: string) => (t && Date.parse(t) > 0 ? t : "");
  const runs = live ? [live.run, ...(r?.runs ?? []).filter((x) => x.n !== live.run.n)] : (r?.runs ?? []);
  for (const run of runs) {
    const rows: Row[] = [];
    const row = (kind: Row["kind"], time: string, words: string, link = "", more = "", step: Partial<Row> = {}) =>
      rows.push({ kind, answer: false, whole: "", question: "", note: "", time, timed: false, words, link, more, run: run.n, up: false, down: false, told: null, ...step });
    if (live && run === live.run) row("now", at(live.since || run.start), doing(live) || "Starting");
    // A Write after the run's drafts may add a step, which stands over them.
    let landed = !run.drafted;
    const lands = () => {
      if (!landed) row("drafted", at(run.drafted), "Written");
      landed = true;
    };
    // A run of before 28 December 2026 may have several bridges between its
    // facts, and they answer one question, so it is asked once over them.
    let last = "";
    for (const s of run.steps ?? []) {
      if (!landed && !(Date.parse(s.at ?? "") > Date.parse(run.drafted ?? ""))) {
        lands();
        last = "";
      }
      const asked = s.asked || s.words || "";
      if (`${s.what} ${asked}` !== last) row("asked", at(s.at), asked, "", "", s.note ? { whole: s.words ?? "", note: s.note } : {});
      last = `${s.what} ${asked}`;
      if (s.found) row("found", at(s.at), s.short || s.answer || (s.what === "check" ? "Checked" : "Found"), s.link, "", { answer: true, whole: s.answer ?? "", question: s.asked ? (s.words ?? "") : "" });
      else if (s.failed) row("failed", at(s.at), s.short || (s.what === "background" ? "Could not be written" : "Could not be looked for"), "", "", { answer: true });
      else if (s.what === "story") row("nothing", at(s.at), noStory, "", "", { answer: true, whole: s.answer ?? "" });
      // A sentence of the drafts no source says, the whole of it a click away.
      else row("nothing", at(s.at), s.answer ? `Not found: ${s.answer}` : "Not found", "", "", { answer: true, whole: s.answer ?? "" });
    }
    lands();
    for (const p of run.pages) {
      const kind = p.failed ? "failed" : p.facts > 0 ? "found" : "nothing";
      row(kind, at(p.at), shortLink(p.link), p.link, gave(p));
    }
    row("start", at(run.start), `Research run ${run.n}`);
    const timed = rows.some((x) => x.time !== "");
    let day = now.toDateString();
    for (const x of rows.toReversed()) {
      if (!x.time) continue;
      const t = new Date(x.time);
      if (t.toDateString() !== day) x.more = [x.more, dayOf(t)].filter(Boolean).join(", ");
      day = t.toDateString();
      x.time = clock(t);
    }
    for (const [i, x] of rows.entries()) {
      x.timed = timed;
      x.up = i > 0;
      x.down = i < rows.length - 1;
    }
    out.push(...rows);
  }
  const told = (t: Continued): Row => ({
    kind: "told", answer: false, whole: "", question: "", note: "", time: dayOfBrief(t.brief), timed: true, words: t.headline, link: `brief:${t.brief}/${t.story}`,
    more: t.sent ? "" : t.open ? "not sent yet" : "not sent", run: 0, up: true, down: true, told: t,
  });
  const later = (of.later ?? []).map(told);
  if (later.length > 0 && out.length > 0) out[0].up = true;
  const earlier = (of.earlier ?? []).map(told);
  if (earlier.length > 0 && out.length > 0) out.at(-1)!.down = true;
  const all = [...later, ...out, ...earlier];
  if (all.length > 0) all.at(-1)!.down = false;
  if (all.length > 0) all[0].up = false;
  return all;
}
