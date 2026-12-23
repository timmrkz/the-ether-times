import type { LinksChoices, LinksWhere } from "./api";

// Where links open, as Settings shows it: the profile chosen, w, and once
// the list was opened every browser profile on this Mac to pick from, c,
// under the browser it belongs to. Ported from Speaker Trail's LinkedinRow.

// The value of a profile in the list: its browser and its folder, the
// folder being what the browser knows it by, whatever its name.
export const whereValue = (app: string, folder: string) => JSON.stringify([app, folder]);

// The value of the row that opens System Settings, which is no profile.
export const ALLOW = "allow";

export function whereOf(value: string): [string, string] | null {
  try {
    const v = JSON.parse(value);
    return Array.isArray(v) && v.length === 2 && typeof v[0] === "string" && typeof v[1] === "string" ? [v[0], v[1]] : null;
  } catch {
    return null;
  }
}

// The rows of the list. The profile chosen is one of them before the
// browsers are read, and while macOS keeps its browser from the app, so
// the control says it without a look at the browser. Where macOS keeps
// one, the last row opens System Settings, where it is allowed.
export function linksOptions(w: LinksWhere | null, c: LinksChoices | null) {
  const rows = (c?.browsers ?? []).flatMap((b) =>
    b.profiles.map((p) => ({ value: whereValue(b.app, p.folder), label: p.name, group: b.app })),
  );
  const chosen = linksChosen(w, c);
  if (w && chosen && !rows.some((r) => r.value === chosen)) {
    rows.unshift({ value: chosen, label: w.name || "Chosen before", group: w.app });
  }
  const refused = c?.refused ?? [];
  if (refused.length) {
    const what = refused.length === 1 ? refused[0] : `${refused.length} browsers`;
    rows.push({ value: ALLOW, label: "Open System Settings", group: `macOS blocks ${what}` });
  }
  return rows;
}

// The value picked, none once the profile is known to be gone.
export const linksChosen = (w: LinksWhere | null, c: LinksChoices | null) => (w?.folder && !c?.gone ? whereValue(w.app, w.folder) : "");

// What the row says under its name.
export function linksSay(w: LinksWhere | null, c: LinksChoices | null): string {
  if (!w) return "";
  if (c?.gone) return "The profile chosen is gone. Choose another";
  if (!w.folder) return "Not chosen yet. Links open where the Mac opens them";
  return w.name ? `${w.app} · ${w.name}` : w.app;
}

// The line under the rows, when there is something to say of the list.
export function linksFoot(c: LinksChoices | null): string | undefined {
  if (!c) return "Looking for profiles";
  return c.browsers.length || c.refused.length ? undefined : "No Chrome, Brave, Edge, Vivaldi or Chromium on this Mac";
}
