package research

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Research takes a page into memory whole and then asks memory. No language model reads
// it: the page's own sentences are its facts, and the grammar and the number space say
// which lie near a question. Which of those few answers it the language model says, by a
// letter alone, since the reading model by itself was wrong too often. "What we need to
// do is find information, map it structurally in our memory model, and then just query
// it. And the only thing that probably requires the language model is to write the
// drafts", the user said on 30 December 2026. A page noted by the language model took it 12 seconds on their Mac and
// 0.4 to open, so a run read 12 and left the others unread. See
// docs/decisions/2026-12-30-research-asks-memory.md.
//
// A Mac that has not fetched the reading model yet reads as before, a few pages noted by
// the language model.

// How far a run that takes pages in goes: opened pages cost next to nothing, so it opens
// more of them a turn and more in all.
const (
	takenTurn = 16
	takenMost = 40
)

// takesIn says the run takes pages into memory without the language model.
func (r Run) takesIn() bool { return r.Mark != nil && r.Embed != nil }

// perTurn is how many pages a turn reads.
func (r Run) perTurn() int {
	if r.takesIn() {
		return takenTurn
	}
	return perTurn
}

// readsFor is how many pages a run may read for n questions open as it starts.
func (r Run) readsFor(n int) int {
	if r.takesIn() {
		return takenMost
	}
	return pagesPerQuestion * max(1, n)
}

// takeIn keeps page, read for lead, whole, and puts every link of it on the frontier for
// the questions still open: which of them is worth opening is weighed there, and no model
// picks any.
func (r Run) takeIn(st *state, lead store.Lead, page Page) {
	open := make([]int, 0, len(st.res.Questions))
	for _, q := range st.res.Questions {
		if q.State == store.QuestionOpen {
			open = append(open, q.ID)
		}
	}
	links := st.unread(page)
	st.seen = append(st.seen, store.ResearchPage{Link: page.Link, Title: page.Title, Text: page.Text, Whole: wholeOf(page), Links: links, At: r.now(), Day: page.At})
	for _, l := range links {
		st.lead(store.Lead{Link: l, From: lead.Link, Said: page.saidOf(l), Step: lead.Step + 1, For: slices.Clone(open)})
	}
}

// unread is the links of page the run has not read, maxLinks at most, each once.
func (st *state) unread(page Page) []string {
	var out []string
	for _, l := range page.Links {
		if l = clean(l); l == "" || l == page.Link || st.read(l) || slices.Contains(out, l) {
			continue
		}
		if out = append(out, l); len(out) == maxLinks {
			break
		}
	}
	return out
}

// wholeOf is the whole text of page where it has more than its Text, empty where not.
func wholeOf(page Page) string {
	if len(page.Whole) <= len(page.Text) {
		return ""
	}
	return page.Whole
}

// askMemory asks what the story leaves open of all the run has taken in and of memory: first
// the questions there were, then those raised of what is known now.
func (r Run) askMemory(ctx context.Context, st *state, c *Counts, t *Turn) error {
	had, before := len(st.res.Facts), c.Again+c.Before
	r.lookAgain(ctx, st, c, everyQuestion)
	raised, err := r.wonder(ctx, st, c)
	if err != nil {
		return err
	}
	r.raise(st, together(r.gaps(ctx, st), raised), func(int) (string, bool) { return "", false })
	r.lookAgain(ctx, st, c, everyQuestion)
	for _, f := range st.res.Facts[min(had, len(st.res.Facts)):] {
		if i := slices.IndexFunc(st.res.Trail, func(r store.Read) bool { return r.Link == f.Page }); i >= 0 {
			st.res.Trail[i].Facts++
			// Only a page that gave a fact is about the story, and so are the accounts it
			// links to.
			if at := slices.IndexFunc(st.had, func(p Page) bool { return p.Link == f.Page }); at >= 0 {
				st.res.Trail[i].Profiles = st.had[at].Profiles
			}
		}
	}
	t.Facts, t.Closed = len(st.res.Facts)-had, c.Again+c.Before-before
	return ctx.Err()
}

// wonder has the language model raise questions once a run, of the first lines of the
// story's items and of the few sentences of the pages that lie closest to the news and say
// more, see newOnNews. Raised of the items alone, what answered them mostly said again what
// the items say. The app makes its own of what the news leaves open, see Run.gaps, and is
// not good enough at it yet: of 16 for an empty place readers called 1 good and of 8 for a
// name 4, of 83 of the language model's 36, and alone they left a story with one question.
// One it has no fitting answer for costs the run those questions and nothing else.
func (r Run) wonder(ctx context.Context, st *state, c *Counts) ([]raisedOne, error) {
	room := ownOpen - st.ownOpen()
	if c.Turns > 0 || room <= 0 {
		return nil, nil
	}
	r.doing(StepPlanning, "")
	var lines []store.Fact
	for _, l := range firstOf(stories.Sentences(st.said), wonderNews) {
		lines = append(lines, store.Fact{ID: len(lines) + 1, Quote: l})
	}
	for _, p := range r.newOnNews(ctx, st, wonderNew) {
		lines = append(lines, store.Fact{ID: len(lines) + 1, Quote: p.words, Page: p.page})
	}
	var w strings.Builder
	st.questions(&w)
	w.WriteString("\nFacts by id:\n")
	listFacts(&w, lines)
	got, err := ask[asked](ctx, r.Model, "the questions a story raises", stories.Ask{System: planSystem + fmt.Sprintf(raiseAsk, raisedFor*room), User: w.String(),
		Schema: `{"type":"object","properties":{` + ownSchema(raisedFor*room, 1) + `},"required":["own"]}`, MaxTokens: planTokens})
	if errors.Is(err, ErrNoFit) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raised := st.raisedOf(got, lines, 1)
	for i := range raised {
		raised[i].From = 0 // a line of the story is no fact of its file
	}
	return raised, nil
}

// What wonder shows the language model: the first sentences of the story's own items and
// what the pages say beside them.
const (
	wonderNews = 4
	wonderNew  = 12
	// toldShare is the share of a sentence's words that stand in the story's own items from
	// which it tells nothing more than they do. Of 33 sentences two readers marked, 16 were
	// over it and one of those was useful, 7 of the 17 others were.
	toldShare = 0.9
)

// saidAlready says the story's own items say already what words does, by the words of both. The
// user has read them, and Write is handed them whole.
func (st *state) saidAlready(words string) bool {
	if st.toldBy == nil {
		st.toldBy = telling(st.headline + "\n" + st.said)
	}
	has, all := 0, 0
	for w := range telling(words) {
		all++
		if st.toldBy[w] {
			has++
		}
	}
	return float64(has) >= toldShare*float64(all)
}

// newOnNews is the most sentences of the pages that lie closest to the news and say more
// than the story's own items, no two of nearly the same words. Without the points of the
// embedding model there are none.
func (r Run) newOnNews(ctx context.Context, st *state, most int) []again {
	all := slices.DeleteFunc(st.passages(), func(p again) bool { return asks(p.words) || st.saidAlready(p.words) })
	near := byWords(all, st.headline+" "+st.news(), answersRead)
	texts := []string{stories.PagesOn(st.news())}
	for _, f := range near {
		texts = append(texts, f.words)
	}
	if len(near) == 0 || st.point(ctx, r.Embed, texts) != nil {
		return nil
	}
	slices.SortStableFunc(near, func(a, b found) int {
		return cmp.Compare(stories.Dot(st.points[texts[0]], st.points[b.words]), stories.Dot(st.points[texts[0]], st.points[a.words]))
	})
	var out []again
	for _, f := range near {
		if len(out) == most {
			break
		}
		if !slices.ContainsFunc(out, func(o again) bool { return alike(o.words, f.words) }) {
			out = append(out, f.again)
		}
	}
	return out
}

// everyQuestion has lookAgain look for every question still open.
const everyQuestion = 1 << 30

// settingsAsked is the questions of Settings the run asks, see questionsOf. Those of the
// user are asked of every story in one wording, so none names what it is about and no
// sentence is found by it: of 33 with an answer on a page the run had read it stood
// among those looked at for none. So a run that takes pages in asks only the ones the app
// makes for its story, and the gaps ask the rest, see Run.gaps.
func (r Run) settingsAsked(s store.Story, items []store.Item) []string {
	if r.takesIn() {
		return questionsOf(nil, s, items)
	}
	return questionsOf(r.Questions, s, items)
}

// reasonsFrom keeps the sentence picked of found for why the news happened, and those the
// reading model marked an answer to that in, as the reasons findReason looks at,
// reasonsMost at most. One of them is told only once it ties to the news.
func (st *state) reasonsFrom(of []found, pick int) {
	kept := 0
	for i, f := range slices.Concat(of[pick:pick+1], of[:pick], of[pick+1:]) {
		if _, ok := f.answer(); !ok && i > 0 || kept == reasonsMost {
			continue
		}
		id := st.factFor(f.again)
		if i := slices.IndexFunc(st.res.Facts, func(o store.Fact) bool { return o.ID == id }); i >= 0 {
			st.res.Facts[i].Joins = store.JoinsReason
			kept++
		}
	}
}

// secondLeast is the least of hintVoices that counts as a second source: one that speaks
// of a third of what the question asks. Set by hand.
const secondLeast = 0.25

// settled says the answer choice picked, f, closes its question: a second source says the
// same and neither has it from the other, see Run.voices, the user said it is right, or
// it was settled for the same question before. Of 20 answers the language model picked 7
// were whole, 10 in part and 3 wrong, so its pick alone settles nothing.
func settled(f found, choice store.Choice) bool {
	return f.hints[hintVoices] >= secondLeast || f.pressed == store.GradeRight || choice.By == store.ChosenByWeights
}

// likely keeps f as the likely answer to q, which stays open, unless one it has is surer,
// and gives 1 for a question that had none.
func (st *state) likely(q *store.Question, f found, choice store.Choice) int {
	if q.Likely && q.Sure >= choice.Sure {
		return 0
	}
	first := 1
	if q.Likely {
		first = 0
	}
	id := st.factFor(f.again)
	q.State, q.Same, q.Best, q.Sure, q.Day, q.Likely, q.Goes = store.QuestionOpen, "", id, choice.Sure, st.published(f.page), true, OfAnother(choice)
	if !slices.Contains(q.Answer, id) {
		q.Answer = append(slices.Clone(q.Answer), id)
	}
	return first
}
