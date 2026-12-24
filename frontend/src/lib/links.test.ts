import { describe, expect, it } from "vitest";
import { linksGone, linksNone, linksSay } from "./links";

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

// Since macOS 27 the app may be refused the browsers' profiles. The row in
// Settings then never says that the profile, or the browser, is gone.
describe("where links open", () => {
  const chrome = [{ app: "Google Chrome", profiles: [{ folder: "Profile 1", name: "Work" }] }];
  const at = { app: "Google Chrome", folder: "Profile 1" };
  const none = { app: "", folder: "" };
  it.each([
    ["the profile chosen", { ...at, known: true, refused: false, browsers: chrome }, "Google Chrome · Work", "Choose a profile", false],
    ["the profile gone", { ...at, folder: "Profile 9", known: false, refused: false, browsers: chrome }, "The profile chosen is gone. Choose another", "Choose a profile", true],
    ["chosen, then refused", { ...at, known: false, refused: true, browsers: [] }, "Google Chrome, in the profile chosen before", "Chosen before", false],
    ["none chosen, refused", { ...none, known: false, refused: true, browsers: [] }, "Links open where the Mac opens them", "Not allowed by macOS", false],
    ["no browser", { ...none, known: false, refused: false, browsers: [] }, "No Chrome, Brave, Edge, Vivaldi or Chromium on this Mac", "No browser profiles", false],
  ])("%s", (_, w, says, holds, gone) => {
    expect([linksSay(w), linksNone(w), linksGone(w)]).toEqual([says, holds, gone]);
  });
});
