package graph

import (
	"testing"

	"ethertimes/internal/grammar"
)

// Who tells a small fact is whoever says all of it, in whatever words.
func TestWhoTellsAFact(t *testing.T) {
	t.Parallel()
	about := Take(Fact{Words: "Coinbase bought Deribit for $2.93 billion."})
	for words, want := range map[string]bool{
		"Deribit was bought by Coinbase for $2.93 billion, the largest deal of the year.": true,
		"Coinbase bought Deribit for $1.5 billion.":                                       false,
		"Coinbase bought Deribit.":                                                        false,
		"Kraken bought Deribit for $2.93 billion.":                                        false,
		"Coinbase has not bought Deribit for $2.93 billion.":                              false,
		"Coinbase denied that it bought Deribit for $2.93 billion.":                       false,
		"Reports that Coinbase bought Deribit for $2.93 billion are false.":               false,
		"Was Deribit bought by Coinbase for $2.93 billion?":                               false,
		"Coinbase bought Deribit for $2.93 billion, Kraken said.":                         true,
	} {
		if got := about.ToldBy(Take(Fact{Words: words}), small(t, about, "bought"), nil, nil).Known(); got != want {
			t.Errorf("%q tells it: %v, want %v", words, got, want)
		}
	}
}

// Where a fact names nobody, whose it is stands around it, in the title too.
func TestAFactThatNamesNobodyIsOfItsPage(t *testing.T) {
	t.Parallel()
	about := Take(Fact{Title: "Base has a busy day", Words: "The network processed 5 million transactions."})
	for title, want := range map[string]bool{"Base breaks its record": true, "Arbitrum breaks its record": false, "": false} {
		b := Take(Fact{Title: title, Words: "Some 5 million transactions were processed by the network."})
		if got := about.ToldBy(b, small(t, about, "processed"), nil, nil).Known(); got != want {
			t.Errorf("told under %q: %v, want %v", title, got, want)
		}
	}
}

// A number that is in no fact of its sentence may be what the sentence is about, so what is
// left of it is told by nobody.
func TestASentenceThatLostANumberTellsNothing(t *testing.T) {
	t.Parallel()
	about := Take(Fact{Words: "38 of the 50 largest tokens rose on Monday."})
	if len(grammar.Left(about.Words, about.Small)) == 0 {
		t.Fatal("the grammar loses nothing here any more, so another sentence has to show it")
	}
	for i := range about.Small {
		if about.ToldBy(Take(Fact{Words: "35 of the 50 largest tokens rose on Monday."}), i, nil, nil).Known() {
			t.Error("38 of 50 told by 35 of 50")
		}
	}
}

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
