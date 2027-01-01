// A run and a page of Performance for the tests, with nothing in them but what a test
// says of them.
import type { MemoryModelTimes, PerformancePage, TimedRunRow } from "./api";

export const aRun = (more: Partial<TimedRunRow>): TimedRunRow => ({
  key: "a/1", name: more.kind ?? "collect", kind: more.name ?? "collect", began: 0, ms: more.took ?? 1000, took: more.ms ?? 1000, end: "done", build: "", story: "",
  sources: 0, found: 0, judged: 0, pages: 0, turns: 0, again: 0, again_ms: 0, held: 0, held_ms: 0, behind: "", updated: false, before: false, far: false, why: [], stuck: false, parts: [], ...more,
});

// A memory of words nobody timed yet.
export const untimed: MemoryModelTimes = { texts: 0, words: 0, bytes: 0, telling: 0, changed: 0, poured: 0, pouring: 0, bubbles: 0, gathering: 0, learned: 0, told: 0, wording: 0, read: 0, reading: 0, draft: 0 };

export const aPage = (more: Partial<PerformancePage>): PerformancePage => ({
  runs: [], kinds: [], measures: [], asks: [], work: [], behind: [], starts: [], builds: { build: "", parts: [], changes: [] }, memory_model: untimed, sources: { 1: "Lido", 2: "Aave" }, stories: {}, lost: [], ...more,
});
