package stories

import (
	"context"
	"errors"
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
// headline alone, a fact by itself, it was 71. How the drafts came out on the
// user's Mac is in docs/decisions/2026-12-27-facts-of-other-stories.md.

// ownFrom is how close a page lies to its story from where its facts are the
// story's. Set on 12 of the 20 stories, it keeps 94 % of their own facts and
// leaves 77 % of the others, and on the 8 it was not set on 82 % and 88 %.
const ownFrom = 0.40

// middleOf is how many items of the brief give the middle of its points. News of
// one trade all lies on one side of the space, so without it everything is
// close to everything. 16 did as well as 256, and with fewer beside the story
// nothing is measured: the middle of a few is about what those few are about.
const middleOf, middleLeast = 32, 16

// The most of the texts that are asked about: what a page or a post is about it
// says at its start.
const (
	ownRunes, middleRunes = 1200, 600
	ownItems              = 8
)

// ErrUnmeasured is a story there is nothing to measure by: no embedding model,
// no words of its own, or a brief of too few items.
var ErrUnmeasured = errors.New("nothing to measure a page by")

// MarkApart is found, the research of s, a story of a brief of items, with each
// fact marked whose page lies apart from the story, see store.Fact.Apart, and
// each other one not. A page the story's items or the user's note link to is its
// own, however far it lies: "ethbench.ai" says little of the news it is the subject of. clean gives
// a link as research writes a page.
//
// A fact that answers the user's note is the story's where its page lies close
// to what the note asks. That it answers only the language model says, and in
// the user's run of 27 December 2026 it had closed "What are the details of the
// Swarm postage batch?" with a standard for quantum safe wallets. 6 of 24 drafts
// told such an answer.
//
// With an error found is as it was given, ErrUnmeasured among them.
func MarkApart(ctx context.Context, embed Embed, items []store.Item, s store.Story, found store.Research, clean func(link string) string) (store.Research, error) {
	linked := map[string]bool{}
	for _, link := range NoteLinks(s.Note) {
		linked[clean(link)] = true
	}
	for _, it := range items {
		if !slices.Contains(s.Told(), it.ID) {
			continue
		}
		linked[clean(it.URL)] = true
		for _, link := range it.Links {
			linked[clean(link)] = true
		}
		for _, l := range it.Linked {
			linked[clean(l.URL)] = true
		}
	}
	var pages []string
	by := map[string][]string{}
	for _, f := range found.Facts {
		if linked[f.Page] {
			continue
		}
		if by[f.Page] == nil {
			pages = append(pages, f.Page)
		}
		by[f.Page] = append(by[f.Page], f.Words())
	}
	var texts []string
	for _, p := range pages {
		texts = append(texts, runes.Prefix(strings.Join(by[p], " "), ownRunes))
	}
	asked := len(texts)
	noted := slices.DeleteFunc(slices.Clone(found.Questions), func(q store.Question) bool { return !noteAsks(q) })
	if len(pages) > 0 {
		for _, q := range noted {
			texts = append(texts, runes.Prefix(q.Text, middleRunes))
		}
	}
	story, at, err := measured(ctx, embed, items, saidOf(items, s), texts)
	if err != nil {
		return found, err
	}
	found.Facts = slices.Clone(found.Facts)
	for i := range found.Facts {
		found.Facts[i].Apart = false
	}
	if len(pages) == 0 {
		return found, nil
	}
	// answers says the fact f of page answers a question of the note page is
	// close to.
	answers := func(f store.Fact, page []float64) bool {
		for j, q := range noted {
			if toldFor(q, f) && dot(page, at[asked+j]) >= ownFrom {
				return true
			}
		}
		return false
	}
	for i, f := range found.Facts {
		n := slices.Index(pages, f.Page)
		if n < 0 || slices.ContainsFunc(f.Also, func(link string) bool { return linked[link] }) {
			continue
		}
		page := at[n]
		found.Facts[i].Apart = dot(page, story) < ownFrom && !answers(f, page)
	}
	return found, nil
}

// saidOf is what the own items of the story s of a brief of items say, the first
// ownItems of them: none where it is told from a dashboard's numbers or a link
// alone.
func saidOf(items []store.Item, s store.Story) []string {
	var own []string
	for _, it := range items {
		if it.Kind != "finding" && slices.Contains(s.Told(), it.ID) && wordCount(it) > 0 && len(own) < ownItems {
			own = append(own, runes.Prefix(meaningText(it), ownRunes))
		}
	}
	return own
}

// measured is where a story of a brief of items lies, by own, what it says, and
// where each of texts does, all seen from the middle of the brief, so
// dot says how close they are. ErrUnmeasured where there is nothing to measure
// by, whatever texts are.
func measured(ctx context.Context, embed Embed, items []store.Item, own, texts []string) (story []float64, at [][]float64, err error) {
	// say are the items that say anything, a link alone too.
	var say, ask []string
	for _, it := range items {
		if it.Kind != "finding" && strings.TrimSpace(meaningText(it)) != "" {
			say = append(say, runes.Prefix(meaningText(it), middleRunes))
		}
	}
	if embed == nil || len(own) == 0 || len(say) < middleLeast+len(own) {
		return nil, nil, ErrUnmeasured
	}
	if len(texts) == 0 {
		return nil, nil, nil
	}
	middle := min(middleOf, len(say))
	for i := range middle {
		ask = append(ask, say[i*len(say)/middle])
	}
	ask = append(append(ask, own...), texts...)
	points, err := embed(ctx, ask)
	if err != nil {
		return nil, nil, err
	}
	if len(points) != len(ask) {
		return nil, nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(ask))
	}
	centre := sumOf(points[:middle], nil, 1/float64(middle))
	story = unit(sumOf(points[middle:middle+len(own)], centre, 1))
	for i := middle + len(own); i < len(points); i++ {
		at = append(at, unit(sumOf(points[i:i+1], centre, 1)))
	}
	return story, at, nil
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

// FromTheMiddle says how close any two of points lie as seen from the middle of
// them all, from -1 to 1, for texts of one trade, see middleOf.
func FromTheMiddle(points [][]float32) func(i, j int) float64 {
	centre := sumOf(points, nil, 1/float64(len(points)))
	at := make([][]float64, len(points))
	for i := range points {
		at[i] = unit(sumOf(points[i:i+1], centre, 1))
	}
	return func(i, j int) float64 { return dot(at[i], at[j]) }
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
