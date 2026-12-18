// What the search over Settings shows: the areas and rows that answer
// what was typed, the way Chrome's settings search does, which Tim asked
// for on 18 December 2026 after two minutes spent looking for the
// Substack setting.
//
// A row answers by its name, by a choice in its list, by the choice it
// has, or by the area of shortcuts it stands under, each the way a list
// answers its search field, see match.ts. The words behind its info mark
// answer only when they hold what was typed, see heldAt. An area whose
// head answers, or whose own info mark's words do, shows whole. Nothing
// typed shows everything.
//
// Where any setting holds what was typed as it stands, only those show:
// the letters picked out in order are for a word typed wrong, and theme
// found Fix the main source's link by them, beside Theme.
import { heldAt, matchedAt } from "./match";
import { FIXED, MAC_DEFAULTS, NUMBERED, NUMBERED_ID, SHORTCUTS, fixedId } from "./shortcuts";

export type SearchRow = {
  id: string;
  name: string;
  // The words behind the row's info mark.
  note?: string;
  // The choices of the row's list, and the one it has.
  choices?: string[];
  chosen?: string;
  // The area of shortcuts the row stands under.
  group?: string;
};

export type SearchArea = { id: string; head: string; note?: string; rows: SearchRow[] };

export type Found = {
  searching: boolean;
  // How many rows show.
  count: number;
  area: (id: string) => boolean;
  row: (area: string, id: string) => boolean;
};

export function rowAnswers(row: SearchRow, typed: string, exact = false): boolean {
  const by = (text: string | undefined) => !!text && answers(text, typed, exact);
  return (
    by(row.name) ||
    by(row.chosen) ||
    by(row.group) ||
    (row.choices ?? []).some(by) ||
    (!!row.note && heldAt(row.note, typed) !== null)
  );
}

// Whether a name answers, as it stands when exact.
function answers(text: string, typed: string, exact: boolean): boolean {
  return exact ? text.toLowerCase().includes(typed.trim().toLowerCase().replace(/\s+/g, " ")) : matchedAt(text, typed) !== null;
}

export function search(areas: SearchArea[], typed: string): Found {
  const searching = typed.trim() !== "";
  if (!searching) {
    return { searching, count: areas.reduce((n, a) => n + a.rows.length, 0), area: () => true, row: () => true };
  }
  const found = (exact: boolean) => {
    const shown = new Map<string, Set<string>>();
    let count = 0;
    for (const a of areas) {
      const whole = answers(a.head, typed, exact) || (!!a.note && heldAt(a.note, typed) !== null);
      const rows = a.rows.filter((r) => whole || rowAnswers(r, typed, exact));
      if (!whole && rows.length === 0) continue;
      shown.set(a.id, new Set(rows.map((r) => r.id)));
      count += rows.length;
    }
    return { shown, count };
  };
  const exact = found(true);
  const { shown, count } = exact.shown.size > 0 ? exact : found(false);
  return {
    searching,
    count,
    area: (id) => shown.has(id),
    row: (area, id) => shown.get(area)?.has(id) ?? false,
  };
}

// The choices of a list other than the one it has that answer, which the
// row names under it, since they are out of sight until the list opens.
export function otherChoices(choices: string[], chosen: string | undefined, typed: string): string[] {
  if (typed.trim() === "") return [];
  return choices.filter((c) => c !== chosen && matchedAt(c, typed) !== null);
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
