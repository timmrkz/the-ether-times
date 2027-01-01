import { describe, expect, test } from "vitest";

import type { Collecting, StoryRow, Today } from "./api";
import { after, busyIn, cards, heardDraft, heardResearch, inLine, placeAtPress, placesTyped, letGoOf, type Heard, dragged, dropAct, dropBefore, dropped, firstLine, found, groupOf, markAct, merges, sameRow, searched, snapShare, sourceNames, stepped, stepTo, tabWork, takesDone, tally, todayKey, typeOver, unsent, walked, workOn } from "./today";
// The cases Go's internal/review reads too, so both name a story alike.
import shared from "../../../internal/review/testdata/typed.json";

const row = (id: string, group: StoryRow["group"], section = "Protocol"): StoryRow => ({
  id,
  headline: id,
  section,
  sources: 2,
  group,
  number: 0,
  accepted: false,
  rejected: false,
  queued: false,
  seconds: 0,
  drafted: false,
  find: id,
  own: false,
  kind: "news",
  unsent: false,
});

const today = (brief: string[], queued: string[], left: string[]): Today => ({
  brief: "b",
  date: "10 December 2026",
  in_brief: brief.map((id) => row(id, "brief")),
  queued: queued.map((id) => row(id, "queued")),
  left_out: left.map((id) => row(id, "left out")),
  dropped_after: 3,
  undo: false,
  redo: false,
  seconds: 0,
  cap: 90,
  drafts: 4,
  least: 8,
  most: 12,
  tagging: {},
  tags_a_brief: 2,
  cashtags_a_post: 1,
  step: "",
  link: "",
  went: "",
  prev: "",
  next: "",
  earlier: false,
  view: 0,
  made: 0,
});

const ids = (rows: StoryRow[]) => rows.map((r) => r.id);

describe("Today", () => {
  // What a Collect took out of Queued stands at the foot of Queued, as Tim
  // asked on 1 January 2027, and the keys walk it there.
  test("a story dropped from Queued is under Queued as well as in Rejected", () => {
    const t = today(["a"], ["q"], ["x", "d", "e", "y"]);
    for (const r of t.left_out) if (["d", "e"].includes(r.id)) r.dropped = true;
    expect(ids(dropped(t, "queued"))).toEqual(["d", "e"]);
    expect(ids(stepped(t, "queued"))).toEqual(["q", "d", "e"]);
    expect(tally(searched(t))).toEqual({ brief: 1, queued: 1, "left out": 4 });
    // Nowhere else, and a search narrows them as it does any row.
    for (const tab of ["brief", "left out"] as const) expect(dropped(t, tab)).toEqual([]);
    expect(ids(dropped(t, "queued", "d"))).toEqual(["d"]);
    expect(dropped(t, "queued", "q")).toEqual([]);
    expect(ids(dropped(t, "queued", "kind:news"))).toEqual(["d", "e"]);
    // Taken into the brief from there, the next one dropped follows, and
    // after the last the story over it. From Rejected its own list goes on.
    const now = today(["a", "d"], ["q"], ["x", "e", "y"]);
    now.left_out[1].dropped = true;
    expect(after(t, now, "d", "queued")).toBe("e");
    expect(after(t, now, "d", "left out")).toBe("e");
    const last = today(["a", "e"], ["q"], ["x", "d", "y"]);
    last.left_out[1].dropped = true;
    expect(after(t, last, "e", "queued")).toBe("d");
    expect(after(t, last, "e", "left out")).toBe("y");
  });

  // Another brief on Today keeps the story open at its place in its list,
  // or the last of a shorter list, as Tim asked, 12 December 2026.
  test("another brief opens the story at the same place in the same list", () => {
    const eleventh = today(["a", "b", "c", "d", "e"], ["u"], ["x", "y"]);
    const twelfth = today(["p", "q", "r", "s", "t", "w"], [], ["z"]);
    expect(sameRow(eleventh, twelfth, "e", "brief")).toBe("t");
    expect(sameRow(twelfth, eleventh, "w", "brief")).toBe("e");
    expect(sameRow(eleventh, twelfth, "y", "left out")).toBe("z");
    expect(sameRow(eleventh, twelfth, "u", "queued")).toBeNull();
    // A story not in the list shown, or a search that leaves the list
    // empty, opens none.
    expect(sameRow(eleventh, twelfth, "u", "brief")).toBeNull();
    expect(sameRow(eleventh, twelfth, "a", "brief", "nothing")).toBeNull();
  });

  // J and K walk the list as it shows: the tab chosen, narrowed by the
  // search, and from either end on round to the other, as Tim asked on 14
  // December 2026.
  test("J and K walk the rows shown, round from either end", () => {
    const t = today(["a", "b"], ["c"], ["d"]);
    expect(ids(walked(t, "brief"))).toEqual(["a", "b"]);
    expect(ids(walked(t, "queued"))).toEqual(["c"]);
    expect(ids(walked(t, "left out"))).toEqual(["d"]);
    expect(ids(walked(t, "brief", "b"))).toEqual(["b"]);
    const rows = walked(t, "brief");
    expect(stepTo(rows, null, 1)).toBe("a");
    expect(stepTo(rows, null, -1)).toBe("b");
    expect(stepTo(rows, "a", 1)).toBe("b");
    expect(stepTo(rows, "b", 1)).toBe("a");
    expect(stepTo(rows, "a", -1)).toBe("b");
    expect(stepTo(rows, "c", 1)).toBe("a");
    expect(stepTo([], null, 1)).toBeNull();
    // One row alone stays where it is.
    expect(stepTo(walked(t, "queued"), "c", 1)).toBe("c");
  });

  test("J and K go on from where a story an act took out of its list stood", () => {
    const rows = walked(today([], ["a", "c", "d"], []), "queued");
    const stood = ["a", "b", "c", "d"];
    expect(stepTo(rows, "b", 1, stood)).toBe("c");
    expect(stepTo(rows, "b", -1, stood)).toBe("a");
    // At an end of its list it goes to the nearest the other way.
    expect(stepTo(rows, "e", 1, [...stood, "e"])).toBe("d");
    expect(stepTo(rows, "z", -1, ["z", ...stood])).toBe("a");
    // One that was never in the list starts at an end, as before.
    expect(stepTo(rows, "b", 1)).toBe("a");
  });

  test("J and K go on from where a story Done, Research or Write moved up its list stood", () => {
    // d moved over b and c, under a, the story done.
    const rows = walked(today([], ["a", "d", "b", "c"], []), "queued");
    const stood = ["a", "b", "c", "d"];
    expect(stepTo(rows, "d", -1, stood)).toBe("c");
    expect(stepTo(rows, "c", 1, stood)).toBe("d");
    // J from the foot of the list as it stood goes on to the nearest the
    // other way, not round to the top.
    expect(stepTo(rows, "d", 1, stood)).toBe("c");
    // With no list as it stood, J goes by the list as it is.
    expect(stepTo(rows, "d", 1)).toBe("b");
    // A story the press left where it was, at the foot, goes round to
    // the top, as J always does there.
    expect(stepTo(walked(today([], ["a", "b", "c"], []), "queued"), "c", 1, ["a", "b", "c"])).toBe("a");
  });

  // The search looks in everything a story says, a word typed at a time
  // by its letters in order, and each tab counts what it holds of it.
  test("the search finds a story by any word it says, and the tabs count where", () => {
    const saying = (id: string, group: StoryRow["group"], find: string) => ({ ...row(id, group), find });
    const lido = saying("l", "queued", "Lido v3 vaults open on mainnet · forum.lido.fi · @hasufl");
    expect(found(lido, "")).toBe(true);
    expect(found(lido, "lido")).toBe(true);
    expect(found(lido, "LIDO V3")).toBe(true);
    expect(found(lido, "valts")).toBe(true);
    expect(found(lido, "hasu vaults")).toBe(true);
    expect(found(lido, "rollup")).toBe(false);
    // Letters picked from words all over the story find nothing: v from
    // vaults, a from open, m from mainnet.
    expect(found(lido, "vam")).toBe(false);
    const t = today(["a"], [], ["d"]);
    t.queued = [lido];
    t.left_out.push(saying("e", "left out", "Lido DAO grants round"));
    expect(tally(searched(t, "lido"))).toEqual({ brief: 0, queued: 1, "left out": 1 });
    expect(tally(searched(t, ""))).toEqual({ brief: 1, queued: 1, "left out": 2 });
  });

  // A click on a row's icon puts kind:data in the search, which shows
  // the stories of that kind alone, with the words typed kept, as Tim
  // asked on 22 December 2026.
  test("a kind asked for shows the stories of that kind alone, and the tabs count them", () => {
    const of = (id: string, group: StoryRow["group"], kind: StoryRow["kind"], find = id) => ({ ...row(id, group), kind, find });
    const t = today([], [], []);
    t.in_brief = [of("a", "brief", "news", "Lido news"), of("b", "brief", "data", "Lido deposits"), of("c", "brief", "data", "Base fees")];
    t.queued = [of("d", "queued", "bookmark")];
    t.left_out = [of("e", "left out", "data"), of("f", "left out", "news", "kinds of data")];
    expect(ids(walked(t, "brief", "kind:data"))).toEqual(["b", "c"]);
    expect(ids(walked(t, "brief", "kind:data lido"))).toEqual(["b"]);
    expect(ids(walked(t, "brief", "kind:news"))).toEqual(["a"]);
    expect(tally(searched(t, "kind:bookmark"))).toEqual({ brief: 0, queued: 1, "left out": 0 });
    expect(tally(searched(t, "kind:data"))).toEqual({ brief: 2, queued: 0, "left out": 1 });
    // A kind still being typed narrows nothing yet.
    expect(ids(walked(t, "brief", "kind:"))).toEqual(["a", "b", "c"]);
  });

  // What the search works out is kept between keys, see found, and it
  // must never answer for a story's old words or for a search before.
  test("a story told again is searched in its new words, and each search answers for itself", () => {
    const saying = (find: string) => ({ ...row("s", "left out"), find });
    const before = saying("Rollup fees fall");
    expect(found(before, "rolup")).toBe(true);
    expect(found(before, "blob")).toBe(false);
    // Today told again: the same story with other words.
    const now = saying("Blob fees fall");
    expect(found(now, "rolup")).toBe(false);
    expect(found(now, "blob")).toBe(true);
    // The row before still answers for its own words.
    expect(found(before, "rolup")).toBe(true);
    // A word typed as part of a longer search answers as it did alone.
    expect(found(now, "blob fal")).toBe(true);
    expect(found(now, "blob rolup")).toBe(false);
    expect(found(before, "rolup fal")).toBe(true);
  });

  // A row says what the model does with its story: drafting one Tim
  // asked to draft, anywhere, and judging or drafting each
  // story the work after a collection names, only while that runs, and
  // never one it does not name, like a story in the brief already judged.
  test("a row says while the model works on its story", () => {
    const brief = row("b", "brief");
    const close = row("c", "queued");
    const run = (stage: Collecting["stage"], working: string[] | null): Collecting => ({
      running: true,
      stopping: false,
      done: 3,
      total: 3,
      found: 2,
      stage,
      stage_done: 0,
      stage_total: 2,
      working,
      last: null,
    });
    const judging = run("judge", ["c"]);
    expect(workOn(null, close, ["c"], null, busyIn(null))).toBe("Writing");
    expect(workOn(null, close, [], judging, busyIn(judging))).toBe("Judging");
    expect(workOn(null, brief, [], judging, busyIn(judging))).toBe("");
    const judgingBoth = run("judge", ["b", "c"]);
    expect(workOn(null, brief, [], judgingBoth, busyIn(judgingBoth))).toBe("Judging");
    const drafting = run("draft", ["b"]);
    expect(workOn(null, brief, [], drafting, busyIn(drafting))).toBe("Writing");
    // A story Tim marked done keeps its tick while it is only ranked.
    const done = { ...brief, accepted: true };
    expect(workOn(null, done, [], judgingBoth, busyIn(judgingBoth))).toBe("");
    // A story Tim asked to research says so, over the run's judging.
    expect(workOn(null, close, [], judging, busyIn(judging), ["c"])).toBe("Researching");
    // Reading the sources and grouping name no story, and Go may say so
    // with null. A run that ended names none, whatever it said last.
    expect(busyIn(run("", null)).size).toBe(0);
    expect(busyIn({ ...drafting, running: false }).size).toBe(0);
  });

  // A tab shows the ring while the model works on a story in it, the
  // run's or a draft Tim asked for, and none with nothing worked on.
  test("a tab shows the work on its stories", () => {
    const t = today(["a", "b"], ["q"], ["r", "s"]);
    const c: Collecting = { running: true, stopping: false, done: 3, total: 3, found: 2, stage: "judge", stage_done: 1, stage_total: 3, working: ["r", "s"], last: null };
    expect(tabWork(t, ["q"], c, busyIn(c))).toEqual({ brief: false, queued: true, "left out": true });
    const ended = { ...c, running: false };
    expect(tabWork(t, [], ended, busyIn(ended))["left out"]).toBe(false);
    expect(tabWork(t, [], ended, busyIn(ended), ["a"])).toEqual({ brief: true, queued: false, "left out": false });
  });

  // Work runs on the newest brief only. An earlier brief that holds the
  // same stories, a story queued into the next keeps its id, shows no
  // work on any tab or row, as Tim asked on 16 December 2026.
  test("an earlier brief shows none of the work on the newest", () => {
    const t = { ...today(["a"], ["q"], ["r"]), earlier: true };
    const c: Collecting = { running: true, stopping: false, done: 3, total: 3, found: 2, stage: "draft", stage_done: 0, stage_total: 1, working: ["a"], last: null };
    expect(tabWork(t, ["q"], c, busyIn(c), ["r"])).toEqual({ brief: false, queued: false, "left out": false });
    for (const r of [...t.in_brief, ...t.queued, ...t.left_out]) expect(workOn(t, r, ["q"], c, busyIn(c), ["r"])).toBe("");
    expect(tabWork({ ...t, earlier: false }, ["q"], c, busyIn(c), ["r"])).toEqual({ brief: true, queued: true, "left out": true });
  });

  // A story dropped on a tab goes to that list: Brief takes it in, not
  // done, Queued queues it for the next brief, Rejected rejects it, and
  // its own tab does nothing.
  test("a drop on a tab moves the story to that list", () => {
    expect(dropAct("queued", "brief")).toBe("takeIn");
    expect(dropAct("brief", "queued")).toBe("queue");
    expect(dropAct("brief", "left out")).toBe("reject");
    expect(dropAct("left out", "brief")).toBe("takeIn");
    expect(dropAct("brief", "brief")).toBeNull();
  });

  // A brief that went out is only read, but a story it did not send is
  // still queued or rejected while it is the newest, so the next brief
  // starts with it, Tim's report of 15 December 2026, 23:58. The Go side
  // marks the rows that take it, and the window only reads the mark.
  test("a story a sent brief did not send still takes Queue, as the Go side marks it", () => {
    expect(unsent({ ...row("r", "left out"), unsent: true })).toBe(true);
    expect(unsent(row("r", "left out"))).toBe(false);
    expect(unsent(undefined)).toBe(false);
  });

  // A story merges into another, or takes one in, on a brief still open,
  // and after Publish only where the brief did not send it, Tim's ask of
  // 15 December 2026. A story of Tim's own never does, nor any story of
  // an earlier brief.
  test("a story merges where it can change", () => {
    const open = today(["a"], ["q"], ["r"]);
    expect(merges(open, open.in_brief[0])).toBe(true);
    expect(merges(open, open.left_out[0])).toBe(true);
    expect(merges(open, { ...open.left_out[0], own: true })).toBe(false);
    const sent = { ...open, went: "b" };
    expect(merges(sent, { ...sent.queued[0], unsent: true })).toBe(true);
    expect(merges(sent, { ...sent.left_out[0], unsent: true })).toBe(true);
    expect(merges(sent, sent.left_out[0])).toBe(false);
    expect(merges(sent, sent.in_brief[0])).toBe(false);
    expect(merges({ ...open, earlier: true }, open.left_out[0])).toBe(false);
    expect(merges(open, undefined)).toBe(false);
  });

  // The keys of the spec's Keys on Today, pressed alone. Cmd and its
  // kind belong to the menus, Undo and Redo among them.
  test("knows its keys", () => {
    const key = (k: string, more: Partial<KeyboardEvent> = {}) =>
      todayKey({ key: k, shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, ...more });
    expect(["j", "k", "a", "q", "d", "x", "K", "J", "n", "e", "w", "r", "p", "/", "Escape"].map((k) => key(k, { shiftKey: k === "K" || k === "J" }))).toEqual([
      "next",
      "previous",
      "takeIn",
      "queue",
      "done",
      "reject",
      "up",
      "down",
      "note",
      "edit",
      "draft",
      "research",
      "preview",
      "search",
      "close",
    ]);
    expect(key("z")).toBeNull();
    expect(key("Z", { shiftKey: true })).toBeNull();
    expect(key("A", { shiftKey: true })).toBeNull();
    expect(key("z", { metaKey: true })).toBeNull();
    expect(key("s")).toBeNull();
    expect(key("Escape", { shiftKey: true })).toBeNull();
  });

  // A number key on its own picks a draft, and comes before a digit an
  // act was given before digits picked a draft. With Shift a digit is
  // another character, with Cmd 1 to 3 go to the tabs, and Option with
  // one is no key of Today's.
  test("a number key picks a draft", () => {
    const key = (k: string, more: Partial<KeyboardEvent> = {}, chosen: Record<string, string> = {}) =>
      todayKey({ key: k, shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, ...more }, chosen);
    for (const k of ["1", "2", "5", "9"]) expect(key(k)).toBe("pickDraft");
    expect(key("0")).toBeNull();
    expect(key("2", { metaKey: true })).toBe("tabQueued");
    expect(key("4", { metaKey: true })).toBeNull();
    expect(key("2", { altKey: true })).toBeNull();
    expect(key("\"", { shiftKey: true })).toBeNull();
    expect(key("2", {}, { reject: "2" })).toBe("pickDraft");
  });

  // A key chosen in Settings does its act, and the key the act came with
  // does nothing any more, see lib/shortcuts.ts.
  test("follows the keys chosen in Settings", () => {
    const key = (k: string, more: Partial<KeyboardEvent> = {}) =>
      todayKey({ key: k, shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, ...more }, { reject: "j", next: "", note: "cmd+k" });
    expect(key("j")).toBe("reject");
    expect(key("x")).toBeNull();
    expect(key("k", { metaKey: true })).toBe("note");
    expect(key("n")).toBeNull();
    expect(key("Escape")).toBe("close");
  });

  // A story that leaves its group goes at once, with no card in its
  // place, and the pane goes on to the one that took its place.
  test("the pane goes on to the story that took the place of one that left", () => {
    const before = today(["a"], ["c", "e", "f"], []);
    const now = today(["a", "e"], ["c", "f"], []);
    expect(groupOf(before, "e")).toBe("queued");
    expect(groupOf(now, "e")).toBe("brief");
    expect(after(before, now, "e")).toBe("f");
    expect(after(today([], ["c", "e"], []), today(["e"], ["c"], []), "e")).toBe("c");
    expect(after(today([], ["e"], []), today(["e"], [], []), "e")).toBe("e");
  });

  // A story dragged in the brief goes anywhere in it, sections or not,
  // and is let go of before the next story, or last.
  test("a drag moves a story anywhere in the brief", () => {
    const rows = [row("a", "brief"), row("b", "brief"), row("c", "brief"), row("s", "brief", "Security")];
    expect(ids(dragged(rows, "a", 2))).toEqual(["b", "c", "a", "s"]);
    expect(ids(dragged(rows, "a", 3))).toEqual(["b", "c", "s", "a"]);
    expect(ids(dragged(rows, "s", 0))).toEqual(["s", "a", "b", "c"]);
    expect(ids(dragged(rows, "c", 9))).toEqual(["a", "b", "s", "c"]);
    expect(dropBefore(dragged(rows, "s", 0), "s")).toBe("a");
    expect(dropBefore(dragged(rows, "a", 3), "a")).toBe("");
  });

  // The pane's width snaps to steps of 5 % between 30 and 50 % of the
  // window.
  test("the pane's width snaps to steps of 5 %", () => {
    expect(snapShare(0.42)).toBe(0.4);
    expect(snapShare(0.43)).toBe(0.45);
    expect(snapShare(0.9)).toBe(0.5);
    expect(snapShare(0.1)).toBe(0.3);
  });

});

// The mark of a row starts research and stops what runs, and Done waits
// for it, as Tim asked on 23 December 2026.
describe("a press on the mark of a story", () => {
  const rest = { readOnly: false, running: false, stopping: false };
  const list: StoryRow["group"][] = ["brief", "queued", "left out"];
  test("starts research in every list, and stops the work that runs or waits, on a story done too", () => {
    for (const group of list) {
      expect(markAct(row("s", group), rest)).toBe("start");
      expect(markAct(row("s", group), { ...rest, running: true })).toBe("stop");
      expect(markAct({ ...row("s", group), accepted: true }, { ...rest, running: true })).toBe("stop");
    }
  });
  test("is the row's where it has nothing to do", () => {
    expect(markAct({ ...row("s", "brief"), accepted: true }, rest)).toBe("");
    expect(markAct(row("s", "brief"), { ...rest, readOnly: true })).toBe("");
    expect(markAct({ ...row("s", "queued"), own: true, headline: "" }, rest)).toBe("");
    expect(markAct({ ...row("s", "queued"), own: true }, rest)).toBe("start");
  });
  test("does nothing while the work is stopping", () => {
    expect(markAct(row("s", "brief"), { ...rest, running: true, stopping: true })).toBe("stopping");
  });
  test("Done waits for research and drafting, and not for judging", () => {
    expect([takesDone(""), takesDone("Judging"), takesDone("Researching"), takesDone("Writing")]).toEqual([true, true, false, false]);
  });
});

describe("sourceNames", () => {
  const item = (source: string, url: string, at = "") => ({ id: url, main: false, source, author: "", url, kind: "post", at, title: "", text: "" });
  const names = (items: ReturnType<typeof item>[]) => sourceNames(items).map((s) => (s.nth ? `${s.name} ${s.nth}` : s.name));
  const at = (h: number) => new Date(2026, 11, 14, h, 16).toISOString();
  test("names each source, numbers a second from one source, and names a page without one by its host", () => {
    expect(names([item("ethresear.ch", "https://ethresear.ch/t/1", at(9)), item("ethresear.ch", "https://ethresear.ch/t/2", at(11)), item("", "https://www.example.org/x")])).toEqual([
      "ethresear.ch",
      "ethresear.ch 2",
      "example.org",
    ]);
  });

  // A source made the main one keeps its number: the names are the
  // items', not their places'.
  test("keeps each number when another is made the main one", () => {
    const a = item("mempoolbrief.com", "https://mempoolbrief.com/1", at(11));
    const b = item("mempoolbrief.com", "https://mempoolbrief.com/2", at(19));
    expect(names([b, a])).toEqual(["mempoolbrief.com 2", "mempoolbrief.com"]);
  });

  // Two that came at one time, or with no time, are numbered by id, so
  // the order the pane lists them in does not change their numbers.
  test("numbers two of one time by their id", () => {
    const a = item("@stani", "https://x.com/1", at(17));
    const b = item("@stani", "https://x.com/2", at(17));
    const c = item("@stani", "https://x.com/3");
    expect(names([b, a, c])).toEqual(["@stani 3", "@stani 2", "@stani"]);
  });
});

describe("heardDraft", () => {
  test("a Write's rule only moves forward, stops at full, and only while it runs", () => {
    let done = heardDraft({}, ["a"], "a", 0.5);
    expect(done).toEqual({ a: 0.5 });
    done = heardDraft(done, ["a"], "a", 0.25);
    expect(done.a).toBe(0.5);
    done = heardDraft(done, ["a"], "a", 1.5);
    expect(done.a).toBe(1);
    expect(heardDraft(done, ["a"], "b", 0.5)).toBe(done);
  });
});

describe("placeAtPress", () => {
  // Research pressed while others run or wait says its place at once,
  // behind all of them, and nothing when none runs.
  test("puts a research pressed behind every other", () => {
    expect(placeAtPress([], "a")).toBe(0);
    expect(placeAtPress(["a"], "a")).toBe(0);
    expect(placeAtPress(["b"], "a")).toBe(1);
    expect(placeAtPress(["b", "c", "a"], "a")).toBe(2);
  });

  // With room for two, a press beside one running runs at once, and one
  // beside two waits first in line.
  test("lets a press run at once while the room has space for it", () => {
    expect(placeAtPress(["b"], "a", 2)).toBe(0);
    expect(placeAtPress(["b", "c"], "a", 2)).toBe(1);
    expect(placeAtPress(["b", "c", "d"], "a", 2)).toBe(2);
    expect(placeAtPress(["b"], "a", 0)).toBe(1);
  });
});

describe("heardResearch", () => {
  // The run going is kept as told, through its drafts, and goes when
  // the research ends, so the pane's line shows it as it goes.
  test("keeps the run going until the research ends", () => {
    const run = { n: 2, start: "2026-12-17T13:00:00Z", pages: [{ link: "https://a.example/", facts: 1 }] };
    let h: Heard = { started: [], done: {} };
    const since = "2026-12-17T13:01:00Z";
    h = heardResearch(h, ["a"], { story: "a", fraction: 0.1, run, step: "reading", since, reading: "https://b.example/" });
    expect(h.live?.a).toEqual({ run, step: "reading", since, reading: "https://b.example/" });
    h = heardResearch(h, ["a"], { story: "a", fraction: 0.85, drafting: true, run, step: "drafting", since });
    expect(h.live?.a).toEqual({ run, step: "drafting", since, reading: "" });
    h = heardResearch(h, ["a"], { story: "a", fraction: 1, done: true });
    expect(h.live).toBeUndefined();
  });

  test("a pressed research's rule only moves forward, stops at full, and its end leaves it to the press", () => {
    let h: Heard = { started: [], done: {} };
    h = heardResearch(h, ["a"], { story: "a", fraction: 0.4 });
    expect(h).toEqual({ started: [], done: { a: 0.4 } });
    h = heardResearch(h, ["a"], { story: "a", fraction: 0.2 });
    expect(h.done.a).toBe(0.4);
    h = heardResearch(h, ["a"], { story: "a", fraction: 1.5 });
    expect(h.done.a).toBe(1);
    expect(heardResearch(h, ["a"], { story: "a", fraction: 1, done: true })).toBe(h);
  });

  test("a research nobody pressed for shows from its first word, waiting its turn, until it ends", () => {
    let h: Heard = { started: [], done: {} };
    h = heardResearch(h, [], { story: "b", fraction: -1 });
    expect(h).toEqual({ started: ["b"], done: { b: -1 } });
    h = heardResearch(h, [], { story: "b", fraction: 0.5 });
    expect(h).toEqual({ started: ["b"], done: { b: 0.5 } });
    h = heardResearch(h, [], { story: "b", fraction: 1, done: true });
    expect(h).toEqual({ started: [], done: {} });
    // A word after the end, the failure said again, brings nothing back.
    expect(heardResearch(h, [], { story: "b", fraction: 1, done: true })).toBe(h);
  });

  // Each story waiting its turn keeps the place last told, which moves
  // up as the line moves, and loses it when its turn comes, or when it
  // is stopped in line, as Tim asked on 17 December 2026.
  test("keeps where each research waits in the line", () => {
    let h: Heard = { started: [], done: {} };
    h = heardResearch(h, [], { story: "a", fraction: -1, place: 2 });
    h = heardResearch(h, ["c"], { story: "c", fraction: -1, place: 3 });
    expect(h.places).toEqual({ a: 2, c: 3 });
    h = heardResearch(h, ["c"], { story: "a", fraction: -1, place: 1 });
    h = heardResearch(h, ["c"], { story: "c", fraction: -1, place: 2 });
    expect(h.places).toEqual({ a: 1, c: 2 });
    h = heardResearch(h, ["c"], { story: "a", fraction: 0 });
    expect(h.places).toEqual({ c: 2 });
    h = heardResearch(h, ["c"], { story: "c", fraction: 1, done: true });
    expect(h.places).toBeUndefined();
  });

  // The drafts after the research are told as drafting, so Research
  // says Writing over the same rule until the research ends.
  test("knows when the research drafts", () => {
    let h: Heard = { started: [], done: {} };
    h = heardResearch(h, [], { story: "a", fraction: 0.5 });
    expect(h.drafting).toBeUndefined();
    h = heardResearch(h, [], { story: "a", fraction: 0.8, drafting: true });
    expect(h.drafting).toEqual(["a"]);
    h = heardResearch(h, [], { story: "a", fraction: 0.9, drafting: true });
    expect(h.drafting).toEqual(["a"]);
    expect(h.done.a).toBe(0.9);
    h = heardResearch(h, [], { story: "a", fraction: 1, done: true });
    expect(h).toEqual({ started: [], done: {} });
  });

  test("says a place in words", () => {
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 111].map(inLine)).toEqual([
      "1st in line",
      "2nd in line",
      "3rd in line",
      "4th in line",
      "11th in line",
      "12th in line",
      "13th in line",
      "21st in line",
      "22nd in line",
      "23rd in line",
      "111th in line",
    ]);
  });
});

describe("cards", () => {
  const ids = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `s${i + 1}` }));
  // A card is its rows' count, a break its number between bars.
  const shape = (rows: { id: string }[], breaks: number[]) => {
    const out: string[] = [];
    let run = 0;
    for (const e of cards(rows, breaks)) {
      if ("at" in e) {
        out.push(String(run), `|${e.at}${e.end ? " end" : ""}|`);
        run = 0;
      } else run++;
    }
    if (run > 0) out.push(String(run));
    return out.join(" ");
  };

  test("breaks the brief after the least and the most, with the number at each break", () => {
    expect(shape(ids(14), [8, 12])).toBe("8 |8| 4 |12| 2");
    expect(shape(ids(11), [8, 12])).toBe("8 |8| 3");
  });

  test("a number the brief reaches exactly ends the list", () => {
    expect(shape(ids(8), [8, 12])).toBe("8 |8 end|");
    expect(shape(ids(12), [8, 12])).toBe("8 |8| 4 |12 end|");
  });

  test("a brief short of the least has no break", () => {
    expect(shape(ids(5), [8, 12])).toBe("5");
    expect(shape([], [8, 12])).toBe("");
  });

  test("each row says whether it starts or ends a card", () => {
    const rows = cards(ids(5), [2]).filter((e) => "row" in e);
    expect(rows.map((e) => ("row" in e ? `${e.top ? "t" : "-"}${e.foot ? "f" : "-"}` : ""))).toEqual(["t-", "-f", "t-", "--", "-f"]);
    expect(cards(ids(1), []).map((e) => ("row" in e ? e.top && e.foot : false))).toEqual([true]);
  });

  test("keeps every row once, in order, keyed by its id, and every break keyed by its number", () => {
    const rows = ids(13);
    const laid = cards(rows, [12, 8, 8]);
    expect(laid.flatMap((e) => ("row" in e ? [e.row] : []))).toEqual(rows);
    expect(laid.filter((e) => "at" in e).map((e) => e.key)).toEqual(["break 8", "break 12"]);
    expect(new Set(laid.map((e) => e.key)).size).toBe(laid.length);
  });

  test("ignores numbers that cannot break a list: none, nothing, or not whole", () => {
    expect(shape(ids(6), [])).toBe("6");
    expect(shape(ids(6), [0, -2, 2.5, Number.NaN])).toBe("6");
    expect(shape(ids(6), [3, 3])).toBe("3 |3| 3");
  });
});

describe("what is typed", () => {
  test.each(shared.lines)("a note names its story $line, as Go names it", ({ note, line }) => {
    expect(firstLine(note)).toBe(line);
  });

  test("shows in the row of its story alone, and counts in the brief's reading time only for a story of the brief", () => {
    const t = { ...today(["a", "b"], ["q"], []), seconds: 20 };
    typeOver(t, "a", { brief: "b", headline: "A", seconds: 4 });
    typeOver(t, "q", { brief: "b", headline: "Q", seconds: 9 });
    expect(t.in_brief.map((r) => [r.headline, r.seconds])).toEqual([["A", 4], ["b", 0]]);
    expect(t.queued[0].headline).toBe("Q");
    expect(t.seconds).toBe(24);
    // The search finds a row by what Go said of it, so none leaves the
    // list under the hand.
    expect(t.in_brief[0].find).toBe("a");
  });

  test("shows on no other brief, and a note has no time to read", () => {
    const t = { ...today(["a"], [], []), seconds: 20 };
    typeOver(t, "a", { brief: "another", headline: "A", seconds: 4 });
    expect(t.in_brief[0].headline).toBe("a");
    typeOver(t, "a", { brief: "b", headline: "A" });
    expect([t.in_brief[0].headline, t.seconds]).toEqual(["A", 20]);
  });

  test("that could not be saved is named by its place, never by its words, which the log would keep", () => {
    const t = today(["a", "b"], ["q"], ["x"]);
    expect(placesTyped(t, [{ story: "b" }, { story: "" }])).toBe("story 2 of Brief and the subject");
    expect(placesTyped(t, [{ story: "q" }, { story: "q" }])).toBe("story 1 of Queued");
    expect(placesTyped(t, [{ story: "x" }])).toBe("story 1 of Rejected");
    expect(placesTyped(null, [{ story: "x" }])).toBe("a story");
  });

  test("that came too late for its brief says where it stood and why it was not kept", () => {
    const t = today(["a"], [], []);
    expect(letGoOf(t, { brief: "before", story: "" })).toBe("What you typed last into the subject was not kept, since the next brief had opened.");
    expect(letGoOf(t, { brief: "before", story: "a" })).toBe("What you typed last into a story of the brief before was not kept, since the next brief had opened.");
    expect(letGoOf({ ...t, went: "sent" }, { brief: "b", story: "a" })).toBe("What you typed last into story 1 of Brief was not kept, since the brief had gone out.");
    expect(letGoOf(t, { brief: "b", story: "gone" })).toBe("What you typed last into a story was not kept, since the story is gone.");
  });
});
