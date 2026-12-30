package graph

import (
	"slices"
	"time"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// When is the days on which the small fact at i of f was or will be so, by its own words,
// read from the day its page is of. It is not known where the fact says none: the day of
// a page is when it was told, not when it happened, and is no stand-in for it.
//
// It is worked out each time and kept nowhere, so a page whose day is put right puts
// right every "yesterday" on it. One the app was given whole has the days it was given.
func (f Fact) When(i int) stories.Span {
	small := f.Small[i]
	if at := i - (len(f.Small) - len(f.Given)); at >= 0 {
		return daysOf(f.Given[at])
	}
	return whenIn(f.Words, f.Day, small)
}

// whenIn is the days the act of small has in text, told or asked on day.
func whenIn(text string, day time.Time, small grammar.Fact) stories.Span {
	return stories.SpanOf(slices.DeleteFunc(stories.TimesIn(text, day, small.Act.Time), func(t stories.Time) bool {
		return !slices.ContainsFunc(small.Places, func(p grammar.Place) bool { return dates(p, t) })
	}))
}

// daysOf is the days g is about, none where nobody told them.
func daysOf(g store.Given) stories.Span {
	if g.To.IsZero() {
		return stories.Span{}
	}
	to := g.To.Truncate(24 * time.Hour)
	return stories.Span{From: to.AddDate(0, 0, 1-max(1, g.Days)), To: to}
}

// dates says that p is where the act of a small fact has the time t. That of a thing, "the
// May 2 exploit", is not when the pool was frozen after it.
func dates(p grammar.Place, t stories.Time) bool {
	return p.When && p.On == grammar.Whole && slices.ContainsFunc(p.Words, func(w grammar.Word) bool { return t.Meets(w.From, w.To) })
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
