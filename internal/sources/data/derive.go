package data

import (
	"cmp"
	"slices"

	"ethertimes/internal/store"
)

// The addresses the reader reads Derive from: DefiLlama's history of
// its options, since Derive's own API keeps none. Its notional volume
// is that of Derive and of Lyra before it, joined by DefiLlama. Its open
// interest is in two answers, of Derive V2 until 6 October 2026 and of
// Derive V3 from that day, which the reader adds day by day, see
// kind.with.
const (
	derivePage     = "https://www.derive.xyz"
	deriveLlama    = "https://defillama.com/protocol/derive"
	deriveNotional = "https://api.llama.fi/summary/options/derive?dataType=dailyNotionalVolume&excludeTotalDataChartBreakdown=true"
	deriveOIV2     = "https://api.llama.fi/summary/open-interest/derive-options?excludeTotalDataChartBreakdown=true"
	deriveOIV3     = "https://api.llama.fi/summary/open-interest/derive-v3-options?excludeTotalDataChartBreakdown=true"
)

// derive is Derive, the options exchange on Ethereum that holds most of
// the options traded on Ethereum and its layer 2s: its weekly notional
// volume and its open interest, both places on every walk. Tim asked for
// Derive first, and only its most significant moves, on 17 December
// 2026, so a finding must stand out as much as deriveBar says. The
// other options venues come later.
var derive = site{
	Address: derivePage,
	Name:    "Derive",
	Section: "defi",
	bar:     deriveBar,
	kinds: map[string]kind{
		"notional": {address: fixedAddress(deriveNotional), page: fixedAddress(deriveLlama),
			name: named("Weekly options volume on Derive"), unit: USD, flow: Sum, parse: parseLlamaOverview},
		"open-interest": {address: fixedAddress(deriveOIV2), with: fixedAddress(deriveOIV3), page: fixedAddress(deriveLlama),
			name: named("Options open interest on Derive"), unit: USD, parse: parseLlamaOverview},
	},
	fixed: []store.Place{
		{Kind: "notional", Name: "Weekly options volume on Derive"},
		{Kind: "open-interest", Name: "Options open interest on Derive"},
	},
	unread: []string{
		"Options premium",
		"Perpetuals",
		"Open interest by market",
		"New markets",
		"Vaults",
	},
}

// deriveBar is how strongly a finding about Derive must stand out. Its
// weekly volume swings by half from one week to the next, so the rules
// alone found 19 things in its last year, one every 19 days. At this bar
// 6 of them are told: its records, the round numbers it passed for the
// first time, and $500 million lost in December 2026 after a month over
// it. A move must stand out as much, and none of its 10 that year did.
const deriveBar = 2.4

// added is two series added day by day: a day in one of them alone is
// its value, a day in both the sum. It is how a chart read from two
// answers, like Derive's open interest before and after V3, is one
// series.
func added(a, b []point) ([]point, error) {
	sum := map[int64]float64{}
	for _, p := range slices.Concat(a, b) {
		sum[p.At.Unix()] += p.Value
	}
	out := make([]point, 0, len(sum))
	for _, p := range slices.Concat(a, b) {
		if v, ok := sum[p.At.Unix()]; ok {
			out = append(out, point{At: p.At, Value: v})
			delete(sum, p.At.Unix())
		}
	}
	slices.SortFunc(out, func(x, y point) int { return cmp.Compare(x.At.Unix(), y.At.Unix()) })
	return checked(out)
}
