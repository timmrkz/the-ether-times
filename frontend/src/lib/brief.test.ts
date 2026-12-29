import { describe, expect, test } from "vitest";

import type { DraftCard, Finding, Preview, PreviewThread } from "./api";
// The cases Go's internal/review reads too, so both count and name alike.
import shared from "../../../internal/review/testdata/typed.json";
import { cardNames, cashtagsHold, joined, numberedCard, place, spans, without, sentences, slots, taken, failedStories, failing, live, meter, out, paneChecks, places, placeWords, publishWords, seconds, sendWords, shareOut, socialWords, stepWords, testWords, threadState, toCheck, wentWords } from "./brief";

const card = (n: number, picked = false, at = n, edited = false): DraftCard => ({ n, at, edited, headline: `h${n}`, blurb: "b", seconds: 5, picked, asked: "", unstated: [], was: null });

describe("the brief", () => {
  // The bar over the list says the reading time against the cap, and
  // the bar under it fills no further than the cap.
  test("says its reading time against the cap", () => {
    expect(meter(31, 90)).toEqual({ words: "31 s of 90 s", fill: 31 / 90, over: false });
    expect(meter(120, 90)).toEqual({ words: "120 s of 90 s", fill: 1, over: true });
    expect(meter(0, 0).fill).toBe(0);
  });

  test.each(shared.seconds)("$headline and $blurb take $seconds s, as Go counts", (c) => {
    expect(seconds(c.headline, c.blurb)).toBe(c.seconds);
  });

  // Tim's own wording is Yours, and the model's drafts count from 1,
  // whatever their place among every draft of the story. His words in
  // a draft's card keep its number for the drafts after it, and that
  // card switched back to the model's words is the Original.
  test("names the cards", () => {
    expect(cardNames([card(-1, true), card(4), card(5)])).toEqual(["Yours", "Draft 1", "Draft 2"]);
    expect(cardNames([card(0), card(1, true)])).toEqual(["Draft 1", "Draft 2"]);
    expect(cardNames([card(-1, true, 0, true), card(1)])).toEqual(["Yours", "Draft 2"]);
    expect(cardNames([card(0, true, 0, true), card(1)])).toEqual(["Original", "Draft 2"]);
  });

  // A number key picks the card its name numbers, Draft 2 for 2, and
  // where Tim typed into a draft, the card at its place, Yours or
  // Original. His words on a card of their own have no number.
  test("a number key picks the card of its number", () => {
    const own = [card(-1, true), card(4), card(5)];
    expect(numberedCard(own, 1)).toBe(own[1]);
    expect(numberedCard(own, 2)).toBe(own[2]);
    expect(numberedCard(own, 3)).toBeNull();
    const typedIn = [card(0), card(-1, true, 1, true), card(2)];
    expect(numberedCard(typedIn, 2)).toBe(typedIn[1]);
    expect(numberedCard(typedIn, 3)).toBe(typedIn[2]);
    expect(numberedCard([], 1)).toBeNull();
  });

  // The card typed into stays the one being edited, by the draft it
  // stands for, while Go turns it into Tim's own wording.
  test("keeps typing in the card it started in", () => {
    const cards = [card(-1, true, -1), card(0), card(1)];
    expect(live(cards, 1)).toBe(1);
    expect(live(cards, null)).toBe(-1);
    expect(live([card(0), card(-1, true, 1, true)], 1)).toBe(1);
    expect(live([card(0), card(1)], 7)).toBeNull();
  });

  // Publish says how far the brief went, and a brief on its way is
  // never offered again.
  test("says how far publishing went", () => {
    expect(publishWords("", "", false)).toBe("Publish");
    expect(publishWords("draft", "", false)).toBe("Publish");
    expect(publishWords("draft", "", true)).toBe("Sending");
    // Ghost has the email, and posts are still to come.
    expect(publishWords("sent", "https://x", true)).toBe("Sending");
    expect(publishWords("scheduled", "", false)).toBe("Scheduled");
    expect(publishWords("sent", "https://x", false)).toBe("Sent");
    expect(publishWords("sending", "https://x", false, true)).toBe("Stopped");
    expect(out("draft", "")).toBe(false);
    expect(out("", "https://x")).toBe(true);
    expect(stepWords("")).toBe("Not sent");
  });

  // A brief copied for Substack is never out, since only Substack
  // knows whether it went, and the box names the places switched on.
  test("names the places and keeps a copied brief open", () => {
    expect(placeWords({ ghost: true, substack: false })).toBe("Ghost");
    expect(placeWords({ ghost: true, substack: true })).toBe("Ghost and Substack");
    expect(placeWords({ ghost: false, substack: true })).toBe("Substack");
    expect(placeWords({ ghost: true, substack: false, x: true })).toBe("Ghost and X");
    expect(placeWords({ ghost: true, substack: true, x: true })).toBe("Ghost, Substack and X");
    expect(placeWords({ ghost: true, substack: false, x: true, farcaster: true })).toBe("Ghost, X and Farcaster");
    expect(socialWords({ ghost: true, substack: false, x: true, farcaster: true })).toBe("X and Farcaster");
    expect(socialWords({ ghost: true, substack: false, farcaster: true })).toBe("Farcaster");
    expect(socialWords({ ghost: true, substack: true })).toBe("");
    expect(stepWords("email copied")).toBe("Email copied");
    expect(out("email copied", "")).toBe(false);
    expect(publishWords("sent", "https://theethertimes.substack.com/p/one", false)).toBe("Sent");
  });

  // The send time in the Mac's own time, as a person says it.
  test("says when it goes out", () => {
    const now = new Date(2026, 11, 11, 10, 0);
    expect(sendWords(new Date(2026, 11, 11, 13, 0).toISOString(), now)).toBe("today at 13:00");
    expect(sendWords(new Date(2026, 11, 12, 13, 0).toISOString(), now)).toBe("tomorrow at 13:00");
    expect(sendWords(new Date(2026, 11, 14, 13, 0).toISOString(), now)).toBe("Monday 14 December at 13:00");
    expect(sendWords("0001-01-01T00:00:00Z", now)).toBe("");
    expect(wentWords("sent", new Date(2026, 11, 11, 9, 48).toISOString(), now)).toBe("Sent today at 09:48");
    // The head of the preview and Publish's title say the whole date,
    // since Publish itself says only Sent.
    expect(wentWords("sent", new Date(2026, 11, 10, 19, 48).toISOString(), now)).toBe("Sent Thursday 10 December at 19:48");
    expect(wentWords("scheduled", new Date(2026, 11, 14, 13, 0).toISOString(), now)).toBe("Scheduled Monday 14 December at 13:00");
    expect(wentWords("sent", undefined, now)).toBe("Sent");
  });

  // A test that never came said "Test sent", on 25 and 26 December 2026.
  test("says which address a test went to and never more of it than is known", () => {
    const test = { at: new Date(2026, 11, 26, 21, 50).toISOString(), to: "editor@example.org" };
    expect(testWords({ ...test, status: "underway" })).toBe("Test of 21:50 on its way to editor@example.org");
    expect(testWords({ ...test, status: "delivered" })).toBe("Test of 21:50 delivered to editor@example.org");
    expect(testWords({ ...test, status: "refused" })).toBe("Test of 21:50 refused by editor@example.org");
    expect(testWords({ ...test, status: "unheard" })).toBe("Test of 21:50 went out, nothing heard from editor@example.org");
  });

  test("tells the checks that failed from those still running", () => {
    const p = {
      findings: [
        { kind: "links", says: "a link answers 404" },
        { kind: "links", says: "", waiting: true },
      ],
    } as Preview;
    const f = failing(p);
    expect(f.failed.map((x) => x.says)).toEqual(["a link answers 404"]);
    expect(f.waiting.map((x) => x.kind)).toEqual(["links"]);
    expect(failing(null)).toEqual({ failed: [], waiting: [] });
  });

  test("lists the checks that failed one line for each story, the brief's own first", () => {
    const failed = [
      { kind: "links", story: "a", headline: "Fork date set", says: "@client: it answers 404 Not Found" },
      { kind: "length", story: "a", headline: "Fork date set", says: "52 words" },
      { kind: "links", story: "a", headline: "Fork date set", says: "https://a.example/y answers 500" },
      { kind: "drafts", story: "b", headline: "Rollups cut fees", says: "" },
      { kind: "length", says: "9 stories, Settings asks for 4 to 8" },
      { kind: "length", says: "130 seconds to read, Settings allows 90" },
    ] as Finding[];
    expect(failedStories(failed)).toEqual([
      { headline: "The brief", wrong: "9 stories, Settings asks for 4 to 8" },
      { headline: "The brief", wrong: "130 seconds to read, Settings allows 90" },
      {
        headline: "Fork date set",
        wrong: "A link does not work, Length",
      },
      { headline: "Rollups cut fees", wrong: "No wording yet" },
    ]);
    expect(failedStories([])).toEqual([]);
  });

  // A story of Tim's own is told only what can go wrong with it, a link
  // that does not work, not that it has no wording or source yet.
  test("a story of your own is not told it has no wording or source yet", () => {
    const checks: Finding[] = [
      { kind: "drafts", story: "own-1", says: "" },
      { kind: "credits", story: "own-1", says: "" },
      { kind: "links", story: "own-1", says: "https://example.org: 404" },
    ];
    expect(paneChecks(checks, true).map((f) => f.kind)).toEqual(["links"]);
    expect(paneChecks(checks, false).map((f) => f.kind)).toEqual(["credits", "links"]);
  });

  // The cards show the cashtags too many in red, so the pane says nothing
  // more, and Publish waits, but for a brief whose email was copied.
  test("cashtags too many hold Publish and are no line of the pane", () => {
    const over = { kind: "cashtags", story: "a", headline: "Funds are back", says: "2, X takes 1 a post" } as Finding;
    expect(paneChecks([over], false)).toEqual([]);
    expect(cashtagsHold({ step: "", findings: [over] as Finding[] } as Preview)).toBe(true);
    expect(cashtagsHold({ step: "email copied", findings: [over] as Finding[] } as Preview)).toBe(false);
    expect(cashtagsHold({ step: "", findings: [{ kind: "length", says: "" }] as Finding[] } as Preview)).toBe(false);
    expect(cashtagsHold(null)).toBe(false);
  });

  // No story's pane says it has no wording yet, the cards waiting for
  // its drafts do, nor that a check is still running, which flashed
  // under the cards as the main source changed.
  test("a pane is told only what was found wrong", () => {
    const checks: Finding[] = [
      { kind: "drafts", story: "a", says: "" },
      { kind: "links", story: "a", says: "Not checked yet", waiting: true },
      { kind: "links", story: "a", says: "example.org: 404" },
    ];
    expect(paneChecks(checks, false)).toEqual([checks[2]]);
  });

  // Each story that fails says what is wrong with it on one line, its
  // checks together.
  test("says each story's failed checks on one line", () => {
    const failed = [
      { kind: "credits", story: "a", headline: "Aztec releases app building skill", says: "" },
      { kind: "drafts", story: "a", headline: "Aztec releases app building skill", says: "" },
      { kind: "drafts", story: "b", headline: "Fork date set", says: "" },
    ] as Finding[];
    expect(failedStories(failed)).toEqual([
      { headline: "Aztec releases app building skill", wrong: "No source to link, No wording yet" },
      { headline: "Fork date set", wrong: "No wording yet" },
    ]);
  });
});

// The thread on X says nothing while every post is out, counts its
// posts while it posts, and says where it stopped, or that it was never
// posted, a brief scheduled, once it is not posting.
describe("the brief's thread", () => {
  const thread = (posted: number, total: number, more: Partial<PreviewThread> = {}): PreviewThread => ({
    network: "X",
    posts: Array.from({ length: total }, (_, i) => ({ line: `post ${i}`, posted: i < posted })),
    failed: "",
    posting: false,
    link: "",
    ...more,
  });

  test("all out says nothing", () => {
    expect(threadState([thread(9, 9)])).toBeNull();
    expect(threadState([])).toBeNull();
    expect(threadState(undefined)).toBeNull();
  });

  test("posting counts the post at work", () => {
    expect(threadState([thread(3, 9, { posting: true })])).toMatchObject({ words: "Posting on X, 4 of 9", posting: true, stopped: false, posted: 3, total: 9 });
  });

  test("Post the rest pressed says posting in the same frame", () => {
    expect(threadState([thread(3, 9, { failed: "X says no" })], true)).toMatchObject({ words: "Posting on X, 4 of 9", posting: true });
  });

  test("a thread that stopped says where", () => {
    expect(threadState([thread(3, 9, { failed: "X says no" })])).toMatchObject({ words: "X stopped at 4 of 9", stopped: true });
    // Cut off with no reason kept, the app quit mid-thread.
    expect(threadState([thread(3, 9)])).toMatchObject({ words: "X stopped at 4 of 9", stopped: true });
  });

  test("a thread never posted waits for Post the rest", () => {
    expect(threadState([thread(0, 9)])).toMatchObject({ words: "Not on X yet", stopped: false, posting: false });
  });

  // With X and Farcaster both on, each thread left says how it stands,
  // so Farcaster stopping is never hidden behind X, and the rule counts
  // every post left.
  test("every network left says how it stands", () => {
    const cast = (posted: number, more: Partial<PreviewThread> = {}) => ({ ...thread(posted, 9, more), network: "Farcaster" });
    const both = threadState([thread(3, 9, { failed: "X says no" }), cast(0, { failed: "Neynar says no" })]);
    expect(both).toMatchObject({ words: "X stopped at 4 of 9 · Farcaster stopped at 1 of 9", stopped: true, posted: 3, total: 18 });
    expect(both?.each.map((e) => e.thread.failed)).toEqual(["X says no", "Neynar says no"]);
    expect(threadState([thread(9, 9), cast(0)])).toMatchObject({ words: "Not on Farcaster yet", network: "Farcaster", stopped: false });
  });

  // The rule on Publish fills with what is out, the email one step and each
  // post one, and is never full while a post is still to come.
  test("how much of a brief on its way is out", () => {
    const on = (step: Preview["step"], threads: PreviewThread[], no_email = false) => shareOut({ step, threads, no_email } as Preview);
    expect(on("sending", [])).toBe(-1);
    expect(shareOut(null)).toBe(-1);
    expect(on("sending", [thread(0, 9)])).toBe(0);
    expect(on("sent", [thread(4, 9)])).toBe(0.5);
    expect(on("sending", [thread(9, 9)])).toBe(0.9);
    expect(on("sent", [thread(9, 9), { ...thread(4, 5), network: "Farcaster" }])).toBeCloseTo(14 / 15);
    expect(on("sent", [thread(4, 8)], true)).toBe(0.5);
  });

  // What the box before a send warned of is counted beside Publish, so it
  // is seen before the press, and is no news once the brief went out.
  test("what there is to look at before the brief goes out", () => {
    const at = (step: Preview["step"], substack: boolean, findings: unknown[]) => ({ step, link: "", places: { ghost: true, substack, x: true, farcaster: false }, findings }) as unknown as Preview;
    const length = { kind: "length", story: "", says: "6 stories, and Settings asks for 8 to 12", waiting: false };
    const runs = { kind: "links", story: "a", headline: "One", says: "", waiting: true };
    expect(toCheck(at("", false, [length, runs]))).toEqual([{ headline: "The brief", wrong: "6 stories, and Settings asks for 8 to 12" }]);
    expect(toCheck(at("draft", true, []))).toEqual([{ headline: "Ghost and Substack", wrong: "Both email, so a reader on both lists gets it twice" }]);
    expect(toCheck(at("sending", true, [length]))).toEqual([]);
    expect(toCheck(null)).toEqual([]);
  });

  // Once the brief is out, the panel under the time it went out lists
  // every place it has a page: its own, then each thread whose first
  // post is out, as Tim asked on 19 December 2026. Nothing before.
  test("the places the brief went out to, each with its page", () => {
    const sent = (more: Partial<Preview>) => ({ step: "sent", link: "", threads: [], ...more }) as unknown as Preview;
    const x = thread(9, 9, { link: "https://x.com/i/status/7" });
    const cast = { ...thread(3, 9, { link: "https://explorer.neynar.com/0xabc" }), network: "Farcaster" };
    expect(places(sent({ link: "https://www.the-ether-times.com/posts/12", threads: [x, cast, thread(0, 9)] }))).toEqual([
      { words: "The brief on the web", site: "the-ether-times.com", network: "" },
      { words: "Its thread on X", site: "x.com", network: "X" },
      { words: "Its thread on Farcaster", site: "explorer.neynar.com", network: "Farcaster" },
    ]);
    // On X alone, with no page of its own.
    expect(places(sent({ threads: [x] })).map((p) => p.network)).toEqual(["X"]);
    expect(places(sent({ step: "", threads: [x] }))).toEqual([]);
    // On Ghost and on Substack, a row each, and none before Ghost sent it.
    const both = { link: "https://www.the-ether-times.com/posts/12", substack: "https://theethertimes.substack.com/p/one" };
    expect(places(sent({ ...both, threads: [x] })).map((p) => `${p.words}, ${p.site}, ${p.network}`)).toEqual([
      "The brief on the web, the-ether-times.com, ",
      "The brief on Substack, theethertimes.substack.com, Substack",
      "Its thread on X, x.com, X",
    ]);
    expect(places(sent({ ...both, step: "email copied", link: "" }))).toEqual([]);
    expect(places(null)).toEqual([]);
  });
});

describe("sentences of a draft", () => {
  // Each sentence keeps the space after it, so the pieces put together
  // are the blurb as it was, and a sentence ends only where the next
  // one starts.
  test("cut a blurb into its sentences and nothing else", () => {
    const cases: [string, string[]][] = [
      ["One. Two? Three!", ["One. ", "Two? ", "Three!"]],
      ["Aave lost $1.5B in a week. Its rate rose to 12.26 %.", ["Aave lost $1.5B in a week. ", "Its rate rose to 12.26 %."]],
      ["The U.S. Treasury and Circle Inc. agreed on Dec. 3. Then it shipped.", ["The U.S. Treasury and Circle Inc. agreed on Dec. 3. ", "Then it shipped."]],
      ["He said “it works.” Then it broke.", ["He said “it works.” ", "Then it broke."]],
      ["Vitalik B. Buterin wrote it, e.g. here. 40 % agreed.", ["Vitalik B. Buterin wrote it, e.g. here. ", "40 % agreed."]],
      ["A line typed\nand the next. lower case is one too.", ["A line typed\n", "and the next. ", "lower case is one too."]],
      // A full stop typed in place of a semicolon, report of 26 December
      // 2026, and what a small word goes on after.
      ["It drained $85.6 million in corporate money. this exploit is 26% of its Q3 EBITDA.", ["It drained $85.6 million in corporate money. ", "this exploit is 26% of its Q3 EBITDA."]],
      ["Is it safe? nobody knows! not yet.", ["Is it safe? ", "nobody knows! ", "not yet."]],
      ["“Is it safe?” he asked. It fell at 5 p.m. on Friday… and the U.S. regulator, Inc. and etc. and so on (approx. half) agreed.", ["“Is it safe?” he asked. ", "It fell at 5 p.m. on Friday… and the U.S. regulator, Inc. and etc. and so on (approx. half) agreed."]],
      ["It fell at 5 p.m. The rest held, Lido etc. Then it ended.", ["It fell at 5 p.m. ", "The rest held, Lido etc. ", "Then it ended."]],
      ["Ends with a stop.\nnew line starts low", ["Ends with a stop.\n", "new line starts low"]],
      ["Sen. Warren and Rep. Emmer wrote No. 4, approx. 30 pages. Approx. half agreed.", ["Sen. Warren and Rep. Emmer wrote No. 4, approx. 30 pages. ", "Approx. half agreed."]],
      ["Lido grew. stETH rose. zkSync and ePBS too. @vitalik said so… Then it ended.", ["Lido grew. ", "stETH rose. ", "zkSync and ePBS too. ", "@vitalik said so… ", "Then it ended."]],
      ["No stop at the end", ["No stop at the end"]],
      ["", []],
    ];
    for (const [text, want] of cases) {
      expect(sentences(text)).toEqual(want);
      expect(sentences(text).join("")).toBe(text);
    }
  });

  // A sentence taken goes at the end of the picked card's blurb, one
  // space after it, and the draft it came from shows it taken however
  // the spaces run.
  test("join the picked blurb and know what it holds", () => {
    expect(joined("First one. ", " Second one. ")).toBe("First one. Second one.");
    expect(joined("  ", "Alone.")).toBe("Alone.");
    expect(taken("First one.\nSecond  one.", "Second one. ")).toBe(true);
    expect(taken("First one.", "Second one.")).toBe(false);
    expect(taken("First one.", "  ")).toBe(false);
  });

  // A sentence goes before any sentence of the blurb or after the last,
  // where the hand lets go of it, with one space round it, and a line
  // typed stays a line.
  test("go between the sentences of a blurb", () => {
    const blurb = "One. Two.\nThree. ";
    expect(slots(blurb)).toEqual([0, 5, 10, 16]);
    expect(slots("")).toEqual([0]);
    expect(place(blurb, 0, " New. ")).toEqual({ text: "New. One. Two.\nThree.", start: 0 });
    expect(place(blurb, 5, "New.")).toEqual({ text: "One. New. Two.\nThree.", start: 5 });
    expect(place(blurb, 10, "New.")).toEqual({ text: "One. Two.\nNew. Three.", start: 10 });
    expect(place(blurb, 16, "New.")).toEqual({ text: "One. Two.\nThree. New.", start: 17 });
    expect(place("", 0, "New.")).toEqual({ text: "New.", start: 0 });
    for (const at of slots(blurb)) {
      const { text, start } = place(blurb, at, "New.");
      expect(text.slice(start, start + 4)).toBe("New.");
      expect(sentences(text).map((s) => s.trim())).toContain("New.");
    }
  });

  // A sentence the blurb holds already moves to where it is let go of,
  // and let go of where it stands, it stays.
  test("move a sentence the blurb holds", () => {
    const blurb = "One. Two. Three.";
    expect(place(blurb, 0, "Three.")).toEqual({ text: "Three. One. Two.", start: 0 });
    expect(place(blurb, 16, "One.")).toEqual({ text: "Two. Three. One.", start: 12 });
    expect(place(blurb, 5, "Two.").text).toBe(blurb);
    expect(place(blurb, 10, "Two.").text).toBe(blurb);
    expect(place("One. Two.\nThree.", 0, "Two.").text).toBe("Two. One.\nThree.");
  });

  // A sentence of the card written in, dragged out of the card, leaves
  // it with one space between the sentences left, and a line kept.
  test("remove a sentence the blurb holds", () => {
    expect(without("One. Two. Three.", "Two.")).toBe("One. Three.");
    expect(without("One. Two. Three.", " One. ")).toBe("Two. Three.");
    expect(without("One. Two. Three.", "Three.")).toBe("One. Two.");
    expect(without("One. Two.\nThree.", "Two.")).toBe("One.\nThree.");
    expect(without("One.", "One.")).toBe("");
    expect(without("One. Two.", "Four.")).toBe("One. Two.");
    expect(without("One. Two.", " ")).toBe("One. Two.");
  });

  // The sentence held is cut where it was held, though its words stand
  // earlier too, at the end of another sentence or as one of their own,
  // and where they no longer stand there, where they stand first.
  test("cut the sentence where it was held", () => {
    const blurb = "Staked ETH rose 4%. Fees fell. ETH rose 4%.";
    const held = spans(blurb).at(-1)!;
    expect(held).toEqual({ words: "ETH rose 4%.", start: 31, end: 43 });
    expect(without(blurb, held.words, held.start)).toBe("Staked ETH rose 4%. Fees fell.");
    expect(place(blurb, 0, held.words, held.start).text).toBe("ETH rose 4%. Staked ETH rose 4%. Fees fell.");
    expect(without("One. One. Two.", "One.", 5)).toBe("One. Two.");
    expect(without("One. Two. One.", "One.", 10)).toBe("One. Two.");
    expect(without("One. Two.", "Two.", 2)).toBe("One.");
    // A sentence of another draft whose words end one of the blurb's is
    // put in, not cut out of it, and found again however its spaces run.
    expect(place("Staked ETH rose 4%. Fees fell.", 0, "ETH rose 4%.").text).toBe("ETH rose 4%. Staked ETH rose 4%. Fees fell.");
    expect(without("One.  Two  words. Three.", "Two words.")).toBe("One.  Three.");
    expect(spans(" One.  Two.\n\nThree. ")).toEqual([
      { words: "One.", start: 1, end: 5 },
      { words: "Two.", start: 7, end: 11 },
      { words: "Three.", start: 13, end: 19 },
    ]);
  });
});
