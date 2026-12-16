import { beforeEach, describe, expect, test, vi } from "vitest";

import type { StoryRow, Today } from "./api";

// The merges that reach the Go side, keep and gone.
const merged = vi.hoisted(() => [] as string[][]);
vi.mock("./api", () => ({
  api: {
    merge: (keep: string, gone: string) => {
      merged.push([keep, gone]);
      return Promise.reject(new Error("only counted"));
    },
  },
  errorText: (e: unknown) => String(e),
  onPreview: () => () => {},
  onResearch: () => () => {},
  onToday: () => () => {},
}));

import { today } from "./today.svelte";

const row = (id: string, group: StoryRow["group"]): StoryRow => ({ id, group, headline: id, section: "Protocol", sources: [] }) as unknown as StoryRow;

const brief = (over: Partial<Today>): Today =>
  ({
    brief: "b",
    in_brief: [row("a", "brief")],
    queued: [row("q", "queued")],
    left_out: [row("r", "left out")],
    went: "",
    earlier: false,
    ...over,
  }) as unknown as Today;

describe("merge", () => {
  beforeEach(() => {
    merged.length = 0;
  });

  // Tim, 15 December 2026: a brief that went out still merges the stories
  // it did not send. The window held the merge back as read only.
  test("a sent brief merges the stories it did not send, and only those", async () => {
    today.now = brief({ went: "b", queued: [{ ...row("q", "queued"), unsent: true }], left_out: [{ ...row("r", "left out"), unsent: true }] });
    await today.merge("q", "r");
    await today.merge("a", "r");
    await today.merge("q", "a");
    expect(merged).toEqual([["q", "r"]]);
  });

  test("an earlier brief merges nothing", async () => {
    today.now = brief({ earlier: true });
    await today.merge("q", "r");
    expect(merged).toEqual([]);
  });
});
