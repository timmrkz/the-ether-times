import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import type { StoryRow, Today } from "./api";

// The merges that reach the Go side, keep and gone.
const merged = vi.hoisted(() => [] as string[][]);
// The stories the pane read from the Go side, by ID.
const read = vi.hoisted(() => [] as string[]);
// Answers the reads so far, each with its story.
const answers = vi.hoisted(() => [] as (() => void)[]);
// Why the next reads of Today or of a story fail, "" while they do not.
const broken = vi.hoisted(() => ({ why: "" }));
// Today as an act on a story answers.
const acted = vi.hoisted(() => ({ now: null as Today | null }));
// Answers the presses of Research so far.
const researched = vi.hoisted(() => [] as (() => void)[]);
async function answered() {
  for (const answer of answers.splice(0)) answer();
  await Promise.resolve();
}
// Today as the Go side answers for each brief gone to, "" the newest.
const days = vi.hoisted(() => ({}) as Record<string, () => Today>);
const chosen = vi.hoisted(() => ({ view: 0 }));
// Tells the window that a check landed, as the Go side does. Today hears
// it only in a window, so there is one before it is made.
const told = vi.hoisted(() => {
  vi.stubGlobal("window", {});
  vi.stubGlobal("document", { activeElement: null });
  return { preview: () => {} };
});
vi.mock("./api", () => ({
  api: {
    showBrief: (id: string) => Promise.resolve({ ...days[id](), view: ++chosen.view }),
    today: vi.fn(() => (broken.why ? Promise.reject(broken.why) : new Promise(() => {}))),
    story: (id: string) => {
      read.push(id);
      if (broken.why) return Promise.reject(broken.why);
      return new Promise((done) => answers.push(() => done({ id })));
    },
    addStory: async () => "own",
    reject: async () => acted.now,
    leaveStory: async () => false,
    research: () => new Promise((done) => researched.push(() => done(today.now))),
    merge: (keep: string, gone: string) => {
      merged.push([keep, gone]);
      return Promise.reject(new Error("only counted"));
    },
  },
  errorText: (e: unknown) => String(e),
  onDrafting: () => () => {},
  onPreview: (heard: () => void) => {
    told.preview = heard;
    return () => {};
  },
  onResearch: () => () => {},
  onToday: () => () => {},
}));

import { api } from "./api";
import { today } from "./today.svelte";

const row = (id: string, group: StoryRow["group"]): StoryRow => ({ id, group, headline: id, section: "Protocol", sources: [] }) as unknown as StoryRow;

const brief = (over: Partial<Today>): Today =>
  ({
    brief: "b",
    in_brief: [row("a", "brief")],
    queued: [row("q", "queued")],
    left_out: [row("r", "left out")],
    went: "",
    earlier: false,
    ...over,
  }) as unknown as Today;

describe("merge", () => {
  beforeEach(() => {
    merged.length = 0;
  });

  // Tim, 15 December 2026: a brief that went out still merges the stories
  // it did not send. The window held the merge back as read only.
  test("a sent brief merges the stories it did not send, and only those", async () => {
    today.now = brief({ went: "b", queued: [{ ...row("q", "queued"), unsent: true }], left_out: [{ ...row("r", "left out"), unsent: true }] });
    await today.merge("q", "r");
    await today.merge("a", "r");
    await today.merge("q", "a");
    expect(merged).toEqual([["q", "r"]]);
  });

  test("an earlier brief merges nothing", async () => {
    today.now = brief({ earlier: true });
    await today.merge("q", "r");
    expect(merged).toEqual([]);
  });
});

describe("the open story as Today is told again", () => {
  beforeEach(() => {
    today.close();
    today.now = brief({});
    today.show("a");
    read.length = 0;
  });

  // Issue 225: every story judged or drafted read the story open again,
  // which runs its checks on the Go side.
  test("a story judged elsewhere leaves the open story as it was", () => {
    today.take(brief({ left_out: [{ ...row("r", "left out"), section: "Ecosystem" }] }), true);
    today.take(brief({ left_out: [{ ...row("r", "left out"), section: "Ecosystem" }], queued: [{ ...row("q", "queued"), drafted: true }] }), true);
    expect(read).toEqual([]);
  });

  // Drafting after a Collect drafts the stories of the brief, which
  // changes how long the brief takes to read with each one.
  test("another story of the brief drafted leaves it, the open story drafted reads it again", () => {
    const b = brief({ in_brief: [row("a", "brief"), row("b", "brief")] });
    today.take(b);
    read.length = 0;
    today.take({ ...b, in_brief: [row("a", "brief"), { ...row("b", "brief"), drafted: true }], seconds: 40 }, true);
    expect(read).toEqual([]);
    today.take({ ...b, in_brief: [{ ...row("a", "brief"), drafted: true }, { ...row("b", "brief"), drafted: true }], seconds: 80 }, true);
    expect(read).toEqual(["a"]);
  });

  // The answer to an act reads it whatever came, as an act may change
  // what only the pane shows, its note or its links.
  test("the answer to an act reads it again", () => {
    today.take(brief({}));
    expect(read).toEqual(["a"]);
  });
});

// The user, 29 December 2026: "when I drag it between the lists brief queued
// rejected Dictation stops. And that should not happen." The pane went on to
// the next story, and the note with the dictation went with it.
describe("the story open moved to another list", () => {
  const before = brief({ in_brief: [row("a", "brief"), row("b", "brief"), row("c", "brief")] });
  const after = brief({ in_brief: [row("b", "brief"), row("c", "brief")], left_out: [row("a", "left out")] });
  beforeEach(() => {
    today.close();
    today.now = before;
    today.tab = "brief";
    today.show("a");
    acted.now = after;
  });
  afterEach(() => (today.dictated = () => false));

  test("stays open while its note is dictated into, and J and K go on from where it stood", async () => {
    today.dictated = () => true;
    await today.act("reject", "a");
    expect(today.open).toBe("a");
    expect(today.now?.left_out.map((r) => r.id)).toEqual(["a"]);
    expect(today.stood).toEqual({ id: "a", rows: ["a", "b", "c"] });
  });

  test("gives its place to the next with no dictation", async () => {
    await today.act("reject", "a");
    expect(today.open).toBe("b");
  });
});

// Tim, 24 December 2026: a field he types in updated its row and the
// reading time only once he left it.
describe("a story typed into", () => {
  const drafted = (id: string, headline: string, seconds: number) => ({ ...row(id, "brief"), headline, seconds, drafted: true });
  const day = (made: number, headline: string, seconds: number) => brief({ made, seconds: seconds + 10, in_brief: [drafted("a", headline, seconds), drafted("b", "b", 10)] });
  const shown = () => [today.now?.in_brief.map((r) => r.headline).join(), today.now?.seconds];
  beforeEach(() => {
    today.close();
    today.now = null;
    today.take(day(1, "was", 5));
    today.show("a");
    read.length = 0;
  });

  test("is in its row and in the reading time at once, and stays there as Go tells Today meanwhile", async () => {
    today.typing("a", { headline: "is", seconds: 7 });
    expect(shown()).toEqual(["is,b", 17]);
    today.take(day(2, "was", 5), true);
    expect(shown()).toEqual(["is,b", 17]);
    expect(read).toEqual([]);
    await today.logged("a", async () => day(3, "is, as Go keeps it", 8));
    expect(shown()).toEqual(["is, as Go keeps it,b", 18]);
    expect(read).toEqual(["a"]);
  });

  test("again before the answer keeps the later words", async () => {
    today.typing("a", { headline: "is", seconds: 7 });
    let done = (_: Today) => {};
    const logged = today.logged("a", () => new Promise((ok) => (done = ok)));
    today.typing("a", { headline: "is more", seconds: 8 });
    done(day(2, "is", 7));
    await logged;
    expect(shown()).toEqual(["is more,b", 18]);
    await today.logged("a", async () => day(3, "is more", 8));
    expect(today.typedInto("a")).toBe(false);
  });

  test("shows what Go has when the words were not kept, and never on another brief", async () => {
    today.typing("a", { headline: "is", seconds: 7 });
    today.now = brief({ brief: "before", in_brief: [drafted("a", "before", 3)], seconds: 3 });
    expect(shown()).toEqual(["before", 3]);
    today.now = day(2, "was", 5);
    await today.logged("a", () => Promise.reject(new Error("the disk is full"))).catch(() => {});
    expect(shown()).toEqual(["was,b", 15]);
  });
});

// A story queued into the next brief keeps its id, so a note saved on the
// brief before may be answered once the next one is shown.
test("a note saved on another brief is not shown as this brief's", async () => {
  today.close();
  today.now = brief({});
  today.show("a");
  await answered();
  today.noted("b", "a", "On this brief.");
  today.noted("before", "a", "On the brief before.");
  expect(today.story?.note).toBe("On this brief.");
});

// An act's answer and a Today told during a collection reach the window
// by separate ways, and the one made first may come last. The window
// kept whichever came last, and since #302 no Today told after the act
// puts it right, so it keeps the newest the Go side made, see made.
describe("take", () => {
  test("a Today made before the one shown is dropped, a newer one taken", () => {
    const shown = (): Today | null => today.now;
    today.now = null;
    today.take(brief({ made: 5, queued: [row("q", "queued")] }));
    today.take(brief({ made: 4, queued: [] }), true);
    expect(shown()?.made).toBe(5);
    expect(shown()?.queued.map((r) => r.id)).toEqual(["q"]);
    today.take(brief({ made: 6, queued: [] }), true);
    expect(shown()?.made).toBe(6);
  });
});

// Issue 572: Today said No stories yet, and a story showed its headline
// alone, when they could not be read.
describe("what could not be read", () => {
  beforeEach(() => {
    today.close();
    broken.why = "input/output error";
  });
  afterEach(() => (broken.why = ""));

  test("Today says why while it has nothing to show, and no longer once told", async () => {
    today.now = null;
    await today.load();
    expect(today.problem).toBe("input/output error");
    today.take(brief({}), true);
    expect(today.problem).toBe("");
    await today.load();
    expect(today.problem).toBe("");
    expect(today.now).not.toBeNull();
  });

  test("a story says why until it is read, and one read stays as it was", async () => {
    today.now = brief({});
    today.show("a");
    await today.reading;
    expect([today.shown, today.story, today.storyProblem]).toEqual(["a", null, "input/output error"]);
    broken.why = "no such file";
    await today.again("a");
    expect(today.storyProblem).toBe("no such file");
    broken.why = "";
    const again = today.again("a");
    await answered();
    await again;
    expect([today.story?.id, today.storyProblem]).toEqual(["a", ""]);
    broken.why = "input/output error";
    await today.again("a");
    expect([today.story?.id, today.storyProblem]).toEqual(["a", ""]);
  });
});

// Issue 314: closing a story over the list in a narrow window left no
// row marked, so Tim lost his place in the list.
describe("the place a story closed leaves", () => {
  beforeEach(() => {
    today.close();
    today.last = null;
    today.now = brief({ in_brief: [row("a", "brief"), row("b", "brief")] });
  });

  test("a story closed stays the place, until another opens", () => {
    today.show("a");
    today.close();
    expect(today.open).toBeNull();
    expect(today.last).toBe("a");
    today.show("b");
    expect(today.last).toBeNull();
    today.close();
    expect(today.last).toBe("b");
  });

  test("closing again with nothing open keeps the place", () => {
    today.show("a");
    today.close();
    today.close();
    expect(today.last).toBe("a");
  });

  test("another brief on Today takes the place away", () => {
    today.show("a");
    today.close();
    today.take(brief({ brief: "c", in_brief: [row("a", "brief")] }));
    expect(today.last).toBeNull();
  });

  test("a story closed because it left the list leaves no place", () => {
    today.show("a");
    today.take(brief({ in_brief: [], queued: [], left_out: [] }));
    expect(today.open).toBeNull();
    expect(today.last).toBeNull();
  });
});

// Tim, 27 December 2026: New story pressed by accident took two presses of
// Escape, and left him on a list with nothing open, not where he was.
describe("New story closed", () => {
  const own = (headline: string): StoryRow => ({ ...row("own", "brief"), own: true, headline });
  const withOwn = (headline = "") => brief({ in_brief: [row("a", "brief"), row("b", "brief"), own(headline)] });
  const at = () => ({ open: today.open, last: today.last, previewing: today.previewing });
  const add = async () => {
    vi.mocked(api.today).mockResolvedValueOnce(withOwn());
    await today.add("brief");
    expect(at()).toEqual({ open: "own", last: null, previewing: today.previewing });
  };
  beforeEach(() => {
    today.close();
    today.last = null;
    today.now = brief({ in_brief: [row("a", "brief"), row("b", "brief")] });
  });

  test("with nothing written goes back to the story open before, or its preview", async () => {
    today.show("a");
    await add();
    today.close();
    expect(at()).toEqual({ open: "a", last: null, previewing: false });
    today.preview(true);
    await add();
    today.close();
    expect(at()).toEqual({ open: "a", last: null, previewing: true });
  });

  test("with nothing written goes back to nothing open, and the place J and K go on from", async () => {
    today.show("b");
    today.close();
    await add();
    today.close();
    expect(at()).toEqual({ open: null, last: "b", previewing: false });
  });

  test("with nothing written, added over another with nothing written, goes back to before both", async () => {
    today.show("a");
    await add();
    await add();
    today.close();
    expect(today.open).toBe("a");
  });

  test("goes back only once, and never to a story that left the lists meanwhile", async () => {
    today.show("a");
    await add();
    today.close();
    today.close();
    expect(today.open).toBeNull();
    today.show("a");
    await add();
    today.take({ ...withOwn(), in_brief: [row("b", "brief"), own("")] });
    today.close();
    expect(today.open).toBeNull();
  });

  test("goes back to the story clicked while it was being added", async () => {
    today.show("a");
    let told = (_: Today) => {};
    vi.mocked(api.today).mockReturnValueOnce(new Promise((done) => (told = done)));
    const added = today.add("brief");
    today.show("b");
    told(withOwn());
    await added;
    expect(today.open).toBe("own");
    today.close();
    expect(today.open).toBe("b");
  });

  test("closes as any story does once it was left and opened again", async () => {
    today.show("a");
    await add();
    today.show("b");
    today.show("own");
    today.close();
    expect(at()).toEqual({ open: null, last: "own", previewing: false });
  });

  test("with words in its note closes as any story does", async () => {
    today.show("a");
    await add();
    today.typing("own", { headline: "Mine" });
    today.close();
    expect(at()).toEqual({ open: null, last: "own", previewing: false });
  });

  test("with words that could not be saved closes as any story does", async () => {
    today.show("a");
    await add();
    const where = { brief: "b", story: "own", field: "note" } as const;
    await today.saves.keep(where, "Mine", () => Promise.reject(new Error("the disk is full"))).catch(() => {});
    today.close();
    expect(at()).toEqual({ open: null, last: "own", previewing: false });
  });
});

// Issue 472: a check that found a link that does not work while the
// preview was open was not in the story's pane once it closed, and a
// story that left the list meanwhile was still there.
describe("the story under the preview", () => {
  beforeEach(() => {
    today.close();
    today.now = brief({ in_brief: [row("a", "brief"), row("b", "brief")] });
    today.show("a");
    today.shown = "a";
    today.preview(true);
    read.length = 0;
    answers.length = 0;
  });

  test("checks that land under the preview are read once, as it closes", () => {
    told.preview();
    told.preview();
    expect(read).toEqual([]);
    today.preview(false);
    expect(read).toEqual(["a"]);
    today.preview(true);
    today.preview(false);
    expect(read).toEqual(["a"]);
  });

  test("a click on the story's row closes the preview on the same", () => {
    told.preview();
    today.show("a");
    expect(today.previewing).toBe(false);
    expect(read).toEqual(["a"]);
  });

  test("a story read again under the preview for another reason is not read twice", () => {
    told.preview();
    today.take(brief({ in_brief: [row("a", "brief"), row("b", "brief")] }));
    today.preview(false);
    expect(read).toEqual(["a"]);
  });

  test("a story that leaves the list gives its place to the next, and the preview stays", async () => {
    today.take(brief({ in_brief: [row("b", "brief")] }));
    expect(today.open).toBe("b");
    expect(read).toEqual(["b"]);
    await answered();
    expect(today.shown).toBe("b");
    expect(today.previewing).toBe(true);
  });

  test("a check that lands while the story clicked is read is not lost", async () => {
    today.show("b");
    told.preview();
    await answered();
    expect(today.previewing).toBe(false);
    expect(read).toEqual(["b", "b"]);
  });

  test("the last story of its list leaves nothing open under the preview", () => {
    today.take(brief({ in_brief: [] }));
    expect(today.open).toBeNull();
    expect(today.previewing).toBe(true);
  });
});

// Tim, 27 December 2026: he clicked an earlier brief in what research
// did, and T brought back whichever story stood at the same place.
// Last in the file: a brief chosen here leaves no older Today behind it.
describe("the way back from an earlier brief", () => {
  const of = (id: string, ids: string[], over: Partial<Today> = {}) => () => brief({ brief: id, in_brief: ids.map((s) => row(s, "brief")), queued: [row("q", "queued")], earlier: true, ...over });
  const at = () => [today.now?.brief, today.open, today.tab, today.query, today.left.length];
  beforeEach(async () => {
    days["27"] = of("27", ["a", "b", "c"], { earlier: false });
    days[""] = days["27"];
    days["25"] = of("25", ["k", "l"]);
    days["24"] = of("24", ["x", "y", "z"]);
    await today.go("");
    today.close();
    today.tab = "brief";
    today.query = "";
    today.show("b");
    await today.goTo("24", "z", 640);
  });
  afterEach(() => {
    today.left = [];
    today.tab = "brief";
    today.query = "";
  });

  test("the day opens with the story clicked, and Back brings back the one left", async () => {
    expect(at()).toEqual(["24", "z", "brief", "", 1]);
    await today.back();
    expect(at()).toEqual(["27", "b", "brief", "", 0]);
    expect(today.returned?.pane).toBe(640);
  });

  test("T, the arrows and a closed pane come back to it too", async () => {
    today.show("x");
    await today.go("");
    expect(at()).toEqual(["27", "b", "brief", "", 0]);
    await today.goTo("24", "z");
    today.close();
    await today.go("25");
    expect(at()).toEqual(["25", null, "brief", "", 1]);
    await today.go("27");
    expect(at()).toEqual(["27", "b", "brief", "", 0]);
  });

  test("the list and the search come back with it", async () => {
    await today.back();
    today.tab = "queued";
    today.query = "q";
    today.show("q");
    await today.goTo("24", "z");
    expect(at()).toEqual(["24", "z", "brief", "", 1]);
    await today.back();
    expect(at()).toEqual(["27", "q", "queued", "q", 0]);
  });

  test("a story moved to another list meanwhile comes back in it, and one gone from the earlier brief still leaves a way back", async () => {
    days["27"] = of("27", ["a", "c"], { earlier: false, queued: [row("b", "queued")] });
    await today.back();
    expect(at()).toEqual(["27", "b", "queued", "", 0]);
    await today.goTo("24", "gone");
    expect(at()[0]).toBe("24");
    await today.back();
    expect(at()).toEqual(["27", "b", "queued", "", 0]);
  });

  test("a click on from there goes back one brief at a time, and T all the way", async () => {
    await today.back();
    await today.goTo("25", "l");
    await today.goTo("24", "z");
    await today.back();
    expect(at()).toEqual(["25", "l", "brief", "", 1]);
    await today.goTo("24", "z");
    await today.go("");
    expect(at()).toEqual(["27", "b", "brief", "", 0]);
  });

  test("a story gone meanwhile gives way to the one at its place, and a new brief ends the way back", async () => {
    days["27"] = of("27", ["a", "c", "d"], { earlier: false });
    await today.back();
    expect(at()).toEqual(["27", "d", "brief", "", 0]);
    await today.goTo("24", "y");
    today.take(brief({ brief: "28", view: chosen.view, in_brief: [row("m", "brief"), row("n", "brief")] }));
    expect(at()).toEqual(["28", "n", "brief", "", 0]);
  });
});

// Go says a research is done a moment before it answers the press, and the
// tab took the story in between for one just begun: its minutes jumped up
// to a whole research, found by the review of 28 December 2026.
describe("the line of research", () => {
  const start = "2026-12-28T12:00:00Z";
  const says = (over: object) => today.heard({ brief: "b", story: "a", fraction: 0, ...over });

  test("a pressed research leaves it once Go says it is done, and is in it again when pressed again", async () => {
    today.take(brief({}));
    for (let again = 0; again < 2; again++) {
      const pressed = today.research("a");
      expect(today.line).toEqual([{ id: "a", place: 0, since: 0 }]);
      says({ step: "reading", run: { n: 1, start, pages: [] }, usual: 240 });
      expect(today.line).toEqual([{ id: "a", place: 0, since: Date.parse(start) }]);
      says({ fraction: 1, done: true });
      expect(today.researching).toEqual(["a"]);
      expect(today.line).toEqual([]);
      while (researched.length === 0) await Promise.resolve();
      researched.shift()!();
      await pressed;
      expect(today.researching).toEqual([]);
    }
  });
});
