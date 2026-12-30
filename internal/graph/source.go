package graph

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// Sources is whom the sentence of f says it has what it tells from, by every name it
// gives them, in small letters: "coinbase" of "Coinbase said that $4 million was drained",
// "blockaid" of "according to Blockaid", and "betint" of "according to BETINT's report"
// and of "according to data from BETINT", since a report knows nothing but whose it is.
// None where one only does something about another act, "Kraken wants to list". unnamed
// says that it has it from somebody and gives no name, "according to the report".
func (f Fact) Sources() (names []string, unnamed bool) {
	from, said := grammar.According(f.Words)
	for _, words := range from {
		names = append(names, namesOf(words)...)
	}
	unnamed = said && len(names) == 0
	for _, small := range f.Small {
		for i, p := range small.Places {
			if p.Part != grammar.Doer || p.On != grammar.Whole || !f.saidBy(small, p) {
				continue
			}
			names = append(names, namesOf(p.Words)...)
			for _, of := range small.Places { // "BETINT's report says"
				if of.On == i && of.Part == "of" {
					names = append(names, namesOf(of.Words)...)
				}
			}
		}
	}
	return names, unnamed
}

// namesOf is the name in words as it is written, "betint report", and by its names alone,
// "betint". None where it has none.
func namesOf(words []grammar.Word) []string {
	named := slices.DeleteFunc(slices.Clone(words), func(w grammar.Word) bool { return w.Name < half })
	if len(named) == 0 {
		return nil
	}
	return slices.Compact([]string{keysOf(words), keysOf(named)})
}

// saidBy says that who, the doer of small, tells another small fact of f: one that has a
// doer of its own, "it" too, where "Kraken wants to list" has Kraken for both.
func (f Fact) saidBy(small grammar.Fact, who grammar.Place) bool {
	return slices.ContainsFunc(f.Small, func(s grammar.Fact) bool {
		return s.Act.Under != "" && s.Act.Under == small.Act.Word && !slices.ContainsFunc(s.Places, func(p grammar.Place) bool {
			return p.Part == grammar.Doer && !p.Back && keysOf(p.Words) == keysOf(who.Words)
		})
	})
}

// keysOf is words by their keys.
func keysOf(words []grammar.Word) string { return strings.Join(spelledOf(words).words, " ") }

// Stands is how f says the words of it given, by the act they stand in: denied is that it
// is not so, and open that it is only planned or thought of. ok is false for a question,
// which says nothing.
func (f Fact) Stands(words string) (denied, open, ok bool) {
	if strings.HasSuffix(strings.TrimRight(f.Words, " \"'”’)"), "?") {
		return false, false, false
	}
	from := strings.Index(f.Words, words)
	for _, small := range f.Small {
		for _, p := range small.Places {
			for _, w := range slices.Concat(p.Amount, p.Words) {
				if from <= w.From && w.To <= from+len(words) {
					return small.Act.Not, !settled(small.Act.Time), true
				}
			}
		}
	}
	return false, false, true
}
