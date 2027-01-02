import { afterEach, describe, expect, test, vi } from "vitest";
import type { Work } from "./working";

// What each part hears of a Stop in the panel of the sidebar.
const pressed = vi.hoisted(() => [] as string[]);
const part = vi.hoisted(() => (name: string) => ({ now: null, view: null, press: () => pressed.push(name) }));
vi.mock("./api", () => ({ api: {}, onKeys: vi.fn(), onWorking: vi.fn() }));
vi.mock("./collecting.svelte", () => ({ collecting: part("collect") }));
vi.mock("./finding.svelte", () => ({ finding: part("find") }));
vi.mock("./laboratory.svelte", () => ({ laboratory: part("laboratory") }));
vi.mock("./storylight.svelte", () => ({ storyLight: { stop: () => pressed.push("light") } }));
vi.mock("./downloads.svelte", () => ({ models: { state: null } }));
vi.mock("./preview.svelte", () => ({ preview: { held: null, undo: () => pressed.push("undo") } }));
vi.mock("./updates.svelte", () => ({ updates: { shown: null }, standing: () => ({ mark: "" }) }));
vi.mock("./today.svelte", () => ({
  today: {
    tab: "brief",
    now: { brief: "b", in_brief: [], queued: [{ id: "s1", group: "queued" }], left_out: [] },
    newest: null,
    goTo: (brief: string, id: string) => pressed.push(`${brief} ${id}`),
    askStop: (id: string, work: string) => pressed.push(`ask ${work} ${id}`),
    pressResearch: (id: string) => pressed.push(`research ${id}`),
    show: (id: string) => pressed.push(`show ${id}`),
  },
}));

import { nav } from "./state.svelte";
import { today } from "./today.svelte";
import { working } from "./working.svelte";

const work = (more: Partial<Work>): Work => ({ key: "k", page: "today", says: "", why: "", story: "", began: 0, fraction: -1, waits: 0, left: -1, stop: "", ...more });

afterEach(() => void pressed.splice(0));

describe("a row of the panel", () => {
  test("stops its work the way the work's own button does, and a story's asks first", () => {
    working.stop(work({ stop: "collect" }));
    working.stop(work({ stop: "find" }));
    working.stop(work({ stop: "laboratory" }));
    working.stop(work({ stop: "light" }));
    working.stop(work({ stop: "research", story: "s1" }));
    working.stop(work({ stop: "draft", story: "s2" }));
    working.stop(work({ stop: "line", story: "s3" }));
    working.stop(work({ stop: "publish" }));
    working.stop(work({}));
    expect(pressed).toEqual(["collect", "find", "laboratory", "light", "ask research s1", "ask draft s2", "research s3", "undo"]);
  });

  test("goes to its page, and to its story in the list the story is in", () => {
    working.go(work({ page: "sources" }));
    expect([nav.view.name, ...pressed]).toEqual(["sources"]);
    working.go(work({ story: "s1" }));
    expect([nav.view.name, today.tab, ...pressed]).toEqual(["today", "queued", "show s1"]);
  });

  // A row that only closed the panel looked like one that does something.
  test("leads to another page or to a story there is, and nowhere else", () => {
    nav.go({ name: "today" });
    expect([work({ page: "sources" }), work({ story: "s1" }), work({}), work({ story: "gone" })].map((w) => working.leads(w))).toEqual([true, true, false, false]);
  });

  // Review of pull request 745: with an earlier brief shown, no waiting story
  // had its name or could be opened.
  test("of a story of the newest brief is called and opened from an earlier one", () => {
    today.newest = { brief: "new", in_brief: [{ id: "s9", headline: "Blobs double" }], queued: [], left_out: [] } as unknown as typeof today.newest;
    const w = work({ story: "s9" });
    expect([working.headline(w), working.leads(w)]).toEqual(["Blobs double", true]);
    working.go(w);
    expect(pressed).toEqual(["new s9"]);
    today.newest = null;
  });

  test("of a story this brief does not hold goes to Today alone", () => {
    working.go(work({ story: "gone" }));
    expect([nav.view.name, ...pressed]).toEqual(["today"]);
  });
});
