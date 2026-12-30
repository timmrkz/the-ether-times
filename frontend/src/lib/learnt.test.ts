import { expect, it } from "vitest";
import type { MemoryLearnt } from "./api";
import { briefsOf, learntCards, lessonsSaid, lessonsTile, rightTile } from "./learnt";

const of = (rest: Partial<MemoryLearnt>): MemoryLearnt => ({ kind: "answers", pressed: 0, judged: [], lessons: 0, needs: 30, tried: 0, right: 0, start: 0, used: false, ...rest });
const all = [
  of({ pressed: 9, lessons: 9, judged: [{ brief: "2026-12-28", of: 5, same: 2 }, { brief: "2026-12-29", of: 4, same: 3 }] }),
  of({ kind: "goes on", pressed: 1, lessons: 1, judged: [{ brief: "2026-12-27", of: 1, same: 1 }] }),
  of({ kind: "known before", pressed: 2 }),
];

it("a card counts every brief together, or the one the pointer is on, and all share one row of bars", () => {
  const briefs = briefsOf(all);
  expect(briefs).toEqual(["2026-12-27", "2026-12-28", "2026-12-29"]);
  expect(learntCards(all, briefs, -1).map((c) => [c.label, c.value, c.corner])).toEqual([
    ["Answers", "5 of 9", "9 of 30 lessons"],
    ["Storylines", "1 of 1", "1 of 30 lessons"],
    ["Background", "None", "0 of 30 lessons"],
  ]);
  const last = learntCards(all, briefs, 2);
  expect(last.map((c) => c.value)).toEqual(["3 of 4", "None", "None"]);
  expect(last[0].bars.map((b) => b.says)).toEqual(["", "2/5", "3/4"]);
});

it("presses the app kept no pick of are said, not passed over", () => {
  expect(learntCards(all, briefsOf(all), -1)[2].sub).toBe("2 presses, all from before it kept its picks");
});

it("the tools have a card, though no tab of their own asks of them", () => {
  const [card] = learntCards([of({ kind: "asks", pressed: 3, lessons: 12, judged: [{ brief: "2026-12-29", of: 3, same: 2 }] })], [], -1);
  expect([card.label, card.value, card.corner]).toEqual(["Tools", "2 of 3", "12 of 30 lessons"]);
  expect(card.about).toContain("on Answers, teach which tool to go by");
});

it("the questions stories raise have a card that says how many were worth asking", () => {
  const asked = of({ kind: "worth asking", pressed: 2, lessons: 27, needs: 90, judged: [{ brief: "2026-12-30", of: 27, same: 11 }] });
  const [card] = learntCards([asked], briefsOf([asked]), -1);
  expect([card.label, card.value, card.sub, card.corner]).toEqual(["Questions", "11 of 27", "worth asking", "27 of 90 lessons"]);
  expect(card.bars[0].label).toBe("Questions, brief of 30 Dec: 11 of 27 worth asking");
  expect(learntCards([{ ...asked, judged: [] }], [], -1)[0].sub).toBe("counted once a story raised some");
});

it("marked words have a card, and are counted in no tile of Overview", () => {
  const marks = of({ kind: "marks", pressed: 3, lessons: 3, needs: 5, judged: [{ brief: "2026-12-29", of: 3, same: 1 }] });
  const [card] = learntCards([marks], [], -1);
  expect([card.label, card.value, card.corner]).toEqual(["Marked words", "1 of 3", "3 of 5 lessons"]);
  expect(card.about).toContain("how many the app had marked by itself");
  expect(card.about).toContain("In a trial it took about 160 to do better.");
  expect(rightTile([marks]).value).toBe("None yet");
  expect(lessonsTile([marks]).rows).toEqual([]);
});

it("what was learned says whether it is used, and what it did beside the app without it", () => {
  const used = of({ lessons: 40, tried: 30, right: 27, start: 21, used: true });
  expect(lessonsSaid(used)).toBe("Lessons in use");
  expect(learntCards([used], [], -1)[0].about).toContain("it is right 27 of 30 times with them, and 21 without");
  expect(learntCards([{ ...used, used: false }], [], -1)[0].about).toContain("is not in use");
});

it("the tiles of Overview sum every kind up, and leave out of what the user judged what a tool said and what came of a question", () => {
  const all = [
    of({ kind: "answers", lessons: 37, used: true, judged: [{ brief: "2026-12-28", of: 4, same: 3 }, { brief: "2026-12-29", of: 6, same: 3 }] }),
    of({ kind: "goes on", lessons: 6, judged: [{ brief: "2026-12-29", of: 2, same: 2 }] }),
    of({ kind: "asks", lessons: 40, judged: [{ brief: "2026-12-29", of: 5, same: 1 }] }),
    of({ kind: "worth asking", lessons: 45, needs: 90, judged: [{ brief: "2026-12-29", of: 20, same: 8 }] }),
  ];
  expect(rightTile(all)).toMatchObject({ value: "8 of 12", sub: "of what you judged, 67 %", bars: [{ says: "75", share: 0.75 }, { says: "63" }] });
  expect(lessonsTile(all)).toMatchObject({ value: "1 of 4", rows: [{ label: "Answers", says: "in use", share: 1 }, { label: "Storylines", says: "6 of 30", share: 0.2 }, { label: "Tools", says: "40", share: 1 }, { label: "Questions", says: "45 of 90", share: 0.5 }] });
  expect(rightTile([of({})])).toMatchObject({ value: "None yet", bars: [] });
});
