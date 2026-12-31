import { describe, expect, test } from "vitest";
import { SHORTCUTS, actOf, current, given, label, recorded, refused, tookSays, waitSays, written } from "./shortcuts";

const press = (key: string, mods: Partial<Record<"metaKey" | "shiftKey" | "altKey" | "ctrlKey", boolean>> = {}) => ({
  key,
  metaKey: false,
  shiftKey: false,
  altKey: false,
  ctrlKey: false,
  ...mods,
});

describe("written", () => {
  test.each([
    ["a letter", press("j"), "j"],
    ["a letter with shift, which the event gives as a capital", press("Z", { shiftKey: true }), "shift+z"],
    ["the space bar", press(" "), "space"],
    ["Cmd and a letter", press("k", { metaKey: true }), "cmd+k"],
    ["Cmd, shift and a letter", press("K", { metaKey: true, shiftKey: true }), "cmd+shift+k"],
    // A German keyboard gives the slash with shift and 7.
    ["the slash with shift", press("/", { shiftKey: true }), "/"],
    ["a German letter", press("Ö", { shiftKey: true }), "shift+ö"],
    ["Escape, which is named", press("Escape"), "Escape"],
    ["shift alone", press("Shift", { shiftKey: true }), null],
    ["Cmd alone", press("Meta", { metaKey: true }), null],
    ["Option, which turns a letter into another character", press("∆", { altKey: true }), null],
    ["Control", press("j", { ctrlKey: true }), null],
  ])("%s", (_, e, key) => {
    expect(written(e)).toBe(key);
  });
});

describe("label", () => {
  test.each([
    ["j", "J"],
    ["shift+z", "⇧ Z"],
    ["cmd+shift+k", "⌘ ⇧ K"],
    ["/", "/"],
    ["", "None"],
  ])("%s", (key, shown) => {
    expect(label(key)).toBe(shown);
  });
});

describe("refused", () => {
  test("a key the Mac keeps says what it does there", () => {
    expect(refused("cmd+q")).toBe("⌘ Q quits the app on every Mac. Pick another");
    expect(refused("cmd+z")).toBe("⌘ Z undoes on every Mac. Pick another");
  });
  test("a named key is the Mac's own", () => {
    expect(refused("Escape")).toBe("Esc works the same on every Mac. Pick another");
    expect(refused("Enter")).toBe("Return works the same on every Mac. Pick another");
    expect(refused("ArrowLeft")).not.toBe("");
  });
  test("a digit picks a draft, and with Cmd is free", () => {
    expect(refused("2")).toBe("2 picks a draft. Pick another");
    expect(refused("9")).not.toBe("");
    expect(refused("cmd+2")).toBe("");
    expect(refused("0")).toBe("");
  });
  test("the space bar is no shortcut, with Cmd and Shift neither", () => {
    for (const key of ["space", "shift+space", "cmd+space"]) expect(refused(key)).toBe("The space bar is no shortcut. Pick another");
  });
  test.each(["j", "d", "shift+z", "cmd+k", "/", "ö"])("%s can be a shortcut", (key) => {
    expect(refused(key)).toBe("");
  });
});

describe("current", () => {
  test("every act has the key it came with until one is chosen", () => {
    const now = current({});
    for (const s of SHORTCUTS) expect(now[s.act]).toBe(s.key);
  });
  test("a key chosen, and none, take the place of the one it came with", () => {
    const now = current({ next: "x", reject: "" });
    expect(now.next).toBe("x");
    expect(now.reject).toBe("");
    expect(now.previous).toBe("k");
  });
  // The keys Tim chose before 23 December 2026, when the acts got other
  // keys: Write had R and Research S.
  test.each<[string, Record<string, string>, Partial<Record<string, string>>]>([
    ["an act whose key another took, on its new key once that is free", { research: "r", draft: "" }, { research: "r", draft: "w" }],
    ["Done, whose space bar went to an act that lost it since", { done: "" }, { done: "d" }],
    ["a key chosen that is another act's own now, on one act alone", { queue: "w" }, { queue: "w", draft: "" }],
    ["an act whose own key another holds, with none", { reject: "j", next: "" }, { reject: "j", next: "" }],
  ])("keys kept from before an update: %s", (_, chosen, want) => {
    expect(current(chosen)).toMatchObject(want);
    for (const [act, key] of Object.entries(want)) if (key) expect(actOf(press(key), chosen)).toBe(act);
  });
  test("no two acts come with the same key", () => {
    const keys = SHORTCUTS.map((s) => s.key);
    expect(new Set(keys).size).toBe(keys.length);
  });
  test("no act comes with a key the Mac keeps", () => {
    for (const s of SHORTCUTS) expect(refused(s.key)).toBe("");
  });
});

describe("actOf", () => {
  test("a key does the act that has it now", () => {
    expect(actOf(press("j"), {})).toBe("next");
    expect(actOf(press("d"), {})).toBe("done");
    expect(actOf(press("w"), {})).toBe("draft");
    expect(actOf(press("r"), {})).toBe("research");
    expect(actOf(press("j"), { reject: "j", next: "" })).toBe("reject");
    expect(actOf(press("x"), { reject: "j", next: "" })).toBe(null);
  });
  test("the space bar, and the keys Dictate, New story and the next draft had, do nothing", () => {
    for (const key of [" ", "m", "s", "c", "v"]) expect(actOf(press(key), {}), key).toBe(null);
  });
  test("Z does nothing, alone or with Shift, since Undo is Cmd+Z, which the menu takes", () => {
    expect(actOf(press("z"), {})).toBe(null);
    expect(actOf(press("Z", { shiftKey: true }), {})).toBe(null);
    // A key chosen for Undo while it was a shortcut does nothing either.
    expect(actOf(press("u"), { undo: "u" })).toBe(null);
  });
  test("Cmd and 1, 2 or 3 goes to a tab, and Cmd+N adds a story", () => {
    expect(["1", "2", "3", "4", "n"].map((k) => actOf(press(k, { metaKey: true }), {}))).toEqual(["tabBrief", "tabQueued", "tabRejected", null, "add"]);
  });
  test("the slash finds with shift too", () => {
    expect(actOf(press("/", { shiftKey: true }), {})).toBe("search");
  });
  test("a key with Cmd is another key", () => {
    expect(actOf(press("j", { metaKey: true }), {})).toBe(null);
    expect(actOf(press("k", { metaKey: true }), { note: "cmd+k" })).toBe("note");
  });
});

describe("given", () => {
  test("a free key goes to the act", () => {
    expect(given({}, "next", "o")).toEqual({ chosen: { next: "o" }, took: null });
  });
  test("a key another act has leaves that one with none", () => {
    expect(given({}, "reject", "j")).toEqual({ chosen: { reject: "j", next: "" }, took: "next" });
  });
  test("an act given its own key back is no longer chosen", () => {
    expect(given({ next: "o" }, "next", "j")).toEqual({ chosen: {}, took: null });
  });
  test("its own key back takes it from the act that had it since", () => {
    expect(given({ reject: "j", next: "" }, "next", "j")).toEqual({ chosen: { reject: "" }, took: "reject" });
  });
  test("the same key again changes nothing", () => {
    expect(given({ next: "o" }, "next", "o")).toEqual({ chosen: { next: "o" }, took: null });
  });
});

describe("recorded", () => {
  const press = (key: string, more: Partial<KeyboardEvent> = {}) => ({ key, metaKey: false, shiftKey: false, altKey: false, ctrlKey: false, ...more });

  test("Escape and Tab keep the key the act had", () => {
    expect(recorded(press("Escape"), "draft", {})).toEqual({ kind: "cancel" });
    expect(recorded(press("Tab"), "draft", {})).toEqual({ kind: "cancel" });
  });

  test("a modifier alone, or a key held down, waits for the key", () => {
    expect(recorded(press("Shift", { shiftKey: true }), "draft", {})).toEqual({ kind: "wait" });
    expect(recorded(press("Meta", { metaKey: true }), "draft", {})).toEqual({ kind: "wait" });
    expect(recorded(press("o", { repeat: true }), "draft", {})).toEqual({ kind: "wait" });
  });

  test("a key the Mac keeps is refused, naming the act", () => {
    expect(recorded(press("q", { metaKey: true }), "search", {})).toEqual({
      kind: "refused",
      says: "⌘ Q quits the app on every Mac. Pick another for Search.",
    });
    expect(recorded(press("Enter"), "draft", {}).kind).toBe("refused");
    expect(recorded(press("o", { altKey: true }), "draft", {}).kind).toBe("refused");
  });

  test("a digit is refused, since it picks a draft", () => {
    expect(recorded(press("3"), "draft", {})).toEqual({ kind: "refused", says: "3 picks a draft. Pick another for Write." });
  });

  test("a free key is the act's from then on", () => {
    expect(recorded(press("o"), "draft", {})).toEqual({ kind: "set", key: "o", chosen: { draft: "o" }, took: null });
  });

  test("a key another act has leaves that act with none", () => {
    expect(recorded(press("j"), "reject", {})).toEqual({ kind: "set", key: "j", chosen: { reject: "j", next: "" }, took: "next" });
  });
});

describe("what Settings says", () => {
  test("where a key went", () => {
    expect(tookSays("reject", "j", "next", "")).toBe("Next story has no shortcut now. J went to Reject.");
    expect(tookSays("next", "j", "reject", "x")).toBe("Reject is back on X. J went to Next story.");
  });

  test("while a tile waits for its key", () => {
    expect(waitSays("draft", "w")).toBe("Write waits for its new key. Esc keeps W.");
    expect(waitSays("next", "")).toBe("Next story waits for its new key. Esc leaves it with none.");
  });
});

describe("what the review found", () => {
  const press = (key: string, more: Partial<KeyboardEvent> = {}) => ({ key, metaKey: false, shiftKey: false, altKey: false, ctrlKey: false, ...more });

  test("a key kept for an act this build does not have is dropped, so it holds no key", () => {
    expect(given({ gone: "o", reject: "j", next: "" }, "draft", "o")).toEqual({ chosen: { reject: "j", next: "", draft: "o" }, took: null });
  });

  test("the key Tim gave Dictate or the next draft before they went is free again", () => {
    expect(given({ dictate: "o", variant: "b" }, "note", "o")).toEqual({ chosen: { note: "o" }, took: null });
    expect(actOf(press("b"), { variant: "b" })).toBe(null);
  });

  test("a refused key is named the Mac's way", () => {
    expect(refused("ArrowLeft")).toBe("← works the same on every Mac. Pick another");
    expect(refused("Enter")).toBe("Return works the same on every Mac. Pick another");
  });
});
