import { beforeEach, expect, it, vi } from "vitest";
import type { Connectable, LightTold } from "./api";

const asked = vi.hoisted(() => [] as { key: string; done: (t: unknown) => void; fail: (e: unknown) => void }[]);
const stops = vi.hoisted(() => ({ n: 0 }));
vi.mock("./api", async (real) => ({
  ...(await real<typeof import("./api")>()),
  api: { storyLight: (brief: string, story: string) => new Promise((done, fail) => asked.push({ key: `${brief}/${story}`, done, fail })), lightStories: async () => [of("2026-12-09", "new")], stopLight: async () => void stops.n++ },
}));
import { storyLight } from "./storylight.svelte";

const of = (brief: string, story: string) => ({ brief, story, headline: story, blurb: "" }) as Connectable;
const told = (headline: string) => ({ headline }) as LightTold;

beforeEach(() => void ((asked.length = 0), (stops.n = 0)));

it("shows the story picked last, whichever answer comes first", async () => {
  const one = storyLight.pick(of("2026-12-08", "one"));
  const two = storyLight.pick(of("2026-12-08", "two"));
  asked[1].done(told("two"));
  await two;
  asked[0].fail(new Error("ended, another was picked"));
  await one;
  expect(storyLight.told?.headline).toBe("two");
  expect(storyLight.why).toBe("");
});

it("asks for a story once, but for one of the newest brief, which may still change", async () => {
  storyLight.all = [of("2026-12-09", "new"), of("2026-12-08", "old")];
  for (const s of storyLight.all) {
    const first = storyLight.pick(s);
    asked.at(-1)!.done(told(s.story));
    await first;
  }
  asked.length = 0;
  void storyLight.pick(storyLight.all[1]);
  expect(asked).toEqual([]);
  expect(storyLight.told?.headline).toBe("old");
  void storyLight.pick(storyLight.all[0]);
  expect(asked.map((a) => a.key)).toEqual(["2026-12-09/new"]);
});

it("starts nothing by itself, and Stop ends the work until Continue", async () => {
  storyLight.picked = storyLight.told = null;
  const close = storyLight.open();
  await storyLight.load();
  expect([storyLight.picked, asked.length]).toEqual([null, 0]);
  const first = storyLight.pick(of("2026-12-09", "new"));
  storyLight.stop();
  asked[0].fail(new Error("context canceled"));
  await first;
  expect([storyLight.stopped, storyLight.working, storyLight.why, stops.n]).toEqual([true, false, "", 1]);
  const again = storyLight.again();
  expect(storyLight.working).toBe(true);
  asked[1].done(told("new"));
  await again;
  close();
  expect([(storyLight.told as LightTold | null)?.headline, stops.n]).toEqual(["new", 2]);
});

it("lets go of the memory once the work ends with the page closed", async () => {
  const close = storyLight.open();
  const going = storyLight.pick(of("2026-12-09", "new"));
  close();
  expect(stops.n).toBe(0);
  asked[0].done(told("new"));
  await going;
  expect(stops.n).toBe(1);
});
