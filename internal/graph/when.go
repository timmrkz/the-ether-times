package graph

import (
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
	var on stories.Span
	for _, p := range small.Places {
		if !p.When {
			continue
		}
		from, to := len(f.Words), 0
		for _, words := range [][]grammar.Word{p.Words, p.Amount} {
			for _, w := range words {
				from, to = min(from, w.From), max(to, w.To)
			}
		}
		if from >= to {
			continue
		}
		s := stories.SpanOf(f.Words, from, to, f.Day, small.Act.Time == grammar.Coming)
		if !on.Known() {
			on = s
		} else {
			on = on.Within(s)
		}
	}
	return on
}

// whenOf is when what f tells by act was or will be so.
func (f Fact) whenOf(act grammar.Act) stories.Span {
	var on stories.Span
	for i, small := range f.Small {
		if s := f.When(i); s.Known() && root(small.Act.Word) == root(act.Word) {
			if !on.Known() {
				on = s
			} else {
				on = on.Within(s)
			}
		}
	}
	return on
}
