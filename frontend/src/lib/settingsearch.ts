// What the search over Settings shows: the areas and rows that answer
// what was typed, the way Chrome's settings search does, which Tim asked
// for on 18 December 2026 after two minutes spent looking for the
// Substack setting.
//
// A row answers by its name, by a choice in its list, by the choice it
// has, by the line under its name, or by the area of shortcuts it stands
// under, and an area whose
// head answers shows whole. Three ways of answering are tried in turn,
// and the first that finds anything is the one the search shows and
// marks, so what is marked is always why it shows:
//
// - exact: a name or a line under one holds what was typed as it stands,
// - notes: the words behind an info mark hold it from the start of a
//   word, see heldAt, lighting the mark, and an area's own mark shows it
//   whole,
// - fuzzy: a name holds the letters typed in order, as a list answers
//   its search field, see match.ts, for a word typed wrong. A line under
//   a name is long enough to hold almost any letters in order, so it
//   does not answer this way.
//
// Names come first, as theme found Fix the main source's link by its
// letters and key every shortcut by the words of its note.
import { containedAt, heldAt, matchedAt } from "./match";
import { FIXED, MAC_DEFAULTS, NUMBERED, NUMBERED_ID, SHORTCUTS, fixedId } from "./shortcuts";

export type SearchRow = {
  id: string;
  name: string;
  // The words behind the row's info mark.
  note?: string;
  // The line under the row's name, as it is on screen.
  line?: string;
  // The choices of the row's list, and the one it has.
  choices?: string[];
  chosen?: string;
  // The area of shortcuts the row stands under.
  group?: string;
};

export type SearchArea = { id: string; head: string; note?: string; rows: SearchRow[] };

export type Mode = "exact" | "notes" | "fuzzy";

export type Found = {
  searching: boolean;
  mode: Mode;
  // How many rows show, an area that shows whole with no rows of its own
  // counting as one.
  count: number;
  area: (id: string) => boolean;
  row: (area: string, id: string) => boolean;
};

// Which letters of a text a search marks: of a name in exact and fuzzy,
// of the line under one in exact, of the words behind an info mark in
// notes, and nothing otherwise.
export type Kind = "name" | "line" | "note";
export function marksOf(text: string, typed: string, mode: Mode, kind: Kind = "name"): number[] | null {
  if (typed.trim() === "" || !text) return null;
  if (kind === "note") return mode === "notes" ? heldAt(text, typed) : null;
  if (mode === "exact") return containedAt(text, typed);
  return mode === "fuzzy" && kind === "name" ? matchedAt(text, typed) : null;
}

const answers = (text: string | undefined, typed: string, mode: Mode, kind: Kind = "name") =>
  !!text && marksOf(text, typed, mode, kind) !== null;

export function rowAnswers(row: SearchRow, typed: string, mode: Mode): boolean {
  if (mode === "notes") return answers(row.note, typed, mode, "note");
  if (answers(row.line, typed, mode, "line")) return true;
  return [row.name, row.chosen, row.group, ...(row.choices ?? [])].some((t) => answers(t, typed, mode));
}

export function search(areas: SearchArea[], typed: string): Found {
  const searching = typed.trim() !== "";
  if (!searching) {
    return {
      searching,
      mode: "exact",
      count: areas.reduce((n, a) => n + (a.rows.length || 1), 0),
      area: () => true,
      row: () => true,
    };
  }
  for (const mode of ["exact", "notes", "fuzzy"] as const) {
    const shown = new Map<string, Set<string>>();
    let count = 0;
    for (const a of areas) {
      const whole = mode === "notes" ? answers(a.note, typed, mode, "note") : answers(a.head, typed, mode);
      const rows = a.rows.filter((r) => whole || rowAnswers(r, typed, mode));
      if (!whole && rows.length === 0) continue;
      shown.set(a.id, new Set(rows.map((r) => r.id)));
      count += rows.length || 1;
    }
    if (shown.size > 0) {
      return { searching, mode, count, area: (id) => shown.has(id), row: (area, id) => shown.get(area)?.has(id) ?? false };
    }
  }
  return { searching, mode: "exact", count: 0, area: () => false, row: () => false };
}

// The choices of a list other than the one it has that answer, which the
// row names under it, since they are out of sight until the list opens.
export function otherChoices(choices: string[], chosen: string | undefined, typed: string, mode: Mode): string[] {
  return choices.filter((c) => c !== chosen && answers(c, typed, mode));
}

// Every tile of the shortcuts as a row, under the area of the app it
// stands under, by the ids Shortcuts.svelte asks about.
export function shortcutRows(): SearchRow[] {
  return [
    ...SHORTCUTS.map((s) => ({ id: s.act, name: s.name, group: s.area })),
    { id: NUMBERED_ID, name: NUMBERED.name, group: NUMBERED.area },
    ...FIXED.map((f) => ({ id: fixedId(f.name), name: f.name, group: MAC_DEFAULTS })),
  ];
}
