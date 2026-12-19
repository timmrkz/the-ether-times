import { beforeEach, describe, expect, test, vi } from "vitest";

import type { StoryRow, Today } from "./api";

// The reads of the email that reach the Go side.
const reads = vi.hoisted(() => ({ n: 0 }));
vi.mock("./api", () => ({
  api: {
    preview: () => {
      reads.n++;
      return new Promise(() => {});
    },
  },
  errorText: (e: unknown) => String(e),
  onPreview: () => () => {},
  onResearch: () => () => {},
  onDrafting: () => () => {},
  onToday: () => () => {},
}));

import { preview } from "./preview.svelte";
import { today } from "./today.svelte";

const row = (id: string, group: StoryRow["group"], over: Partial<StoryRow> = {}): StoryRow => ({ id, group, headline: id, section: "", find: id, ...over }) as unknown as StoryRow;
const told = (over: Partial<Today> = {}): Today =>
  ({ brief: "b", in_brief: [row("a", "brief")], queued: [row("q", "queued")], left_out: [row("r", "left out")], view: 0, ...over }) as unknown as Today;

describe("the preview as Today is told again", () => {
  beforeEach(() => {
    today.previewing = true;
    preview.heard(told());
    reads.n = 0;
  });

  // Issue 225: every story judged or drafted read the email again, and
  // its frame jumped to the top.
  test("a story judged outside the brief leaves the email as it was", () => {
    preview.heard(told({ left_out: [row("r", "left out", { section: "Protocol" })] }));
    preview.heard(told({ left_out: [row("r", "left out", { section: "Protocol" })], queued: [row("q", "queued", { drafted: true })] }));
    expect(reads.n).toBe(0);
  });

  test("a story of the brief drafted, or the brief sent, reads the email again", () => {
    preview.heard(told({ in_brief: [row("a", "brief", { drafted: true, find: "a drafted" })] }));
    expect(reads.n).toBe(1);
    preview.heard(told({ in_brief: [row("a", "brief", { drafted: true, find: "a drafted" })], went: "b" }));
    expect(reads.n).toBe(2);
  });

  test("with the story open in place of the email nothing is read, and the email is read once shown", () => {
    today.previewing = false;
    preview.heard(told({ in_brief: [row("a", "brief", { drafted: true })] }));
    expect(reads.n).toBe(0);
  });
});
