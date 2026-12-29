// A run and a page of Performance for the tests, with nothing in them but what a test
// says of them.
import type { PerformancePage, TimedRunRow } from "./api";

export const aRun = (more: Partial<TimedRunRow>): TimedRunRow => ({
  key: "a/1", name: more.kind ?? "collect", kind: more.name ?? "collect", began: 0, ms: more.took ?? 1000, took: more.ms ?? 1000, end: "done", build: "", story: "",
  sources: 0, found: 0, judged: 0, pages: 0, turns: 0, again: 0, again_ms: 0, held: 0, held_ms: 0, behind: "", updated: false, before: false, far: false, why: [], stuck: false, parts: [], ...more,
});

export const aPage = (more: Partial<PerformancePage>): PerformancePage => ({
  runs: [], kinds: [], measures: [], asks: [], work: [], behind: [], starts: [], builds: { build: "", parts: [], changes: [] }, sources: { 1: "Lido", 2: "Aave" }, stories: {}, lost: [], ...more,
});
