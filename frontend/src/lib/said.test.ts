import { describe, expect, test } from "vitest";
import { controlOf, type Seen } from "./said";

// The element pressed first, then every element round it out to the page,
// the way chainOf in said.ts walks them.
const card: Seen = { tag: "div", className: "card svelte-1x" };
const page: Seen = { tag: "section", className: "scroll svelte-1x" };

describe("what a press is an act on", () => {
  test("a press on the background is no act", () => {
    expect(controlOf([page])).toBeNull();
    expect(controlOf([card, page])).toBeNull();
  });

  test("a press on a line of text with a title is no act", () => {
    expect(controlOf([{ tag: "span", title: "Saved", text: "Saved", className: "small muted" }, card, page])).toBeNull();
  });

  test("a press on the icon in a button is an act on the button, by its label", () => {
    const icon: Seen = { tag: "svg" };
    const bin: Seen = { tag: "button", label: "Remove the X Bearer token", className: "quiet danger bin" };
    expect(controlOf([icon, bin, card, page])).toBe('button.quiet "Remove the X Bearer token"');
  });

  test("a button without a label is named by its words", () => {
    expect(controlOf([{ tag: "button", text: "  Save  ", className: "act svelte-9" }, card])).toBe('button.act "Save"');
  });

  test("a field is an act on the field", () => {
    expect(controlOf([{ tag: "input", label: "Theme", className: "num" }, card])).toBe('input.num "Theme"');
    expect(controlOf([{ tag: "div", editable: true, className: "note" }, card])).toBe("div.note");
  });

  test("a row of a list is named by its label, never by what it says", () => {
    const row: Seen = { tag: "div", role: "option", text: "Vitalik proposes a new EIP for blobs", className: "row" };
    expect(controlOf([row, card])).toBe("div.row");
    expect(controlOf([{ ...row, label: "Dark" }, card])).toBe('div.row "Dark"');
  });

  test("the classes Svelte adds say nothing and are left out", () => {
    expect(controlOf([{ tag: "a", text: "Open", className: "svelte-abc link" }])).toBe('a.link "Open"');
  });
});
