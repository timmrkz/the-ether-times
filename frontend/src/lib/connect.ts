// What the search for a story of another day offers, see Connect.svelte. Kept
// apart from drawing so it can be tested.

import type { Connectable } from "./api";
import { heldAt, matchedAt } from "./match";

// One story offered, with the letters of its headline and of its blurb that
// answered what was typed.
export interface Offer {
  of: Connectable;
  headline: number[];
  blurb: number[];
}

// How many are offered at once: more than anybody reads down, where another
// word typed finds it sooner.
const MOST = 40;

// The stories that answer what was typed, those by their headline first, each
// lot in the order Go gave, the closest first. Nothing typed is answered by all.
export function offered(all: Connectable[], typed: string): Offer[] {
  const byHeadline: Offer[] = [];
  const byBlurb: Offer[] = [];
  for (const of of all) {
    const headline = matchedAt(of.headline, typed);
    const blurb = heldAt(of.blurb, typed);
    if (headline) byHeadline.push({ of, headline, blurb: blurb ?? [] });
    else if (blurb) byBlurb.push({ of, headline: [], blurb });
  }
  return [...byHeadline, ...byBlurb].slice(0, MOST);
}
