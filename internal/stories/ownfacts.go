package stories

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Research keeps facts of pages that tell of something else. For "Swarm is
// coming home to Ethereum", 22 December 2026, 28 of its 29 facts did, a
// framework for swarms of AI agents and the prices of the day among them, and 7
// of its 8 drafts told of the framework. A fact is of the story where its page
// is about it, and that the embedding model can say: the page's facts as one
// point, beside the point of what the story's own items say.
//
// Tried on 20 stories sent from 21 to 26 December 2026, 520 facts, each read
// and put down as the story's own or not before its page was measured. Any fact
// of the story lies closer than any other in 94 of 100 pairs. Held against the
// headline alone, a fact by itself, it was 71.

// ownFrom is how close a page lies to its story from where its facts are the
// story's. Set on 12 of the 20 stories, it keeps 94 % of their own facts and
// leaves 77 % of the others, and on the 8 it was not set on 82 % and 88 %.
const ownFrom = 0.40

// middleOf is how many items of the brief give the middle of its points. News of
// one trade all lies on one side of the space, so without it everything is
// close to everything. 16 did as well as 256.
const middleOf = 32

// The most of the texts that are asked about: what a page or a post is about it
// says at its start.
const (
	ownRunes, middleRunes = 1200, 600
	ownItems              = 8
)

// Apart is a page that lies too far from its story, how close it is and how
// many facts it gave.
type Apart struct {
	Page  string  `json:"page"`
	Close float64 `json:"close"`
	Facts int     `json:"facts"`
}

// OwnFacts is the research of s, a story of a brief of items, without the facts
// of the pages that lie apart from it, and those pages. A page a bridge goes to
// stays, and so does the reason: those were looked for, and often on a page about
// something else. So does what answers the user's note, where its page lies close
// to what the note asks. That a fact answers it only the language model says, and
// in the user's run of 27 December 2026 it had closed "What are the details of the
// Swarm postage batch?" with a standard for quantum safe wallets. All 6 of 24
// drafts that still told of another matter told such an answer. What is left out
// marks the background as untold, since it was written from it.
func OwnFacts(ctx context.Context, embed Embed, items []store.Item, s store.Story) (store.Research, []Apart, error) {
	found := *s.Research
	var texts []string
	said := slices.DeleteFunc(slices.Clone(items), func(it store.Item) bool {
		return it.Kind == "finding" || strings.TrimSpace(meaningText(it)) == ""
	})
	for i := range min(middleOf, len(said)) {
		texts = append(texts, runes.Prefix(meaningText(said[i*len(said)/min(middleOf, len(said))]), middleRunes))
	}
	middle := len(texts)
	for _, it := range said {
		if slices.Contains(s.Told(), it.ID) && len(texts) < middle+ownItems {
			texts = append(texts, runes.Prefix(meaningText(it), ownRunes))
		}
	}
	own := len(texts)
	var pages []string
	by := map[string][]string{}
	for _, f := range found.Facts {
		if by[f.Page] == nil {
			pages = append(pages, f.Page)
		}
		by[f.Page] = append(by[f.Page], f.Words())
	}
	// Told from a dashboard's numbers alone, the story has no words to be near.
	if own == middle || len(pages) == 0 {
		return found, nil, nil
	}
	for _, p := range pages {
		texts = append(texts, runes.Prefix(strings.Join(by[p], " "), ownRunes))
	}
	asked := len(texts)
	noted := slices.DeleteFunc(slices.Clone(found.Questions), func(q store.Question) bool { return !noteAsks(q) })
	for _, q := range noted {
		texts = append(texts, runes.Prefix(q.Text, middleRunes))
	}
	points, err := embed(ctx, texts)
	if err != nil {
		return found, nil, err
	}
	if len(points) != len(texts) {
		return found, nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	centre := sumOf(points[:middle], nil, 1/float64(middle))
	story := unit(sumOf(points[middle:own], centre, 1))
	// at is the point of the text i as seen from the middle.
	at := func(i int) []float64 { return unit(sumOf(points[i:i+1], centre, 1)) }
	var apart []Apart
	for i, p := range pages {
		if close := dot(at(own+i), story); close < ownFrom {
			apart = append(apart, Apart{Page: p, Close: close})
		}
	}
	// answers says f, a fact of the page apart[i], answers a question of the
	// note its page is close to.
	answers := func(i int, f store.Fact) bool {
		page := at(own + slices.Index(pages, apart[i].Page))
		for j, q := range noted {
			if toldFor(q, f) && dot(page, at(asked+j)) >= ownFrom {
				return true
			}
		}
		return false
	}
	why, hasWhy := found.Why()
	found.Facts = slices.DeleteFunc(slices.Clone(found.Facts), func(f store.Fact) bool {
		i := slices.IndexFunc(apart, func(a Apart) bool { return a.Page == f.Page })
		if i < 0 || hasWhy && f.ID == why.ID ||
			slices.ContainsFunc(found.Bridges, func(b store.Bridge) bool { return b.Page == f.Page }) ||
			answers(i, f) {
			return false
		}
		apart[i].Facts++
		found.Untold = true
		return true
	})
	return found, slices.DeleteFunc(apart, func(a Apart) bool { return a.Facts == 0 }), nil
}

// sumOf is the sum of points, each of unit length once seen from centre, or as
// it is with none, times by.
func sumOf(points [][]float32, centre []float64, by float64) []float64 {
	sum := make([]float64, len(points[0]))
	for _, p := range points {
		at := make([]float64, len(sum))
		for i := range at {
			at[i] = float64(p[i])
			if centre != nil {
				at[i] -= centre[i]
			}
		}
		if centre != nil {
			at = unit(at)
		}
		for i := range at {
			sum[i] += at[i] * by
		}
	}
	return sum
}

// dot is how close two points of unit length are.
func dot(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

// unit is p at length one, and p where it has none.
func unit(p []float64) []float64 {
	n := 0.0
	for _, x := range p {
		n += x * x
	}
	if n == 0 {
		return p
	}
	n = math.Sqrt(n)
	out := make([]float64, len(p))
	for i, x := range p {
		out[i] = x / n
	}
	return out
}
