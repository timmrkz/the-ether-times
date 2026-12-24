import { describe, expect, test } from "vitest";
import type { OpenQuestions, OpenWeek } from "./api";
import { cards, daysOf, weeksShown } from "./openquestions";

const week = (from: string, to: string, searched: number, answered = 0, drafted = 0): OpenWeek => ({ from, to, searched, answered, drafted, micros: searched * 7_000 });
const quiet = week("2026-12-03", "2026-12-09", 0);
const before = week("2026-12-10", "2026-12-16", 40, 10, 5);
const last = week("2026-12-17", "2026-12-23", 55, 28, 20);
const open = (weeks: OpenWeek[], few = 0): OpenQuestions => ({ weeks, spent: 1_160_000, budget: 3_000_000, few });

describe("the open questions on Searches", () => {
  test("say the last seven days, and what the month spent of its share", () => {
    const o = open([quiet, before, last]);
    const shown = weeksShown(o);
    expect(cards(o, shown, 1).map((c) => [c.label, c.value, c.sub])).toEqual([
      ["Questions answered", "28 of 55", "last 7 days"],
      ["Reached a draft", "20", "last 7 days"],
      ["Cost of the searches", "$0.39", "$1.16 of $3 this month"],
      ["Cost of an answer", "1.4 cents", "last 7 days"],
    ]);
    expect(cards(o, shown, 1)[1].shares).toEqual([0.25, 1]);
  });

  test("say a week picked by its days", () => {
    const o = open([quiet, before, last], 2);
    expect(daysOf(before)).toBe("10 Dec to 16 Dec");
    expect(cards(o, weeksShown(o), 0).map((c) => [c.value, c.sub, c.warn])).toEqual([
      ["10 of 40", "10 Dec to 16 Dec", false],
      ["5", "10 Dec to 16 Dec", false],
      ["$0.28", "10 Dec to 16 Dec", false],
      ["2.8 cents", "10 Dec to 16 Dec", false],
    ]);
  });

  test("warn on the first card alone while few are answered", () => {
    const o = open([last], 2);
    expect(cards(o, weeksShown(o), 0).map((c) => c.warn)).toEqual([true, false, false, false]);
    expect(cards(o, weeksShown(o), 0)[0].sub).toBe("Few were, so 2 a day are searched");
  });

  test("have no bar for the weeks before the first search, and none before any", () => {
    expect(weeksShown(open([quiet, quiet, before, quiet, last]))).toEqual([before, quiet, last]);
    expect(weeksShown(open([quiet, quiet]))).toEqual([]);
  });

  test("cost nothing to say for a week without an answer", () => {
    const none = week("2026-12-17", "2026-12-23", 9);
    const o = open([none]);
    expect(cards(o, weeksShown(o), 0)[3]).toMatchObject({ value: "—", shares: [0] });
  });
});
