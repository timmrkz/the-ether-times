// What Settings says under Simulations, from what the Go side measured
// and counted, see SimulationsSay in today.go: how long the last
// simulations took, beside their number, as the spec's Time asks, and how
// often the default agreed with what went out, as its Agreement asks.

import type { SimulationsSay } from "./api";

const share = (v: number) => `${Math.round(v * 100)} %`;

// The time the last simulations took, in seconds, and each on average,
// or "" before the first.
export function timingSays(t: SimulationsSay["timing"]): string {
  if (t.simulations === 0) return "";
  const all = Math.round(t.took / 1e9);
  const each = Math.round(t.took / 1e9 / t.simulations);
  const n = t.simulations === 1 ? "The last simulation" : `The last ${t.simulations} simulations`;
  return t.simulations === 1 ? `${n} took ${all} s` : `${n} took ${all} s, ${each} s each`;
}

// The agreement over the last briefs that went out, and each lens's, or
// null before the first went out, when there is nothing to say.
export function agreementSays(a: SimulationsSay["agreement"]): { all: string; lenses: string[] } | null {
  if (a.briefs === 0) return null;
  const over = a.briefs === 1 ? "Over the last brief" : `Over the last ${a.briefs} briefs`;
  return {
    all: `${over}, the default had ${share(a.had)} of your picks, and you kept ${share(a.kept)} of it`,
    lenses: a.lenses.map((l) => `${l.lens}: had ${share(l.had)}, kept ${share(l.kept)}`),
  };
}
