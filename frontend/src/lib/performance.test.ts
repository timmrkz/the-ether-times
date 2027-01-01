// The words of Performance: what a card says, see lib/performance.ts. What a run
// says is in timedruns.test.ts. The numbers are Go's, tested in internal/timings.
import { describe, expect, it } from "vitest";
import type { LanguageModel, Measure } from "./api";
import { beside, besideTheModel, card, change, inSeconds, named, onOverview, partNamed, seconds, shares } from "./performance";
import { untimed } from "./timedmade";

const measure = (more: Partial<Measure>): Measure => ({ key: "judge", unit: "ms", usual: 1000, daily: false, more: true, points: [], ...more });

describe("a time", () => {
  it("is always seconds, with three figures", () => {
    expect([412, 9994, 9996, 99_940, 99_960, 1_045_000].map(seconds)).toEqual(["0.41 s", "9.99 s", "10.0 s", "99.9 s", "100 s", "1,045 s"]);
  });
  it("has the same decimals all down a column", () => {
    expect([412, 1_045_000].map((ms) => inSeconds(ms))).toEqual(["0.41", "1,045.00"]);
  });
});

describe("a card", () => {
  it("says which way a number went, faster where more is better", () => {
    expect(change(measure({}), 1120)).toBe("12 % slower");
    expect(change(measure({ key: "speed", unit: "tokens", usual: 20 }), 22)).toBe("10 % faster");
    expect(change(measure({}), 1001)).toBe("as usual");
    expect(change(measure({ usual: 0 }), 1001)).toBe("");
  });
  it("tells a share apart by its points", () => {
    expect(change(measure({ key: "kept", unit: "percent", usual: 70 }), 64)).toBe("6 points less");
    expect(change(measure({ key: "kept", unit: "percent", usual: 70.2 }), 71)).toBe("1 point more");
  });
  it("shows the last, and the one the pointer is on with when it was", () => {
    const m = measure({ points: [{ run: "a/1", at: Date.UTC(2026, 11, 23, 12), value: 5000, of: 26, far: true }, { run: "a/2", at: Date.UTC(2026, 11, 24, 12), value: 1000, of: 26, far: false }] });
    expect(card(m, -1)).toMatchObject({ value: "1.00 s", sub: "a story, usually 1.00 s", far: false });
    expect(card(m, 0)).toMatchObject({ value: "5.00 s", change: "400 % slower", far: true });
    expect(card(m, 0).sub).toMatch(/^a story, 23 Dec \d\d:00$/);
    expect(card(m, -1).bars.map((b) => [b.run, b.share, b.says])).toEqual([["a/1", 1, "5.0"], ["a/2", 0.2, "1.0"]]);
  });
  it("says why the one shown took longer in the place of what is usual", () => {
    const m = measure({ points: [{ run: "a/1", at: 0, value: 1000, of: 26, far: false }, { run: "a/2", at: 1, value: 5000, of: 26, far: true }] });
    const why = (p: { run: string }) => (p.run === "a/2" ? "Judged 90 stories, usually 26" : "");
    expect(card(m, -1, why).sub).toBe("Judged 90 stories, usually 26");
    expect(card(m, 0, why).sub).toMatch(/^a story, /);
  });
  it("has no numbers over bars too many for them", () => {
    const points = Array.from({ length: 9 }, (_, i) => ({ run: `a/${i}`, at: i, value: 1, of: 1, far: false }));
    expect(card(measure({ points }), -1).bars.every((b) => b.says === "")).toBe(true);
  });
});

describe("what the language model did", () => {
  it("share their time, and one that took none is left out", () => {
    expect(shares([{ name: "the fact check", times: 1, all: 300 }, { name: "", times: 1, all: 100 }, { name: "none", times: 1, all: 0 }], "Nobody")).toEqual([
      { name: "The fact check", ms: 300, times: 1, part: 75, bar: 1 },
      { name: "Nobody", ms: 100, times: 1, part: 25, bar: 1 / 3 },
    ]);
  });
});

it("every tile of Overview is a measure with words", () => {
  expect(onOverview.map(partNamed)).toEqual(["Collect", "Research", "Dictate", "Find after Collect", "Language model", "Open the app"]);
  expect([1, 2].map((n) => beside(n).map(partNamed))).toEqual([
    ["Collect", "Research", "Dictate", "Language model", "Open the app"],
    ["Collect", "Research", "Dictate", "Open the app"],
  ]);
});

it("a run is called what the app calls it on the screen, on every page alike", () => {
  expect(["check the user's words", "find sources", "open the app"].map(named)).toEqual(["Check your words", "Find", "Open the app"]);
});

describe("the memory of words beside the language model", () => {
  const said = (...args: Parameters<typeof besideTheModel>) => Object.fromEntries(besideTheModel(...args).map((r) => [r.name, [r.memory, r.language]]));

  it("holds each thing in the same unit", () => {
    const m = { ...untimed, texts: 6676, words: 48_648, bytes: 27 << 20, telling: 85 << 20, changed: 3, poured: 1_610_888, pouring: 2000, bubbles: 401_499, gathering: 988, told: 522, wording: 1278, read: 7550, reading: 10_000, draft: 9000 };
    const language = { installed: true, onDisk: 14_900_000_000, needs: 17 * 2 ** 30, helperNeeds: 2 ** 30 } as LanguageModel;
    expect(said({ memory_model: m, kinds: [{ key: "research", usual: 237_000 }] as never }, language)).toEqual({
      "On disk": ["No file of its own", "14.9 GB"],
      "Memory it takes": ["27 MB, 85 MB while it tells", "18 GB"],
      "Reads in a second": ["805,444 words", "755 tokens"],
      "Writes one text from it": ["0.52 s by its light, 1.28 s for the language model to word it", "9.00 s a draft"],
      "Takes in what is new": ["3 times", "Never"],
      "Makes its bubbles": ["401,499 in 0.99 s", "Has none"],
      "A story, first page to drafts": ["", "237 s"],
    });
  });
  it("says nothing of what was not timed, and makes no number up", () => {
    for (const [name, [memory, language]] of Object.entries(said({ memory_model: untimed, kinds: [] }))) {
      expect([name, memory]).toEqual([name, ""]);
      expect(["", "Never", "Has none"]).toContain(language);
    }
  });
});

it("a card of words says how many, and its bars in thousands", () => {
  const c = card(measure({ key: "knows", unit: "words", usual: 0, points: [{ run: "a/1", at: 0, value: 48_648, of: 6676, far: false }] }), -1);
  expect([c.value, c.bars[0].says]).toEqual(["48,648", "49k"]);
  expect(c.sub).toMatch(/^in 6,676 texts, /);
});
