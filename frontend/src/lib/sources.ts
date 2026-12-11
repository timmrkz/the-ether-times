// How Sources says its numbers, and which rows it shows, see the spec's
// Sources and Sources.svelte.

import type { SourceRow, SourcesPage } from "./api";
import { clock } from "./collecting";

// Money comes in millionths of a dollar and is said in cents, $13.40. A
// source that costs nothing says so with a dash.
export function dollars(micros: number): string {
  if (micros < 0) return "—";
  return `$${(Math.round(micros / 10_000) / 100).toFixed(2)}`;
}

// When a source was last collected: the time on a day it was today, the
// day before that, as 8 Dec, and a dash before the first.
export function lastCollected(checked: string | null, now: Date): string {
  if (!checked) return "—";
  const at = new Date(checked);
  if (at.toDateString() === now.toDateString()) return clock(at);
  return at.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

// A sum said in whole dollars, $46, where cents would only be noise.
const whole = (micros: number) => `$${Math.round(micros / 1_000_000)}`;

export type Tab = "all" | "suggested" | "failing";

// The rows of a tab whose name, kind or address holds what was typed.
// Which source is under Failing or Suggested is Go's to say, look, state
// and costly, so this only filters. Suggested holds what the app found,
// to add or remove, and the paid sources it suggests removing.
export function shown(rows: SourceRow[], tab: Tab, typed: string): SourceRow[] {
  const q = typed.trim().toLowerCase();
  return rows.filter(
    (r) =>
      (tab === "all" || (tab === "suggested" ? r.state === "suggested" || r.costly : r.look)) &&
      (!q || r.name.toLowerCase().includes(q) || r.kind.toLowerCase().includes(q) || r.address.toLowerCase().includes(q)),
  );
}

// How many rows each tab has, as Go counted them.
export function counts(p: SourcesPage): Record<Tab, number> {
  return { all: p.sources.length, suggested: p.suggested, failing: p.look };
}

// The three numbers on top, each with its line.
export function stats(p: SourcesPage): { label: string; value: string; sub: string }[] {
  return [
    {
      label: "Cost this month",
      value: dollars(p.spent),
      sub: `of ${whole(p.budget)} · about ${whole(p.on_course)} by month's end`,
    },
    { label: "Healthy", value: `${p.healthy} of ${p.read}`, sub: `${p.failing} failing · ${p.empty} empty` },
    { label: "Suggested", value: String(p.suggested), sub: "to add or remove" },
  ];
}

// What a row's Health says: its health while it is read, with its days
// of probation left beside it, and where it is in its life when it is
// not read, suggested, retired or paused, in the muted colour of a
// source not collected. A paid source the app suggests removing says why
// in the colour of a warning.
export function standing(r: SourceRow): { tone: "" | "warn" | "err" | "off"; words: string } {
  const tone = { good: "", warn: "warn", bad: "err", new: "off", wait: "warn" } as const;
  if (r.costly) return { tone: "warn", words: r.life };
  if (r.state === "suggested" || r.state === "retired" || r.state === "paused") return { tone: "off", words: r.life || r.state };
  if (r.state === "probation" && r.life) return { tone: tone[r.health], words: `${r.says} · ${r.life}` };
  return { tone: tone[r.health], words: r.says };
}

// The act a row offers on the source's life, in the words of its button:
// Add takes a suggested source in, Pause and Resume stop and start one,
// Bring back puts a retired one on probation.
export type LifeAct = "accept" | "pause" | "resume" | "bring back";
export function lifeAct(r: SourceRow): { act: LifeAct; label: string; title: string } | null {
  switch (r.state) {
    case "suggested":
      return { act: "accept", label: "Add", title: "Read it from the next collection, on probation for 20 briefs" };
    case "paused":
      return { act: "resume", label: "Resume", title: "Read it again from the next collection" };
    case "retired":
      return { act: "bring back", label: "Bring back", title: "Read it again, on probation for 20 briefs" };
    case "active":
    case "probation":
      return { act: "pause", label: "Pause", title: "Leave it out of collections until you resume it" };
  }
  return null;
}

// What a row that left its tab by an act says in its place, the way a
// removed row says Removed, with Undo.
export function actSaid(act: LifeAct): string {
  return { accept: "Added, on probation for 20 briefs", pause: "Paused", resume: "Resumed", "bring back": "Brought back, on probation for 20 briefs" }[act];
}
