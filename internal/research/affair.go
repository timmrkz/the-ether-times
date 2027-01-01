package research

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Where an affair ends. The numbers were set by looking at some twenty stories on a copy of the
// pages kept until 27 December 2026, by the session that built it, and by no count.
const (
	// A word holds a story together when few pages have it, rareLeast, about 5 of 100, and
	// more so the more often the story says it, holdsLeast.
	rareLeast  = 3.0
	holdsLeast = 4.0
	// A page is near when it has nearLeast of what the nearWords heaviest words of the
	// story weigh, and nearHalf of what the three nearest pages have, so an affair ends
	// where the next page lies clearly further off.
	nearWords = 12
	nearLeast = 0.38
	nearHalf  = 0.55
	// It names one of the namesMost heaviest names among those words that any page has, where
	// there are any: two pacts about tokens in South Korea share most words and are two affairs.
	namesMost = 3
	// A long page touches everything a little, so one of more than longPage words counts
	// for less, by longLess, the longer it is.
	longPage = 400
	longLess = 0.4
	// affairMost is the most pages beside the story's own, since each is taken apart.
	affairMost = 24
)

// Lens is what the app knows of the affair of own, the pages of one story, as things and
// the bridges between them: own first, then the pages of the archive that tell of the same,
// the nearest first. A page out after by is left out, so a story never knows what came later,
// and one that says no day is taken. What an earlier brief told is none, since a language
// model wrote it, and neither is a change to code. It is worked out each time and kept nowhere.
// See docs/decisions/2027-01-01-a-story-is-a-lens-on-memory.md.
func (a *Archive) Lens(own []Page, by time.Time) *graph.Web {
	facts := graph.TakeAll(factsIn(own))
	return graph.New(slices.Concat(facts, graph.TakeAll(factsIn(a.affair(own, facts, by))))).Web()
}

// affair is the pages nearest to own, whose facts are given, the nearest first.
func (a *Archive) affair(own []Page, facts []graph.Fact, by time.Time) []Page {
	if a.Len() == 0 {
		return nil
	}
	mine := map[string]bool{}
	for _, p := range own {
		mine[p.Link] = true
	}
	// whole is what the heaviest words weigh, could what those of each page do, and about
	// is the pages that name whom the story is about. A story of no name asks for none.
	whole, could := 0.0, map[int64]float64{}
	names, about := 0, map[int64]bool{}
	for i, h := range a.holding(facts, mine) {
		if i < nearWords {
			whole += h.weighs
		}
		subject := h.name && len(h.in) > 0 && i < nearWords && names < namesMost
		if subject {
			names++
		}
		for _, k := range h.in {
			could[k] += h.weighs
			about[k] = about[k] || subject
		}
	}
	type near struct {
		page  Page
		words int
		share float64
	}
	// What the same link has in several parts is one page, the one of the most words.
	fullest := map[string]near{}
	for k, sum := range could {
		p := a.at(k)
		if names > 0 && !about[k] || p.Code || strings.HasPrefix(p.Link, earlierScheme) || p.At.After(by) {
			continue
		}
		words := a.parts[k>>32].lens[k&(1<<32-1)]
		if words > fullest[p.Link].words {
			fullest[p.Link] = near{p, words, sum / math.Pow(max(1, float64(words)/longPage), longLess)}
		}
	}
	var all []near
	for _, n := range fullest {
		if n.share >= nearLeast*whole {
			all = append(all, n)
		}
	}
	slices.SortFunc(all, func(x, y near) int {
		return cmp.Or(cmp.Compare(y.share, x.share), y.page.At.Compare(x.page.At), cmp.Compare(x.page.Link, y.page.Link))
	})
	nearest := 0.0
	three := all[:min(3, len(all))]
	for _, n := range three {
		nearest += n.share / float64(len(three))
	}
	var out []Page
	for _, n := range all[:min(affairMost, len(all))] {
		if n.share >= nearHalf*nearest {
			out = append(out, n.page)
		}
	}
	return out
}

// holdsIt is a word that holds a story together, what it weighs, the other pages that have
// it, and whether the story mostly says it as a name.
type holdsIt struct {
	word   string
	weighs float64
	in     []int64
	name   bool
}

// holding is the words that hold a story of these facts together, the heaviest first: those
// of its things, since what is done and when is said of many.
func (a *Archive) holding(facts []graph.Fact, mine map[string]bool) []holdsIt {
	type said struct{ facts, named int }
	all := map[string]said{}
	for _, f := range facts {
		in := map[string]bool{}
		for _, t := range f.Things {
			if t.When {
				continue
			}
			for _, w := range t.Words {
				for _, term := range stories.Terms(w.Text) {
					in[term] = in[term] || w.Name >= 0.5
				}
			}
		}
		for w, name := range in {
			s := all[w]
			s.facts++
			if name {
				s.named++
			}
			all[w] = s
		}
	}
	var out []holdsIt
	for w, s := range all {
		in := slices.DeleteFunc(a.having(w), func(k int64) bool { return mine[a.at(k).Link] })
		rare := a.rareIn(len(in))
		if weighs := rare * math.Sqrt(float64(s.facts)); rare > rareLeast && weighs > holdsLeast {
			out = append(out, holdsIt{w, weighs, in, 2*s.named > s.facts})
		}
	}
	slices.SortFunc(out, func(x, y holdsIt) int { return cmp.Or(cmp.Compare(y.weighs, x.weighs), cmp.Compare(x.word, y.word)) })
	return out
}

// factsIn is the sentences of pages, each once a page, as facts to take apart. A question
// says nothing, and a row of a table has lost the names of its columns.
func factsIn(pages []Page) []graph.Fact {
	var out []graph.Fact
	for _, p := range pages {
		had := map[string]bool{}
		add := func(words string) {
			if words == "" || had[words] || strings.HasSuffix(words, "?") {
				return
			}
			had[words] = true
			out = append(out, graph.Fact{ID: store.Sentence{Words: words, Page: p.Link}.ID(), Words: words, Page: p.Link, Title: p.Title, Day: p.At})
		}
		if !strings.Contains(p.Text, p.Title) {
			add(factOf(p.Title))
		}
		for _, l := range linesOf(p.Title, p.Text) {
			if !store.Tabled(l.text) {
				add(factOf(cmp.Or(l.fact, l.text)))
			}
		}
	}
	return out
}
