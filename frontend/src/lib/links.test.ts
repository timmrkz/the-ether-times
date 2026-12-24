import { describe, expect, it } from "vitest";

// Every link the app opens goes through the Go side, OpenSource, OpenItem
// or OpenLink, which opens it in the Chrome profile chosen in Settings.
// So the interface neither links out by itself nor opens a window: a
// link that did would open wherever the Mac opens links instead.
const files = import.meta.glob(["../**/*.svelte", "../**/*.ts", "!../**/*.test.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

describe("links", () => {
  it("open only through the Go side", () => {
    const anchor = /<a\s[^>]*href/;
    const out = Object.entries(files)
      .filter(([, text]) => anchor.test(text) || text.includes("window.open(") || text.includes("Browser.OpenURL"))
      .map(([file]) => file);
    expect(out).toEqual([]);
  });
});
