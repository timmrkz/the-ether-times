package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// tries is how often the model is asked for an answer that fits.
const tries = 2

// ErrNoFit is an answer of the model that did not fit, as often as it
// was asked.
var ErrNoFit = errors.New("the language model's answer did not fit")

// ask asks m until its answer decodes into a T, at most tries times.
// what names the ask in the error, so the log says which did not fit.
func ask[T any](ctx context.Context, m stories.Model, what string, a stories.Ask) (T, error) {
	var zero T
	var last error
	a.Name = what
	parse := func(answer string) (T, error) {
		var v T
		err := json.Unmarshal([]byte(strings.TrimSpace(answer)), &v)
		return v, err
	}
	for i := range tries {
		text, err := m(ctx, stories.Fitted(a, i+1, parse))
		if err != nil {
			return zero, err
		}
		var v T
		if v, last = parse(text); last == nil {
			return v, nil
		}
	}
	return zero, fmt.Errorf("%w, %s: %w", ErrNoFit, what, last)
}

// Every list of an answer has an end, maxItems in its schema. The
// numbers of the questions a link may answer had none, and for the page
// of a client's repository the model counted on from them, 10, 11, 12,
// to 244, until its tokens were spent and the answer was cut off. That
// ended the research of one story each time it was pressed, reports of
// 24 December 2026, 18:20 and 18:48, issue 551.

// maxLinks is the most links of a page the model is shown.
const maxLinks = 40

// noted is the model's note of one page. A fact is the number of the line
// of the page that states it, see linesOf, so the words kept are the
// page's own and none is copied: a quote that was off by a word was a fact
// lost, and nothing said so.
type noted struct {
	Facts []struct {
		Line    int   `json:"line"`
		Answers []int `json:"answers"`
	} `json:"facts"`
	Links []struct {
		N   int   `json:"n"`
		For []int `json:"for"`
	} `json:"links"`
	Note string `json:"note"`
}

const noteSystem = `You read one web page for the research of a news story about Ethereum. A page of The Ether Times is what an earlier brief told its readers.
List the facts this page itself states that help answer the open questions: names, numbers, dates, what was done, how it works, why, what it changes and for whom, who disagrees.
The page's text comes in numbered lines. For each fact give as line the number of the one line that states it and says by itself what it is about, each line once, and as answers the numbers of the open questions it answers. A line that starts with | is a row of a table, under the line that names its columns with ||, and one that starts with - stands under the last heading, with #: each is read with them.
Never state anything the page does not say, nor what you know from elsewhere. A page with nothing on the questions has no facts.
Then pick up to 5 of the numbered links worth reading next, the closest to the source first: the project's own post, the repository, the specification, the forum thread, the dashboard, each with the questions it may answer.
Note is one line on what the page is and what it gave.`

// noteSchema holds the note of a page of n lines to them.
func noteSchema(n int) string {
	return `{"type":"object","properties":{"facts":{"type":"array","maxItems":8,"items":{"type":"object","properties":{"line":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(max(n, 1)) + `},"answers":{"type":"array","maxItems":10,"items":{"type":"integer"}}},"required":["line","answers"]}},"links":{"type":"array","maxItems":5,"items":{"type":"object","properties":{"n":{"type":"integer"},"for":{"type":"array","maxItems":10,"items":{"type":"integer"}}},"required":["n","for"]}},"note":{"type":"string"}},"required":["facts","links","note"]}`
}

// note gives the ask of what page, its text in lines, states for the open
// questions, and which of its links to read next, with the links the model
// is shown, so their numbers can be read back, and what the model reads for
// it, for why to go on from. The ask reads nothing of st, so it may run
// beside another page's.
func (r Run) note(st *state, page Page, lines []line) (func(context.Context) (noted, error), []string, string) {
	var w strings.Builder
	w.WriteString("Open questions:\n")
	for _, q := range st.res.Questions {
		// The one for the story's reason is asked by itself, see why.
		if q.State == store.QuestionOpen && !q.Reason {
			fmt.Fprintf(&w, "%d. %s\n", q.ID, q.Text)
		}
	}
	fmt.Fprintf(&w, "\nPage: %s\n", page.Link)
	if page.Title != "" {
		fmt.Fprintf(&w, "Title: %s\n", oneLine(page.Title, 300))
	}
	w.WriteString("Text, in numbered lines:\n")
	for i, l := range lines {
		fmt.Fprintf(&w, "%d. %s\n", i+1, l.text)
	}
	var shown []string
	for _, l := range page.Links {
		l = clean(l)
		if l == "" || l == page.Link || st.read(l) || slices.Contains(shown, l) {
			continue
		}
		shown = append(shown, l)
		if len(shown) == maxLinks {
			break
		}
	}
	st.seen = append(st.seen, store.ResearchPage{Link: page.Link, Title: page.Title, Text: page.Text, Links: slices.Clone(shown), At: r.now()})
	if len(shown) > 0 {
		w.WriteString("\nLinks on the page:\n")
		for i, l := range shown {
			fmt.Fprintf(&w, "%d. %s\n", i+1, l)
		}
	}
	a := stories.Ask{System: noteSystem, User: w.String(), Schema: noteSchema(len(lines)), MaxTokens: 1200}
	return func(ctx context.Context) (noted, error) { return ask[noted](ctx, r.Model, "the notes of a page", a) }, shown, a.User
}

// joined is the sentences of a page that say why the news happened, each
// with how it joins it, a store.Fact.Joins, or none where the page says
// that no reason is known.
type joined struct {
	Why []struct {
		Line int    `json:"line"`
		Kind string `json:"kind"`
	} `json:"why"`
}

// whyAsk is what asks a page why the story happened: what happened and the
// question go in it. It comes after the page as the note read it, as the
// ask's Then, so the page is not read twice.
// Asked in the note itself, beside its facts and its links, the model
// missed the reasons it finds when asked alone, tried on pages of the
// report of 24 December 2026.
const whyAsk = `Leave the facts and the links aside now, and find out from this page why something happened.
What happened: %s
The question: %s
In why give the numbers of the one or two lines of the page that answer it best, each with its kind. A line answers it when its own words say one of these about this very event:
- reason: why somebody did it, what they wanted, what caused it, or what made it possible or necessary now.
- led: an earlier event the page itself joins to it, with words like after, because, following or since.
A line does not answer it when it only tells the event again, says what a thing is or how it works, says what will follow, or is about something else. Two things on the same day are no reason. When the page says that no reason is known or given, give that line with the kind none. When the page says nothing on why, which is so of most pages, why is empty.
`

// whySchema holds the answer to whyAsk of a page of n lines to them.
func whySchema(n int) string {
	return `{"type":"object","properties":{"why":{"type":"array","maxItems":2,"items":{"type":"object","properties":{"line":{"type":"integer","minimum":1,"maximum":` + strconv.Itoa(max(n, 1)) + `},"kind":{"enum":["reason","led","none"]}},"required":["line","kind"]}}},"required":["why"]}`
}

// why gives the ask of which lines of the page say why the story happened,
// of the lines it has, read being what its note was asked of, or nil where
// none is asked: once the reason is known well enough as the turn begins, see
// state.settled, or of a dashboard, which says what moved beside what, never
// why. A story that names nothing of its own has every page read, so only
// those it leads to itself are asked: a page on Bitcoin's fall gave the
// reason of that for the costs on layer 2, tried on 24 December 2026. An
// answer that does not fit is none, and loses nothing the note found. The
// ask reads nothing of st, as the note's does.
func (r Run) why(st *state, lead store.Lead, lines int, read string) func(context.Context) (joined, error) {
	q := st.reason()
	if q == nil || !st.asksWhy || st.given[lead.Link] || st.findings[lead.Link] || st.subject.none() && !st.near[lead.Link] && !st.first[lead.Link] && !st.cited(lead) {
		return nil
	}
	a := stories.Ask{System: noteSystem, User: read, Then: fmt.Sprintf(whyAsk, st.happened(), q.Text), Schema: whySchema(lines), MaxTokens: 500}
	return func(ctx context.Context) (joined, error) {
		got, err := ask[joined](ctx, r.Model, "why the story happened", a)
		if errors.Is(err, ErrNoFit) {
			return joined{}, nil
		}
		return got, err
	}
}

// narrowed is the model's answer on the file: which facts leave it,
// which new ones only repeat another, and what is written from all
// of them. The facts themselves are not in it: each is written once, by
// the note of its page, and kept in those words, issue 188.
type narrowed struct {
	Maker      string `json:"maker"`
	Core       string `json:"core"`
	Background string `json:"background"`
	Drop       []int  `json:"drop"`
	Same       []struct {
		ID int `json:"id"`
		As int `json:"as"`
	} `json:"same"`
	Sides []struct {
		Who   string `json:"who"`
		Says  string `json:"says"`
		Facts []int  `json:"facts"`
	} `json:"sides"`
}

// narrowSystem has the core tell what the story's items say, which stand
// first in the ask, see storyOf. Without them the model wrote the core
// from the facts alone, a page's other news among them: of the 11
// stories researched for the brief of 23 December 2026 six had a core
// about other news, like the market's $16.6 billion of tokenized assets
// told as what Securitize moved, and every draft tells the core.
const narrowSystem = `You keep the research file of a news story, for a brief about Ethereum whose readers do not follow it every day. The story comes first, as its own items tell it.
The file has its old facts, and the last pages gave new ones, each by its id. Every fact stays in the file in its own words, unless you list its id in drop.
The file holds at most 30 facts and 1200 words. Drop, old or new, what such a reader needs least, at least as many as you are told. Keep what they need most: what happened exactly, what the key terms and numbers mean, compared to what, why it is this way, the context, and what it changes for those who hold, use or build on Ethereum. A new fact that only repeats another fact, old or new, goes in same, with the id of the fact it repeats as as.
Core is the story's news in one sentence: what its items say happened, who did it and when, never other news of the facts. It says of whom or what a number is, as the items do: what a whole market did is not one company's, and what happened on many chains is not Ethereum's. Name Ethereum in it only where the items do. Background is what a newcomer needs to follow it, from the story's facts only. Sides are who sees it how, each with the ids of the facts behind it in facts. Facts of other news stand beside the story, each group under the sentence that joins it: they are in neither, and never a reason for the story's news. The core, the background and what a side says are plain words, with no fact ids in them, in no kind of bracket. Maker is the team, company or project whose own work the news is, by its name as the facts give it, empty when the facts do not name one.`

// narrowSchema is the answer of a sorting that has to drop at least
// least of its most facts to keep the file within maxFacts.
func narrowSchema(least, most int) string {
	return `{"type":"object","properties":{"core":{"type":"string"},"background":{"type":"string"},"drop":{"type":"array","minItems":` + strconv.Itoa(least) + `,"maxItems":` + strconv.Itoa(most) + `,"items":{"type":"integer"}},"same":{"type":"array","maxItems":` + strconv.Itoa(most) + `,"items":{"type":"object","properties":{"id":{"type":"integer"},"as":{"type":"integer"}},"required":["id","as"]}},"sides":{"type":"array","maxItems":4,"items":{"type":"object","properties":{"who":{"type":"string"},"says":{"type":"string"},"facts":{"type":"array","maxItems":30,"items":{"type":"integer"}}},"required":["who","says","facts"]}},"maker":{"type":"string"}},"required":["core","background","drop","same","sides","maker"]}`
}

// sorted is what a sorting did to the file: the new facts that entered
// it, the facts the model dropped, and those the app cut to hold the
// file to maxFacts and maxWords when the model dropped too few.
type sorted struct{ added, dropped, cut int }

// narrow sorts the pool of new facts into the file. The model answers
// only what changes: the facts that leave, the new ones that repeat
// another, and the core, the background and the sides, which it writes
// again from all of them. It no longer writes the file's facts out again
// each turn, about 1,000 tokens, issue 188. It is told how many facts
// the file holds and how many it has to drop at least, and may drop
// more, but never a fact the file needs, see below. When it drops too
// few the app cuts the newest of those the file does not need first. A fact
// enters only from the pool, so none comes without its page. answers
// are the questions the pool's facts answer, by question: a fact that
// repeats another answers by the one it repeats.
func (r Run) narrow(ctx context.Context, st *state, pool []store.Fact, answers map[int][]int) (sorted, error) {
	var w strings.Builder
	if st.story != "" {
		fmt.Fprintf(&w, "The story: %s\n", st.story)
	}
	if st.res.Core != "" {
		fmt.Fprintf(&w, "Core: %s\n", st.res.Core)
	}
	if st.res.Background != "" {
		fmt.Fprintf(&w, "Background: %s\n", st.res.Background)
	}
	w.WriteString("Old facts:\n")
	words := listFacts(&w, st.res.Facts)
	w.WriteString("\nNew facts:\n")
	words += listFacts(&w, pool)
	n := len(st.res.Facts) + len(pool)
	least := max(n-maxFacts, 0)
	fmt.Fprintf(&w, "\nThe file and the new facts hold %d facts and %d words, of at most %d and %d. Drop at least %d.\n", n, words, maxFacts, maxWords, least)
	got, err := ask[narrowed](ctx, r.Model, "the sorting of the facts", stories.Ask{System: narrowSystem, User: w.String(), Schema: narrowSchema(least, n), MaxTokens: 1500})
	if err != nil {
		return sorted{}, err
	}
	all := append(slices.Clone(st.res.Facts), pool...)
	isNew, beside, joins := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for _, f := range pool {
		isNew[f.ID] = true
	}
	for _, f := range all {
		beside[f.ID], joins[f.ID] = f.Beside != "", f.Joins != ""
	}
	// The facts the file needs most: those that answer a question, back a
	// side, say why the story happened, or state a number the story's drafts tell, so a redraft can
	// still back what the last round said. The model dropped 243 of the
	// 606 facts that answered a question in the brief of 20 December
	// 2026, and a second Research on Fraxtal dropped the facts behind the
	// numbers its first drafts told, issue 369. The answer is untrusted:
	// the model never drops a fact the file needs, and the app cuts them
	// last.
	needed := map[int]bool{}
	for _, q := range st.res.Questions {
		for _, id := range q.Answer {
			needed[id] = true
		}
	}
	for _, ids := range answers {
		for _, id := range ids {
			needed[id] = true
		}
	}
	for _, side := range got.Sides {
		for _, id := range side.Facts {
			needed[id] = !beside[id] || needed[id]
		}
	}
	for _, f := range all {
		if f.Joins != "" || st.told(f.Quote+"\n"+f.Says) {
			needed[f.ID] = true
		}
	}
	drop := map[int]bool{}
	for _, id := range got.Drop {
		if !needed[id] && slices.ContainsFunc(all, func(f store.Fact) bool { return f.ID == id }) {
			drop[id] = true
		}
	}
	// A new fact the model says repeats another that stays, old or new,
	// adds its page to that one's and does not enter itself. A fact that
	// repeats a repeat is left as it is, so no two point at each other. One
	// of the story's own never gives way to one of other news.
	stays := func(id int) bool {
		return !drop[id] && slices.ContainsFunc(all, func(f store.Fact) bool { return f.ID == id })
	}
	repeats, targets := map[int]int{}, []int{}
	for _, s := range got.Same {
		_, asRepeats := repeats[s.As]
		_, already := repeats[s.ID]
		// Its words say why, and the other's do not: "Eigen Labs closes
		// EigenDA because its customers are too few" is no repeat of that
		// it closes EigenDA.
		if joins[s.ID] && !joins[s.As] {
			continue
		}
		if !isNew[s.ID] || s.ID == s.As || drop[s.ID] || !stays(s.As) || asRepeats || already || slices.Contains(targets, s.ID) || (beside[s.As] && !beside[s.ID]) {
			continue
		}
		repeats[s.ID] = s.As
		targets = append(targets, s.As)
	}
	var facts []store.Fact
	for _, f := range all {
		if _, repeat := repeats[f.ID]; !drop[f.ID] && !repeat {
			facts = append(facts, f)
		}
	}
	for _, f := range pool {
		as, repeat := repeats[f.ID]
		if !repeat {
			continue
		}
		i := slices.IndexFunc(facts, func(k store.Fact) bool { return k.ID == as })
		if f.Page != facts[i].Page && !slices.Contains(facts[i].Also, f.Page) {
			facts[i].Also = append(facts[i].Also, f.Page)
		}
		if needed[f.ID] {
			needed[as] = true
		}
		for q, ids := range answers {
			for j, id := range ids {
				if id == f.ID {
					answers[q][j] = as
				}
			}
		}
	}
	// What the model did not drop that the file has no room for: first
	// the newest of the facts the file does not need, those of other news
	// before the story's own, then the newest of the rest.
	cut := 0
	for over(facts) {
		i := len(facts) - 1
		rank := func(f store.Fact) int {
			switch {
			case needed[f.ID]:
				return 0
			case !beside[f.ID]:
				return 1
			}
			return 2
		}
		for j := i; j >= 0; j-- {
			if rank(facts[j]) > rank(facts[i]) {
				i = j
			}
		}
		facts = slices.Delete(facts, i, i+1)
		cut++
	}
	added := 0
	for _, f := range facts {
		if isNew[f.ID] {
			added++
		}
	}
	st.res.Facts = facts
	st.res.Core = oneLine(stories.Uncited(got.Core), 400)
	if st.core != "" {
		st.res.Core = st.core
	}
	if maker := oneLine(got.Maker, 100); maker != "" {
		st.res.Maker = maker
	}
	// The model numbers its text by the facts it was shown, "[6, 15]"
	// or "(21, 44)", in the core, the background and the sides, and a
	// draft copied those numbers as footnotes, report of 16 December
	// 2026. The ids of a side are in its Facts.
	st.res.Background = oneLine(stories.Uncited(got.Background), 1500)
	st.res.Sides = st.res.Sides[:0]
	for _, s := range got.Sides {
		var ids []int
		for _, id := range s.Facts {
			if !beside[id] && slices.ContainsFunc(facts, func(f store.Fact) bool { return f.ID == id }) {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 && strings.TrimSpace(s.Who) != "" {
			st.res.Sides = append(st.res.Sides, store.Side{Who: oneLine(s.Who, 100), Says: oneLine(stories.Uncited(s.Says), 400), Facts: ids})
		}
	}
	return sorted{added: added, dropped: len(drop), cut: cut}, nil
}

// listFacts writes facts a line each by its id, those of other news after
// the story's own, under the sentence that joins them to it, and says how
// many words they are.
func listFacts(w *strings.Builder, facts []store.Fact) int {
	words := 0
	for sentence, group := range stories.ByBeside(facts) {
		if sentence != "" {
			fmt.Fprintf(w, "Of other news, beside the story: %q\n", sentence)
			words += len(strings.Fields(sentence))
		}
		for _, f := range group {
			fmt.Fprintf(w, "%d. %s\n", f.ID, f.Words())
			words += len(strings.Fields(f.Words()))
		}
	}
	return words
}

// over says facts are more than the file holds, maxFacts and maxWords,
// the sentences that join them to the story counted once each.
func over(facts []store.Fact) bool {
	return len(facts) > maxFacts || listFacts(&strings.Builder{}, facts) > maxWords
}

// asked is the model's plan for the next pages.
type asked struct {
	Answered []struct {
		Question int   `json:"question"`
		Facts    []int `json:"facts"`
	} `json:"answered"`
	Leads []struct {
		Question int   `json:"question"`
		Links    []int `json:"links"`
	} `json:"leads"`
	Own []struct {
		Text   string `json:"text"`
		Serves int    `json:"serves"`
		From   int    `json:"from"`
		Guess  string `json:"guess"`
		Links  []int  `json:"links"`
	} `json:"own"`
}

// answers is the facts that answer each question, by its id.
func (a asked) answers() map[int][]int {
	out := map[int][]int{}
	for _, q := range a.Answered {
		out[q.Question] = append(out[q.Question], q.Facts...)
	}
	return out
}

const askSystem = `You plan the research of a news story about Ethereum.
From the file, say which open questions its facts now answer, by the ids of those facts.
For each open question still unanswered, pick the numbered links most likely to answer it, the closest to the source first.
You may raise up to 3 new questions this story in particular raises, each under one numbered research question it serves, growing from one fact of the file by its id, with your guess at the answer and the links that may confirm or refute it. Ask only what a page published by now can state as a fact: who, what, which, when, how much, how it works, or the reason somebody gave. Never ask what will happen, what it could lead to, what effect it has on a market, a price or a sentiment, or whether two things go together: no page states it. Raise fewer questions, or none, rather than a guess. Name in the question and the guess the projects, companies, people and numbers the answer would hold: the app's archive is searched by those words. Never ask what the file answers or what was asked before.`

// answeredSchema is the questions the file answers, which the plan and the
// check of the last turn both say.
const answeredSchema = `"answered":{"type":"array","maxItems":20,"items":{"type":"object","properties":{"question":{"type":"integer"},"facts":{"type":"array","maxItems":30,"items":{"type":"integer"}}},"required":["question","facts"]}}`

const askSchema = `{"type":"object","properties":{` + answeredSchema + `,"leads":{"type":"array","maxItems":20,"items":{"type":"object","properties":{"question":{"type":"integer"},"links":{"type":"array","maxItems":4,"items":{"type":"integer"}}},"required":["question","links"]}},"own":{"type":"array","maxItems":3,"items":{"type":"object","properties":{"text":{"type":"string"},"serves":{"type":"integer"},"from":{"type":"integer"},"guess":{"type":"string"},"links":{"type":"array","maxItems":4,"items":{"type":"integer"}}},"required":["text","serves","from","guess","links"]}}},"required":["answered","leads","own"]}`

// checkSystem and checkSchema are the last turn's, which plans nothing:
// no turn is left to read the links it would pick or to answer the
// questions it would raise, and they were most of what the plan writes.
// Which questions the facts answer is still asked, in the plan's words.
const checkSystem = `You check the research of a news story about Ethereum.
From the file, say which open questions its facts now answer, by the ids of those facts.`

const checkSchema = `{"type":"object","properties":{` + answeredSchema + `},"required":["answered"]}`

// maxShownLeads is the most links of the frontier the plan is made from.
const maxShownLeads = 40

// file is the head of an ask about the research as it stands: what the
// story is, in the words the file gives it. The facts follow by their
// ids, each in one wording, Fact.Words, and without the pages a draft is
// shown, about 1,000 tokens fewer to read, issue 188.
func (st *state) file(w *strings.Builder) {
	if st.res.Core != "" {
		fmt.Fprintf(w, "Core: %s\n", stories.Uncited(st.res.Core))
	}
	if st.res.Background != "" {
		fmt.Fprintf(w, "Background: %s\n", stories.Uncited(st.res.Background))
	}
	for _, s := range st.res.Sides {
		fmt.Fprintf(w, "Side of %s: %s\n", s.Who, stories.Uncited(s.Says))
	}
}

// questionsAndFacts shows every question with its state, and every fact,
// each by its id.
func (st *state) questionsAndFacts(w *strings.Builder) {
	w.WriteString("\nQuestions:\n")
	for _, q := range st.res.Questions {
		fmt.Fprintf(w, "%d. %s (%s)\n", q.ID, q.Text, q.State)
	}
	w.WriteString("\nFacts by id:\n")
	for _, f := range st.res.Facts {
		fmt.Fprintf(w, "%d. %s\n", f.ID, f.Words())
	}
}

// check asks which open questions the file answers, once the last turn
// has read its pages, and says how many it closed. With no question open
// it asks nothing.
func (r Run) check(ctx context.Context, st *state) (int, error) {
	if st.open() == 0 {
		return 0, nil
	}
	var w strings.Builder
	st.file(&w)
	st.questionsAndFacts(&w)
	got, err := ask[asked](ctx, r.Model, "the questions the facts answer", stories.Ask{System: checkSystem, User: w.String(), Schema: checkSchema, MaxTokens: 1200})
	if err != nil {
		return 0, err
	}
	return st.answer(got.answers()), nil
}

// ask asks which questions the file answers, where the open ones may be
// answered, and what the story raises, checks every answer against the
// file, the questions and the frontier, and says how many questions it
// closed.
func (r Run) ask(ctx context.Context, st *state) (int, error) {
	leads := st.pick(maxShownLeads, false)
	var w strings.Builder
	st.file(&w)
	w.WriteString("\nResearch questions:\n")
	fixed := 0
	for _, q := range st.res.Questions {
		if q.OfSettings() {
			fixed++
			fmt.Fprintf(&w, "R%d. %s\n", fixed, q.Text)
		}
	}
	st.questionsAndFacts(&w)
	w.WriteString("\nLinks not read yet:\n")
	for i, p := range leads {
		fmt.Fprintf(&w, "%d. %s %s\n", i+1, p.lead.Link, reason(p.lead))
	}
	got, err := ask[asked](ctx, r.Model, "the plan of the next pages", stories.Ask{System: askSystem, User: w.String(), Schema: askSchema, MaxTokens: 1200})
	if err != nil {
		return 0, err
	}
	closed := st.answer(got.answers())
	link := func(n int) (string, bool) {
		if n < 1 || n > len(leads) {
			return "", false
		}
		return leads[n-1].lead.Link, true
	}
	for _, l := range got.Leads {
		if q := st.question(l.Question); q == nil || q.State != store.QuestionOpen {
			continue
		}
		for _, n := range l.Links {
			if to, ok := link(n); ok {
				st.forLead(to, l.Question)
			}
		}
	}
	for _, o := range got.Own {
		text := oneLine(o.Text, 300)
		if text == "" || o.Serves < 1 || o.Serves > fixed || st.ownOpen() >= ownOpen || st.asked(text) ||
			!slices.ContainsFunc(st.res.Facts, func(f store.Fact) bool { return f.ID == o.From }) {
			continue
		}
		q := store.Question{ID: st.nextQuestion(), Text: text, Serves: o.Serves, Own: true, From: o.From, Guess: oneLine(o.Guess, 300), State: store.QuestionOpen}
		st.res.Questions = append(st.res.Questions, q)
		for _, n := range o.Links {
			if to, ok := link(n); ok {
				st.forLead(to, q.ID)
			}
		}
	}
	return closed, nil
}

// forLead marks the lead of link as one for question q.
func (st *state) forLead(link string, q int) {
	for i := range st.res.Frontier {
		if l := &st.res.Frontier[i]; l.Link == link && !slices.Contains(l.For, q) {
			l.For = append(l.For, q)
		}
	}
}

// ownOpen is how many of the story's own questions are open.
func (st *state) ownOpen() int {
	n := 0
	for _, q := range st.res.Questions {
		if q.Own && q.State == store.QuestionOpen {
			n++
		}
	}
	return n
}

// asked says a question too close in words to text was asked before,
// whatever became of it: the model may not ask the same thing again in
// other words.
func (st *state) asked(text string) bool {
	return slices.ContainsFunc(st.res.Questions, func(q store.Question) bool { return alike(q.Text, text) })
}

// reason says to the plan why a link not read yet is worth reading: the
// words it came with, or else the questions it may answer, which grow as
// more pages link to it.
func reason(l store.Lead) string {
	if l.Why != "" {
		return oneLine(l.Why, 120)
	}
	if len(l.For) == 0 {
		return ""
	}
	ids := make([]string, len(l.For))
	for i, q := range l.For {
		ids[i] = strconv.Itoa(q)
	}
	return "(may answer " + strings.Join(ids, ", ") + ")"
}

// split is the model's reading of Tim's note: what it asks research.
type split struct {
	// Questions is nil when the answer lacks them, which is no answer.
	Questions *[]noteQuestion `json:"questions"`
	// Part is the part of the industry the story is about, a key of
	// stories.Subjects, or none.
	Part string `json:"part"`
}

var splitSystem = `You read the note the editor of The Ether Times wrote on a news story about Ethereum, and say what it asks research to find out.
Give at most 3 questions, each one thing to find out, written so it stands alone, with the names it is about spelled out.
For each question first copy as words the words of the note that ask it, or that say it is missing or not explained, one run of them, exactly as the note has them. The question asks what those words ask, no more and nothing else.
Leave out what is only about how to write the story, its words, its length or its tone, and the editor's own view.
Never make up a question the note does not ask. Many notes ask research nothing and give no questions: one that only says the story is no news, was told before or does not belong here, or that speaks of the app or of a draft.
As subject give the one or two names or terms each question is about, copied from the note or the headline as they are written there: an answer has to name one of them. Never a number.
As asks give what kind of question it is:
- reason: why the headline's own news happened, what caused it, or why now. Never why something else is as it is.
- ethereum: what the news means for Ethereum, or where Ethereum stands in it.
- other: any other question.
As part give the part of the industry the headline's news is of, only where it is of that whole part, wherever it runs: its size, a rule for it, or companies going into it. News of one chain, one protocol, a hack or a token's price is of none. One of these, or none: ` + stories.SubjectsSaid() + `.`

var splitSchema = `{"type":"object","properties":{"questions":{"type":"array","maxItems":3,"items":{"type":"object","properties":{"words":{"type":"string"},"question":{"type":"string"},"subject":{"type":"array","maxItems":2,"items":{"type":"string"}},"asks":{"enum":["` + asksReason + `","` + asksEthereum + `","` + asksOther + `"]}},"required":["words","question","subject","asks"]}},"part":{"enum":` + stories.SubjectEnum("none") + `}},"required":["questions","part"]}`

// asksReason and asksEthereum are the kinds of a note's question the app
// has more for than the pages it reads: the story's question for its
// reason, see state.askReason, and Ethereum's share of the part of the
// industry the story is about, see store.Question.Share.
const (
	asksReason   = "reason"
	asksEthereum = "ethereum"
	asksOther    = "other"
)

// readNote makes the note text the steer of the run, see setNote, and
// gives how many questions it opened, counting in c what the split did
// for the log. The model splits a note into the questions it asks, once
// for each wording of it: a note of three asks was one question beside
// seven, and a fact on any of them closed it, report of 20 December
// 2026. A note the model could not split, or whose answer lacks its
// questions, is one question, as it was before, and is tried again on
// the next run. Only a stop is an error.
func (r Run) readNote(ctx context.Context, st *state, text string, c *Counts) (int, error) {
	key := stories.NoteKey(text)
	if st.noteRead && key == st.noteTried {
		return 0, nil
	}
	st.noteRead, st.noteTried = true, key
	if key == "" {
		return st.setNote("", nil), nil
	}
	if key == st.res.Note {
		return 0, nil
	}
	var w strings.Builder
	fmt.Fprintf(&w, "Headline: %s\n\nNote:\n%s\n", oneLine(st.headline, 300), key)
	got, err := ask[split](ctx, r.Model, "the questions of the note", stories.Ask{System: splitSystem, User: w.String(), Schema: splitSchema, MaxTokens: 400})
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil || got.Questions == nil {
		c.NoteFailed++
		opened := st.setNote(text, []noteQuestion{{Question: oneLine(text, 500)}})
		// The note is split again on the next run.
		st.res.Note = ""
		return opened, nil
	}
	qs := held(*got.Questions, key, st.headline, st.written)
	c.NoteSplits++
	c.NoteQuestions = len(qs)
	for _, q := range *got.Questions {
		c.NoteTermsGiven += len(q.Subject)
	}
	for _, q := range qs {
		c.NoteTerms += len(q.Subject)
	}
	// The judge read the story whole, so what it said the news is of comes
	// before the part read off the headline here.
	share := st.share
	if share == nil || !share.Counted() {
		share = stories.ShareIn(got.Part, r.Shares)
	}
	if share != nil && share.Counted() {
		for i := range qs {
			if qs[i].Asks == asksEthereum {
				qs[i].share = share
			}
		}
	}
	return st.setNote(text, qs), nil
}

// asksOfNews says that the question text, which asks why, asks it of the
// headline's own news: it says two of the headline's things or more. The
// model calls every why a reason, told not to or given another kind for
// it: why a thirty-minute settlement is a selling point, on a story of
// Codex's lowest value in a year, and why there was a deadlock, on the
// Senate filling four seats. Only a reason for the news answers a
// question for it, so those two had never been answered. Each says one
// thing of its headline, the name, and the four that ask why of the news
// said two or more, on the notes of 16 to 24 December 2026. A name of
// several words is one thing: why the Ethereum Foundation holds no public
// report is no reason for its sale of ETH.
func asksOfNews(text, headline string) bool {
	news := newsWords(headline)
	said, left := 0, newsWords(text)
	for _, name := range longName.FindAllString(text, -1) {
		held := false
		for w := range newsWords(name) {
			held = held || news[w]
			delete(left, w)
		}
		if held {
			said++
		}
	}
	for w := range left {
		if news[w] {
			said++
		}
	}
	return said >= 2
}

// longName is a name of two words or more, each with a capital, as a
// question writes it.
var longName = regexp.MustCompile(`\p{Lu}[\p{L}\p{N}]*(?: \p{Lu}[\p{L}\p{N}]*)+`)

// newsWords are the words of a headline or a question that say what it is
// about, its numbers too, each without the s it ends on, so starts is
// start.
func newsWords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range stories.Terms(s) {
		if !notSubject[w] {
			out[strings.TrimSuffix(w, "s")] = true
		}
	}
	for _, w := range words(s) {
		if _, err := strconv.Atoi(w); err == nil {
			out[w] = true
		}
	}
	return out
}

// subjectsMost is the most terms a question of the note is about.
const subjectsMost = 2

// notSubject are words that name nothing a fact could be about.
var notSubject = map[string]bool{
	"what": true, "which": true, "who": true, "whom": true, "how": true, "why": true, "when": true, "where": true,
	"is": true, "are": true, "was": true, "were": true, "the": true, "this": true, "that": true, "these": true,
	"it": true, "its": true, "does": true, "did": true, "will": true, "new": true, "and": true, "for": true,
}

// wordsMost is the most letters of a note a question is shown to ask.
const wordsMost = 300

// ownWords is the words the model copied from note, empty unless the note has
// them in one run, letter for letter but for spaces, capitals and the marks
// between words. The model words the questions of a note, so nobody can say
// for sure that one asks what the user did, and this says which of their
// words it was made from, as they asked on 25 December 2026: "how sure can
// we verifiably be that the rewording is close to the core of my own note?"
func ownWords(copied, note string) string {
	had := words(copied)
	if len(had) == 0 || !strings.Contains(" "+strings.Join(words(note), " ")+" ", " "+strings.Join(had, " ")+" ") {
		return ""
	}
	return oneLine(copied, wordsMost)
}

// asksWith are the words of a note that asks, in the two languages the user
// writes, or that says something is missing or unclear, and startsWith those
// that ask only as the first word, as in "is this a prop AMM".
var asksWith, startsWith = wordSet(`who whom whose what which when where why how whether
	unclear missing unsure sure know wonder wondering curious confirm verify verifiable explain explained explains defined clarify understand understands
	wer wen wem wessen welche welcher welches welchen wann wo woher warum wieso weshalb wie ob unklar fehlt fehlen erklärt erklären`),
	wordSet(`is are was were do does did can could will would has have ist sind war hat kann wird`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(s) {
		out[w] = true
	}
	return out
}

// asking says that the words the model copied for a question ask something.
// It makes questions of what the user only states, told in two ways not to:
// "Monad is also not Ethereum" became "What is the difference between Monad
// and Ethereum?", and its answer would be told by every draft in the place
// of what joins the story's facts. Of the 43 questions the model made of the
// user's 50 notes of 16 to 24 December 2026 this leaves out 15. The drafts
// read the whole note either way.
func asking(copied string) bool {
	had := words(copied)
	return strings.Contains(copied, "?") || len(had) > 0 && startsWith[had[0]] || slices.ContainsFunc(had, func(w string) bool { return asksWith[w] })
}

// heardLeast is the least letters of a name that is put right by one letter,
// since short words are often a letter apart.
const heardLeast = 5

// heard is text with each name dictation misheard by one letter written as
// the headline has it: "What is Bob AMM?" on a story of bopAMM, which no page
// answers and which would go to the web like that. The model puts most right,
// Codecs for Codex and Aztag for Aztec, and not this one, told to or not. A
// word other news knows, as a name or as one of the language, is meant as it
// is: Stark is not Spark.
func heard(text, headline string, written usage) string {
	said, has := strings.Fields(text), strings.Fields(headline)
	for i := 0; i < len(said); i++ {
		for _, long := range []int{2, 1} {
			if i+long > len(said) {
				continue
			}
			name := strings.Join(said[i:i+long], " ")
			bare := bareWord(name)
			spoken := strings.Join(words(bare), "")
			if len(spoken) < heardLeast || strings.ToLower(name) == name || names(headline, bare) ||
				long == 1 && (written.name(spoken) || written.everyday(spoken)) {
				continue
			}
			if at := slices.IndexFunc(has, func(w string) bool {
				w = strings.Join(words(bareWord(w)), "")
				return len(w) >= heardLeast && oneApart(spoken, w)
			}); at >= 0 && strings.ToLower(has[at]) != has[at] {
				// What stands round the name in the question stays.
				said = slices.Replace(said, i, i+long, strings.Replace(name, bare, bareWord(has[at]), 1))
			}
		}
	}
	return strings.Join(said, " ")
}

// oneApart says one letter put in, left out or changed makes b of a.
func oneApart(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if a == b || len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}

// held is the questions of a split as Go keeps them: each on one line,
// none twice, at most three, and of each subject at most two terms, each
// a name the note or the headline holds, see names, and no word that
// names nothing, so a subject the model made up asks nothing of a fact.
// One that asks why of something else than the headline's news is no
// question for the story's reason, see asksOfNews, and one made from words
// that ask nothing is none, see asking. A name one letter off the headline's
// is written as it has it, see heard. Its words are the
// note's or none, see ownWords.
func held(qs []noteQuestion, note, headline string, written usage) []noteQuestion {
	in := note + " " + headline
	var out []noteQuestion
	for _, q := range qs {
		text := heard(oneLine(q.Question, 300), headline, written)
		if text == "" || strings.TrimSpace(q.Words) != "" && !asking(q.Words) || slices.ContainsFunc(out, func(o noteQuestion) bool { return o.Question == text }) {
			continue
		}
		var subject []string
		for _, term := range q.Subject {
			term = oneLine(term, 60)
			joined := strings.Join(words(term), "")
			if len(joined) <= 2 || notSubject[joined] || slices.Contains(subject, term) || !names(in, term) {
				continue
			}
			subject = append(subject, heard(term, headline, written))
			if len(subject) == subjectsMost {
				break
			}
		}
		asks := q.Asks
		if asks == asksReason && !asksOfNews(text, headline) {
			asks = asksOther
		}
		out = append(out, noteQuestion{Question: text, Words: ownWords(q.Words, note), Subject: subject, Asks: asks})
		if len(out) == 3 {
			break
		}
	}
	return out
}
