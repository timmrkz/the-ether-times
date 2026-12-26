package quality

import (
	"cmp"
	"slices"
	"strings"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Page is what the tab Briefs of the Performance page shows.
type Page struct {
	// Briefs are those that went out, the oldest first.
	Briefs []Brief `json:"briefs"`
	// Measures are what is counted of each, in the order of measured.
	Measures []Measure `json:"measures"`
}

// Measure is one thing counted of every brief, a point for each of
// Page.Briefs in their order.
type Measure struct {
	Key    string  `json:"key"`
	Points []Point `json:"points"`
	// Usual is the point in the middle of every brief but the last, also
	// of those before the ones on the page, with an Of of 0 until there
	// are enough to say, see usualFrom.
	Usual Point `json:"usual"`
}

// Point is a measure of one brief: Value of Of, 5 of 8 stories, or a
// Value that is the average of Of blurbs. Of is 0 where there was nothing
// to count.
type Point struct {
	Value float64 `json:"value"`
	Of    int     `json:"of"`
}

// share is how high the point is beside others: its part of Of, or for an
// average the value itself.
func (p Point) share(average bool) float64 {
	if average || p.Of == 0 {
		return p.Value
	}
	return p.Value / float64(p.Of)
}

// The measures, by their Key.
const (
	// Areas is how many of the sections of a brief its stories are of.
	Areas = "areas"
	// Mix is how many stories came from a dashboard's numbers or the
	// user's bookmarks, the rest from the news.
	Mix = "mix"
	// New is how many stories tell of nobody told of before, see
	// Story.Told, and Sources how many different ones the stories link to.
	New     = "new"
	Sources = "sources"
	// Words is how many words of a blurb the user changed, and Headlines
	// and Blurbs how many of each went out as the model wrote them.
	Words     = "words"
	Headlines = "headlines"
	Blurbs    = "blurbs"
	// Facts is how many sentences of the drafts the fact check put right.
	Facts = "facts"
)

// measured is every measure, in the order of the page, what it counts of a
// brief and whether that is an average.
var measured = []struct {
	key     string
	average bool
	of      func(b *Brief) Point
}{
	{Areas, false, func(b *Brief) Point {
		return Point{float64(different(b, func(s *Story) string { return s.Area })), len(stories.Sections)}
	}},
	{Mix, false, func(b *Brief) Point {
		return count(b, func(s *Story) (int, int) { return one(s.Kind != stories.KindNews), 1 })
	}},
	{New, false, func(b *Brief) Point { return count(b, func(s *Story) (int, int) { return one(s.Told == nil), 1 }) }},
	{Sources, false, func(b *Brief) Point {
		p := count(b, func(s *Story) (int, int) { return 0, one(s.From != "") })
		p.Value = float64(different(b, func(s *Story) string { return s.From }))
		return p
	}},
	{Words, true, func(b *Brief) Point {
		p := edits(b, func(e *Edit) int { return e.Changed })
		if p.Of > 0 {
			p.Value /= float64(p.Of)
		}
		return p
	}},
	{Headlines, false, func(b *Brief) Point { return edits(b, func(e *Edit) int { return one(e.Headline) }) }},
	{Blurbs, false, func(b *Brief) Point { return edits(b, func(e *Edit) int { return one(e.Blurb) }) }},
	{Facts, false, func(b *Brief) Point { return count(b, func(s *Story) (int, int) { return s.Mended, s.Checked }) }},
}

// usualFrom is how many briefs before the last there have to be until
// what is usual is said, as many as the times of a run need, see
// timings.Measure.
const usualFrom = 3

// PageOf is the page of the newest shown of briefs, the oldest first, all
// that is known of the sources by srcs. The briefs before them say what
// their stories told of already, and what is usual.
func PageOf(briefs []Brief, srcs map[int64]store.Source, shown int) Page {
	// The briefs are shared, see store.PerBrief, so what is said of one
	// beside the others is written into a copy.
	briefs = slices.Clone(briefs)
	for i := range briefs {
		briefs[i].Stories = slices.Clone(briefs[i].Stories)
		for j := range briefs[i].Stories {
			s := &briefs[i].Stories[j]
			if s.main.URL != "" {
				s.From = thebrief.Credit(s.main, srcs[s.main.Source])
			}
			s.Told = toldBefore(briefs[:i+1], j)
		}
	}
	from := max(0, len(briefs)-shown)
	page := Page{Briefs: briefs[from:], Measures: make([]Measure, len(measured))}
	for i, m := range measured {
		all := make([]Point, len(briefs))
		for j := range briefs {
			all[j] = m.of(&briefs[j])
		}
		page.Measures[i] = Measure{Key: m.key, Points: all[from:], Usual: usual(all, m.average)}
	}
	return page
}

// usual is the point in the middle of all but the last, the lower of two,
// and none until usualFrom of them counted something.
func usual(all []Point, average bool) Point {
	before := slices.DeleteFunc(slices.Clone(all[:max(0, len(all)-1)]), func(p Point) bool { return p.Of == 0 })
	if len(before) < usualFrom {
		return Point{}
	}
	slices.SortStableFunc(before, func(a, b Point) int { return cmp.Compare(a.share(average), b.share(average)) })
	return before[(len(before)-1)/2]
}

// toldBefore is who the story at at of the last of briefs tells of that
// was told of already: by a story over it, or by one of the Recent briefs
// before, the newest first.
func toldBefore(briefs []Brief, at int) *Told {
	last := len(briefs) - 1
	names := briefs[last].Stories[at].names
	for i := last; i >= max(0, last-Recent); i-- {
		before := briefs[i].Stories
		if i == last {
			before = before[:at]
		}
		for _, s := range before {
			for _, name := range names {
				if slices.ContainsFunc(s.names, func(n string) bool { return strings.EqualFold(n, name) }) {
					return &Told{Name: name, At: briefs[i].At}
				}
			}
		}
	}
	return nil
}

// different is how many different words of gives for the stories of b, ""
// for none.
func different(b *Brief, of func(s *Story) string) int {
	seen := map[string]bool{}
	for i := range b.Stories {
		if w := of(&b.Stories[i]); w != "" {
			seen[w] = true
		}
	}
	return len(seen)
}

// count adds up what of gives for each story of b, how many of how many.
func count(b *Brief, of func(s *Story) (n, all int)) Point {
	var p Point
	for i := range b.Stories {
		n, all := of(&b.Stories[i])
		p.Value += float64(n)
		p.Of += all
	}
	return p
}

// edits adds up what of gives for the stories of b that were written by
// the model, and how many those are.
func edits(b *Brief, of func(e *Edit) int) Point {
	return count(b, func(s *Story) (int, int) {
		if s.Edit == nil {
			return 0, 0
		}
		return of(s.Edit), 1
	})
}

func one(is bool) int {
	if is {
		return 1
	}
	return 0
}
