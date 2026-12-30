package graph

import (
	"slices"
	"strings"

	"ethertimes/internal/grammar"
	"ethertimes/internal/stories"
)

// Telling is how surely one small fact was told by another: the act, and the place of it
// that is found least. Both are from 0 to 1, and both 0 where something speaks against it.
type Telling struct{ Act, Places float64 }

// Known says that all of it was told. In doubt it is new: a new fact taken for known is
// lost, and a known one taken for new is only kept twice.
func (t Telling) Known() bool { return t.Act >= half && t.Places >= half }

// ButAct says that all but the act was told, so it hangs on whether two verbs say one thing.
func (t Telling) ButAct() bool { return t.Act < half && t.Places >= half }

// Told is how surely the small fact at i of a, with all it says, was told by the one at
// j of b, which the caller knows to be the earlier. b may say more. What fills a place
// makes no difference, a name, a thing, an amount and a day are held alike.
//
// Only a place that says who or what counts, so a fact with "it" in one is not known.
// One with a single place, or with neither a name nor an amount, "users move assets", says
// too little to be told from another like it, and so does "the bank said" without what it
// said, which is a small fact of its own. Where it names nobody, "the network processed 5
// million", whose it is stands around it, so the two have to be about the same names. What
// hangs on a thing, "reports that it was sold are false", nobody says is so. What only says
// what a thing is, "Paribu is an exchange", is no news either way and never known.
func Told(a Fact, i int, b Fact, j int, verbs *Verbs, rare grammar.Rare) Telling {
	now, before := a.Small[i], b.Small[j]
	verb := grammar.Lemma(now.Act.Word)
	if verb == "be" || len(now.Places) < 2 || now.Act.Not != before.Act.Not || settled(now.Act.Time) != settled(before.Act.Time) || a.over(now) || a.reported(now) || b.reported(before) {
		return Telling{}
	}
	least, dated, amount, name := 1.0, false, false, false
	for _, p := range now.Places {
		amount, name = amount || !p.When && len(p.Amount) > 0, name || !p.When && hasName(p)
		if p.When {
			dated = true
			continue
		}
		found := 0.0
		for _, q := range before.Places {
			if !crossed(end(now, p), end(before, q)) {
				found = max(found, grammar.SamePlace(p, q, rare).Told)
			}
		}
		if least = min(least, found); least == 0 {
			return Telling{}
		}
	}
	if !name && (!amount || !sameAbout(a, b, rare)) {
		return Telling{}
	}
	// The days come last, since reading them takes the longest. "Yesterday" is another
	// one on every page, so they are held as days, and as words only where nobody can say
	// which day it is.
	day, then := a.When(i), b.When(j)
	switch {
	case day.Apart(then) || dated && day.Known() && !covers(day, then):
		return Telling{}
	case dated && !day.Known():
		least = min(least, times(now, before, rare))
	}
	return Telling{Act: grammar.SameAct(verb, before.Act.Word, verbs.near(verb, before.Act.Word)), Places: least}
}

// over says that what small tells is another small fact of f: the "said" of "the bank said
// that it sold".
func (f Fact) over(small grammar.Fact) bool {
	return slices.ContainsFunc(f.Small, func(s grammar.Fact) bool { return s.Act.Under != "" && s.Act.Under == small.Act.Word })
}

// reported says that small hangs on a thing and no act of f, the "sold" of "reports that it
// was sold".
func (f Fact) reported(small grammar.Fact) bool {
	return small.Act.Under != "" && !slices.ContainsFunc(f.Small, func(s grammar.Fact) bool { return s.Act.Word == small.Act.Under })
}

// sameAbout says that b names at least half of what a names in its sentence and its title,
// each word counted by how rare it is.
func sameAbout(a, b Fact, rare grammar.Rare) bool {
	theirs := strings.Fields(strings.Join(slices.Concat(b.Nodes, b.Of), " "))
	all, both := 0.0, 0.0
	var had []string
	for _, w := range strings.Fields(strings.Join(slices.Concat(a.Nodes, a.Of), " ")) {
		if slices.Contains(had, w) {
			continue
		}
		had = append(had, w)
		weight := 1.0
		if rare != nil {
			weight = rare(w)
		}
		if all += weight; slices.Contains(theirs, w) {
			both += weight
		}
	}
	return all > 0 && both >= half*all
}

// covers says that then tells of no day outside day: "on the 13th" tells "in December",
// and "in December" does not tell "on the 13th".
func covers(day, then stories.Span) bool {
	return then.Known() && (day.From.IsZero() || !then.From.IsZero() && !then.From.Before(day.From)) &&
		(day.To.IsZero() || !then.To.IsZero() && !then.To.After(day.To))
}

// times is how surely every time now says was told by one before says, by their words.
func times(now, before grammar.Fact, rare grammar.Rare) float64 {
	least := 1.0
	for _, p := range now.Places {
		if !p.When {
			continue
		}
		found := 0.0
		for _, q := range before.Places {
			if q.When {
				found = max(found, grammar.SamePlace(p, q, rare).Told)
			}
		}
		least = min(least, found)
	}
	return least
}

// crossed says that one of two places is of who did it and the other of whom it was done to.
func crossed(p, q string) bool {
	return p == grammar.Doer && q == grammar.Object || p == grammar.Object && q == grammar.Doer
}

// end is the part of f that p is of: the cash of "a small amount of cash was taken" is of
// what was taken.
func end(f grammar.Fact, p grammar.Place) string {
	for range f.Places { // no more steps than places, whatever they say of each other
		if p.On == grammar.Whole {
			break
		}
		p = f.Places[p.On]
	}
	return p.Part
}
