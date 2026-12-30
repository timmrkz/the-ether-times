package graph

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// half is from where on something is likelier so than not.
const half = 0.5

// filled is what stands in the place a question asks for.
type filled struct {
	words string
	// fit is how well the fact fits the question, from 0 to 1, and whole says that it has
	// all the question says.
	fit   float64
	whole bool
}

// fill is what b says in the place the question a asks for. Who, what, when and how
// much are places of one small fact and are held against it alike, so none has a way of
// its own.
//
// Why is no place of a fact but another fact it goes back to, so no gap here is one.
//
// A third of the fit each is for whom and what the question names, anywhere b names
// them, for an act that means the same, and for a place that takes what is asked for.
// A question that names nobody has that third of no fact, and one that only asks what
// something is or has none for the act: a fact about anything says that much.
func fill(a, b Fact, verbs *Verbs) filled {
	const parts = 3
	about := 0.0
	if len(a.Nodes) > 0 {
		about = float64(count(a.Nodes, b.Names)) / float64(len(a.Nodes))
	}
	best := filled{fit: about / parts}
	at := slices.IndexFunc(a.Asks.Places, func(p grammar.Place) bool { return p.Asked != "" && p.Asked != "why" })
	if at < 0 {
		return best
	}
	asked, verb := a.Asks.Places[at], grammar.Lemma(a.Asks.Act.Word)
	sure := !slices.ContainsFunc(a.Asks.Places, func(p grammar.Place) bool { return p.Unsure })
	names := 0 // of the question in the small fact itself, where two fit alike
	for _, f := range b.Small {
		act := 0.0
		if !bare[verb] {
			act = grammar.SameAct(verb, f.Act.Word, verbs.near(verb, f.Act.Word))
		}
		in := count(a.Nodes, func(node string) bool {
			return slices.ContainsFunc(f.Places, func(p grammar.Place) bool { return spelledOf(p.Words).has(node) })
		})
		for _, p := range f.Places {
			words := phrase(b.Words, p)
			if p.Back || words == "" || asks(a, words) {
				continue
			}
			takes := takes(asked, p)
			fit := (about + act + takes) / parts
			if order := cmp.Or(cmp.Compare(fit, best.fit), cmp.Compare(in, names)); order > 0 && takes > 0 {
				best = filled{words, fit, sure && !p.Unsure && about == 1 && act >= half && takes >= half}
				names = in
			}
		}
	}
	return best
}

// takes is how well what stands in p suits the place asked for, 1 where nothing would
// suit it better: "what" asks as readily for a name as for a thing.
func takes(asked, p grammar.Place) float64 {
	k := asked.Kinds
	same := k.Same(p.Kinds) / max(k.Amount, k.Day, k.Name, k.Thing, 0.25)
	other := func(a, b string) bool { return asked.Part == a && p.Part == b }
	switch {
	case other(grammar.Doer, grammar.Object) || other(grammar.Object, grammar.Doer):
		same /= 2 // Who runs it is not whom it runs.
	case asked.Part != "" && asked.Part != p.Part:
		same *= 0.8 // What was launched stands before what it was launched with.
	}
	if len(asked.Words) > 0 && len(p.Amount) > 0 && len(p.Words) > 0 && !slices.ContainsFunc(asked.Words, func(w grammar.Word) bool {
		return slices.ContainsFunc(p.Words, func(o grammar.Word) bool { return root(key(o.Text)) == root(key(w.Text)) })
	}) {
		same /= 2 // How many clients is not how many blocks.
	}
	return same
}

// bare are the verbs that tell no act by themselves.
var bare = map[string]bool{"": true, "be": true, "is": true, "have": true, "do": true}

// asks says that the question a has every word of words already.
func asks(a Fact, words string) bool {
	for w := range strings.FieldsSeq(words) {
		if k := key(w); k != "" && !slices.Contains(a.said.words, k) {
			return false
		}
	}
	return true
}

// phrase is what fills p as text has it: its amount with what it is one of, or its words.
func phrase(text string, p grammar.Place) string {
	if much := p.Much(text); much != "" {
		return much
	}
	from, to := len(text), 0
	for _, w := range p.Words {
		from, to = min(from, w.From), max(to, w.To)
	}
	return text[min(from, to):to]
}

// spelledOf is words that are known to be of one thing.
func spelledOf(words []grammar.Word) spelled {
	var out spelled
	for _, w := range words {
		out.words, out.chance = append(out.words, key(w.Text)), append(out.chance, 1)
	}
	return out
}
