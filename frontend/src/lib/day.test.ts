import { describe, expect, it } from "vitest";
import { briefDate, dayOf } from "./day";

describe("the day a brief goes out", () => {
  it("is the date in Berlin, written out", () => {
    expect(briefDate(new Date("2026-12-08T12:00:00Z"))).toBe("8 December 2026");
  });

  it("turns over at midnight in Berlin, not in London", () => {
    // 23:30 in London is half past midnight in Berlin.
    expect(briefDate(new Date("2026-12-08T23:30:00Z"))).toBe("9 December 2026");
  });
});

describe("a day of the calendar", () => {
  it("is said the way the head of Today says a date", () => {
    expect(dayOf("2026-12-08")).toBe("8 December 2026");
    expect(dayOf("2026-01-31")).toBe("31 January 2026");
  });

  it("is left as it is when it is no day", () => {
    expect(dayOf("soon")).toBe("soon");
  });
});
