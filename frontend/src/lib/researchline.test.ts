import { describe, expect, test } from "vitest";
import type { StoryRow, Today } from "./api";
import { lineSaid, readyIn, type InLine } from "./researchline";

const now = Date.parse("2026-12-28T12:00:00Z");
const running = (id: string, seconds: number): InLine => ({ id, place: 0, since: now - seconds * 1000 });
const waiting = (id: string, place: number): InLine => ({ id, place, since: 0 });
const day = (brief: string[], queued: string[], left: string[]): Today => {
  const rows = (ids: string[]) => ids.map((id) => ({ id }) as StoryRow);
  return { brief: "b", in_brief: rows(brief), queued: rows(queued), left_out: rows(left) } as Today;
};

describe("when the stories in the line of research are ready", () => {
  const seconds = (line: InLine[], room = 2) => Object.fromEntries(readyIn(line, 240, room, now));

  test("one that runs takes what is left of the usual time", () => {
    expect(seconds([running("a", 100)])).toEqual({ a: 140 });
  });

  test("one that runs over its time still takes a little", () => {
    expect(seconds([running("a", 900)])).toEqual({ a: 36 });
  });

  test("one just pressed, whose turn nobody told yet, takes the whole of it", () => {
    expect(seconds([{ id: "a", place: 0, since: 0 }])).toEqual({ a: 240 });
  });

  // The next goes where a turn is free first, whatever order the window
  // heard of them in.
  test("those that wait take the turns as they come free, in their order", () => {
    expect(seconds([waiting("third", 3), waiting("first", 1), running("a", 40), waiting("second", 2), running("b", 200)])).toEqual({ a: 200, b: 40, first: 280, second: 440, third: 520 });
  });

  test("with one at a time they wait for each other", () => {
    expect(seconds([running("a", 0), waiting("b", 1), waiting("c", 2)], 1)).toEqual({ a: 240, b: 480, c: 720 });
  });
});

describe("what the tabs say of the line of research", () => {
  const line = [running("a", 120), running("q", 0), waiting("b", 1), waiting("c", 2)];
  const none = { count: 0, left: "" };

  test("each tab counts its own stories, those that run too, and says when its last is ready", () => {
    expect(lineSaid(day(["a", "b", "c"], ["q"], ["r"]), line, 240, 2, now)).toEqual({ brief: { count: 3, left: "8 min" }, queued: { count: 1, left: "4 min" }, "left out": none });
  });

  test("with too few researches to go by it counts and says no time", () => {
    expect(lineSaid(day(["a", "b"], [], []), line, 0, 2, now).brief).toEqual({ count: 2, left: "" });
  });

  test("the last minute is never none", () => {
    expect(lineSaid(day(["a"], [], []), [running("a", 9000)], 60, 2, now).brief.left).toBe("1 min");
  });

  test("an earlier brief and a line with nothing in it say nothing", () => {
    const all = { brief: none, queued: none, "left out": none };
    expect(lineSaid({ ...day(["a"], [], []), earlier: true }, line, 240, 2, now)).toEqual(all);
    expect(lineSaid(day(["a"], [], []), [], 240, 2, now)).toEqual(all);
    expect(lineSaid(null, line, 240, 2, now)).toEqual(all);
  });
});
