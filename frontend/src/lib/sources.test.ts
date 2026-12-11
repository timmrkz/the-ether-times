import { describe, expect, test } from "vitest";

import type { SourceRow, SourcesPage } from "./api";
import { actSaid, counts, dollars, keptSort, lastCollected, lifeAct, nextSort, shown, sorted, standing, startSort, stats } from "./sources";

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
  life: "",
  costly: false,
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
      { label: "Suggested", value: "0", sub: "to add or remove" },
    ]);
  });

  // Suggested lists what the app found and the paid sources it suggests
  // removing, which stay in All as well.
  test("lists the costly sources under Suggested", () => {
    const rows = [row({ id: 1 }), row({ id: 2, costly: true, life: "Costs $3.20 this month, in no brief in 30 days" }), row({ id: 3, state: "suggested" })];
    expect(shown(rows, "suggested", "").map((r) => r.id)).toEqual([2, 3]);
    expect(shown(rows, "all", "").map((r) => r.id)).toEqual([1, 2, 3]);
  });

  // Health says a source's health alone, and Paused or Retired for one
  // the app does not read. Where it is in its life, why it was
  // suggested and why it might go are only in the title.
  test("says where a source stands", () => {
    expect(standing(row({ health: "bad", says: "Failed 1 of last 4" }))).toEqual({ tone: "err", words: "Failed 1 of last 4", title: "" });
    expect(standing(row({ state: "probation", says: "OK", life: "On probation, 12 briefs left" }))).toEqual({ tone: "", words: "OK", title: "On probation, 12 briefs left" });
    expect(standing(row({ state: "suggested", health: "new", says: "Not collected yet", why: "", life: "Linked from 2 stories in briefs" }))).toEqual({
      tone: "off",
      words: "Not collected yet",
      title: "Linked from 2 stories in briefs",
    });
    expect(standing(row({ state: "retired", life: "Retired. In none of its 20 briefs on probation" })).words).toBe("Retired");
    expect(standing(row({ state: "paused", life: "Paused", health: "bad", says: "Failed 3 of last 10" }))).toEqual({ tone: "off", words: "Paused", title: "" });
    expect(standing(row({ costly: true, says: "OK", life: "Costs $3.20 this month, in no brief in 30 days" }))).toEqual({
      tone: "",
      words: "OK",
      title: "Costs $3.20 this month, in no brief in 30 days",
    });
  });

  // Each state offers the one act that moves it on, and Add and Bring
  // back say what they did in the row's place.
  test("offers the act that moves a source on", () => {
    expect(lifeAct(row({ state: "suggested" }))?.label).toBe("Add");
    expect(lifeAct(row({ state: "active" }))?.label).toBe("Pause");
    expect(lifeAct(row({ state: "probation" }))?.label).toBe("Pause");
    expect(lifeAct(row({ state: "paused" }))?.label).toBe("Resume");
    expect(lifeAct(row({ state: "retired" }))?.label).toBe("Bring back");
    expect(lifeAct(row({ state: "removed" }))).toBeNull();
    expect(actSaid("accept")).toBe("Added, on probation for 20 briefs");
  });

  // A column head sorts as Finder's do: words from A, numbers and times
  // from the most, a second click turns it round, and ties keep their
  // names in order.
  test("sorts by a column, ties by name", () => {
    const rs = [
      row({ id: 1, name: "ethresear.ch", kind: "Forum", items: 7, cost: -1, health: "good" }),
      row({ id: 2, name: "@avsa", kind: "X", items: 6, cost: 40000, health: "good" }),
      row({ id: 3, name: "@dannyryan", kind: "X", items: 0, cost: 10000, health: "bad" }),
      row({ id: 4, name: "blog.ethereum.org", kind: "Feed", items: 0, cost: -1, health: "warn" }),
      row({ id: 5, name: "source 10", kind: "Feed", items: 0, cost: -1, health: "good" }),
      row({ id: 6, name: "source 9", kind: "Feed", items: 0, cost: -1, health: "good" }),
    ];
    const names = (s: Parameters<typeof sorted>[1]) => sorted(rs, s).map((r) => r.name);
    expect(names(startSort)).toEqual(["@avsa", "blog.ethereum.org", "@dannyryan", "ethresear.ch", "source 9", "source 10"]);
    expect(names(nextSort(startSort, "name"))).toEqual(["source 10", "source 9", "ethresear.ch", "@dannyryan", "blog.ethereum.org", "@avsa"]);
    const items = nextSort(startSort, "items");
    expect(items).toEqual({ key: "items", down: true });
    expect(names(items)).toEqual(["ethresear.ch", "@avsa", "blog.ethereum.org", "@dannyryan", "source 9", "source 10"]);
    expect(names(nextSort(startSort, "cost")).slice(0, 2)).toEqual(["@avsa", "@dannyryan"]);
    expect(names(nextSort(startSort, "health")).slice(0, 2)).toEqual(["@dannyryan", "blog.ethereum.org"]);
    expect(nextSort(startSort, "kind")).toEqual({ key: "kind", down: false });
    expect(names(nextSort(startSort, "kind"))).toEqual(["blog.ethereum.org", "source 9", "source 10", "ethresear.ch", "@avsa", "@dannyryan"]);
  });

  test("keeps the sort chosen, and starts from the name", () => {
    expect(keptSort(JSON.stringify({ key: "cost", down: true }))).toEqual({ key: "cost", down: true });
    expect(keptSort(null)).toEqual(startSort);
    expect(keptSort("{\"key\":\"nope\",\"down\":true}")).toEqual(startSort);
    expect(keptSort("not json")).toEqual(startSort);
  });
});
