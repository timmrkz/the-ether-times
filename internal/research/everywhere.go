package research

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A question nobody answered is asked of every sentence the app holds, whatever
// story brought it. Every other look keeps to pages that name whom the story is
// about, and an answer another story brought is mostly on a page that does not. Of
// 63 questions research had left open on 26 to 29 December 2026 it found an answer
// to two, as the other looks did, one of them another, and something that helps for
// 22 where they had it for 15. More of its sentences are about somebody else, 24 of
// 100 against 14. So nobody goes by what it finds: it stands on the tab Answers of
// Memory, where the user says whether it is right, and only then it is the answer,
// see review.Guided.

// EverywhereWay is the store.Choice.Way of a choice made here. Its hints are
// answersWay's, but closeness is of the sentence behind its page's title and the
// words count among all pages. The user's word on them is kept apart and is no
// lesson for when to go by any other pick, see memory.Trust.
const EverywhereWay = 2

// FromEverywhere says c is such a choice.
func FromEverywhere(c store.Choice) bool {
	return c.Kind == store.ChoiceAnswers && c.Way == EverywhereWay
}

const (
	// everywhereRead is how many sentences are held against a question by meaning.
	// With 500, 1,000 and 2,000 the right one was among the first four no more
	// often.
	everywhereRead = 200
	// everywhereMost is how many questions a run asks so.
	everywhereMost = 4
)

// askEverywhere asks each question still open as the run ends of all the app
// holds, but for the story's own pages, those the run read, what earlier briefs
// said themselves and changes to code. A question the model picks a sentence for
// stays open, with the choice for the user, and nothing Write is handed changes. One
// that has a pick for the user already, which only their own word speaks against,
// is not asked: it is likelier right.
func (r Run) askEverywhere(ctx context.Context, st *state, c *Counts) {
	if r.Archive.Len() == 0 {
		return
	}
	for _, q := range st.res.Questions {
		if c.Everywhere == everywhereMost || ctx.Err() != nil {
			return
		}
		about := store.AskedOf(st.id, q)
		if !st.unsettled(q) || slices.ContainsFunc(st.chose, func(c store.Choice) bool { return c.About == about && c.Best > 0 }) {
			continue
		}
		of := r.nearest(ctx, st, q, r.everywhere(st, q), func(p again) string {
			if title := st.titles[p.page]; title != "" {
				return title + " | " + p.words
			}
			return p.words
		})
		if len(of) == 0 {
			continue
		}
		c.Everywhere++
		choice, held, pick, ok := r.holds(ctx, st, c, q, of, EverywhereWay)
		if !ok || pick < 0 {
			continue
		}
		c.Offered++
		choice.Doubted = true
		st.chose = append(st.chose, choice)
		st.question(q.ID).Held = held
	}
}

// everywhere is the sentences of the archive with the rarest words of q that may
// answer it, the best first.
func (r Run) everywhere(st *state, q store.Question) []found {
	var all []again
	share := map[again]float64{}
	for _, s := range r.Archive.Said(q.Text, everywhereRead, func(p Page) bool {
		return p.Code || st.own[p.Link] || st.read(p.Link) || strings.HasPrefix(p.Link, earlierScheme)
	}) {
		link := s.page.Link
		st.titles[link], st.unnamed[link], st.days[link] = s.page.Title, st.neverNamed(link, s.page), s.page.At
		p := again{page: link, words: s.words}
		share[p] = s.share
		all = append(all, p)
	}
	may := st.mayAnswer(q)
	var out []found
	for _, p := range r.pressed(st, q, slices.DeleteFunc(all, func(p again) bool { return !may(p) })) {
		out = append(out, found{p, []float64{0, share[again{page: p.page, words: p.words}], 0}})
	}
	return out
}

// heldLine is one sentence of a page of the archive, and the share of a question's
// words it and its page's title have, each counted by how rare it is.
type heldLine struct {
	page  Page
	words string
	share float64
}

// Said is the most sentences of the archive that share the rarest words with
// question, the best first, none of a page skip says and none twice. The title of
// its page counts as said by every sentence of it: most name whom they are about
// there alone.
//
// It reads the pages in the order of what the words of the whole page would give,
// and no page that could not give one better than those it has.
func (a *Archive) Said(question string, most int, skip func(Page) bool) []heldLine {
	if a.Len() == 0 || most <= 0 {
		return nil
	}
	asked, whole := map[string]float64{}, 0.0
	could := map[int64]float64{}
	for _, w := range stories.Terms(question) {
		if _, had := asked[w]; had {
			continue
		}
		var in []int64
		for i, p := range a.parts {
			for _, ps := range p.terms[w] {
				if a.hidden[i] == nil || !a.hidden[i][ps.page] {
					in = append(in, at(i, ps.page))
				}
			}
		}
		rare := math.Log(1 + float64(a.n)/float64(max(len(in), 1)))
		asked[w] = rare
		whole += rare
		for _, k := range in {
			could[k] += rare
		}
	}
	pages := make([]int64, 0, len(could))
	for k := range could {
		pages = append(pages, k)
	}
	slices.SortFunc(pages, func(x, y int64) int { return cmp.Or(cmp.Compare(could[y], could[x]), cmp.Compare(x, y)) })
	type once struct{ title, words string }
	had := map[once]bool{}
	var out []heldLine
	for _, k := range pages {
		if len(out) == most && could[k]/whole <= out[most-1].share {
			break
		}
		page := a.parts[k>>32].pages[k&(1<<32-1)]
		if skip != nil && skip(page) {
			continue
		}
		for _, l := range linesOf(page.Title, page.Text) {
			words := factOf(cmp.Or(l.fact, l.text))
			if words == "" || store.Tabled(l.text) || had[once{page.Title, words}] {
				continue
			}
			had[once{page.Title, words}] = true
			share, met := 0.0, map[string]bool{}
			for _, text := range [...]string{page.Title, words} {
				for _, w := range stories.Terms(text) {
					if rare, is := asked[w]; is && !met[w] {
						met[w] = true
						share += rare / whole
					}
				}
			}
			if share == 0 || len(out) == most && share <= out[most-1].share {
				continue
			}
			at, _ := slices.BinarySearchFunc(out, share, func(s heldLine, share float64) int {
				if s.share >= share {
					return -1
				}
				return 1
			})
			out = slices.Insert(out, at, heldLine{page, words, share})
			out = out[:min(len(out), most)]
		}
	}
	return out
}
