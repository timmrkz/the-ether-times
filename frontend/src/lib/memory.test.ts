import { describe, expect, test } from "vitest";

import type { Memory, MemorySaid } from "./api";
import { knows, lastSaid, NO, nothing, proofSaid, share, ways, YES } from "./memory";

const none = { right: 0, found: 0, let_in: 0 };
const fresh: Memory = {
  read: true,
  next: null,
  last: null,
  lines: 0,
  stories: 0,
  own: 0,
  new: 0,
  yours: 0,
  score: { said: 0, yes: 0, taught: none, own: none, today: none, differ: 0, won: 0, verdict: "" },
  running: false,
  error: "",
};

describe("the memory in the Laboratory", () => {
  test("says what an answer did, what the app had guessed, whether the two agree and what led it there", () => {
    const said = (you: number, app: number, of: Partial<MemorySaid> = {}) => lastSaid({ key: "a/b", you, app, by: "", kept_out: "", ...of });
    expect(said(NO, YES)).toEqual({ did: "You said No, so a story more like the later one is kept out.", guessed: "The app had guessed Yes.", same: false });
    expect(said(YES, YES, { by: "The vote" })).toEqual({ did: "You said Yes, so the two are linked.", guessed: "The app had guessed Yes too, by way of “The vote”.", same: true });
    expect(said(YES, NO, { kept_out: "A new name" })).toEqual({
      did: "You said Yes, so the two are linked.",
      guessed: "The app had guessed No, since it is closer to “A new name”, which you kept out.",
      same: false,
    });
  });

  test("says why there is nothing to answer", () => {
    expect(nothing(fresh).head).toBe("Nothing to answer right now");
    expect(nothing({ ...fresh, running: true }).head).toBe("The app reads your briefs");
    expect(nothing({ ...fresh, read: false }).head).toBe("The app reads your briefs");
  });

  test("says what it knows and who made its links", () => {
    expect(knows(fresh)).toMatch(/^It knows no storyline yet\./);
    expect(knows({ ...fresh, lines: 1, stories: 2, own: 1, new: 1, yours: 0 })).toBe("It knows 1 storyline of 2 stories. 1 link came from the pages research read for your stories, 1 of them new to Today, and 0 from you.");
  });

  test("proves nothing before enough answers, and then one way or the other", () => {
    const says = (verdict: string) => proofSaid({ ...fresh, score: { ...fresh.score, differ: 7, won: 5, verdict } });
    expect(says("")).toBe("Not proven yet: what it learned changed the guess on 7 storylines, 5 of them for the better, and it takes 10 at least");
    expect(says("better")).toMatch(/^It learns:/);
    expect(says("worse")).toMatch(/^It gets worse:/);
    expect(says("same")).toMatch(/^It does not learn:/);
  });

  test("puts what the links of the daily work add before what the answers add", () => {
    expect(ways(fresh).map((w) => w.key)).toEqual(["today", "own", "taught"]);
    expect([share(0, 0), share(2, 9)]).toEqual(["—", "2 of 9"]);
  });
});
