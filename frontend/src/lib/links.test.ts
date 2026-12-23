import { describe, expect, it } from "vitest";
import { ALLOW, linksChosen, linksFoot, linksOptions, linksSay } from "./links";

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

// Settings says where links open from what it keeps, and reads the browsers
// only once the list is opened, c, which macOS 27 may refuse it. It then
// never says that the profile, or the browser, is gone.
describe("where links open", () => {
  const chrome = "Google Chrome";
  const work = { app: chrome, folder: "Profile 1", name: "Work" };
  const none = { app: "", folder: "", name: "" };
  const profiles = [
    { folder: "Default", name: "Personal" },
    { folder: "Profile 1", name: "Work" },
  ];
  const read = { gone: false, refused: [], browsers: [{ app: chrome, profiles }] };
  it.each([
    ["chosen, not read", work, null, "Google Chrome · Work", ["Work"], "Work", "Looking for profiles"],
    ["chosen before names were kept", { ...work, name: "" }, null, "Google Chrome", ["Chosen before"], "Chosen before", "Looking for profiles"],
    ["chosen, read", work, { ...read, where: work }, "Google Chrome · Work", ["Personal", "Work"], "Work", undefined],
    ["chosen, refused", work, { ...read, where: work, refused: [chrome], browsers: [] }, "Google Chrome · Work", ["Work", "Open System Settings"], "Work", undefined],
    ["gone", { ...work, folder: "Profile 9" }, { ...read, where: work, gone: true }, "The profile chosen is gone. Choose another", ["Personal", "Work"], undefined, undefined],
    ["none chosen, refused", none, { ...read, where: none, refused: [chrome, "Vivaldi"], browsers: [] }, "Not chosen yet. Links open where the Mac opens them", ["Open System Settings"], undefined, undefined],
    ["no browser", none, { ...read, where: none, browsers: [] }, "Not chosen yet. Links open where the Mac opens them", [], undefined, "No Chrome, Brave, Edge, Vivaldi or Chromium on this Mac"],
  ])("%s", (_, w, c, says, rows, picked, foot) => {
    const options = linksOptions(w, c);
    expect(linksSay(w, c)).toBe(says);
    expect(options.map((o) => o.label)).toEqual(rows);
    expect(options.find((o) => o.value === linksChosen(w, c))?.label).toBe(picked);
    expect(linksFoot(c)).toBe(foot);
  });

  it("says over the row to System Settings what macOS blocks", () => {
    const over = (refused: string[]) => linksOptions(none, { ...read, where: none, refused, browsers: [] }).at(-1);
    expect(over([chrome])).toEqual({ value: ALLOW, label: "Open System Settings", group: "macOS blocks Google Chrome" });
    expect(over([chrome, "Vivaldi"])?.group).toBe("macOS blocks 2 browsers");
  });
});
