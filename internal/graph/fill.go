package graph

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

// half is from where on something is likelier so than not.
const half = 0.5

// sure is from where on the grammar leaves little doubt.
const sure = 0.95

// filled is what stands in the place a question asks for.
type filled struct {
	words string
	// fit is how well the fact fits the question, from 0 to 1, and whole says that it has
	// all the question says.
	fit   float64
	whole bool
	// most is the best fit there can be for the question.
	most float64
	// denied is what a fact says it is not: the Kraken of "Kraken no longer runs Ink".
	denied string
}

// fill is what b says in the place the question a asks for. Who, what, when and how
// much are places of one small fact and are held against it alike, so none has a way of
// its own.
//
// Why is no place of a fact but another fact it goes back to, so no gap here is one.
//
// The fit has an equal share for whom and what the question names, anywhere b names
// them, for an act that means the same, for a place that takes what is asked for, and
// where the question says more, for that, see held. Which place of b is the answer goes
// by the first three alone.
//
// A fact that denies what the question asks about tells of another act, so it answers
// nothing, and says who or what it is not.
// A question that names nobody has that third of no fact, and one that only asks what
// something is or has none for the act: a fact about anything says that much.
func fill(a, b Fact, verbs *Verbs) filled {
	const parts = 3
	about := 0.0
	if len(a.Nodes) > 0 {
		about = float64(count(a.Nodes, b.Names)) / float64(len(a.Nodes))
	}
	best := filled{fit: about / parts, most: 1}
	if a.Asks.Act.Asked != "" {
		return happened(a, b, best)
	}
	at := slices.IndexFunc(a.Asks.Places, func(p grammar.Place) bool { return p.Asked != "" && p.Asked != "why" })
	if at < 0 {
		return best
	}
	asked, verb := a.Asks.Places[at], grammar.Lemma(a.Asks.Act.Word)
	clear := !slices.ContainsFunc(a.Asks.Places, func(p grammar.Place) bool { return p.Unsure })
	// Whom it names counts already, so this is what else it says.
	says := slices.DeleteFunc(slices.Clone(a.Asks.Places), func(p grammar.Place) bool {
		return p.Asked != "" || slices.ContainsFunc(a.Nodes, spelledOf(p.Words).has)
	})
	whole := float64(parts + min(len(says), 1))
	top := about / whole
	denied := ""
	names := 0 // of the question in the small fact itself, where two fit alike
	for i, f := range b.Small {
		if a.about.Known() && a.about.Apart(b.When(i)) {
			continue // What was so in December answers nothing about November.
		}
		act := 0.0
		if !bare[verb] {
			act = grammar.SameAct(verb, f.Act.Word, verbs.near(verb, f.Act.Word))
		}
		// "What did Kraken stop listing?" asks for what is not listed any more.
		denies := f.Act.Not != a.Asks.Act.Not && (f.Act.Under == "" || grammar.Lemma(f.Act.Under) != grammar.Lemma(verb))
		open := f.Act.Time == grammar.Maybe // "Coinbase fears that Kraken runs Ink"
		in := count(a.Nodes, func(node string) bool {
			return slices.ContainsFunc(f.Places, func(p grammar.Place) bool { return spelledOf(p.Words).has(node) })
		})
		for _, places := range bothWays(a.Asks.Act, f) {
			held, against := held(says, places)
			against = against || turned(a, places)
			for _, p := range places {
				words := phrase(b.Words, p)
				if p.Back || words == "" || asks(a, words) {
					continue
				}
				takes := takes(asked, p)
				if denies {
					if denied == "" && about == 1 && takes >= half && (act >= half || bare[verb] && bare[grammar.Lemma(f.Act.Word)]) {
						denied = words
					}
					continue
				}
				fit := (about + act + takes) / parts
				if takes > 0 {
					top = max(top, (about+act+takes+held)/whole)
				}
				if order := cmp.Or(cmp.Compare(fit, best.fit), cmp.Compare(in, names)); order > 0 && takes > 0 {
					best = filled{words: words, fit: fit, whole: clear && !p.Unsure && !against && !open && about == 1 && act >= half && takes >= half}
					names = in
				}
			}
		}
	}
	best.fit, best.most, best.denied = top, 1, denied
	if bare[verb] {
		best.most = (whole - 1) / whole
	}
	return best
}

// bothWays is the places of f, and where f and the question's act asks both only say what
// something is, those turned round too: "The CEO is Jane Doe" and "Jane Doe is the CEO"
// are one fact.
func bothWays(asks grammar.Act, f grammar.Fact) [][]grammar.Place {
	out := [][]grammar.Place{f.Places}
	if grammar.Lemma(asks.Word) != "be" || grammar.Lemma(f.Act.Word) != "be" {
		return out
	}
	turned := slices.Clone(f.Places)
	for i, p := range turned {
		switch p.Part {
		case grammar.Doer:
			turned[i].Part = grammar.Object
		case grammar.Object:
			turned[i].Part = grammar.Doer
		}
	}
	return append(out, turned)
}

// turned says that whom the question a has do it has it done to them in a fact, or the
// other way round: "Ink runs on the OP Stack" says nothing of who runs Ink.
func turned(a Fact, in []grammar.Place) bool {
	core := func(p grammar.Place) bool {
		return p.On == grammar.Whole && !p.Unsure && len(p.Words) > 0 && (p.Part == grammar.Doer || p.Part == grammar.Object)
	}
	return slices.ContainsFunc(a.Asks.Places, func(q grammar.Place) bool {
		return core(q) && q.Asked == "" && !slices.ContainsFunc(in, func(p grammar.Place) bool {
			return core(p) && p.Part == q.Part
		}) && slices.ContainsFunc(in, func(p grammar.Place) bool { return core(p) && theSame(a, q, p) })
	})
}

// happened is what b says came of whom the question a names, "What happened to X?", or
// what they did, "What did X do?": an act that has them in the place a has them, which is
// either one where a leaves that open. What only is something tells nothing that happened.
func happened(a, b Fact, best filled) filled {
	const parts = 3
	of := slices.IndexFunc(a.Asks.Places, func(p grammar.Place) bool { return p.On == grammar.Whole && !p.When && len(p.Words) > 0 })
	if of < 0 {
		return best
	}
	who, about := a.Asks.Places[of], best.fit
	for i, f := range b.Small {
		if bare[grammar.Lemma(f.Act.Word)] || f.Act.Not || f.To == 0 || a.about.Known() && a.about.Apart(b.When(i)) {
			continue
		}
		from, to, in, clear := f.From, f.To, false, !who.Unsure
		for _, p := range f.Places {
			if p.On != grammar.Whole || p.Part != grammar.Doer && p.Part != grammar.Object {
				continue
			}
			if len(p.Words) > 0 && theSame(a, who, p) {
				in = in || who.Part == "" || who.Part == p.Part
				clear = clear && !p.Unsure
				continue
			}
			for _, w := range slices.Concat(p.Words, p.Amount) {
				from, to = min(from, w.From), max(to, w.To)
			}
		}
		// The first of two that fit alike is what the sentence tells.
		if fit := about + 2.0/parts; in && fit > best.fit {
			best = filled{words: b.Words[from:to], fit: fit, whole: clear && about*parts == 1 && settled(f.Act.Time), most: 1}
		}
	}
	return best
}

// theSame says that p names whom the place who of the question a does, or where it has no
// name, "the bridge", the same thing.
func theSame(a Fact, who, p grammar.Place) bool {
	if len(a.Nodes) > 0 {
		return slices.ContainsFunc(a.Nodes, spelledOf(p.Words).has)
	}
	return root(key(who.Words[who.Head].Text)) == root(key(p.Words[p.Head].Text))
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
	for w := range strings.FieldsFuncSeq(words, pieces) {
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
		if k := key(w.Text); k != "" {
			out.words, out.chance = append(out.words, k), append(out.chance, 1)
		}
	}
	return out
}

// held is how much of what a question says of the event, the $20 million of "When did Aave
// raise $20 million?", stands in the same places of a fact, from 0 to 1, and against says
// that one of them surely is another there. A place the fact leaves open is neither.
func held(says, in []grammar.Place) (share float64, against bool) {
	places := 0
	for _, a := range says {
		var best grammar.Alike
		found := false
		for _, b := range in {
			if a.Part != "" && b.Part != a.Part {
				continue
			}
			if is := grammar.SamePlace(a, b, nil); !found || is.Same-is.Other > best.Same-best.Other {
				best, found = is, true
			}
		}
		if found {
			places++
			share += best.Same - best.Other
			against = against || best.Other >= sure
		}
	}
	return max(0, share) / float64(max(places, 1)), against
}
