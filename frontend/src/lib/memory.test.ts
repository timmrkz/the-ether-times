import { describe, expect, test } from "vitest";

import type { Memory, MemorySaid } from "./api";
import { growView, knows, lastSaid, NO, nothing, pressedGrow, proofSaid, share, ways, YES } from "./memory";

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
  left: 3,
  all: 3,
  running: false,
  growing: false,
  stopping: false,
  waiting: false,
  seconds: 6,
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
    expect(nothing({ ...fresh, running: true, growing: true }).head).toBe("Nothing to answer right now");
    expect(nothing({ ...fresh, read: false }).head).toBe("The app reads your briefs");
  });

  test("says what it knows and who made its links", () => {
    expect(knows(fresh)).toMatch(/^It knows no storyline yet\./);
    expect(knows({ ...fresh, lines: 1, stories: 2, own: 1, new: 1, yours: 0 })).toBe("It knows 1 storyline of 2 stories. It made 1 link itself, 1 of them new to Today, and 0 came from you.");
  });

  test("Grow says how long it takes, how far it is and what is left, and is no button with nothing to read", () => {
    const at = (of: Partial<Memory>) => {
      const { button, press, status, fraction } = growView({ ...fresh, ...of });
      return { button, press, status, fraction };
    };
    expect(at({})).toEqual({ button: "Grow", press: "start", status: "3 to read, about 6 s, costs nothing", fraction: -1 });
    const going = pressedGrow({ ...fresh, left: 2, seconds: 4 }, "start");
    expect(at(going)).toEqual({ button: "Growing", press: "stop", status: "1 of 3 stories, 0 links, about 4 s left", fraction: 1 / 3 });
    expect(at({ ...going, waiting: true }).status).toBe("1 of 3 stories, 0 links, waiting behind research");
    expect(at(pressedGrow(going, "stop"))).toEqual({ button: "Stopping", press: "", status: "Stopping", fraction: 1 / 3 });
    expect(at({ left: 2, seconds: 4 }).button).toBe("Continue");
    expect(at({ left: 0, own: 2, new: 1 })).toEqual({ button: "Grow", press: "", status: "Done, 3 stories read, 2 links made, 1 new to Today", fraction: -1 });
    expect(at({ error: "the server is gone" }).status).toBe("Could not start");
    expect(at({ error: "the server is gone", left: 2 }).status).toBe("Stopped at 1 of 3 stories");
    expect(growView({ ...fresh, error: "the server is gone" }).info).toBe("the server is gone");
    expect(at({ read: false, left: 0, all: 0 })).toEqual({ button: "Grow", press: "", status: "", fraction: -1 });
    expect(at({ running: true }).press).toBe("");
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
