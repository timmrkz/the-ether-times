package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
func ask[T any](ctx context.Context, m stories.Model, a stories.Ask) (T, error) {
	var zero T
	var last error
	for range tries {
		text, err := m(ctx, a)
		if err != nil {
			return zero, err
		}
		var v T
		if last = json.Unmarshal([]byte(strings.TrimSpace(text)), &v); last == nil {
			return v, nil
		}
	}
	return zero, fmt.Errorf("%w: %w", ErrNoFit, last)
}

// maxLinks is the most links of a page the model is shown.
const maxLinks = 40

// noted is the model's note of one page.
type noted struct {
	Facts []struct {
		Says    string `json:"says"`
		Quote   string `json:"quote"`
		Answers []int  `json:"answers"`
	} `json:"facts"`
	Links []struct {
		N   int    `json:"n"`
		Why string `json:"why"`
		For []int  `json:"for"`
	} `json:"links"`
	Note string `json:"note"`
}

const noteSystem = `You read one web page for the research of a news story about Ethereum. A page of The Ether Times is what an earlier brief told its readers.
List the facts this page itself states that help answer the open questions: names, numbers, dates, what was done, how it works, why, what it changes and for whom, who disagrees.
For each fact give its words, the exact words of the page that state it as quote, copied letter for letter, 5 to 25 words, and the numbers of the open questions it answers.
Never state anything the page does not say, nor what you know from elsewhere. A page with nothing on the questions has no facts.
Then pick up to 8 of the numbered links worth reading next, the closest to the source first: the project's own post, the repository, the specification, the forum thread, the dashboard. Say why and which questions each may answer.
Note is one line on what the page is and what it gave.`

const noteSchema = `{"type":"object","properties":{"facts":{"type":"array","maxItems":8,"items":{"type":"object","properties":{"says":{"type":"string"},"quote":{"type":"string"},"answers":{"type":"array","items":{"type":"integer"}}},"required":["says","quote","answers"]}},"links":{"type":"array","maxItems":8,"items":{"type":"object","properties":{"n":{"type":"integer"},"why":{"type":"string"},"for":{"type":"array","items":{"type":"integer"}}},"required":["n","why","for"]}},"note":{"type":"string"}},"required":["facts","links","note"]}`

// note asks the model what page states for the open questions, and
// which of its links to read next. The links it is shown are kept, so
// their numbers can be read back.
func (r Run) note(ctx context.Context, st *state, page Page) (noted, error) {
	var w strings.Builder
	w.WriteString("Open questions:\n")
	for _, q := range st.res.Questions {
		if q.State == store.QuestionOpen {
			fmt.Fprintf(&w, "%d. %s\n", q.ID, q.Text)
		}
	}
	fmt.Fprintf(&w, "\nPage: %s\n", page.Link)
	if page.Title != "" {
		fmt.Fprintf(&w, "Title: %s\n", oneLine(page.Title, 300))
	}
	fmt.Fprintf(&w, "Text:\n%s\n", page.Text)
	st.shown = st.shown[:0]
	for _, l := range page.Links {
		l = clean(l)
		if l == "" || l == page.Link || st.read(l) || slices.Contains(st.shown, l) {
			continue
		}
		st.shown = append(st.shown, l)
		if len(st.shown) == maxLinks {
			break
		}
	}
	if len(st.shown) > 0 {
		w.WriteString("\nLinks on the page:\n")
		for i, l := range st.shown {
			fmt.Fprintf(&w, "%d. %s\n", i+1, l)
		}
	}
	return ask[noted](ctx, r.Model, stories.Ask{System: noteSystem, User: w.String(), Schema: noteSchema, MaxTokens: 1200})
}

// narrowed is the model's rewrite of the file.
type narrowed struct {
	Maker      string `json:"maker"`
	Core       string `json:"core"`
	Background string `json:"background"`
	Facts      []struct {
		ID   int    `json:"id"`
		Says string `json:"says"`
	} `json:"facts"`
	Same []struct {
		ID int `json:"id"`
		As int `json:"as"`
	} `json:"same"`
	Sides []struct {
		Who   string `json:"who"`
		Says  string `json:"says"`
		Facts []int  `json:"facts"`
	} `json:"sides"`
}

const narrowSystem = `You keep the research file of a news story about Ethereum, for readers who do not follow Ethereum every day.
Rewrite the file from its old facts and the new facts the last pages gave. Keep what such a reader needs most: what happened exactly, what the key terms and numbers mean, compared to what, why it is this way, the context, and what it changes for those who hold, use or build on Ethereum. Drop what matters less: at most 30 facts and 1200 words in all.
Every fact you keep is an old or a new fact by its id. You may reword it, never add to it. A new fact that only repeats an old one goes in same, with the id of the old one as as.
Core is the story in one sentence. Background is what a newcomer needs to follow it, from the facts only. Sides are who sees it how, each with the ids of the facts behind it in facts. The core, the background, every fact and what a side says are plain words, with no fact ids in them, in no kind of bracket. Maker is the team, company or project whose own work the news is, by its name as the facts give it, empty when the facts do not name one.`

const narrowSchema = `{"type":"object","properties":{"core":{"type":"string"},"background":{"type":"string"},"facts":{"type":"array","maxItems":30,"items":{"type":"object","properties":{"id":{"type":"integer"},"says":{"type":"string"}},"required":["id","says"]}},"same":{"type":"array","items":{"type":"object","properties":{"id":{"type":"integer"},"as":{"type":"integer"}},"required":["id","as"]}},"sides":{"type":"array","maxItems":4,"items":{"type":"object","properties":{"who":{"type":"string"},"says":{"type":"string"},"facts":{"type":"array","items":{"type":"integer"}}},"required":["who","says","facts"]}},"maker":{"type":"string"}},"required":["core","background","facts","same","sides","maker"]}`

// narrow rewrites the file from its facts and the pool of new ones, and
// says how many new facts entered it. A fact enters only by its ID, so
// none comes without its page.
func (r Run) narrow(ctx context.Context, st *state, pool []store.Fact) (int, error) {
	var w strings.Builder
	if st.res.Core != "" {
		fmt.Fprintf(&w, "Core: %s\n", st.res.Core)
	}
	if st.res.Background != "" {
		fmt.Fprintf(&w, "Background: %s\n", st.res.Background)
	}
	w.WriteString("Old facts:\n")
	for _, f := range st.res.Facts {
		fmt.Fprintf(&w, "%d. %s\n", f.ID, f.Says)
	}
	w.WriteString("\nNew facts:\n")
	for _, f := range pool {
		fmt.Fprintf(&w, "%d. %s\n", f.ID, f.Says)
	}
	got, err := ask[narrowed](ctx, r.Model, stories.Ask{System: narrowSystem, User: w.String(), Schema: narrowSchema, MaxTokens: 3000})
	if err != nil {
		return 0, err
	}
	byID := map[int]store.Fact{}
	isNew := map[int]bool{}
	for _, f := range st.res.Facts {
		byID[f.ID] = f
	}
	for _, f := range pool {
		byID[f.ID], isNew[f.ID] = f, true
	}
	var facts []store.Fact
	words, added := 0, 0
	for _, g := range got.Facts {
		f, ok := byID[g.ID]
		if !ok || slices.ContainsFunc(facts, func(k store.Fact) bool { return k.ID == g.ID }) {
			continue
		}
		if says := oneLine(stories.Uncited(g.Says), 400); says != "" {
			f.Says = says
		}
		words += len(strings.Fields(f.Says))
		if len(facts) == maxFacts || words > maxWords {
			break
		}
		facts = append(facts, f)
		if isNew[f.ID] {
			added++
		}
	}
	for _, s := range got.Same {
		i := slices.IndexFunc(facts, func(f store.Fact) bool { return f.ID == s.As })
		n, ok := byID[s.ID]
		if i < 0 || !ok || !isNew[s.ID] || n.Page == facts[i].Page || slices.Contains(facts[i].Also, n.Page) {
			continue
		}
		facts[i].Also = append(facts[i].Also, n.Page)
	}
	st.res.Facts = facts
	st.res.Core = oneLine(stories.Uncited(got.Core), 400)
	if maker := oneLine(got.Maker, 100); maker != "" {
		st.res.Maker = maker
	}
	// The model numbers its text by the facts it was shown, "[6, 15]"
	// or "(21, 44)", in the core, the background, the facts and the
	// sides, and a draft copied those numbers as footnotes, report of
	// 16 December 2026. The ids of a side are in its Facts.
	st.res.Background = oneLine(stories.Uncited(got.Background), 1500)
	st.res.Sides = st.res.Sides[:0]
	for _, s := range got.Sides {
		var ids []int
		for _, id := range s.Facts {
			if slices.ContainsFunc(facts, func(f store.Fact) bool { return f.ID == id }) {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 && strings.TrimSpace(s.Who) != "" {
			st.res.Sides = append(st.res.Sides, store.Side{Who: oneLine(s.Who, 100), Says: oneLine(stories.Uncited(s.Says), 400), Facts: ids})
		}
	}
	return added, nil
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

const askSystem = `You plan the research of a news story about Ethereum.
From the file, say which open questions its facts now answer, by the ids of those facts.
For each open question still unanswered, pick the numbered links most likely to answer it, the closest to the source first.
You may raise up to 3 new questions this story in particular raises, each under one numbered research question it serves, growing from one fact of the file by its id, with your guess at the answer and the links that may confirm or refute it. Name in the question and the guess the projects, companies, people and numbers the answer would hold: the app's archive is searched by those words. Never ask what the file answers or what was asked before.`

const askSchema = `{"type":"object","properties":{"answered":{"type":"array","items":{"type":"object","properties":{"question":{"type":"integer"},"facts":{"type":"array","items":{"type":"integer"}}},"required":["question","facts"]}},"leads":{"type":"array","items":{"type":"object","properties":{"question":{"type":"integer"},"links":{"type":"array","maxItems":4,"items":{"type":"integer"}}},"required":["question","links"]}},"own":{"type":"array","maxItems":3,"items":{"type":"object","properties":{"text":{"type":"string"},"serves":{"type":"integer"},"from":{"type":"integer"},"guess":{"type":"string"},"links":{"type":"array","maxItems":4,"items":{"type":"integer"}}},"required":["text","serves","from","guess","links"]}}},"required":["answered","leads","own"]}`

// maxShownLeads is the most links of the frontier the plan is made from.
const maxShownLeads = 40

// ask asks which questions the file answers, where the open ones may be
// answered, and what the story raises, checks every answer against the
// file, the questions and the frontier, and says how many questions it
// closed.
func (r Run) ask(ctx context.Context, st *state) (int, error) {
	leads := st.pick(maxShownLeads, false)
	var w strings.Builder
	w.WriteString(stories.ResearchFile(st.res))
	w.WriteString("\nResearch questions:\n")
	fixed := 0
	for _, q := range st.res.Questions {
		if !q.Own && !q.Note {
			fixed++
			fmt.Fprintf(&w, "R%d. %s\n", fixed, q.Text)
		}
	}
	w.WriteString("\nQuestions:\n")
	for _, q := range st.res.Questions {
		fmt.Fprintf(&w, "%d. %s (%s)\n", q.ID, q.Text, q.State)
	}
	w.WriteString("\nFacts by id:\n")
	for _, f := range st.res.Facts {
		fmt.Fprintf(&w, "%d. %s\n", f.ID, f.Says)
	}
	w.WriteString("\nLinks not read yet:\n")
	for i, p := range leads {
		fmt.Fprintf(&w, "%d. %s %s\n", i+1, p.lead.Link, oneLine(p.lead.Why, 120))
	}
	got, err := ask[asked](ctx, r.Model, stories.Ask{System: askSystem, User: w.String(), Schema: askSchema, MaxTokens: 1200})
	if err != nil {
		return 0, err
	}
	answers := map[int][]int{}
	for _, a := range got.Answered {
		answers[a.Question] = append(answers[a.Question], a.Facts...)
	}
	closed := st.answer(answers)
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
