import { describe, expect, it } from "vitest";
import { marksOf, otherChoices, search, shortcutRows, type SearchArea } from "./settingsearch";

// Settings as it stands on main, in short, with the words of its info
// marks, for the search Tim asked for on 18 December 2026. He looked two
// minutes for the Substack setting, a choice out of sight in a list.
const areas: SearchArea[] = [
  {
    id: "budgets",
    head: "Budgets",
    note: "What each paid API may spend in a month, in US dollars. Once it is spent, collecting stops asking that API until the month turns, in Berlin.",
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
      { id: "blurb_words", name: "Blurb words", note: "How many words a blurb has. The language model writes to it and keeps every draft" },
    ],
  },
  {
    id: "language",
    head: "Language model",
    note: "A language model on this Mac judges every story and writes the brief. Nothing is sent to a paid model.",
    rows: [{ id: "model", name: "Judge and write with", choices: ["Gemma 4 26B A4B", "Gemma 4 12B", "Qwen3 14B"], chosen: "Gemma 4 26B A4B" }],
  },
  {
    id: "appearance",
    head: "Appearance",
    rows: [{ id: "theme", name: "Theme", choices: ["As the system", "Light", "Dark"], chosen: "Dark" }],
  },
  {
    id: "shortcuts",
    head: "Shortcuts",
    note: "Click a key, then press the new one. Esc keeps the key it had.",
    rows: shortcutRows(),
  },
  { id: "links", head: "Links", rows: [{ id: "open", name: "Links open in", choices: ["Chosen before"], chosen: "Chosen before", line: "Google Chrome" }] },
  { id: "logs", head: "Logs", rows: [] },
];

const shows = (typed: string) => {
  const f = search(areas, typed);
  return areas.flatMap((a) => (f.area(a.id) ? [`${a.id}: ${a.rows.filter((r) => f.row(a.id, r.id)).map((r) => r.id).join(" ")}`.trim()] : []));
};

describe("search", () => {
  it("shows everything with nothing typed", () => {
    expect(search(areas, "  ").searching).toBe(false);
    expect(shows("")).toHaveLength(7);
  });

  it("finds a row by a choice of its list it does not have", () => {
    expect(shows("light")).toEqual(["appearance: theme"]);
  });

  it("finds a row by the choice it has", () => {
    expect(shows("gemma")).toEqual(["language: model"]);
  });

  // Tim searched for Google and for Chrome on 23 December 2026 and found
  // nothing, with Google Chrome on screen under Links open in.
  it("finds a row by the line under its name, as typed and never by its letters", () => {
    expect(shows("google")).toEqual(["links: open"]);
    expect(shows("chrome")).toEqual(["links: open"]);
    expect(marksOf("Google Chrome", "chrome", "exact", "line")).toEqual([7, 8, 9, 10, 11, 12]);
    expect(shows("gglchr")).toEqual([]);
    expect(marksOf("Google Chrome", "gglchr", "fuzzy", "line")).toBeNull();
  });

  it("shows an area whole when its head holds what was typed", () => {
    expect(shows("budget")).toEqual(["budgets: x exa"]);
  });

  it("finds by the letters in order only when no name holds them as typed", () => {
    expect(shows("budgt")).toEqual(["budgets: x exa"]);
    expect(search(areas, "budgt").mode).toBe("fuzzy");
    // theme found Fix the main source's link by its letters, beside Theme.
    expect(shows("theme")).toEqual(["appearance: theme"]);
  });

  it("finds by the words behind an info mark only when no name holds them", () => {
    expect(shows("berlin")).toEqual(["budgets: x exa", "brief: send_time"]);
    expect(search(areas, "berlin").mode).toBe("notes");
    // The note of Blurb words keeps every draft, and the note of the
    // shortcuts, Esc keeps the key, shows them whole.
    expect(shows("keeps")).toEqual(["brief: blurb_words", `shortcuts: ${shortcutRows().map((r) => r.id).join(" ")}`]);
  });

  it("takes the words of a note from the start of a word", () => {
    // Berlin holds "rlin", but no word of any note starts with it.
    expect(search(areas, "rlin").mode).not.toBe("notes");
    expect(shows("rlin")).not.toContain("brief: send_time");
  });

  it("finds shortcuts by the area of the app they stand under", () => {
    expect(shows("details page")[0]).toMatch(/^shortcuts: done /);
    expect(shows("mac defaults")[0]).toMatch(/^shortcuts: fixed:Undo fixed:Redo fixed:Leave a field/);
  });

  it("counts an area with no rows that shows as one setting", () => {
    expect(shows("logs")).toEqual(["logs:"]);
    expect(search(areas, "logs").count).toBe(1);
  });

  it("finds nothing for words in no setting", () => {
    expect(shows("zebra")).toEqual([]);
    expect(search(areas, "zebra").count).toBe(0);
  });
});

describe("marksOf", () => {
  it("marks what made the row show, by the way the search answered", () => {
    expect(marksOf("Judge and draft with", "draft", "exact")).toEqual([10, 11, 12, 13, 14]);
    expect(marksOf("Language model", "gem", "exact")).toBeNull();
    expect(marksOf("Budgets", "budgt", "fuzzy")).toEqual([0, 1, 2, 3, 5]);
  });

  it("marks the words behind an info mark only when they made it show", () => {
    expect(marksOf("Berlin time", "berlin", "notes", "note")).toEqual([0, 1, 2, 3, 4, 5]);
    expect(marksOf("Berlin time", "berlin", "exact", "note")).toBeNull();
    expect(marksOf("Send at", "send", "notes")).toBeNull();
  });
});

describe("otherChoices", () => {
  it("names the choices that answer other than the one the list has", () => {
    expect(otherChoices(["Ghost", "Substack"], "Ghost", "substack", "exact")).toEqual(["Substack"]);
    expect(otherChoices(["Gemma 4 26B A4B", "Gemma 4 12B"], "Gemma 4 26B A4B", "gemma", "exact")).toEqual(["Gemma 4 12B"]);
    expect(otherChoices(["Ghost", "Substack"], "Ghost", "ghost", "exact")).toEqual([]);
    expect(otherChoices(["Ghost", "Substack"], "Ghost", "", "exact")).toEqual([]);
  });
});
