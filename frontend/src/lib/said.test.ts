import { beforeEach, describe, expect, test, vi } from "vitest";

// What reaches the Go side as an act, see Acted in applog.go.
const acted = vi.hoisted(() => [] as string[]);
vi.mock("./api", () => ({
  api: {
    acted: (a: { what: string }) => {
      acted.push(a.what);
      return Promise.resolve();
    },
    said: () => Promise.resolve(),
  },
  tellTo: () => {},
}));

import type { SearchRow } from "./api";
import { controlOf, keyed, keysMean, pressed, type LogElement } from "./said";
import { actLabel } from "./searches";

// An element as the page has it, inside the one given, and inside the
// page's body at the top.
function el(tag: string, inside: LogElement | null, attrs: Record<string, string> = {}, text = "", over: Partial<LogElement> = {}): LogElement {
  return {
    tagName: tag.toUpperCase(),
    className: attrs.class ?? "",
    textContent: text,
    isContentEditable: false,
    parentElement: inside,
    getAttribute: (name) => attrs[name] ?? null,
    hasAttribute: (name) => name in attrs,
    ...over,
  };
}

const body = el("body", null);
const page = el("section", body, { class: "scroll svelte-1x" });
const card = el("div", page, { class: "card svelte-1x" });

beforeEach(() => {
  acted.length = 0;
});

describe("what a press is an act on", () => {
  // What Tim did, 9 December 2026: clicks on the empty background each
  // made a line of the log.
  test("a press on the background makes no act", () => {
    expect(pressed(page)).toBeNull();
    expect(pressed(card)).toBeNull();
    expect(pressed(body)).toBeNull();
    expect(acted).toEqual([]);
  });

  test("a press on a line of text is no act", () => {
    expect(pressed(el("span", card, { class: "small muted" }, "Saved"))).toBeNull();
    expect(acted).toEqual([]);
  });

  test("a press on the icon in a button is one act, on the button, by its label", () => {
    const bin = el("button", card, { "aria-label": "Remove the X Bearer token", class: "quiet danger bin" });
    expect(pressed(el("svg", bin))).toBe('pressed button.quiet "Remove the X Bearer token"');
    expect(acted).toEqual(['pressed button.quiet "Remove the X Bearer token"']);
  });

  test("a button without a label is named by its words", () => {
    expect(controlOf(el("button", card, { class: "act svelte-9" }, "  Save  "))).toBe('button.act "Save"');
  });

  test("a field is an act on the field", () => {
    expect(controlOf(el("input", card, { "aria-label": "Theme", class: "num" }))).toBe('input.num "Theme"');
    expect(controlOf(el("div", card, { class: "note" }, "", { isContentEditable: true }))).toBe("div.note");
  });

  // Queue, Reject and Draft in a story's pane were all "pressed button"
  // in the report of 22 December 2026.
  test("a button of a story's pane is named for the log, with its story", () => {
    const pane = el("section", card, { "data-private": "", "data-of": "story 3fa" });
    const queue = el("button", pane, { "data-log": "Queue" }, "Queue Devnet goes live");
    expect(pressed(el("span", queue, { class: "word" }, "Queue"))).toBe('pressed button "Queue" of story 3fa');
    // Its name for the log goes before its label, and what is nearest is
    // what it is part of.
    const row = el("tr", pane, { "data-of": "source 12" });
    expect(controlOf(el("button", row, { "data-log": "Newest post", "aria-label": "Open" }))).toBe('button "Newest post" of source 12');
  });

  // The mark on a story's row starts its research, and the row opens it.
  test("a part of a control that does its own is named before the control", () => {
    const row = el("button", card, { "data-private": "", "data-log": "Row", "data-of": "story 3fa" });
    const mark = el("span", row, { "data-log": "Research" });
    expect(controlOf(el("svg", mark))).toBe('button "Research" of story 3fa');
    expect(controlOf(el("span", row, {}, "Devnet goes live"))).toBe('button "Row" of story 3fa');
  });

  test("a key says the act it asks for, where the screen gives it one", () => {
    const q = { key: "q", metaKey: false, ctrlKey: false, altKey: false, shiftKey: false } as KeyboardEvent;
    expect(keyed(q, null)).toBe("q on nothing");
    const leave = keysMean((e) => (e.key === "q" ? "Queue of story 3fa" : null));
    expect(keyed(q, null)).toBe("q, Queue of story 3fa, on nothing");
    expect(keyed({ ...q, key: "w" } as KeyboardEvent, el("button", card, {}, "Save"))).toBe('w on button "Save"');
    leave();
    expect(keyed(q, null)).toBe("q on nothing");
  });

  test("a row of a list is named by its label, never by its words", () => {
    const row = el("div", card, { role: "option", class: "row" }, "Dark");
    expect(controlOf(row)).toBe("div.row");
    expect(controlOf(el("div", card, { role: "option", class: "row", "aria-label": "Dark" }))).toBe('div.row "Dark"');
  });

  // The log never holds what a story, an item or a note says. A report
  // carries those in its briefs, apart from the log.
  test("a control inside what shows a story is named by its label alone, never by its words", () => {
    const story = el("article", card, { "data-private": "", class: "story" });
    const headline = "Vitalik proposes a new EIP for blobs";
    expect(controlOf(el("button", story, { class: "open" }, headline))).toBe("button.open");
    expect(controlOf(el("span", el("button", story, { class: "open", "aria-label": "Open the story" }, headline), {}, headline))).toBe(
      'button.open "Open the story"',
    );
    expect(controlOf(el("button", card, { "data-private": "", class: "pick" }, headline))).toBe("button.pick");
  });

  // Pause on a search Find sources made from a story was labelled with
  // the search's words, the story's own, and the log wrote them, issue
  // 226. Each button of a search's row, labelled by actLabel as
  // Searches.svelte labels it, is pressed here and the act read for the
  // words. The row itself is not private, only the spans of its words,
  // so the label alone keeps the words out. That the screen labels its
  // buttons through actLabel is held in searches.test.ts.
  test("a press on a search made from a story never writes its words", () => {
    const words = "Lido's dual governance went live";
    for (const way of ["story", "gap", "like", "yours", "built", "home"] as const) {
      const r = { way, words } as SearchRow;
      const row = el("tr", card);
      for (const act of ["Pause", "Resume", "Remove"]) {
        const what = pressed(el("svg", el("button", row, { class: "quiet bin", "aria-label": actLabel(act, r) })));
        expect(what?.startsWith(`pressed button.quiet "${act} `), `${act} on a search made ${way}`).toBe(true);
        expect(what?.includes(words), `${act} on a search made ${way} wrote ${what}`).toBe(!["story", "gap", "like"].includes(way));
      }
    }
  });

  test("the classes Svelte adds say nothing and are left out", () => {
    expect(controlOf(el("a", card, { class: "svelte-abc link" }, "Open"))).toBe('a.link "Open"');
  });

  // The words of every element round the control cost a third of a
  // millisecond a press on a page as full as Today. Only the control's
  // own are read.
  test("only the control's own words are read", () => {
    const read: string[] = [];
    const spy = (name: string, inside: LogElement | null, attrs: Record<string, string> = {}): LogElement => {
      const e = el(name, inside, attrs);
      Object.defineProperty(e, "textContent", {
        get: () => {
          read.push(name);
          return name;
        },
      });
      return e;
    };
    const list = spy("ul", spy("main", body));
    controlOf(spy("span", spy("button", list, { class: "act" })));
    expect(read).toEqual(["button"]);
  });
});
