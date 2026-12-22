import { describe, expect, it } from "vitest";
import { found, readDraft, repeated, together, wordsOf, type Field } from "./facts";

// Four drafts the app wrote on 21 December 2026, as they were.
const PANOPTIC = [
  {
    headline: "Panoptic V2 halts markets after exploit",
    blurb:
      "Panoptic paused its V2 markets and disabled its interface after a $405k exploit. The loss was limited to legacy Pod contracts. This event affects users of the first on-chain, permissionless options protocol. The attacker swapped USDC to ETH and sent the funds to Tornado Cash.",
  },
  {
    headline: "Panoptic V2 markets pause after exploit",
    blurb:
      "An exploit affecting legacy Pod contracts led Panoptic to disable its interface and pause markets. The protocol uses these Pod contracts to manage permissions. The incident involved errors in fee accounting. This event occurred while Panoptic V2 holds $262k in Total Value Locked.",
  },
  {
    headline: "Panoptic V2 exploit hits legacy contracts",
    blurb:
      "Options allow users to trade the price movement of an asset without owning it. Panoptic provides these permissionless contracts onchain. An exploit targeting legacy Pod contracts resulted in a $405k loss. The protocol now has $262k in total value locked in V2.",
  },
  {
    headline: "Incorrect fee accounting causes Panoptic loss",
    blurb:
      "Incorrect fee accounting led to a $405k exploit on Panoptic V2. An attacker exercised ProxyAdmin privileges through Multicall3. This action was possible because the account had delegated its authorization. The incident only impacted the protocol's legacy Pod contracts.",
  },
];

type Draft = { headline: string; blurb: string };

// The words repeated names in each draft with the draft of number picked,
// counted from 0, picked.
const read = (drafts: Draft[]) => together(drafts.map(readDraft));
const grey = (drafts: Draft[], picked = 0) => repeated(read(drafts), picked).map((spans, i) => spans.map(([s, e]) => drafts[i].blurb.slice(s, e)));

// The words found marks in each draft for words selected in one.
function marks(drafts: Draft[], draft: number, words: string, field: Field = "blurb") {
  const start = drafts[draft][field].indexOf(words);
  if (start < 0) throw new Error(`draft ${draft} does not say "${words}"`);
  return found(read(drafts), { draft, field, start, end: start + words.length }).map((at, i) => ({
    headline: at.headline.map(([s, e]) => drafts[i].headline.slice(s, e)),
    blurb: at.blurb.map(([s, e]) => drafts[i].blurb.slice(s, e)),
  }));
}
const blurbs = (...drafts: string[]) => drafts.map((blurb) => ({ headline: "", blurb }));

// What is grey in the drafts not picked.
describe("repeated", () => {
  it("greys what the picked draft says already, and keeps what is new in the same sentence", () => {
    expect(grey(PANOPTIC)).toEqual([
      [],
      ["legacy Pod contracts", "Panoptic to disable its interface and pause markets"],
      ["legacy Pod contracts", "$405k loss"],
      ["$405k exploit on Panoptic V2", "legacy Pod contracts"],
    ]);
  });

  it("follows the draft picked", () => {
    const [first, , , last] = grey(PANOPTIC, 3);
    expect(last).toEqual([]);
    expect(first).toEqual(["$405k exploit", "legacy Pod contracts"]);
  });

  // What is grey is passed over, so nothing new may be in it.
  it("never greys a word or a number the picked draft does not hold", () => {
    PANOPTIC.forEach((mine, picked) => {
      const held = new Set(wordsOf(mine.blurb).map((w) => w.k));
      for (const words of grey(PANOPTIC, picked).flat()) for (const w of wordsOf(words)) expect(held, words).toContain(w.k);
    });
  });

  it.each([
    ["The exploit affected Panoptic V2 users.", "The exploit did not affect Panoptic V2 users.", []],
    ["The exploit did not affect Panoptic V2 users.", "The exploit affected Panoptic V2 users.", []],
    ["ETH rose 5% to $3,400 on Monday.", "ETH fell 5% to $3,400 on Monday.", ["5% to $3,400 on Monday"]],
    ["ETH was up 5% at $3,400.", "ETH was down 5% at $3,400.", ["5% at $3,400"]],
    ["Aave approved the V4 proposal.", "Aave rejected the V4 proposal.", ["V4 proposal"]],
    ["The fork is planned for the first half of 2027.", "The fork is planned for the second half of 2027.", ["fork is planned", "half of 2027"]],
    ["Aave lost $5 million in the exploit.", "Aave lost $9 million in the exploit.", ["Aave lost"]],
  ])("with %j picked, greys in %j only what it repeats", (mine, other, want) => {
    expect(grey(blurbs(mine, other))[1]).toEqual(want);
  });

  it("greys a sentence the picked draft holds word for word, however short", () => {
    expect(grey(blurbs("Fees fell. It is over.", "It is over. Nobody knows why."))[1]).toEqual(["It is over."]);
  });

  it("greys nothing for a word in common, a date in common, or with no draft picked", () => {
    expect(grey(blurbs("Lido raised its cap on December 18.", "Gas doubled on December 18."))[1]).toEqual([]);
    expect(grey(blurbs("Lido raised its cap.", "Lido hired a lawyer."))[1]).toEqual([]);
    expect(grey(PANOPTIC, -1)).toEqual([[], [], [], []]);
  });
});

// What is marked in the other drafts for the words Tim selects.
describe("found", () => {
  it("marks the words selected in every other draft, its headline too, and none in their own", () => {
    expect(marks(PANOPTIC, 0, "legacy Pod contracts")).toEqual([
      { headline: [], blurb: [] },
      { headline: [], blurb: ["legacy Pod contracts", "Pod contracts"] },
      { headline: ["legacy contracts"], blurb: ["legacy Pod contracts"] },
      { headline: [], blurb: ["legacy Pod contracts"] },
    ]);
  });

  it("finds words selected in a headline, and half a word as the whole", () => {
    expect(marks(PANOPTIC, 2, "legacy", "headline")[0].blurb).toEqual(["legacy"]);
    expect(marks(PANOPTIC, 0, "nterfac")[1].blurb).toEqual(["interface"]);
  });

  it("finds a word in its other endings, and a number however it is written", () => {
    expect(marks(blurbs("The bridge was paused.", "It pauses bridges."), 0, "paused")[1].blurb).toEqual(["pauses"]);
    expect(marks(blurbs("It lost $404,500.", "A $405k loss."), 0, "$404,500")[1].blurb).toEqual(["$405k"]);
    expect(marks(blurbs("It minted 3.5 billion tokens.", "The $3.5B is gone, 3.5 of it today."), 0, "3.5 billion")[1].blurb).toEqual(["$3.5B"]);
    expect(marks(blurbs("It fell 22%.", "A fall of 22 per cent, 22 days on."), 0, "22%")[1].blurb).toEqual(["22 per cent"]);
    expect(marks(blurbs("It holds 32,820 ETH.", "The 32k are safe."), 0, "32,820")[1].blurb).toEqual(["32k"]);
  });

  it.each([
    ["fee", "fees"],
    ["L2", "L2s"],
    ["uses", "use"],
    ["needs", "need"],
    ["swap", "swapped"],
    ["proposes", "proposal"],
  ])("finds %s and %s for each other", (a, b) => {
    expect(marks(blurbs(`A ${a}.`, `A ${b}.`), 0, a)[1].blurb).toEqual([b]);
    expect(marks(blurbs(`A ${a}.`, `A ${b}.`), 1, b)[0].blurb).toEqual([a]);
  });

  it("tells words that only begin alike from each other", () => {
    expect(marks(blurbs("A state.", "A station."), 0, "state")[1].blurb).toEqual([]);
  });

  it("marks the story's own name beside a rarer word selected, and alone when it is all there is", () => {
    const named = blurbs("Metis paused deposits.", "Metis has a new chair. Metis paused deposits. Metis is up. Validators wait. Nobody left. Fees fell.");
    expect(marks(named, 0, "Metis paused")[1].blurb).toEqual(["Metis paused"]);
    expect(marks(named, 0, "Metis")[1].blurb).toEqual(["Metis", "Metis", "Metis"]);
  });

  it("still marks the common word when the rarer one stands in no other draft", () => {
    expect(marks(blurbs("Metis hired Ada.", "Metis is up. Metis is down."), 0, "Metis hired Ada")[1].blurb).toEqual(["Metis", "Metis"]);
  });

  it("never runs a mark from one sentence into the next", () => {
    expect(marks(blurbs("Kraken delays GALA.", "It asked Kraken. GALA fell."), 0, "Kraken delays GALA")[1].blurb).toEqual(["Kraken", "GALA"]);
  });

  it("marks nothing for small words or a space", () => {
    const none = { headline: [], blurb: [] };
    expect(marks(PANOPTIC, 0, "was")).toEqual([none, none, none, none]);
    expect(marks(PANOPTIC, 0, " ")).toEqual([none, none, none, none]);
  });

  // Every selection of up to four words of the drafts marks something
  // elsewhere when one of its words stands there, as Tim could not rely
  // on the first mockup.
  it("never stays silent when a word selected stands in another draft", () => {
    const drafts = read(PANOPTIC);
    let tried = 0;
    PANOPTIC.forEach((d, draft) => {
      for (const field of ["headline", "blurb"] as const) {
        const said = [...d[field].matchAll(/\S+/g)];
        const elsewhere = new Set(PANOPTIC.flatMap((o, i) => (i === draft ? [] : [...o.headline.toLowerCase().split(/\W+/), ...o.blurb.toLowerCase().split(/\W+/)])));
        for (let n = 1; n <= 4; n++) {
          for (let i = 0; i + n <= said.length; i++) {
            const last = said[i + n - 1];
            const [start, end] = [said[i].index, last.index + last[0].length];
            const telling = wordsOf(d[field].slice(start, end)).some((w) => elsewhere.has(d[field].slice(start + w.start, start + w.end).toLowerCase()));
            if (!telling) continue;
            tried++;
            const at = found(drafts, { draft, field, start, end });
            expect(at.some((a) => a.headline.length + a.blurb.length > 0), d[field].slice(start, end)).toBe(true);
          }
        }
      }
    });
    expect(tried).toBeGreaterThan(300);
  });
});
