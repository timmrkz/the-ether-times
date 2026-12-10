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

// A source that needs a look: it failed, it is quiet for too long, or it
// waits for a key or a budget.
const needsLook = (r: SourceRow) => r.health === "bad" || r.health === "warn" || r.health === "wait";

// The rows of a tab whose name, kind or address holds what was typed.
export function shown(rows: SourceRow[], tab: Tab, typed: string): SourceRow[] {
  const q = typed.trim().toLowerCase();
  return rows.filter(
    (r) =>
      (tab === "all" || (tab === "suggested" ? r.state === "suggested" : r.state !== "suggested" && needsLook(r))) &&
      (!q || r.name.toLowerCase().includes(q) || r.kind.toLowerCase().includes(q) || r.address.toLowerCase().includes(q)),
  );
}

// How many rows each tab has, as its count says.
export function counts(rows: SourceRow[]): Record<Tab, number> {
  return {
    all: rows.length,
    suggested: rows.filter((r) => r.state === "suggested").length,
    failing: rows.filter((r) => r.state !== "suggested" && needsLook(r)).length,
  };
}

// The three numbers on top, each with its line.
export function stats(p: SourcesPage): { label: string; value: string; sub: string }[] {
  const read = p.sources.filter((r) => r.state !== "suggested").length;
  return [
    {
      label: "Cost this month",
      value: dollars(p.spent),
      sub: `of ${whole(p.budget)} · on course for ${whole(p.on_course)}`,
    },
    { label: "Healthy", value: `${p.healthy} of ${read}`, sub: `${p.failing} failing · ${p.empty} empty` },
    { label: "Suggested", value: String(p.suggested), sub: "to accept or dismiss" },
  ];
}
