import { beforeEach, expect, test, vi } from "vitest";

const calls = vi.hoisted(() => [] as { asked: number; loaded: number; seen: number; painted: number; today: number; frame: number }[]);
vi.mock("./api", () => ({ api: { opened: (at: (typeof calls)[number]) => (calls.push(at), Promise.resolve()) } }));

beforeEach(() => {
  calls.length = 0;
  vi.resetModules();
});

// A page whose clock and frames move only as the test moves them.
async function aPage() {
  let ms = 0;
  let paints: { startTime: number }[] = [];
  const page = { visibilityState: "hidden", addEventListener: (_: string, fn: () => void) => (looks = fn) };
  let looks = () => {};
  const frames: (() => void)[] = [];
  let load = () => {};
  vi.stubGlobal("window", { addEventListener: (_: string, fn: () => void) => (load = fn) });
  vi.stubGlobal("document", page);
  vi.stubGlobal("performance", { timeOrigin: 1000, now: () => ms, getEntriesByName: () => paints });
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) => frames.push(fn));
  const { opened } = await import("./opening");
  return { opened, at: (to: number) => (ms = to), loads: () => load(), comesUp: () => ((page.visibilityState = "visible"), looks()), paints: () => (paints = [{ startTime: ms }]), draws: () => frames.splice(0).forEach((fn) => fn()) };
}

test("the page says once when it was asked for, loaded, seen, first painted, held Today and was given a frame", async () => {
  const page = await aPage();
  page.at(200);
  page.loads();
  page.at(210);
  page.comesUp();
  page.at(230);
  page.paints();
  page.comesUp();
  page.at(240);
  page.opened();
  page.at(300);
  page.opened();
  expect(calls).toEqual([]);
  page.at(1900);
  page.draws();
  page.opened();
  page.draws();
  expect(calls).toEqual([{ asked: 1000, loaded: 1200, seen: 1210, painted: 1230, today: 1240, frame: 2900 }]);
});

test("stories that are there before the page is loaded whole are taken for its end", async () => {
  const page = await aPage();
  page.at(90);
  page.opened();
  page.at(100);
  page.draws();
  expect(calls).toEqual([{ asked: 1000, loaded: 1090, seen: 0, painted: 0, today: 1090, frame: 1100 }]);
});
