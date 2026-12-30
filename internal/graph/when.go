package graph

import (
	"slices"

	"ethertimes/internal/grammar"
	"ethertimes/internal/stories"
)

// When is the days on which the small fact at i of f was or will be so, by its own words,
// read from the day its page is of. It is not known where the fact says none: the day of
// a page is when it was told, not when it happened, and is no stand-in for it.
//
// It is worked out each time and kept nowhere, so a page whose day is put right puts
// right every "yesterday" on it.
func (f Fact) When(i int) stories.Span {
	small := f.Small[i]
	times := stories.TimesIn(f.Words, f.Day, small.Act.Time)
	return stories.SpanOf(slices.DeleteFunc(times, func(t stories.Time) bool {
		return !slices.ContainsFunc(small.Places, func(p grammar.Place) bool { return dates(p, t) })
	}))
}

// dates says that p is where a small fact has the time t. The parser misses some, "On
// October 8th", so a place of the act whose every word is of the time is one too, but not
// "the April 2026 exploit", which happened then while the fact need not have.
func dates(p grammar.Place, t stories.Time) bool {
	words := slices.Concat(p.Words, p.Amount)
	if p.When {
		return slices.ContainsFunc(words, func(w grammar.Word) bool { return t.Meets(w.From, w.To) })
	}
	return (p.On == grammar.Whole || p.Part == "on") && len(words) > 0 &&
		!slices.ContainsFunc(words, func(w grammar.Word) bool { return !t.Meets(w.From, w.To) })
}

// whenOf is when what f tells by act was or will be so.
func (f Fact) whenOf(act grammar.Act) stories.Span {
	for i, small := range f.Small {
		if s := f.When(i); s.Known() && root(small.Act.Word) == root(act.Word) {
			return s
		}
	}
	return stories.Span{}
}

// askedOf is the days a question asks about, "in November", from its Day, the day it is
// asked. None where it names no day, so also where when is what it asks for.
//
// Every fact is kept with its own days, and the question picks among them. Of 80 pairs
// told of one act with another value, the later one replaced the earlier for 7, and for
// 46 both stayed true, so no fact is ever taken away because a later one says otherwise.
func (f Fact) askedOf() stories.Span {
	return stories.SpanOf(stories.TimesIn(f.Words, f.Day, f.Asks.Act.Time))
}
