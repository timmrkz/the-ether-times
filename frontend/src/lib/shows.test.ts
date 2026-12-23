import { expect, test, vi } from "vitest";

const lines = vi.hoisted(() => [] as string[]);
vi.mock("./said", () => ({ said: (text: string, how: { level: string }) => lines.push(`${how.level} ${text}`) }));

import { shows } from "./shows";

test("what the app shows is a line each time it changes, and never again while it stays", () => {
  shows("tab", "brief");
  shows("story", "3fa");
  shows("tab", "brief");
  shows("tab", "queued");
  shows("tab", "brief");
  expect(lines).toEqual(["info shows: tab brief", "info shows: story 3fa", "info shows: tab queued", "info shows: tab brief"]);
});
