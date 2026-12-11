import { describe, expect, it } from "vitest";
import type { LinksWhere } from "./api";
import { linksChosen, linksOptions, linksSay, whereOf, whereValue } from "./links";

const chrome = { app: "Google Chrome", profiles: [{ folder: "Default", name: "Personal" }, { folder: "Profile 1", name: "Work" }] };
const where = (w: Partial<LinksWhere>): LinksWhere => ({ app: "", folder: "", known: false, browsers: [chrome], ...w });

describe("where links open", () => {
  it("lists every profile under its browser, by the folder the browser knows it by", () => {
    expect(linksOptions(where({}))).toEqual([
      { value: whereValue("Google Chrome", "Default"), label: "Personal", group: "Google Chrome" },
      { value: whereValue("Google Chrome", "Profile 1"), label: "Work", group: "Google Chrome" },
    ]);
    expect(whereOf(whereValue("Google Chrome", "Profile 1"))).toEqual(["Google Chrome", "Profile 1"]);
    expect(whereOf("nonsense")).toBeNull();
    expect(whereOf("[1,2]")).toBeNull();
  });

  it("says the profile chosen while it is there, and that it is gone when it is not", () => {
    const chosen = where({ app: "Google Chrome", folder: "Profile 1", known: true });
    expect(linksSay(chosen)).toBe("Google Chrome · Work");
    expect(linksChosen(chosen)).toBe(whereValue("Google Chrome", "Profile 1"));
    const gone = where({ app: "Google Chrome", folder: "Profile 7" });
    expect(linksSay(gone)).toBe("The profile chosen is gone. Choose another");
    expect(linksChosen(gone)).toBe("");
  });

  it("says nothing is chosen yet, or that there is no browser to choose from", () => {
    expect(linksSay(where({}))).toBe("Not chosen yet. Links open where the Mac opens them");
    expect(linksSay(where({ browsers: [] }))).toBe("No Chrome, Brave, Edge, Vivaldi or Chromium on this Mac");
    expect(linksSay(null)).toBe("");
  });
});
