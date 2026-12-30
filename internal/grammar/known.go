package grammar

import (
	"slices"
	"strings"
	"unicode"
)

// Known is a small fact somebody knows whole, so its places are given and not found in
// a sentence: of whom, what is said of it, what that is and how it was worked out,
// "Ink", "fees", "$1.28 million" and "the mean of 7 days". Any may be empty.
type Known struct{ Of, What, Is, As string }

// How is the part of a place that says how what is told was worked out.
const How = "as"

// Fact is p as the fact Facts would find in "the fees of Ink are $1.28 million", so
// nobody who holds two facts against each other asks where one came from. in is the
// text it is told in: what stands there has its bytes, and what doesn't has none.
func (p Known) Fact(in string) Fact {
	out := Fact{Act: Act{Word: isAct, Time: Now}}
	of := Whole
	if p.What != "" {
		out.Places, of = append(out.Places, given(Doer, Whole, p.What, in, false)), 0
	}
	switch {
	case p.Of == "":
	case of == Whole:
		out.Places = append(out.Places, given(Doer, Whole, p.Of, in, true))
	default:
		out.Places = append(out.Places, given("of", of, p.Of, in, true))
	}
	if p.Is != "" {
		out.Places = append(out.Places, given(Object, Whole, p.Is, in, false))
	}
	if p.As != "" {
		out.Places = append(out.Places, given(How, Whole, p.As, in, false))
	}
	return out
}

// given is the place told by text, which stands in in or doesn't.
func given(part string, on int, text, in string, name bool) Place {
	at := strings.Index(in, text)
	out := Place{Part: part, On: on}
	for _, w := range words(text) {
		x := Word{Text: w.text}
		if at >= 0 {
			x.From, x.To = at+w.from, at+w.to
		}
		if name || strings.IndexFunc(w.text, unicode.IsUpper) == 0 {
			x.Name = surely
		}
		if part == Object && amounts(w.text) {
			out.Amount = append(out.Amount, x)
		} else if strings.ContainsFunc(w.text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			out.Words = append(out.Words, x)
		}
	}
	out.Head = max(0, len(out.Words)-1)
	switch {
	case len(out.Amount) > 0:
		out.Kinds.Amount = 1
	case slices.ContainsFunc(out.Words, func(w Word) bool { return w.Name >= maybe }):
		out.Kinds.Name = 1
	default:
		out.Kinds.Thing = 1
	}
	return out
}

// amounts says that a word is part of how much: a number, a sign of money, a share or
// what a number is counted in, "million".
func amounts(w string) bool {
	w = strings.ToLower(w)
	_, _, is := number(w)
	return is || moneys[w] != "" || slices.Contains(shares, w) || magnitude[w] != 0
}
