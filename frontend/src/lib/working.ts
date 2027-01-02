// What the app works on, in words and page by page. Go tells every run as it
// begins and ends, see cmd/ethertimes-app/working.go, so nothing works
// unseen, the hard rule the user made on 29 December 2026. Each run belongs
// to one page: its dot pulses in the rail, and in the open sidebar a ring
// stands at the end of its row, which opens what runs there, see
// AtWork.svelte. A run is said here by its name in the timings, and
// TestEveryRunIsSaidOnTheScreen fails on one that is not. One that slipped
// through all the same is said by that name, on Today, since a plain word is
// better than none.

import type { Collecting, Laboratory, ModelsState, SourceFinding, Worked, Working, Works } from "./api";
import type { CollectView } from "./collecting";
import type { FindView } from "./finding";
import type { LabView } from "./laboratory";
import { named } from "./performance";
import { stillTakes, type InLine } from "./researchline";

// The pages whose work shows on their row.
export type WorkPage = "today" | "sources" | "memory" | "settings" | "laboratory" | "updates";

export type RunSaid = {
  page: WorkPage;
  // What its Stop in the panel ends, where nothing but the run knows of it.
  stop?: Stops;
  // What it is doing, and why, for whoever wonders what the Mac works on.
  says: string;
  why: string;
};

export const runsSaid: Record<string, RunSaid> = {
  collect: { page: "today", says: "Collecting", why: "You pressed Collect." },
  "work on the stories": { page: "today", says: "Working on the stories", why: "Groups and judges what a Collect brought." },
  research: { page: "today", says: "Researching", why: "A story in the brief, or one you pressed Research on." },
  write: { page: "today", says: "Writing", why: "You pressed Write." },
  polish: { page: "today", says: "Polishing", why: "You pressed Polish." },
  "check the user's words": { page: "today", says: "Checking your words", why: "Looks for what the sources contradict." },
  "mark the answers": { page: "memory", says: "Marking the answers", why: "In cards from before the app had the reading model." },
  "follow a story's light": { page: "memory", says: "Following a story's light", why: "You picked it on Light. The first of a day pours the memory as it stood then.", stop: "light" },
  "find sources": { page: "sources", says: "Finding sources", why: "Reads the sites your stories came from." },
  dictate: { page: "today", says: "Listening", why: "You pressed Dictate." },
  laboratory: { page: "laboratory", says: "Running the tests", why: "You started them." },
  "load the language model": { page: "settings", says: "Loading the language model", why: "As the app opens or the model changes." },
  "load the speech model": { page: "settings", says: "Loading the speech model", why: "So Dictate hears at once." },
  "open the app": { page: "today", says: "Opening", why: "The app starts." },
  publish: { page: "today", says: "Sending the brief", why: "You pressed Publish or Send a test." },
  "post the brief": { page: "today", says: "Posting the brief", why: "On the social networks, a post at a time." },
  ask: { page: "today", says: "Asking the language model", why: "Outside of any other work." },
};

export const runSaid = (w: Pick<Working, "name">): RunSaid => runsSaid[w.name] ?? { page: "today", says: named(w.name), why: "" };

// What Stop in the panel ends, none for work that ends by itself in
// seconds or is stopped on its page.
export type Stops = "collect" | "find" | "laboratory" | "research" | "draft" | "publish" | "line" | "light";

// A piece of work a page has in hand.
export type Work = {
  key: string;
  page: WorkPage;
  says: string;
  why: string;
  // The story it works on, "" for none, whose headline then stands over
  // why.
  story: string;
  // When it began, 0 while nobody said.
  began: number;
  // How far it came, from 0 to 1, -1 while not known.
  fraction: number;
  // Its place where it waits its turn, 1 for the next, 0 for work at work.
  waits: number;
  // In about how many seconds it is done, those before it included, -1 for
  // what nobody can say: work the user ends, and a kind that never ran.
  left: number;
  stop: Stops | "";
};

// A story Research, Write or Polish works on.
export type OnStory = { id: string; run: "research" | "write"; stopping: boolean; drafting: boolean; fraction: number };

// Everything the window knows of work in hand.
export type InHand = {
  runs: readonly Working[];
  collecting: Collecting | null;
  collect: CollectView;
  finding: SourceFinding | null;
  find: FindView;
  stories: readonly OnStory[];
  // The stories that wait their turn of research, and in how many seconds
  // each story of the line has its drafts, see readyIn in researchline.ts.
  line: readonly InLine[];
  ready: ReadonlyMap<string, number>;
  // The stories whose work was stopped, until Go says it ended.
  stopping: readonly string[];
  // How long each kind of run usually takes, in ms by its name, and the
  // moment the time left is said for.
  usual: Readonly<Record<string, number>>;
  now: number;
  models: ModelsState | null;
  // Whether a sign-in to X waits for X.
  connecting: boolean;
  laboratory: Laboratory | null;
  lab: LabView | null;
  // What the Updates page says it works on, null for nothing.
  updating: { head: string; more: string; left: number } | null;
  // What was pressed and waits out its countdown, null for nothing, see
  // lib/preview.svelte.ts.
  held: { act: keyof typeof heldSaid; at: number } | null;
};

// Why a story is researched, by who started it, see workAs.by in Go.
const researchedBy: Record<string, string> = {
  press: "You pressed Research.",
  "taken in": "You took it into the brief.",
  app: "The app took it into the brief.",
  "moved on": "It has three new items or more since its research.",
  bookmarked: "You bookmarked a post of it on X.",
  again: "Its research was cut short, so it runs again.",
};

// What waits out its countdown before anything is sent.
const heldSaid = {
  publish: { says: "Sending the brief in a moment", why: "You pressed Publish. Nothing is sent yet." },
  mark: { says: "Marking the brief sent in a moment", why: "You pressed Publish. Nothing is marked yet." },
  post: { says: "Posting the brief in a moment", why: "You pressed Post the rest. Nothing is posted yet." },
};

const collects = ["collect", "work on the stories"];
const onStories = ["research", "write", "polish"];
// Runs the user ends, so nobody knows when.
const endedByHand = ["dictate"];

// inHand is all the app works on. What a press starts is known to the
// window before Go begins the run, and says how far it came, so it is read
// from the state its button is drawn from. Every other run is one Go told
// of, and so is one those states do not know of.
export function inHand(h: InHand): Work[] {
  const runOf = (names: readonly string[], story = "") => h.runs.find((r) => names.includes(r.name) && (!story || r.story === story));
  const began = (names: readonly string[], story = "") => Date.parse(runOf(names, story)?.began ?? "") || 0;
  const work = (key: string, said: RunSaid, more: Partial<Work> = {}): Work => ({ key, story: "", began: 0, fraction: -1, waits: 0, left: -1, stop: "", ...said, ...more });
  // How long a run of a kind still takes, begun at a moment, 0 for not yet.
  const left = (name: string, since: number) => (h.usual[name] > 0 && !endedByHand.includes(name) ? stillTakes(h.usual[name] / 1000, since, h.now) : -1);
  // When the last story of the line is done, for what waits behind it.
  const afterLine = Math.max(0, ...h.ready.values());
  const out: Work[] = [];
  const told = new Set<string>();

  if (h.held) out.push(work("publish", { page: "today", ...heldSaid[h.held.act] }, { began: h.held.at, left: left("publish", 0), stop: "publish" }));
  if (h.collecting?.running) {
    collects.forEach((n) => told.add(n));
    const name = h.runs.some((r) => r.name === collects[1]) ? collects[1] : "collect";
    const said = runsSaid[name];
    out.push(work("collect", { ...said, says: h.collect.button, why: `${said.why} ${h.collect.status}.` }, { began: began(collects), left: left(name, began(collects)), fraction: h.collect.fraction, stop: h.collect.press === "stop" ? "collect" : "" }));
  }
  for (const s of h.stories) {
    // Polish is a Write to the window, and its run says which it is.
    const name = h.runs.some((r) => r.name === "polish" && r.story === s.id) ? "polish" : s.run;
    const said = runsSaid[name];
    const says = s.stopping ? "Stopping" : s.drafting ? runsSaid.write.says : said.says;
    const why = researchedBy[runOf(["research"], s.id)?.by ?? ""] ?? said.why;
    out.push(work(`story ${s.id}`, { ...said, says, why }, { story: s.id, began: began(onStories, s.id), left: name === "research" ? (h.ready.get(s.id) ?? -1) : left(name, began([name], s.id)), fraction: s.fraction, stop: s.stopping ? "" : s.run === "research" ? "research" : "draft" }));
  }
  // A story that waits is a row of its own, so each can be opened or taken out
  // of the line.
  for (const s of h.line.toSorted((a, b) => a.place - b.place)) {
    out.push(work(`story ${s.id}`, { page: "today", says: "", why: "" }, { story: s.id, waits: s.place, left: h.ready.get(s.id) ?? -1, stop: "line" }));
  }
  if (h.finding?.running) {
    told.add("find sources");
    const why = h.finding.after ? "Follows every Collect." : "You pressed Find.";
    out.push(work("find", { ...runsSaid["find sources"], says: h.finding.stopping ? "Stopping" : "Finding sources", why: h.finding.stopping ? why : `${why} ${h.find.status}.` }, { began: began(["find sources"]), left: left("find sources", began(["find sources"])), fraction: h.find.fraction, stop: h.find.press === "stop" ? "find" : "" }));
  } else if (h.finding?.waiting) {
    out.push(work("find", { ...runsSaid["find sources"], why: "Follows every Collect, once the research is done." }, { waits: 1, left: left("find sources", 0) < 0 ? -1 : afterLine + left("find sources", 0) }));
  }
  if (h.laboratory?.running) {
    told.add("laboratory");
    out.push(work("laboratory", { ...runsSaid.laboratory, why: `${h.laboratory.done} of ${h.laboratory.total}${h.laboratory.waiting ? ", waiting behind research" : ""}.` }, { began: began(["laboratory"]), left: h.laboratory.seconds + (h.laboratory.waiting ? afterLine : 0), fraction: h.lab?.fraction ?? -1, stop: h.lab?.press === "stop" ? "laboratory" : "" }));
  }
  for (const d of h.models?.downloads ?? []) {
    if (d.state === "running") out.push(work(`download ${d.kind}`, { page: "settings", says: "Downloading a model", why: d.name }, { fraction: d.fraction, left: d.remaining }));
  }
  if (h.connecting) out.push(work("x", { page: "settings", says: "Connecting X", why: "Waits for your answer in the browser." }));
  if (h.updating) out.push(work("updates", { page: "updates", says: h.updating.head, why: h.updating.more }, { left: h.updating.left }));

  // One taken out of the line is gone from the press on, and never shows as
  // research at work until its run has ended.
  const ofStory = new Set([...[...h.stories, ...h.line].map((s) => s.id), ...h.stopping]);
  for (const r of h.runs) {
    if (told.has(r.name) || (onStories.includes(r.name) && ofStory.has(r.story))) continue;
    out.push(work(`run ${r.id}`, runSaid(r), { story: r.story, began: Date.parse(r.began) || 0, left: left(r.name, Date.parse(r.began) || 0) }));
  }
  return out;
}

// What the ring of a page shows: whether anything works, how many pieces of
// work it stands for where there is more than one, how far a single one
// came, and whether all that is left waits its turn. Null for no ring.
export type RingSaid = { busy: boolean; count: number; fraction: number; waits: boolean };

export function ringOf(works: readonly Work[]): RingSaid | null {
  if (works.length === 0) return null;
  const running = works.filter((w) => w.waits === 0);
  const all = works.length;
  return { busy: running.length > 0, count: all > 1 ? all : 0, fraction: all === 1 && running.length === 1 ? running[0].fraction : -1, waits: running.length === 0 };
}

// In how many seconds all the work of a page is done, by what is said of
// each piece, -1 where nobody can say. It is the one time left there is of a
// page, as the user asked on 30 December 2026: at the head of its panel and
// beside its ring.
export const leftOf = (works: readonly Work[]): number => Math.max(-1, ...works.map((w) => w.left));

// Whether a page has work at work, which its dot in the rail pulses for.
export const atWork = (works: readonly Work[]): boolean => works.some((w) => w.waits === 0);

// How many runs that ended a page's panel shows, of which Go keeps the last
// two of a kind, see worksKept, so the checks of words, the most of them,
// leave room for the rest.
const shownBefore = 6;

// The runs of a page that ended since the app opened, the latest first.
export const before = (works: Works, page: WorkPage): Worked[] => works.before.filter((w) => runSaid(w).page === page).slice(0, shownBefore);

const outcomes: Record<Worked["outcome"], string> = { done: "Done", failed: "Failed", stopped: "Stopped" };
export const cameOf = (w: Worked): string => outcomes[w.outcome];

// How long work took or runs already, in milliseconds: 12 s, 4 min, 1 h 5 min.
export function long(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return `${s} s`;
  const min = Math.round(s / 60);
  return min < 60 ? `${min} min` : `${Math.floor(min / 60)} h ${min % 60} min`;
}
