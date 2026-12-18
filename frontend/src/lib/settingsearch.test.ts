import { describe, expect, it } from "vitest";
import { otherChoices, search, type SearchArea } from "./settingsearch";

// Settings as it stands, in short, for the search Tim asked for on 18
// December 2026. He looked two minutes for the Substack setting.
const areas: SearchArea[] = [
  {
    id: "budgets",
    head: "Budgets",
    note: "What each paid API may spend in a month. Once it is spent, collecting stops until the month turns, in Berlin.",
    rows: [
      { id: "x", name: "X" },
      { id: "exa", name: "Exa" },
    ],
  },
  {
    id: "brief",
    head: "The brief",
    rows: [
      { id: "send_time", name: "Send at", note: "When the brief goes out, Berlin time, like 13:00" },
      { id: "blurb_words", name: "Blurb words", note: "The language model keeps every draft" },
      { id: "send_through", name: "Send through", choices: ["Kit", "Substack"], chosen: "Kit" },
    ],
  },
  {
    id: "language",
    head: "Language model",
    rows: [{ id: "model", name: "Judge and draft with", choices: ["Gemma 4 26B A4B", "Gemma 4 12B", "Qwen3 14B"], chosen: "Gemma 4 26B A4B" }],
  },
  {
    id: "shortcuts",
    head: "Shortcuts",
    rows: [
      { id: "draft", name: "Draft", group: "Details page" },
      { id: "note", name: "Note", group: "Details page" },
      { id: "undo", name: "Undo", group: "History" },
      { id: "redo", name: "Redo", group: "History" },
    ],
  },
];

const shows = (typed: string) => {
  const f = search(areas, typed);
  return areas.flatMap((a) => (f.area(a.id) ? [`${a.id}: ${a.rows.filter((r) => f.row(a.id, r.id)).map((r) => r.id).join(" ")}`] : []));
};

describe("search", () => {
  it("shows everything with nothing typed", () => {
    expect(search(areas, "  ").searching).toBe(false);
    expect(search(areas, "").count).toBe(10);
    expect(shows("")).toHaveLength(4);
  });

  it("finds a row by a choice of its list it does not have", () => {
    expect(shows("substack")).toEqual(["brief: send_through"]);
    expect(search(areas, "substack").count).toBe(1);
  });

  it("finds a row by the choice it has", () => {
    expect(shows("gemma")).toEqual(["language: model"]);
  });

  it("shows an area whole when its head answers", () => {
    expect(shows("budgt")).toEqual(["budgets: x exa"]);
  });

  it("shows an area whole when the words behind its info mark hold what was typed", () => {
    expect(shows("berlin")).toEqual(["budgets: x exa", "brief: send_time"]);
  });

  it("finds rows by their names and their notes together", () => {
    expect(shows("draft")).toEqual(["brief: blurb_words", "language: model", "shortcuts: draft"]);
  });

  it("finds shortcuts by the area of the app they stand under", () => {
    expect(shows("history")).toEqual(["shortcuts: undo redo"]);
  });

  it("finds nothing for words in no setting", () => {
    expect(shows("zebra")).toEqual([]);
    expect(search(areas, "zebra").count).toBe(0);
  });
});

describe("otherChoices", () => {
  it("names the choices that answer other than the one the list has", () => {
    expect(otherChoices(["Kit", "Substack"], "Kit", "substack")).toEqual(["Substack"]);
    expect(otherChoices(["Gemma 4 26B A4B", "Gemma 4 12B"], "Gemma 4 26B A4B", "gemma")).toEqual(["Gemma 4 12B"]);
    expect(otherChoices(["Kit", "Substack"], "Kit", "kit")).toEqual([]);
    expect(otherChoices(["Kit", "Substack"], "Kit", "")).toEqual([]);
  });
});

describe("search, exact first", () => {
  const some: SearchArea[] = [
    { id: "appearance", head: "Appearance", rows: [{ id: "theme", name: "Theme" }] },
    { id: "shortcuts", head: "Shortcuts", rows: [{ id: "link", name: "Fix the main source's link", group: "Details page" }] },
  ];
  const shows = (typed: string) => {
    const f = search(some, typed);
    return some.flatMap((a) => a.rows.filter((r) => f.row(a.id, r.id)).map((r) => r.id));
  };

  it("shows only what holds the word when something does", () => {
    expect(shows("theme")).toEqual(["theme"]);
  });

  it("finds by the letters in order when nothing holds them as typed", () => {
    expect(shows("thme")).toEqual(["theme", "link"]);
  });
});
