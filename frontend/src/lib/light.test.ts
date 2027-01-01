import { describe, expect, it } from "vitest";
import type { LightPicture } from "./api";
import { at, bright, paths, stands, travels, when } from "./light";

const picture: LightPicture = {
  words: [
    { word: "client", x: 0, y: 0, own: true },
    { word: "archive", x: 0.1, y: 0 },
    { word: "third", x: 1, y: 1 },
    { word: "disk", x: 0.2, y: 0 },
  ],
  ties: [],
  glow: [
    [80, 60, 50, 0],
    [40, 0, 0, 100],
  ],
};

describe("the light going through a space", () => {
  it("stands on the lens, goes to each step and ends on the last", () => {
    expect(at(0, 2)).toEqual({ step: 0, gone: 0 });
    expect(at(stands, 2)).toEqual({ step: 0, gone: 0 });
    expect(at(stands + travels / 2, 2).gone).toBeCloseTo(0.5);
    expect(at(when(1), 2)).toEqual({ step: 1, gone: 0 });
    expect(at(when(2) + 60, 2)).toEqual({ step: 2, gone: 0 });
    expect(at(0, 0)).toEqual({ step: 0, gone: 0 });
  });

  it("goes to a word told next from the two nearest it lay on", () => {
    expect(paths(picture, 0)).toEqual([
      [1, 3],
      [0, 3],
    ]);
    // The last step leads nowhere.
    expect(paths(picture, 1)).toEqual([]);
  });

  it("lights a word as the light arrives and lets the one before fade", () => {
    expect(bright(picture, 0, 0, 3)).toBe(0);
    expect(bright(picture, 0, 0.4, 3)).toBe(0);
    expect(bright(picture, 0, 1, 3)).toBeCloseTo(1);
    expect(bright(picture, 0, 1, 0)).toBeCloseTo(0.4);
    expect(bright(picture, 1, 0, 0)).toBeCloseTo(0.4);
  });
});
