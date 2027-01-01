import { describe, expect, it } from "vitest";
import type { LightPicture } from "./api";
import { at, bright, question, reaches, skin, stands, stepped, times, travels, when } from "./light";

const picture: LightPicture = {
  words: [
    { word: "client", x: 0, y: 0, own: true },
    { word: "archive", x: 0.1, y: 0 },
    { word: "third", x: 1, y: 1 },
    { word: "disk", x: 0.2, y: 0 },
  ],
  ties: [],
  bubbles: [],
  glow: [
    [80, 60, 50, 0],
    [40, 0, 0, 100],
  ],
  ways: [
    [],
    [
      { a: 0, b: 1, light: 90, held: true },
      { a: 1, b: 3, light: 40, held: true },
      { a: 1, b: 2, light: 5 },
    ],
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

  it("stands on every step exactly where it arrives, however long the story", () => {
    for (let k = 0; k <= 40; k++) expect(at(when(k), 40)).toEqual({ step: k, gone: 0 });
  });

  it("goes one step on or back at a press, and never waits out what stands", () => {
    // On, from a step that stands, the light leaves at once.
    const on = stepped(when(1), 3, 1);
    expect(at(on.from, 3)).toEqual({ step: 1, gone: 0 });
    expect(at(on.from + 0.1, 3).gone).toBeGreaterThan(0);
    expect(at(on.to, 3)).toEqual({ step: 2, gone: 0 });
    // Back, the same way the other way round.
    const back = stepped(when(2), 3, -1);
    expect(back).toEqual({ from: on.to, to: on.from });
    // On its way it ends what is under way, or turns round.
    const between = when(1) + stands + travels / 2;
    expect(stepped(between, 3, 1)).toEqual({ from: between, to: when(2) });
    expect(at(stepped(between, 3, -1).to, 3)).toEqual({ step: 1, gone: 0 });
    // Neither end goes further.
    expect(stepped(when(3), 3, 1).to).toBe(when(3));
    expect(stepped(0, 3, -1).to).toBe(0);
  });

  it("goes on from a word once it came there, and ends where a connection doesn't hold", () => {
    expect(times(picture.ways[1])).toEqual([
      [0, 0.5],
      [0.5, 1],
      [0.5, 1],
    ]);
    const [whole, , lost] = picture.ways[1].map(reaches);
    expect(whole).toBe(1);
    expect(lost).toBeLessThan(0.5);
    expect(times([])).toEqual([]);
  });

  it("lights a word as the light comes to it and lets the one before fade", () => {
    expect(bright(picture, 0, 0, 3)).toBe(0);
    expect(bright(picture, 0, 0.8, 3)).toBe(0);
    expect(bright(picture, 0, 1, 3)).toBeCloseTo(1);
    expect(bright(picture, 0, 1, 0)).toBeCloseTo(0.4);
    expect(bright(picture, 1, 0, 0)).toBeCloseTo(0.4);
  });
});

it("asks in words what a word is to the one it is of", () => {
  expect(question("nsubj", "pays")).toBe("Who or what pays?");
  expect(question("nummod", "$")).toBe("How much?");
  expect(question("nummod", "wallets")).toBe("How many wallets?");
  expect(question("obl in", "pays")).toBe("Pays in what?");
  expect(question("nmod:poss", "contract")).toBe("Whose contract?");
  expect(question("which", "cftc")).toBe("What else is known of cftc?");
  expect(question("is", "metis")).toBe("What is metis?");
  expect(question("compound", "million")).toBe("How many million?");
  expect(question("compound", "contract")).toBe("Which contract?");
});

it("the skin of a bubble leaves room round every word in it, one line of words too", () => {
  for (const of of [
    [[0, 0], [10, 0], [20, 0]],
    [[0, 0], [40, 10], [15, 30], [18, 12]],
  ] as [number, number][][]) {
    const around = skin(of, 8);
    for (const [x, y] of of) {
      // Every edge has the place on the same side.
      const sides = around.map((a, i) => {
        const b = around[(i + 1) % around.length];
        return (b[0] - a[0]) * (y - a[1]) - (b[1] - a[1]) * (x - a[0]);
      });
      expect(sides.every((s) => s > 0)).toBe(true);
    }
  }
});
