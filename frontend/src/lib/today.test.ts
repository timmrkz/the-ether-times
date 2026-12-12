import { describe, expect, test } from "vitest";

import type { StoryRow, Today } from "./api";
import { actWords, after, counts, day, dragged, drafting, dropAct, dropBefore, found, groupOf, sameRow, snapShare, sourceNames, stepTo, todayKey, walked } from "./today";

const row = (id: string, group: StoryRow["group"], section = "Protocol"): StoryRow => ({
  id,
  headline: id,
  section,
  sources: 2,
  group,
  number: 0,
  update: false,
  covered: false,
  status: "",
  accepted: false,
  rejected: false,
  seconds: 0,
  drafted: false,
  find: id,
});

const today = (brief: string[], undecided: string[], left: string[]): Today => ({
  brief: "b",
  date: "10 December 2026",
  in_brief: brief.map((id) => row(id, "brief")),
  undecided: undecided.map((id) => row(id, "undecided")),
  left_out: left.map((id) => row(id, "left out")),
  undo: false,
  redo: false,
  voted: "v1",
  seconds: 0,
  cap: 90,
  step: "",
  link: "",
  went: "",
  prev: "",
  next: "",
  earlier: false,
  view: 0,
});

const ids = (rows: StoryRow[]) => rows.map((r) => r.id);

describe("Today", () => {
  // Another brief on Today keeps the story open at its place in its list,
  // or the last of a shorter list, as Tim asked, 12 December 2026.
  test("another brief opens the story at the same place in the same list", () => {
    const eleventh = today(["a", "b", "c", "d", "e"], ["u"], ["x", "y"]);
    const twelfth = today(["p", "q", "r", "s", "t", "w"], [], ["z"]);
    expect(sameRow(eleventh, twelfth, "e", "brief")).toBe("t");
    expect(sameRow(twelfth, eleventh, "w", "brief")).toBe("e");
    expect(sameRow(eleventh, twelfth, "y", "left out")).toBe("z");
    expect(sameRow(eleventh, twelfth, "u", "undecided")).toBeNull();
    // A story not in the list shown, or a search that leaves the list
    // empty, opens none.
    expect(sameRow(eleventh, twelfth, "u", "brief")).toBeNull();
    expect(sameRow(eleventh, twelfth, "a", "brief", "nothing")).toBeNull();
  });

  // J and K walk the list as it shows: the tab chosen, narrowed by the
  // search, stopping at either end.
  test("J and K walk the rows shown", () => {
    const t = today(["a", "b"], ["c"], ["d"]);
    expect(ids(walked(t, "brief"))).toEqual(["a", "b"]);
    expect(ids(walked(t, "undecided"))).toEqual(["c"]);
    expect(ids(walked(t, "left out"))).toEqual(["d"]);
    expect(ids(walked(t, "brief", "b"))).toEqual(["b"]);
    const rows = walked(t, "brief");
    expect(stepTo(rows, null, 1)).toBe("a");
    expect(stepTo(rows, null, -1)).toBe("b");
    expect(stepTo(rows, "a", 1)).toBe("b");
    expect(stepTo(rows, "b", 1)).toBe("b");
    expect(stepTo(rows, "a", -1)).toBe("a");
    expect(stepTo(rows, "c", 1)).toBe("a");
    expect(stepTo([], null, 1)).toBeNull();
  });

  // The search looks in everything a story says, a word typed at a time
  // by its letters in order, and each tab counts what it holds of it.
  test("the search finds a story by any word it says, and the tabs count where", () => {
    const saying = (id: string, group: StoryRow["group"], find: string) => ({ ...row(id, group), find });
    const lido = saying("l", "undecided", "Lido v3 vaults open on mainnet · forum.lido.fi · @hasufl");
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
    t.undecided = [lido];
    t.left_out.push(saying("e", "left out", "Lido DAO grants round"));
    expect(counts(t, "lido")).toEqual({ brief: 0, undecided: 1, "left out": 1 });
    expect(counts(t, "")).toEqual({ brief: 1, undecided: 1, "left out": 2 });
  });

  // A row says the model drafts its story: one Tim asked to draft,
  // anywhere, and one in the brief with no drafts while the work after a
  // collection runs, never one already drafted or out of the brief then.
  test("a row says while its story is drafted", () => {
    const brief = row("b", "brief");
    const done = { ...row("d", "brief"), drafted: true };
    const close = row("c", "undecided");
    expect(drafting(close, ["c"], false)).toBe(true);
    expect(drafting(brief, [], true)).toBe(true);
    expect(drafting(brief, [], false)).toBe(false);
    expect(drafting(done, [], true)).toBe(false);
    expect(drafting(close, [], true)).toBe(false);
  });

  // A story dropped on a tab goes to that list: Brief takes it in, not
  // done, Undecided leaves it to be decided, Rejected rejects it, and its own
  // tab does nothing.
  test("a drop on a tab moves the story to that list", () => {
    expect(dropAct("undecided", "brief")).toBe("takeIn");
    expect(dropAct("brief", "undecided")).toBe("undecide");
    expect(dropAct("brief", "left out")).toBe("reject");
    expect(dropAct("left out", "brief")).toBe("takeIn");
    expect(dropAct("brief", "brief")).toBeNull();
  });

  // The keys of the spec's Keys on Today, pressed alone, and Z with Shift
  // to redo. Cmd and its kind belong to the menus.
  test("knows its keys", () => {
    const key = (k: string, more: Partial<KeyboardEvent> = {}) =>
      todayKey({ key: k, shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, ...more });
    expect(["j", "k", "a", " ", "x", "K", "J", "n", "e", "r", "v", "p", "z", "m", "/", "Escape"].map((k) => key(k, { shiftKey: k === "K" || k === "J" }))).toEqual([
      "next",
      "previous",
      "takeIn",
      "done",
      "reject",
      "up",
      "down",
      "note",
      "edit",
      "draft",
      "variant",
      "preview",
      "undo",
      "dictate",
      "search",
      "close",
    ]);
    expect(key("Z", { shiftKey: true })).toBe("redo");
    expect(key("A", { shiftKey: true })).toBeNull();
    expect(key("z", { metaKey: true })).toBeNull();
    expect(key("q")).toBeNull();
    expect(key("Escape", { shiftKey: true })).toBeNull();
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
    expect(groupOf(before, "e")).toBe("undecided");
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

describe("Looking back", () => {
  test("names every act a story can have had in plain words", () => {
    expect(["accept", "take_in", "reject", "pull_in", "undecide", "reopen", "main", "move", "note", "hand_edit", "redraft"].map(actWords)).toEqual([
      "Done",
      "Put in the brief",
      "Rejected",
      "Pulled in from Rejected",
      "Put in Undecided",
      "Taken back",
      "Chose the main source",
      "Moved",
      "Note",
      "Hand edit",
      "Drafted",
    ]);
  });

  test("says the day of an act, and nothing for a time it cannot read", () => {
    expect(day("2026-12-09T12:00:00Z")).toBe("9 Dec");
    expect(day("not a time")).toBe("");
  });
});

describe("sourceNames", () => {
  const item = (source: string, author: string, url: string) => ({ id: url, main: false, source, author, url, kind: "post", at: "", title: "", text: "" });
  test("names each source, an author where one source gave two, and a host where there is no name", () => {
    expect(
      sourceNames([item("ethresear.ch", "a", "https://ethresear.ch/t/1"), item("ethresear.ch", "b", "https://ethresear.ch/t/2"), item("", "", "https://www.example.org/x")]).map((s) => s.name),
    ).toEqual(["ethresear.ch", "ethresear.ch, b", "example.org"]);
  });
});
