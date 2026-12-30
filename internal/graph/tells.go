package graph

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// ToldBy is how surely b tells the small fact at i of f, whichever of the two came first. It
// says nothing of what that is worth: whether two have it from one origin only who knows
// the web can say.
//
// A question tells nothing. Nor does a sentence with a number or a day its facts lack: "38
// of the 50 rose" without the 38 would be told by every other count.
func (f Fact) ToldBy(b Fact, i int, verbs *Verbs, rare grammar.Rare) Telling {
	if b.asking() {
		return Telling{}
	}
	var best Telling
	for j := range b.Small {
		if t := Told(f, i, b, j, verbs, rare); min(t.Act, t.Places) > min(best.Act, best.Places) || best.Places == 0 {
			best = t
		}
	}
	if best.Places > 0 && (len(grammar.Left(f.Words, f.Small)) > 0 || len(grammar.Left(b.Words, b.Small)) > 0) {
		return Telling{}
	}
	return best
}

// asking says that the sentence of f is a question.
func (f Fact) asking() bool { return strings.HasSuffix(strings.TrimRight(f.Words, " \"'”’)"), "?") }

// Says is the words of the small fact at i of f, its act among them, to look for others
// that tell it.
func (f Fact) Says(i int) string {
	small := f.Small[i]
	words := []string{small.Act.Word}
	for _, p := range small.Places {
		for _, w := range slices.Concat(p.Amount, p.Words) {
			words = append(words, w.Text)
		}
	}
	return strings.Join(words, " ")
}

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
