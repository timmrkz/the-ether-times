package grammar

import (
	"slices"
	"strings"
	"testing"
)

// posed is every question made of what text leaves open.
func posed(text string) []string {
	var out []string
	for _, f := range Facts(text) {
		for _, g := range f.Gaps(text) {
			if q := Pose(text, f, g); q != "" {
				out = append(out, q)
			}
		}
	}
	return out
}

// A fact that says too little gives the question that asks for just that, in its own
// words, whichever place it is.
func TestAGapInAFactIsAskedFor(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		"Lido holders approved a governance package.":                {"Which governance package did Lido holders approve?"},
		"The vault was drained on Tuesday.":                          {"Who drained the vault?"},
		"The bridge was hacked in December.":                         {"Who hacked the bridge?"},
		"The keys were stolen from Ledger.":                          {"Who stole the keys from Ledger?"},
		"The tokens were sold in December.":                          {"Who sold the tokens?"},
		"Kraken will list several tokens.":                           {"When will Kraken list several tokens?", "Which tokens will Kraken list?", "How many tokens will Kraken list?"},
		"Attackers drained Balancer on Monday.":                      {"Which Attackers drained Balancer on Monday?"},
		"Uniswap paused the pool after a security incident.":         {"After which security incident did Uniswap pause the pool?"},
		"Coinbase bought Deribit for $2.9 billion on 3 May.":         nil,
		"Aave will launch V4 on 3 March.":                            nil,
		"Aave has not paused any markets.":                           nil,
		"Total Value Locked on Ethereum in dollars.":                 nil,
		"The Trust and its reserves were moved by their custodians.": nil,
	} {
		got := posed(text)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q asks %q, want %q", text, got, want)
		}
	}
}

// What only names a thing, "the fees paid on Ethereum", tells no act somebody did, and
// what is meant to be, "exploits to drain wallets", is not to come.
func TestWhatNoFactTellsIsNotAskedFor(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"Lending passes Liquid Staking to lead fees paid on Ethereum",
		"Hackers used exploits to drain wallets.",
		"Banks holding the token sold it.",
		"The company said its reserves grew.",
	} {
		for _, q := range posed(text) {
			if strings.Contains(q, "paid") || strings.Contains(q, "will") || strings.Contains(q, "holding") || strings.Contains(q, "its reserves") {
				t.Errorf("%q asks %q", text, q)
			}
		}
	}
}

// Any text at all may stand on a page. A question made of it is one the grammar reads as
// asking for that very gap.
func FuzzPose(f *testing.F) {
	f.Add("Kraken will list several tokens.")
	f.Add("“Ünïswap” paused a pool, (a vault) after 3 % was drained…")
	f.Add("The The a an were stolen will be by a")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 400 {
			return
		}
		for _, q := range posed(text) {
			if !strings.HasSuffix(q, "?") || len(q) > 2*len(text)+40 {
				t.Errorf("%q asks %q", text, q)
			}
		}
	})
}
