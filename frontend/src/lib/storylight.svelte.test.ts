import { beforeEach, expect, it, vi } from "vitest";
import type { Connectable, LightTold } from "./api";

const asked = vi.hoisted(() => [] as { key: string; done: (t: unknown) => void; fail: (e: unknown) => void }[]);
vi.mock("./api", async (real) => ({
  ...(await real<typeof import("./api")>()),
  api: { storyLight: (brief: string, story: string) => new Promise((done, fail) => asked.push({ key: `${brief}/${story}`, done, fail })) },
}));
import { storyLight } from "./storylight.svelte";

const of = (brief: string, story: string) => ({ brief, story, headline: story, blurb: "" }) as Connectable;
const told = (headline: string) => ({ headline }) as LightTold;

beforeEach(() => (asked.length = 0));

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
