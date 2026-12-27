package sources

import (
	"slices"
	"strings"
	"testing"
)

// Movement is no chain on Ethereum, whatever DefiLlama's index says of it,
// and neither is one that runs on it.
func TestMovementIsNoChainOnEthereum(t *testing.T) {
	got, err := ParseChains([]byte(`{"chainCoingeckoIds":{"Arbitrum":{"parent":{"chain":"Ethereum"}},"Movement":{"parent":{"chain":"Ethereum"}},"On Movement":{"parent":{"chain":"Movement"}}}}`))
	if want := []string{"Arbitrum", "Ethereum"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("chains %q, %v, want %q", got, err, want)
	}
}

// DefiLlama's index is untrusted: whatever it says, the chains on
// Ethereum hold Ethereum, are held to MaxChains, and each is a name.
func FuzzParseChains(f *testing.F) {
	f.Add(`{"chainCoingeckoIds":{"Arbitrum":{"parent":{"chain":"Ethereum"}},"ApeChain":{"parent":{"chain":"Arbitrum"}},"Solana":{}}}`)
	f.Add(`{"chainCoingeckoIds":{"A":{"parent":{"chain":"B"}},"B":{"parent":{"chain":"A"}},"C":{"parent":{"chain":"Ethereum"}}}}`)
	f.Add(`{"chainCoingeckoIds":{"":{"parent":{"chain":"Ethereum"}},"x\n":{"parent":null}}}`)
	f.Fuzz(func(t *testing.T, doc string) {
		chains, err := ParseChains([]byte(doc))
		if err != nil {
			return
		}
		if !slices.Contains(chains, "Ethereum") || len(chains) > MaxChains || !slices.IsSorted(chains) {
			t.Fatalf("chains %q", chains)
		}
		for _, c := range chains {
			if c == "" || len([]rune(c)) > 60 || strings.ContainsAny(c, "\n\r\x00") {
				t.Fatalf("chain %q", c)
			}
		}
	})
}
