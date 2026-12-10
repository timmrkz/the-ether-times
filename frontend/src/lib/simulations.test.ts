import { describe, expect, test } from "vitest";

import { agreementSays, timingSays } from "./simulations";

describe("Simulations in Settings", () => {
  // The measured time stands beside the number of simulations, in
  // seconds, and nothing before the first ran.
  test("says how long the last simulations took", () => {
    expect(timingSays({ simulations: 0, took: 0, at: "" })).toBe("");
    expect(timingSays({ simulations: 8, took: 192e9, at: "" })).toBe("The last 8 simulations took 192 s, 24 s each");
    expect(timingSays({ simulations: 1, took: 21.4e9, at: "" })).toBe("The last simulation took 21 s");
  });

  // The agreement over the briefs that went out, and each lens's.
  test("says how often the default agreed", () => {
    expect(agreementSays({ briefs: 0, had: 0, kept: 0, lenses: [] }).all).toContain("Not compared yet");
    const said = agreementSays({ briefs: 12, had: 0.854, kept: 0.9, lenses: [{ lens: "Security", had: 0.7, kept: 0.8 }] });
    expect(said.all).toBe("Over the last 12 briefs, the default had 85 % of your picks, and you kept 90 % of it");
    expect(said.lenses).toEqual(["Security: had 70 %, kept 80 %"]);
  });
});
