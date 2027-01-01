package research

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"ethertimes/engine/trace"
	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Memory is what the app has kept: every item, what earlier briefs ran, and each
// fact research found for any story. Every question is asked of it once in a run, beside
// the pages of the next turn, while those load, so it costs no turn. The questions of a
// story's first research come up as its first pages are read, and are asked beside the
// second. What memory has for one waits until those pages and the tools were heard, see
// lookAgain, and before the next pages are chosen or the web is paid, it is taken up.
//
// What it finds about the story itself is an answer, as a sentence of the story's
// pages is. An answer another story brought mostly stands on a page that never names
// this one. Of 63 questions research had left open on 26 to 29 December 2026 such
// sentences answered two, and helped with 22 where the others had for 15, and more
// of them are about somebody else, 24 of 100 against 14. So nobody goes by one yet:
// it stands on the tab Answers of Memory, where the user says whether it is right,
// see FromEverywhere, and what they say teaches when to go by the next.

const (
	// rememberMost is how many questions are asked of memory at a time.
	rememberMost = 4
	// rememberRead is how many sentences are held against a question by meaning.
	// With 500, 1,000 and 2,000 the right one was among the first four no more
	// often.
	rememberRead = 200
	// rememberNamed is how many facts that name what the question names are among
	// them, whatever other words they use.
	rememberNamed = 40
)

// everywhereWay is the store.Choice.Way of picks from memory for a day, on 29 December
// 2026, when it was asked for them apart from every other place.
const everywhereWay = 2

// AnswerHints is what was known of the option at of c, a choice of an answer, as
// answersWay counts it, whatever way it was made, and nil where it is none. Nobody
// knew yet how much of its question a sentence of an older way has, so that says
// nothing for or against it, nor who gave the same answer, how old it was, what the
// reading model says of it or if it answered the same question before.
func AnswerHints(c store.Choice, at int) []float64 {
	if c.Kind != store.ChoiceAnswers || at < 0 || at >= len(c.Hints) {
		return nil
	}
	hints := c.Hints[at]
	switch {
	case c.Way == answersWay && len(hints) == answerHints:
		return hints
	case c.Way == 4 && len(hints) == hintLinked:
		return append(slices.Clone(hints), 0)
	case c.Way == 3 && len(hints) == hintRead:
		return append(slices.Clone(hints), unread, 0)
	case (c.Way == 1 || c.Way == everywhereWay) && len(hints) == hintOwn+1:
		return append(slices.Clone(hints), float64(2-c.Way), 0.5, 0, 0, unread, 0)
	}
	return nil
}

// OfAnother says the pick of c is of a sentence another story brought.
func OfAnother(c store.Choice) bool {
	hints := AnswerHints(c, c.Best-1)
	return hints != nil && hints[hintStory] == 0
}

// Unproven says the pick of c is such a sentence the language model picked. What the
// app's own weights picked answered this very question before, so whose story it came
// with says nothing against it.
func Unproven(c store.Choice) bool { return c.By == store.ChosenByModel && OfAnother(c) }

// FromEverywhere says c is such a pick, and that nobody goes by it before the user
// says so.
func FromEverywhere(c store.Choice) bool { return c.Doubted && OfAnother(c) }

// remembering is a question on its way through memory: what may answer it, and once
// recalling is through the sentences shown to the language model, the best first, and
// which it picked. about names the question for what the user pressed.
type remembering struct {
	q           store.Question
	news, about string
	of          []found
	// same is the question answered before that this one is, nil for none. Its answer
	// is the pick, and nobody is asked.
	same *Answered
	pick int
	sure float64
	err  error
}

// toRemember is the next questions memory was not asked in this run, most at most,
// each with what may answer it. One that has a pick for the user already is not
// asked: that is likelier right.
func (r Run) toRemember(ctx context.Context, st *state, c *Counts, questions []store.Question, most int) []remembering {
	if r.Archive.Len() == 0 {
		return nil
	}
	var out []remembering
	for _, q := range questions {
		if len(out) == most {
			break
		}
		about := store.AskedOf(st.id, q)
		if st.remembered[q.ID] || q.Reason || slices.ContainsFunc(st.chose, func(c store.Choice) bool { return c.About == about && c.Best > 0 }) {
			continue
		}
		st.remembered[q.ID] = true
		// Without the known questions the search still says what it finds.
		known, err := r.nearest(ctx, st, q)
		c.KnownFailed = c.KnownFailed || err != nil && !errors.Is(err, context.Canceled)
		if len(known) > 0 && known[0].hints[hintLinked] >= sameSure {
			// Which words of it are the answer, for settles and for Memory to show.
			of := []found{known[0].found}
			r.mark(ctx, q.Text, of)
			known[0].found = of[0]
		}
		if len(known) > 0 && r.settles(ctx, st, known[0], q) {
			out = append(out, remembering{q: q, same: &known[0].Answered, of: []found{known[0].found}, sure: r.sureOf(known[0])})
			continue
		}
		if of := withLinked(known, r.kept(st, q)); len(of) > 0 {
			out = append(out, remembering{q: q, news: st.news(), about: about, of: of})
		}
	}
	return out
}

// kept is the sentences of memory that may answer q: those with its rarest words,
// those of the pages about the story, and the facts that name what it names.
func (r Run) kept(st *state, q store.Question) []found {
	asked := r.Archive.asks(q.Text)
	var all []again
	had := map[string]bool{}
	add := func(page Page, words string) {
		if id := (store.Sentence{Words: words, Page: page.Link}).ID(); !had[id] {
			had[id] = true
			all = append(all, st.keptAt(page, words, q))
		}
	}
	for _, p := range st.archived(r.Archive, q) {
		had[store.Sentence{Words: p.words, Page: p.page}.ID()] = true
		p.day = st.days[p.page]
		all = append(all, p)
	}
	skip := func(p Page) bool {
		return p.Code || st.own[p.Link] || st.read(p.Link) || strings.HasPrefix(p.Link, earlierScheme)
	}
	for _, s := range r.Archive.said(asked, rememberRead, skip) {
		add(s.page, s.words)
	}
	named := map[string][]string{}
	for _, n := range r.Archive.Knows().Find(graph.Ask("", q.Text, r.now()), rememberNamed) {
		if page := r.Archive.page(n.Fact.Page); !skip(page) {
			page.Given = n.Fact.Given
			named[n.Fact.ID] = n.Named
			add(page, n.Fact.Words)
		}
	}
	may := st.mayAnswer(q)
	var out []found
	for _, p := range r.pressed(st, q, slices.DeleteFunc(all, func(p again) bool { return !may(p) })) {
		// A name in another spelling is the same word, "Up Shift" and Upshift.
		if share := asked.share(append(named[store.Sentence{Words: p.words, Page: p.page}.ID()], st.titles[p.page], p.words)...); share > 0 {
			out = append(out, foundOf(p, share))
		}
	}
	return out
}

// keptAt is a sentence of a page the app kept, with what the run has to know of it.
func (st *state) keptAt(page Page, words string, q store.Question) again {
	if _, is := st.titles[page.Link]; !is {
		st.titles[page.Link], st.unnamed[page.Link], st.days[page.Link] = page.Title, st.neverNamed(page.Link, page), page.At
	}
	st.count(page.Link, page.Given)
	return again{page: page.Link, title: st.titles[page.Link], words: words, story: st.ofStory(page, words, q), day: page.At}
}

// withLinked is what a search found, all, behind the answers of known questions, linked,
// each sentence once. Where both found one it is the search's.
func withLinked(linked []led, all []found) []found {
	var out []found
	for _, k := range linked {
		l := k.found
		at := slices.IndexFunc(all, func(f found) bool { return f.page == l.page && f.words == l.words })
		if at >= 0 {
			all[at].linked, all[at].hints[hintLinked] = true, max(all[at].hints[hintLinked], l.hints[hintLinked])
			continue
		}
		if !slices.ContainsFunc(out, func(f found) bool { return f.page == l.page && f.words == l.words }) {
			l.beside = true
			out = append(out, l)
		}
	}
	return append(out, all...)
}

// ofStory says that a sentence of page is about the story of st.
func (st *state) ofStory(page Page, words string, q store.Question) bool {
	lead := store.Lead{Link: page.Link, For: []int{q.ID}}
	return st.aboutStory(lead, page) && st.tells(lead, page, words)
}

// recalling has the embedding model place what may answer the question, and the language
// model say which does, but for one answered before. It reads nothing of the run's state,
// so several are asked side by side, and beside the pages of a turn.
func (r Run) recalling(ctx context.Context, a remembering) remembering {
	if a.same != nil {
		return a
	}
	ctx, step := trace.Start(ctx, "ask memory", trace.Int("sentences", len(a.of)))
	a.of = r.theNearest(ctx, a.news, a.about, a.q, a.of, func(ctx context.Context, texts []string) ([][]float32, error) {
		return pointsOf(ctx, r.Embed, texts)
	})
	a.pick, a.sure, a.err = r.pickOf(ctx, a.news, a.q, a.of)
	step.End(a.err)
	return a
}

// remember asks memory the next of questions, as many at a time as there are slots,
// where no page loads beside it: before the web is paid, and as a run ends.
func (r Run) remember(ctx context.Context, st *state, c *Counts, questions []store.Question) {
	asks := r.toRemember(ctx, st, c, questions, rememberMost)
	if len(asks) == 0 {
		return
	}
	r.doing(StepPlanning, "")
	// Its only error is that the run was stopped, which who called it sees.
	_ = stories.SideBySide(ctx, r.Slots, func(i int) (func(context.Context) remembering, bool) {
		if i >= len(asks) {
			return nil, false
		}
		return func(ctx context.Context) remembering { return r.recalling(ctx, asks[i]) }, true
	}, func(_ int, a remembering) error {
		st.memorySaid(c, a)
		return nil
	})
}

// memorySaid keeps what memory said to a question until lookAgain comes to it.
func (st *state) memorySaid(c *Counts, a remembering) {
	c.Remembered++
	if a.err != nil {
		c.AgainFailed = c.AgainFailed || !errors.Is(a.err, context.Canceled)
		return
	}
	st.recalled[a.q.ID] = a
}

// remembered keeps what memory said to a question. A pick about the story answers it,
// and one another story brought is for the user, until what they said speaks for it.
func (r Run) remembered(st *state, c *Counts, a remembering) {
	// None of what other stories brought is no news to the user, nor is none of nothing.
	if a.pick < 0 && !slices.ContainsFunc(a.of, func(f found) bool { return f.story }) {
		return
	}
	choice, held := st.choiceOf(a.q, a.of, a.pick, a.sure, r.now())
	if a.same != nil {
		choice.By = store.ChosenByWeights
		c.Before++
	}
	if a.pick >= 0 && a.same == nil && !a.of[a.pick].story {
		c.Offered++
	}
	r.take(st, c, a.q, a.of, choice, held, a.pick)
	if a.same != nil {
		st.question(a.q.ID).Same = a.same.About
	}
}

// rarity is the words of a question and how rare each is in the archive.
type rarity struct {
	rare  map[string]float64
	in    map[string][]int64
	whole float64
}

// asks counts how rare each word of question is among every page that counts, see holds.
func (a *Archive) asks(question string) rarity {
	out := rarity{rare: map[string]float64{}, in: map[string][]int64{}}
	if a == nil {
		return out
	}
	for _, w := range stories.Terms(question) {
		if _, had := out.rare[w]; had {
			continue
		}
		out.in[w] = a.having(w)
		out.rare[w] = a.rareIn(len(out.in[w]))
		out.whole += out.rare[w]
	}
	return out
}

// having is every page that counts and has word, see holds.
func (a *Archive) having(word string) []int64 {
	var in []int64
	for i, p := range a.parts {
		for _, ps := range p.terms[word] {
			if a.holds(i, ps.page) {
				in = append(in, at(i, ps.page))
			}
		}
	}
	return in
}

// rareIn is how rare a word is that n pages have, of those that count.
func (a *Archive) rareIn(n int) float64 { return math.Log(1 + float64(a.all)/float64(max(n, 1))) }

// share is how much of the question's words texts have between them, each counted by
// how rare it is.
func (q rarity) share(texts ...string) float64 {
	share, met := 0.0, map[string]bool{}
	for _, text := range texts {
		for _, w := range stories.Terms(text) {
			if rare, is := q.rare[w]; is && !met[w] {
				met[w] = true
				share += rare / q.whole
			}
		}
	}
	return share
}

// page is the page of link as it was kept first, with nothing but its link where
// none was.
func (a *Archive) page(link string) Page {
	if p, is := a.first[link]; is {
		return p
	}
	return Page{Link: link}
}

// heldLine is one sentence of a page of the archive, and the share of a question's
// words it and its page's title have, each counted by how rare it is.
type heldLine struct {
	page  Page
	words string
	share float64
}

// said is the most sentences of the archive that share the rarest words with the
// question q, the best first, none of a page skip says and none twice. The title of
// its page counts as said by every sentence of it: most name whom they are about
// there alone. What research found on a page that is an item too is among them, 907
// of its 4,112 facts of December 2026: a search for pages takes each link once, as
// the item, which holds the first lines alone.
//
// It reads the pages in the order of what the words of the whole page would give,
// and no page that could not give one better than those it has.
func (a *Archive) said(q rarity, most int, skip func(Page) bool) []heldLine {
	if a.Len() == 0 || most <= 0 {
		return nil
	}
	could := map[int64]float64{}
	for w, in := range q.in {
		for _, k := range in {
			could[k] += q.rare[w]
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
		if len(out) == most && could[k]/q.whole <= out[most-1].share {
			break
		}
		page := a.at(k)
		if skip != nil && skip(page) {
			continue
		}
		for _, l := range linesOf(page.Title, page.Text) {
			words := factOf(cmp.Or(l.fact, l.text))
			if words == "" || store.Tabled(l.text) || had[once{page.Title, words}] {
				continue
			}
			had[once{page.Title, words}] = true
			share := q.share(page.Title, words)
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

// at is the page k places, see at.
func (a *Archive) at(k int64) Page { return a.parts[k>>32].pages[k&(1<<32-1)] }
