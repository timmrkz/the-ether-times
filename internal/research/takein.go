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
	return toldIn(st.toldBy, words)
}

// toldIn says told, the words of a text, has nearly all that words tells.
func toldIn(told map[string]bool, words string) bool {
	has, all := 0, 0
	for w := range telling(words) {
		all++
		if told[w] {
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

// What the language model is shown of the pages to find why the news happened: the sentences
// the reading model is surest find a reason in, and those closest to the news. The four
// closest to the question why mostly tell the news again. Of the reasons of 18
// old stories 7 stood among the reading model's first 16 and 15 among its first 51.
const (
	whyMarked = 51
	whyNews   = 12
	// whyOfPage is how many sentences of one page the reading model is asked of, from its top. A
	// thousand take it some 6 seconds on the user's Mac. Notes read a page to its first 25.
	whyOfPage = 80
)

// onPages is the sentences of the pages that may say why the news happened or more about it,
// page by page in the order the pages have them, so one is read beside what stands around
// it. Those the check refused as a reason are out,
// and so are those that tell the news alone. Of a tool only the first stays, what made the most of a change.
func (r Run) onPages(ctx context.Context, st *state) []again {
	var all []found
	seen := map[string]bool{}
	of := map[string]int{}
	news := telling(st.news())
	for _, p := range st.passages() {
		if seen[p.words] || toldIn(news, p.words) || asks(p.words) || st.refused(p.words) || st.given[p.page] && of[p.page] > 0 || of[p.page] == whyOfPage {
			continue
		}
		seen[p.words] = true
		of[p.page]++
		all = append(all, foundOf(p, 0))
	}
	question := st.whyWords()
	if question == reasonWords {
		question = "Why did this happen: " + st.news()
	}
	r.sureOfWhy(ctx, st, question, all)
	near := map[string]bool{}
	for _, p := range r.newOnNews(ctx, st, whyNews) {
		near[p.words] = true
	}
	sure := slices.Clone(all)
	slices.SortStableFunc(sure, func(a, b found) int { return cmp.Compare(b.hints[hintRead], a.hints[hintRead]) })
	for _, f := range sure[:min(len(sure), whyMarked)] {
		near[f.words] = true
	}
	var out []again
	for _, f := range all {
		if near[f.words] {
			out = append(out, f.again)
		}
	}
	return out
}

// sureOfWhy gives each of all how sure the reading model is that it answers question, which
// it is asked once of each sentence.
func (r Run) sureOfWhy(ctx context.Context, st *state, question string, all []found) {
	if st.whySure == nil {
		st.whySure = map[string]float64{}
	}
	fresh := slices.DeleteFunc(slices.Clone(all), func(f found) bool { _, had := st.whySure[f.words]; return had })
	if r.mark(ctx, question, fresh) {
		for _, f := range fresh {
			st.whySure[f.words] = f.hints[hintRead]
		}
	}
	for i := range all {
		all[i].hints[hintRead] = st.whySure[all[i].words]
	}
}

// joinAs keeps p as a fact of the story that joins the news as how says, one of store.Joins.
// One that joins it already stays what it is, and gives false.
func (st *state) joinAs(p again, how string) bool {
	id := st.factFor(p)
	i := slices.IndexFunc(st.res.Facts, func(f store.Fact) bool { return f.ID == id })
	if i < 0 || st.res.Facts[i].Joins != "" {
		return false
	}
	st.res.Facts[i].Joins = how
	if how == store.JoinsReason {
		st.res.Facts[i].Before = st.saidBefore(p)
	}
	return true
}

// saidBefore is what the page of p says right before it, see before, which may name whom p
// calls it or they.
func (st *state) saidBefore(p again) string {
	at := slices.IndexFunc(st.had, func(on Page) bool { return on.Link == p.page })
	if at < 0 {
		return ""
	}
	lines := linesOf(st.had[at].Title, cmp.Or(st.had[at].Whole, st.had[at].Text))
	return before(lines, 1+slices.IndexFunc(lines, func(l line) bool { return strings.Contains(cmp.Or(l.fact, l.text), p.words) }))
}

// addsMost is how many sentences of the pages Write is handed beside the news.
const addsMost = 2

// sortAsk asks which sentences of the pages say why the news happened and which tell more
// about it. The question why, held against the four sentences closest to it, found no
// reason for 8 stories the user compared drafts of on 30 December 2026, where the research
// before had one for 2. What Write was handed beside the news were the likely answers of
// questions the app had made of the same pages, and most of these told the news again,
// something general, or older news.
var sortAsk = fmt.Sprintf(`
A reader has read the news. Say by their numbers which of the sentences the writer needs beside it.
why: at most %d that say why this news happened or what it is for, the best first: what somebody wanted, feared, lacked or decided before it, or what went wrong. A sentence that only tells the news again, or what comes of it, is none.
add: at most %d others the reader would want to know next, the most telling first. Each says something new about this very news: what it is worth, whom it reaches, what it changes, what came of it, or what is still open. Leave out one that tells what the news says already, that says how such things work in general, that is about another matter or an earlier event by itself, or that nobody could follow without the sentences around it.
Leave a list empty when no sentence belongs in it.`, reasonsMost, addsMost)

var sortSchema = fmt.Sprintf(`{"type":"object","additionalProperties":false,"required":["why","add"],"properties":{"why":{"type":"array","maxItems":%d,"items":{"type":"integer"}},"add":{"type":"array","maxItems":%d,"items":{"type":"integer"}}}}`, reasonsMost, addsMost)

// reasonOnPages looks for why the news happened, first through what the pages say where the
// run takes them in, see sortPages, and then as every run does, see findReason.
func (r Run) reasonOnPages(ctx context.Context, st *state, c *Counts) error {
	if r.takesIn() {
		if err := r.sortPages(ctx, st, c); err != nil {
			return err
		}
	}
	return r.findReason(ctx, st, c)
}

// sortPages has the language model pick of what the pages say the sentences that may be the
// reason, which findReason then ties to the news and checks, and those that say more about
// the news, see store.JoinsAdds, in place of the ones picked before. It looks again only
// once the run read more. An answer that does not fit leaves what there is.
func (r Run) sortPages(ctx context.Context, st *state, c *Counts) error {
	if st.sorted == len(st.had) {
		return nil
	}
	told := r.onPages(ctx, st)
	if len(told) == 0 || ctx.Err() != nil {
		return ctx.Err()
	}
	r.doing(StepSorting, "")
	var w strings.Builder
	fmt.Fprintf(&w, "The news: %s\nWhat it says:\n%s\nWhat pages say:\n", st.news(), st.itemsTold())
	for i, p := range told {
		if t := st.titles[p.page]; t != "" && (i == 0 || told[i-1].page != p.page) {
			fmt.Fprintf(&w, "On %q:\n", oneLine(t, 160))
		}
		fmt.Fprintf(&w, "%d. %s\n", i+1, p.words)
	}
	got, err := ask[struct{ Why, Add []int }](ctx, r.Model, "what the pages add to the news", stories.Ask{System: reasonSystem, User: w.String() + sortAsk, Schema: sortSchema, MaxTokens: 60})
	if err != nil && !errors.Is(err, ErrNoFit) {
		return err
	}
	if st.sorted = len(st.had); err != nil {
		return nil
	}
	picked := func(numbers []int, most int) []again {
		var out []again
		for _, n := range numbers[:min(len(numbers), most)] {
			if n >= 1 && n <= len(told) {
				out = append(out, told[n-1])
			}
		}
		return out
	}
	why, held := st.res.Why()
	if !held {
		for _, p := range picked(got.Why, reasonsMost) {
			st.joinAs(p, store.JoinsReason)
		}
	}
	for i := range st.res.Facts {
		if f := &st.res.Facts[i]; f.Joins == store.JoinsAdds {
			f.Joins = ""
		}
	}
	c.Adds = 0
	for _, p := range picked(got.Add, addsMost) {
		if p.words != why.Words() && !st.saidAlready(p.words) && len(st.unnamed[p.page]) == 0 && st.joinAs(p, store.JoinsAdds) {
			c.Adds++
		}
	}
	return nil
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
