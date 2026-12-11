import { describe, expect, test } from "vitest";

import type { StoryRow, Today } from "./api";
import { actWords, after, day, dragged, dropBefore, gone, meta, moved, shown, snapShare, sourceNames, stepTo, still, todayKey, walked } from "./today";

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
});

const ids = (rows: StoryRow[]) => rows.map((r) => r.id);

describe("Today", () => {
  // A new vote that moves a story the user did not touch shows it going
  // from where it stood, with no Undo, and an act, which keeps the vote,
  // shows none of that.
  test("a new vote shows the rows it moved going", () => {
    const before = today(["a", "b"], ["c"], []);
    const after = { ...today(["a", "c"], [], ["b"]), voted: "v2" };
    expect(moved(before, after)).toEqual([
      { row: before.in_brief[1], group: "brief", at: 1, went: "left out", act: -1 },
      { row: before.undecided[0], group: "undecided", at: 0, went: "brief", act: -1 },
    ]);
    expect(moved(before, { ...after, voted: "v1" })).toEqual([]);
    expect(moved(null, after)).toEqual([]);
    expect(moved({ ...before, voted: "" }, after)).toEqual([]);
  });

  // J and K walk the list as it shows: the brief, the undecided, and the
  // left out only while that group is unfolded, stopping at either end.
  test("J and K walk the rows shown", () => {
    const t = today(["a", "b"], ["c"], ["d"]);
    expect(ids(walked(t, false))).toEqual(["a", "b", "c"]);
    expect(ids(walked(t, true))).toEqual(["a", "b", "c", "d"]);
    const rows = walked(t, false);
    expect(stepTo(rows, null, 1)).toBe("a");
    expect(stepTo(rows, null, -1)).toBe("c");
    expect(stepTo(rows, "b", 1)).toBe("c");
    expect(stepTo(rows, "c", 1)).toBe("c");
    expect(stepTo(rows, "a", -1)).toBe("a");
    expect(stepTo([], null, 1)).toBeNull();
  });

  // The keys of the spec's Keys on Today, pressed alone, and Z with Shift
  // to redo. Cmd and its kind belong to the menus.
  test("knows its keys", () => {
    const key = (k: string, more: Partial<KeyboardEvent> = {}) =>
      todayKey({ key: k, shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, ...more });
    expect(["j", "k", "a", "x", "u", "d", "n", "e", "r", "v", "p", "z", "Escape"].map((k) => key(k))).toEqual([
      "next",
      "previous",
      "accept",
      "reject",
      "up",
      "down",
      "note",
      "edit",
      "redraft",
      "variant",
      "preview",
      "undo",
      "close",
    ]);
    expect(key("Z", { shiftKey: true })).toBe("redo");
    expect(key("A", { shiftKey: true })).toBeNull();
    expect(key("z", { metaKey: true })).toBeNull();
    expect(key("q")).toBeNull();
  });

  // A story accepted out of Undecided keeps its place there for a moment,
  // saying it went into the brief, and the list goes on to the one that
  // took its place. Undo brings it back, and its place is its own again.
  test("a row that leaves its group keeps its place for a moment", () => {
    const before = today(["a"], ["c", "e", "f"], []);
    const now = today(["a", "e"], ["c", "f"], []);
    const g = gone(before, now, "e", 1)!;
    expect(g).toMatchObject({ group: "undecided", at: 1, went: "brief" });
    expect(shown(now.undecided, "undecided", [g]).map((s) => (s.kind === "row" ? s.row.id : `gone ${s.gone.row.id}`))).toEqual([
      "c",
      "gone e",
      "f",
    ]);
    expect(after(before, now, "e")).toBe("f");
    expect(after(today([], ["c", "e"], []), today(["e"], ["c"], []), "e")).toBe("c");
    expect(after(today([], ["e"], []), today(["e"], [], []), "e")).toBe("e");
    expect(still(now, [g])).toEqual([g]);
    expect(still(before, [g])).toEqual([]);
    expect(gone(before, today(["a"], ["e", "c", "f"], []), "e", 2)).toBeNull();
  });

  // A story dragged in the brief moves within its own section, which the
  // brief runs in their order, and is let go of before the next of its
  // section, or last.
  test("a drag stays in its section", () => {
    const rows = [row("a", "brief"), row("b", "brief"), row("c", "brief"), row("s", "brief", "Security")];
    expect(ids(dragged(rows, "a", 2))).toEqual(["b", "c", "a", "s"]);
    expect(ids(dragged(rows, "a", 3))).toEqual(["b", "c", "a", "s"]);
    expect(ids(dragged(rows, "s", 0))).toEqual(["a", "b", "c", "s"]);
    expect(ids(dragged(rows, "c", 0))).toEqual(["c", "a", "b", "s"]);
    expect(dropBefore(dragged(rows, "c", 0), "c")).toBe("a");
    expect(dropBefore(dragged(rows, "a", 2), "a")).toBe("");
  });

  // The pane's width snaps to steps of 5 % between 30 and 50 % of the
  // window.
  test("the pane's width snaps to steps of 5 %", () => {
    expect(snapShare(0.42)).toBe(0.4);
    expect(snapShare(0.43)).toBe(0.45);
    expect(snapShare(0.9)).toBe(0.5);
    expect(snapShare(0.1)).toBe(0.3);
  });

  test("says a row's section and Update, and never how many sources told it", () => {
    expect(meta(row("a", "brief"))).toBe("Protocol");
    expect(meta({ ...row("a", "brief", ""), sources: 1, update: true })).toBe("Update");
    expect(meta({ ...row("a", "brief", ""), sources: 3 })).toBe("");
  });
});

describe("Looking back", () => {
  test("names every act a story can have had in plain words", () => {
    expect(["accept", "reject", "pull_in", "move", "note", "hand_edit"].map(actWords)).toEqual([
      "Taken in",
      "Left out",
      "Pulled in from Left out",
      "Moved",
      "Note",
      "Hand edit",
    ]);
  });

  test("says the day of an act, and nothing for a time it cannot read", () => {
    expect(day("2026-12-09T12:00:00Z")).toBe("9 Dec");
    expect(day("not a time")).toBe("");
  });
});

describe("sourceNames", () => {
  const item = (source: string, author: string, url: string) => ({ source, author, url, kind: "post", at: "", title: "", text: "" });
  test("names each source, an author where one source gave two, and a host where there is no name", () => {
    expect(
      sourceNames([item("ethresear.ch", "a", "https://ethresear.ch/t/1"), item("ethresear.ch", "b", "https://ethresear.ch/t/2"), item("", "", "https://www.example.org/x")]).map((s) => s.name),
    ).toEqual(["ethresear.ch", "ethresear.ch, b", "example.org"]);
  });
});
