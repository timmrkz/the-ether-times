package graph

import "testing"

// A sentence names whom it has a fact from, so two sites that quote one company are not
// two who know.
func TestWhomASentenceHasItFrom(t *testing.T) {
	t.Parallel()
	for words, want := range map[string]string{
		"The attacker drained $4 million from Aave, Blockaid said.":     "blockaid",
		"Coinbase said that the attacker drained $4 million from Aave.": "coinbase",
		"Coinbase bought Deribit.":                                      "",
		"Kraken wants to list in New York.":                             "",
		"The attacker managed to drain $4 million from Aave.":           "",
		"The rise helped Aave earn $4 million.":                         "",
		"The bank said that it sold 4 million shares.":                  "",
		"The attacker drained $4 million from Aave.":                    "",
	} {
		if got := Take(Fact{Words: words}).Source(); got != want {
			t.Errorf("%q has it from %q, want %q", words, got, want)
		}
	}
}
