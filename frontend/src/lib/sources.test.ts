import { describe, expect, test } from "vitest";

import type { SourceRow, SourcesPage } from "./api";
import { counts, dollars, lastCollected, shown, stats } from "./sources";

const row = (r: Partial<SourceRow>): SourceRow => ({
  id: 1,
  name: "@example",
  kind: "X",
  address: "@example",
  state: "active",
  health: "good",
  says: "OK",
  why: "",
  look: false,
  replies: null,
  checked: null,
  items: 0,
  in_briefs: 0,
  cost: 0,
  page: "",
  note: "",
  ...r,
});

describe("Sources", () => {
  test("says money in dollars and cents, and nothing for a free source", () => {
    expect(dollars(13_400_000)).toBe("$13.40");
    expect(dollars(5_000)).toBe("$0.01");
    expect(dollars(0)).toBe("$0.00");
    expect(dollars(-1)).toBe("—");
  });

  test("says when a source was collected, by the time today and the day before", () => {
    const now = new Date(2026, 11, 10, 15, 0);
    expect(lastCollected(new Date(2026, 11, 10, 6, 30).toISOString(), now)).toBe("06:30");
    expect(lastCollected(new Date(2026, 11, 8, 6, 30).toISOString(), now)).toBe("8 Dec");
    expect(lastCollected(null, now)).toBe("—");
  });

  // Failing lists the rows Go marks for a look, Suggested the suggested
  // ones, and the field narrows any tab to the sources whose name, kind
  // or address holds what was typed. The tabs count what Go counted.
  test("shows the rows of a tab that hold what was typed", () => {
    const rows = [
      row({ id: 1, name: "@a" }),
      row({ id: 2, name: "ethresear.ch", kind: "Forum", address: "https://ethresear.ch", health: "bad", look: true }),
      row({ id: 3, name: "EF blog", kind: "Feed", health: "warn", look: true }),
      row({ id: 4, name: "@s", state: "suggested", health: "warn" }),
    ];
    const ids = (rs: SourceRow[]) => rs.map((r) => r.id);
    expect(ids(shown(rows, "all", ""))).toEqual([1, 2, 3, 4]);
    expect(ids(shown(rows, "failing", ""))).toEqual([2, 3]);
    expect(ids(shown(rows, "suggested", ""))).toEqual([4]);
    expect(ids(shown(rows, "all", " FORUM "))).toEqual([2]);
    expect(ids(shown(rows, "failing", "blog"))).toEqual([3]);
    const page = { spent: 0, budget: 0, on_course: 0, read: 3, healthy: 1, failing: 1, empty: 1, look: 2, suggested: 1, sources: rows };
    expect(counts(page)).toEqual({ all: 4, suggested: 1, failing: 2 });
  });

  test("says the three numbers on top as the mockup does", () => {
    const page: SourcesPage = {
      spent: 13_400_000,
      budget: 50_000_000,
      on_course: 46_300_000,
      read: 2,
      healthy: 1,
      failing: 1,
      empty: 0,
      look: 1,
      suggested: 0,
      sources: [row({}), row({ health: "bad" }), row({ state: "suggested" })],
    };
    expect(stats(page)).toEqual([
      { label: "Cost this month", value: "$13.40", sub: "of $50 · about $46 by month's end" },
      { label: "Healthy", value: "1 of 2", sub: "1 failing · 0 empty" },
      { label: "Suggested", value: "0", sub: "to accept or dismiss" },
    ]);
  });
});
