package sources

import (
	"encoding/json"
	"errors"
	"slices"
)

// DefiLlama's index of everything it lists, api.llama.fi/config, says
// of each chain the chain it runs on. ParseChains reads it for the
// chains on Ethereum, which the events reader keeps hacks of and the
// data reader keeps options venues of.

// MaxChains is the most chains on Ethereum a reader keeps, and
// maxDepth how many chains deep one may run on it: a layer 3 runs on a
// layer 2, which runs on Ethereum.
const (
	MaxChains = 2000
	maxDepth  = 4
)

// ErrNoEthereum is an index that names no chain on Ethereum, which
// DefiLlama's never is: an answer that is not its index.
var ErrNoEthereum = errors.New("the answer names no chain on Ethereum")

// notOnEthereum is what DefiLlama's index has on Ethereum by mistake.
// Movement began as a layer 2 and is a chain of its own since, which the
// user met as a story in Queued on 26 December 2026. That day the index
// had 17 chains on Ethereum that ETHBEAT, which looks at how a chain works,
// does not list, and the other 16 were layer 2s too small for it.
var notOnEthereum = []string{"Movement"}

// ParseChains reads DefiLlama's index of everything it lists and gives
// Ethereum and every chain that runs on it, a layer 2 or a chain on one,
// in the names its hacks use, sorted.
func ParseChains(doc []byte) ([]string, error) {
	var v struct {
		Chains map[string]struct {
			Parent *struct {
				Chain string `json:"chain"`
			} `json:"parent"`
		} `json:"chainCoingeckoIds"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		return nil, err
	}
	on := func(name string) bool {
		for range maxDepth {
			if slices.Contains(notOnEthereum, name) {
				return false
			}
			c, ok := v.Chains[name]
			if !ok || c.Parent == nil {
				return false
			}
			if name = c.Parent.Chain; name == "Ethereum" {
				return true
			}
		}
		return false
	}
	out := []string{"Ethereum"}
	for name := range v.Chains {
		if n := Plain(name, 60); n != "" && name != "Ethereum" && on(name) && len(out) < MaxChains {
			out = append(out, n)
		}
	}
	if len(out) == 1 {
		return nil, ErrNoEthereum
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
