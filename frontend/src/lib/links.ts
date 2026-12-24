import type { LinksWhere } from "./api";

// Where links open, as Settings shows it: every browser profile on this
// Mac to pick from, under the browser it belongs to, and how the choice
// stands. Ported from Speaker Trail's LinkedinRow.

// The value of a profile in the list: its browser and its folder, the
// folder being what the browser knows it by, whatever its name.
export const whereValue = (app: string, folder: string) => JSON.stringify([app, folder]);

export function whereOf(value: string): [string, string] | null {
  try {
    const v = JSON.parse(value);
    return Array.isArray(v) && v.length === 2 && typeof v[0] === "string" && typeof v[1] === "string" ? [v[0], v[1]] : null;
  } catch {
    return null;
  }
}

export function linksOptions(w: LinksWhere | null) {
  return (w?.browsers ?? []).flatMap((b) =>
    b.profiles.map((p) => ({ value: whereValue(b.app, p.folder), label: p.name, group: b.app })),
  );
}

// The value picked, only while that profile is there.
export const linksChosen = (w: LinksWhere | null) => (w?.known ? whereValue(w.app, w.folder) : "");

export const profileCount = (w: LinksWhere | null) => w?.browsers.reduce((n, b) => n + b.profiles.length, 0) ?? 0;

// What the row says under its name.
export function linksSay(w: LinksWhere | null): string {
  if (!w) return "";
  if (w.known) {
    const p = w.browsers.find((b) => b.app === w.app)?.profiles.find((x) => x.folder === w.folder);
    return p ? `${w.app} · ${p.name}` : "";
  }
  // macOS 27 keeps every app from the browsers' folders, so the app
  // cannot tell whether the profile is still there, and opens links in it.
  if (w.folder && w.refused) return `${w.app}, in the profile chosen before`;
  if (w.folder) return "The profile chosen is gone. Choose another";
  if (profileCount(w)) return "Not chosen yet. Links open where the Mac opens them";
  if (w.refused) return "Links open where the Mac opens them";
  return "No Chrome, Brave, Edge, Vivaldi or Chromium on this Mac";
}

// What the list says with no profile picked in it.
export function linksNone(w: LinksWhere | null): string {
  if (w?.refused && w.folder) return "Chosen before";
  if (profileCount(w)) return "Choose a profile";
  return w?.refused ? "Not allowed by macOS" : "No browser profiles";
}

// Whether the profile chosen is gone, which the list warns of.
export const linksGone = (w: LinksWhere | null) => !!w && !w.known && !w.refused && !!w.folder;
