import { beforeEach, expect, test, vi } from "vitest";

const lines = vi.hoisted(() => [] as string[]);
vi.mock("./said", () => ({ said: (text: string) => lines.push(text) }));

import { Sorting } from "./sorting.svelte";
import type { Column } from "./table";

beforeEach(() => vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} }));

test("a table sorted by a click on a head says so in the log, by the column", () => {
  const name: Column<string> = { key: "name", label: "Name", share: 50, words: (r) => r };
  const sorting = new Sorting("tags", { key: "name", down: false });
  sorting.by(name, sorting.on([name]));
  sorting.by(name, sorting.on([name]));
  expect(lines).toEqual(["shows: tags sorted by name, down", "shows: tags sorted by name, up"]);
});
