import { describe, expect, test } from "vitest";
import { laps } from "./onward";

// the fill of a model's download flashed at its head once a
// second, and the user asked that progress never be seen going back.
describe("a fill of work in hand", () => {
  test("keeps its fill while the share holds or grows", () => {
    const lap = laps();
    expect([0, 0.03, 0.0301, 0.0301, 0.5, 1].map(lap)).toEqual([0, 0, 0, 0, 0, 0]);
  });

  test("gets a new fill when the share falls, never the old one going back", () => {
    const lap = laps();
    expect([0.4, 0.9, 0.1, 0.2, 0.05].map(lap)).toEqual([0, 0, 1, 1, 2]);
  });

  test("starts afresh after a spell with no share", () => {
    const lap = laps();
    expect([0.8, -1, 0.1].map(lap)).toEqual([0, 0, 0]);
  });
});
