import { describe, expect, it } from "vitest";
import { runSaid } from "./working";

// Work the interface was never told of still shows, by the name the
// timings have for it, since the app never works unseen.
describe("a run in words", () => {
  it("says what it is and why", () => {
    expect(runSaid({ name: "find sources" })).toEqual({ says: "Finding sources", why: "Follows every Collect. Reads the sites your stories came from." });
  });
  it("says one nobody gave words by its name", () => {
    expect(runSaid({ name: "learn from the brief" })).toEqual({ says: "Learn from the brief", why: "" });
  });
});
