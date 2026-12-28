import { describe, expect, test } from "vitest";
import type { OpenQuestions, OpenWeek, SearchRow } from "./api";
import { answerOf, cards, columns, daysOf, questionsOf, weekAt } from "./openquestions";
import { sorted } from "./table";

const week = (from: string, to: string, searched: number, answered = 0, drafted = 0): OpenWeek => ({ from, to, searched, answered, drafted, micros: searched * 7_000 });
const quiet = week("2026-12-03", "2026-12-09", 0);
const before = week("2026-12-10", "2026-12-16", 40, 10, 5);
const last = week("2026-12-17", "2026-12-23", 55, 28, 20);
const open = (weeks: OpenWeek[], few = 0): OpenQuestions => ({ weeks, spent: 1_160_000, budget: 3_000_000, few });

describe("the open questions on Searches", () => {
  test("say the last seven days, and what the month spent of its share", () => {
    const o = open([quiet, before, last]);
    expect(cards(o, 2).map((c) => [c.label, c.value, c.sub])).toEqual([
      ["Questions answered", "28 of 55", "last 7 days"],
      ["Reached a draft", "20", "last 7 days"],
      ["Cost of the searches", "$0.39", "$1.16 of $3 this month"],
      ["Cost of an answer", "1.4 cents", "last 7 days"],
    ]);
    // Every bar says its number, as Tim asked on 24 December 2026.
    expect(cards(o, 2).map((c) => c.bars.map((b) => b.says))).toEqual([
      ["", "10", "28"],
      ["", "5", "20"],
      ["", "28¢", "39¢"],
      ["", "2.8¢", "1.4¢"],
    ]);
    expect(cards(o, 2)[1].bars.map((b) => b.share)).toEqual([0, 0.25, 1]);
  });

  test("say a sum of a dollar or more in tenths", () => {
    expect(cards(open([{ ...last, micros: 994_000 }, { ...last, micros: 996_000 }]), 0)[2].bars.map((b) => b.says)).toEqual(["99¢", "$1.0"]);
  });

  test("say a week picked by its days", () => {
    const o = open([quiet, before, last], 2);
    expect(daysOf(before)).toBe("10 Dec to 16 Dec");
    expect(cards(o, 1).map((c) => [c.value, c.sub, c.warn])).toEqual([
      ["10 of 40", "10 Dec to 16 Dec", false],
      ["5", "10 Dec to 16 Dec", false],
      ["$0.28", "10 Dec to 16 Dec", false],
      ["2.8 cents", "10 Dec to 16 Dec", false],
    ]);
  });

  test("warn on the first card alone while few are answered", () => {
    const o = open([last], 2);
    expect(cards(o, 0).map((c) => c.warn)).toEqual([true, false, false, false]);
    expect(cards(o, 0)[0].sub).toBe("Few were, so 2 a day are searched");
  });

  // Hidden until the first search, they looked missing to Tim on 24
  // December 2026.
  test("say when the first search comes before there is one", () => {
    expect(cards(open([quiet, quiet]), 1).map((c) => [c.value, c.sub])).toEqual([
      ["None yet", "Starts with the next research"],
      ["0", "last 7 days"],
      ["$0.00", "$1.16 of $3 this month"],
      ["—", "last 7 days"],
    ]);
  });

  test("cost nothing to say for a week without an answer", () => {
    const none = week("2026-12-17", "2026-12-23", 9);
    const o = open([none]);
    expect(cards(o, 0)[3]).toMatchObject({ value: "—", bars: [{ share: 0, says: "" }] });
  });
});

// Tim saw one of two questions answered on 24 December 2026, and nowhere
// which.
describe("the questions themselves", () => {
  const asked = (key: string, day: string, r: Partial<SearchRow> = {}) =>
    ({ key, way: "gap", words: `What did ${key} cost?`, from: "Bridge drained", day, failed: "", data: false, answered: false, told: false, elsewhere: false, ...r }) as SearchRow;
  const rows = [
    asked("a", "2026-12-23", { answered: true, told: true }),
    asked("b", "2026-12-17", { answered: true }),
    asked("c", "2026-12-16", { data: true }),
    asked("d", "2026-12-10", { failed: "Exa answered 500" }),
    { ...asked("yours", ""), way: "yours" } as SearchRow,
  ];
  const keys = (w: OpenWeek, typed = "") => questionsOf(rows, w, typed).map((r) => r.key);

  test("are those of the week the cards show, and no search for sources", () => {
    expect(keys(last)).toEqual(["a", "b"]);
    expect(keys(before)).toEqual(["c", "d"]);
    expect(keys(quiet)).toEqual([]);
  });

  // The cards count the week shown, so the list and the tab's count are of
  // that one week too.
  test("are those of the last seven days until a week is picked, and again once it is gone", () => {
    const weeks = [quiet, before, last];
    expect([weekAt(weeks, ""), weekAt(weeks, before.from), weekAt(weeks, "2026-10-01")]).toEqual([2, 1, 2]);
  });

  test("are those of every week while something is typed", () => {
    expect(keys(last, "kind:data")).toEqual(["c"]);
    expect(keys(last, "cost")).toEqual(["a", "b", "c", "d"]);
  });

  test("say what became of each", () => {
    expect(rows.slice(0, 4).map(answerOf)).toEqual(["In a draft", "Answered", "Not found", "Failed"]);
    expect(answerOf(asked("e", "2026-12-26", { elsewhere: true }))).toBe("Found elsewhere");
  });

  // Tim could not click Answered to see every answered question, on 28
  // December 2026.
  test("show those of every week a click on an answer asks for", () => {
    expect(keys(last, "answer:answered")).toEqual(["b"]);
    expect(keys(last, 'answer:"in a draft"')).toEqual(["a"]);
    expect(keys(last, 'answer:"not found" kind:data')).toEqual(["c"]);
    expect(keys(last, 'answer:"not found" kind:question')).toEqual([]);
  });

  // Failed and Not found counted as the same, so they stood mixed.
  test("sorted by their answer stand in groups, the best first", () => {
    const more = [asked("z", "2026-12-10"), ...rows.slice(0, 4), asked("e", "2026-12-26", { elsewhere: true }), asked("y", "2026-12-10", { failed: "Exa answered 500" })];
    expect(sorted(more, columns, { key: "answer", down: true }).map(answerOf)).toEqual(["In a draft", "Answered", "Found elsewhere", "Not found", "Not found", "Failed", "Failed"]);
  });
});
