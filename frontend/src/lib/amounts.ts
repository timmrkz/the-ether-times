// The amounts a text states, read as internal/stories/amounts.go reads them
// for the numbers no source states, held to it by the cases both read,
// internal/stories/testdata/amounts.json. An amount is a number that
// counts as a fact: one with a unit, a per cent, a dollar sign or a word
// of size, or one of 32 or more that is not a year.

// start and end are its letters in the text, its sign of money and its
// unit with it.
export type Amount = { value: number; percent: boolean; start: number; end: number };

const NUMBER = /(\$\s?)?(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?(?:[\s-]?(%|percent\b|per cent\b|k\b|thousand\b|m\b|mn\b|mln\b|million\b|b\b|bn\b|bln\b|billion\b|t\b|tn\b|trn\b|trillion\b))?/gi;
const SIZES: Record<string, number> = { k: 1e3, thousand: 1e3, m: 1e6, mn: 1e6, mln: 1e6, million: 1e6, b: 1e9, bn: 1e9, bln: 1e9, billion: 1e9, t: 1e12, tn: 1e12, trn: 1e12, trillion: 1e12 };

export function amountsIn(text: string): Amount[] {
  const out: Amount[] = [];
  for (const m of text.matchAll(NUMBER)) {
    const [, money, digits, point = ""] = m;
    let all = m[0];
    let size = m[4] ?? "";
    // The 21-million of a link's "1-21-million-loss" is 1.21 million.
    if (size && !money && all.at(-size.length - 1) === "-") {
      all = all.slice(0, -size.length - 1);
      size = "";
    }
    // A number that names something, the 8483 of EIP-8483, the 6 of v6 or
    // the 45 of 14:45, is none.
    if (/(?:[a-z#._:\d]|[a-z]-)$/i.test(text.slice(0, m.index + (money?.length ?? 0)).slice(-2))) continue;
    const unit = size.toLowerCase();
    const said = Number(digits.replaceAll(",", "") + point);
    const percent = unit === "%" || unit.startsWith("per");
    if (!unit && !money && (said < 32 || (said >= 1900 && said <= 2100 && !point && !digits.includes(",")))) continue;
    out.push({ value: percent || !unit ? said : said * SIZES[unit], percent, start: m.index, end: m.index + all.length });
  }
  return out;
}

// sameAmount says a and b are one amount as two texts may write it:
// 32,820 and 32k, 125 % and 125 percent. A number said in thousands or
// rounded is within 3 % of itself.
export function sameAmount(a: Amount, b: Amount): boolean {
  if (a.percent !== b.percent) return false;
  return a.value === b.value || Math.abs(a.value - b.value) / Math.max(a.value, b.value) <= 0.03;
}
