package graph

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// Source is whom the sentence of f says it has what it tells from, "coinbase" of
// "Coinbase said that $4 million was drained" and "blockaid" of "according to Blockaid",
// in small letters. Empty where it names nobody, "the bank said" too, and where one only
// does something about another act, "Kraken wants to list".
func (f Fact) Source() string {
	for _, small := range f.Small {
		for _, p := range small.Places {
			if p.On == grammar.Whole && hasName(p) && (p.Part == "according" || p.Part == grammar.Doer && f.saidBy(small, p)) {
				return keys(p)
			}
		}
	}
	return ""
}

// saidBy says that who, the doer of small, tells another small fact of f: one that has a
// doer of its own, "it" too, where "Kraken wants to list" has Kraken for both.
func (f Fact) saidBy(small grammar.Fact, who grammar.Place) bool {
	return slices.ContainsFunc(f.Small, func(s grammar.Fact) bool {
		return s.Act.Under != "" && s.Act.Under == small.Act.Word && !slices.ContainsFunc(s.Places, func(p grammar.Place) bool {
			return p.Part == grammar.Doer && !p.Back && keys(p) == keys(who)
		})
	})
}

// hasName says that a word of p is a name.
func hasName(p grammar.Place) bool {
	return slices.ContainsFunc(p.Words, func(w grammar.Word) bool { return w.Name >= half })
}

// keys is the words of p by their keys.
func keys(p grammar.Place) string { return strings.Join(spelledOf(p.Words).words, " ") }
