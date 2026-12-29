import { beforeEach, describe, expect, test, vi } from "vitest";

const go = vi.hoisted(() => ({
  window: ((globalThis as { window?: unknown }).window ??= globalThis),
  asked: [] as string[],
  full: false,
  today: { saves: null as unknown as import("./saves.svelte").Saves, take: () => {} },
}));
vi.mock("./api", () => ({
  api: {
    retitle: async (brief: string, subject: string) => {
      if (go.full) throw new Error("the disk is full");
      go.asked.push(`${brief}: ${subject}`);
    },
    editDone: async (brief: string) => void go.asked.push(`${brief} logged`),
  },
}));
vi.mock("./preview.svelte", () => ({ preview: { load: async () => {}, typed: () => {} } }));
vi.mock("./today.svelte", () => ({ today: go.today }));

import { Saves } from "./saves.svelte";
import { SubjectTyping } from "./subject.svelte";

describe("the subject typed, issue 570", () => {
  let subject: SubjectTyping;
  // The field of the page, as WebKit leaves it once its pane is gone.
  let field: string;
  const type = (brief: string, words: string) => subject.typed(brief, (field = words));
  beforeEach(() => {
    vi.useFakeTimers();
    go.asked.length = 0;
    go.full = false;
    go.today.saves = new Saves({ failed: () => {}, over: () => false, dropped: () => {}, shown: async () => {} });
    subject = new SubjectTyping();
  });

  test("is saved as it was typed when its pane goes at once, not as the field that is gone reads", async () => {
    type("day", "Mine ");
    field = "";
    subject.left();
    await go.today.saves.settled();
    expect(go.asked).toEqual(["day: Mine", "day logged"]);
    expect([field, subject.on]).toEqual(["", false]);
  });

  test("is saved on its own brief when the next one opens under the hand, which is typed into from then on", async () => {
    type("day", "Mine");
    subject.shows("next");
    expect(subject.on).toBe(false);
    subject.typed("next", "Hers");
    subject.left();
    await go.today.saves.settled();
    expect(go.asked).toEqual(["day: Mine", "next: Hers", "next logged"]);
  });

  test("is saved once the hand rests, once, and logged once it is left", async () => {
    type("day", "M");
    type("day", "Mine");
    subject.shows("day");
    vi.advanceTimersByTime(300);
    await go.today.saves.settled();
    expect(go.asked).toEqual(["day: Mine"]);
    expect(subject.on).toBe(true);
    subject.left();
    await go.today.saves.settled();
    expect(go.asked).toEqual(["day: Mine", "day logged"]);
    subject.left();
    await go.today.saves.settled();
    expect(go.asked).toHaveLength(2);
  });

  test("stays when it could not be saved, under its brief", async () => {
    go.full = true;
    type("day", "Mine");
    subject.left();
    await go.today.saves.settled();
    expect([subject.lost("day"), subject.lost("next")]).toEqual(["Mine", null]);
  });
});
