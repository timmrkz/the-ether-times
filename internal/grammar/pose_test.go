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
		"Most losses stemmed from a breach at Kestrel.":              nil,
		"Newer attacks cut the strength of the curve.":               nil,
		"Larger banks joined the network in May.":                    nil,
		"The Trust and its reserves were moved by their custodians.": nil,
		"Total Value Locked on Ethereum in dollars.":                 nil,
	} {
		got := posed(text)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q asks %q, want %q", text, got, want)
		}
	}
}

// why is every question for the cause made of text.
func why(text string) []string {
	var out []string
	for _, f := range Facts(text) {
		if g, ok := f.Why(); ok {
			if q := Pose(text, f, g); q != "" {
				out = append(out, q)
			}
		}
	}
	return out
}

// A fact that doesn't say why gives the question for its cause, and names in it whom and
// what it is about.
func TestAFactIsAskedWhy(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Aave retired its old market.":                 "Why did Aave retire its old market?",
		"Kraken delists several tokens.":               "Why does Kraken delist several tokens?",
		"US Senators back the bill.":                   "Why do US Senators back the bill?",
		"The bridge was closed in December.":           "Why was the bridge closed?",
		"Kraken will close the pool on 3 May.":         "Why will Kraken close the pool?",
		"Lido's fees rose 70% as traders came back.":   "Why did Lido's fees rise 70%?",
		"Aave Retired Its Old Market in 2026":          "Why did Aave retire Its Old Market?",
		"Aave has not paused any markets.":             "",
		"The company said.":                            "",
		"Most losses stemmed from a breach at Kraken.": "Why did most losses stem from a breach at Kraken?",
		"Several banks joined the network.":            "Why did several banks join the network?",
		"Battle-tested contracts guard it.":            "",
		"Coinbase lost $2 billion, outpacing Kraken.":  "Why did Coinbase lose $2 billion?",
	} {
		if got := why(text); len(got) == 0 && want != "" || len(got) > 0 && got[0] != want {
			t.Errorf("%q asks %q, want %q", text, got, want)
		}
	}
}

// An act that only tells which thing is meant is not what a reader asks the cause of. One
// set off by a comma tells something of its own.
func TestAnActThatOnlySaysWhichIsNotAskedWhy(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]string{
		"The wallets had a bad year, according to experts who spoke with Lido.":   nil,
		"Kraken paid users who lost funds and left the app.":                      {"Why did Kraken pay users?"},
		"The plan, which ends the reward, is scheduled to activate on 7 January.": {"Why does the plan end the reward?"},
	} {
		if got := why(text); !slices.Equal(got, want) {
			t.Errorf("%q asks %q, want %q", text, got, want)
		}
	}
}

// Words that compare are told from those that only end like one by what a treebank taught.
func TestAWordThatComparesIsKnown(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"Most banks joined the network.":       true,
		"Newer wallets joined the network.":    true,
		"The network took the lowest fees.":    true,
		"The largest bank joined the network.": true,
		"Several banks joined the network.":    false,
		"Other banks joined the network.":      false,
		"Former bankers joined the network.":   false,
		"Super wallets joined the network.":    false,
	} {
		got := false
		for _, f := range Facts(text) {
			got = got || slices.ContainsFunc(f.Places, func(p Place) bool { return slices.ContainsFunc(p.Words, compares) })
		}
		if got != want {
			t.Errorf("%q compares %t, want %t", text, got, want)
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
		for _, q := range append(posed(text), why(text)...) {
			if !strings.HasSuffix(q, "?") || len(q) > 2*len(text)+40 {
				t.Errorf("%q asks %q", text, q)
			}
		}
	})
}
