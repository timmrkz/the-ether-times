package graph

import (
	"slices"
	"testing"
)

// A sentence names whom it has a fact from, so two sites that quote one company are not
// two who know.
func TestWhomASentenceHasItFrom(t *testing.T) {
	t.Parallel()
	for words, want := range map[string]string{
		"The attacker drained $4 million from Aave, Blockaid said.":                   "blockaid",
		"Coinbase said that the attacker drained $4 million from Aave.":               "coinbase",
		"The wallets put $17,000 on it, according to BETINT’s report.":                "betint",
		"The wallets put $17,000 on it, according to data from Arkham.":               "arkham",
		"The attacker took 38,192 ETH and 18.7 million DAI, according to PeckShield.": "peckshield",
		"BETINT’s report says that the wallets put $17,000 on it.":                    "betint",
		// As basecamp.markets wrote it, which closed a question on one origin, and with
		// the "according to" nowhere near what it speaks of.
		"Together, those 61 wallets put about $17,000 into “US strike on Cuba by December 31?” when Polymarket Cuba odds sat near 13% a minute before Trump posted, according to BETINT’s report.": "betint",
		"The wallets put $17,000 on it, according to the report.": "?",
		"Coinbase bought Deribit.":                                "",
		"Kraken wants to list in New York.":                       "",
		"The attacker managed to drain $4 million from Aave.":     "",
		"The rise helped Aave earn $4 million.":                   "",
		"The bank said that it sold 4 million shares.":            "",
		"The attacker drained $4 million from Aave.":              "",
	} {
		got, unnamed := Take(Fact{Words: words}).Sources()
		if unnamed != (want == "?") || want == "" && len(got) > 0 || len(want) > 1 && !slices.Contains(got, want) {
			t.Errorf("%q has it from %q, unnamed %v, want %q", words, got, unnamed, want)
		}
	}
}

// The same words can stand in a sentence that denies them, only plans them or asks.
func TestHowASentenceSaysWhatItSays(t *testing.T) {
	t.Parallel()
	for words, want := range map[string][3]bool{
		"Coinbase paid $2.93 billion for Deribit.":                  {false, false, true},
		"Coinbase did not pay $2.93 billion for Deribit.":           {true, false, true},
		"Coinbase will pay $2.93 billion for Deribit.":              {false, true, true},
		"Did Coinbase really pay $2.93 billion for Deribit?":        {false, false, false},
		"Coinbase and Deribit agreed, and $2.93 billion was a lot.": {false, false, true},
	} {
		if denied, open, ok := Take(Fact{Words: words}).Stands("$2.93 billion"); [3]bool{denied, open, ok} != want {
			t.Errorf("%q: denied %v, open %v, says %v, want %v", words, denied, open, ok, want)
		}
	}
}
