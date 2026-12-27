package research

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Tried is what came of a question asked again on pages of its own, see
// Run.Try: the facts that answer it, none while it stays open, what the trail
// says of each page, and whether only the look through what was read already
// found the answer, see lookAgain.
type Tried struct {
	Answer []store.Fact
	Read   []store.Read
	Again  bool
	// Aside are the pages a run would have left unread as other news, see
	// aboutStory, found the way the trail says, or by a search for the
	// question.
	Aside []string
	// Wrong is each ask of the language model whose answer was of no use, so
	// a question still open may have had its answer.
	Wrong []string
	// Looks are the looks through all that was read, see lookThrough.
	Looks []Look
}

// wholeLooks is how often a question is asked of all that was read, since an
// answer that comes and goes is none to build on. The first counts, as a run
// asks once. The model keeps what it read, so the others take a second or two.
const wholeLooks = 3

// wholeMost is how many letters of what was read are shown at most, so the ask
// fits the model as it is loaded, see engine.PromptRoom: a whole page,
// sources.MaxWhole, its numbers, and the facts of a file.
const wholeMost = 45_000

// Look is what the language model said of a question once: the words of the
// passage it named, what that says, what the question misses, its yes or no,
// and whether research takes that for an answer.
type Look struct {
	Passage string `json:"passage"`
	Says    string `json:"says"`
	Misses  string `json:"misses"`
	Answers string `json:"answers"`
	Taken   bool   `json:"taken"`
}

// lookThrough looks for the answer to q in all st has, in the order it was
// read, each page under its title, where lookAgain shows the model only the
// againPassages closest. It asks in the same words, so what differs between the
// two is what the model sees. by is the passage that answers, nil for none.
func (r Run) lookThrough(ctx context.Context, st *state, q store.Question) (looks []Look, by *again, err error) {
	var w strings.Builder
	fmt.Fprintf(&w, "%s\nq1: %s\n", r.lookHead(st), q.Text)
	var shown []again
	letters, under := 0, ""
	for _, p := range st.passages() {
		line := fmt.Sprintf("%d. %q\n", len(shown)+1, p.words)
		if title := st.titled(p.page); title != under {
			line, under = title+"\n"+line, title
		}
		if letters += utf8.RuneCountInString(line); letters > wholeMost {
			break
		}
		w.WriteString(line)
		shown = append(shown, p)
	}
	if len(shown) == 0 {
		return nil, nil, nil
	}
	may := st.mayAnswer(q)
	ctx, looking := trace.Start(ctx, "look through all that was read", trace.Int("passages", len(shown)))
	defer func() { looking.End(err) }()
	for i := range wholeLooks {
		got, err := ask[map[string]verdict](ctx, r.Model, "the answer in all that was read", stories.Ask{System: againSystem, User: w.String() + againAsk, Schema: againSchema([]int{len(shown)}), MaxTokens: 120})
		if err != nil {
			return looks, by, err
		}
		v := got["q1"]
		named, _ := v.passage(shown)
		p, ok := v.answer(q.Text, shown)
		ok = ok && may(p)
		looks = append(looks, Look{Passage: named.words, Says: v.Says, Misses: v.Misses, Answers: v.Answers, Taken: ok})
		if ok && i == 0 {
			by = &p
		}
	}
	return looks, by, nil
}

// Try asks the question id of s again, on what its research knows and on the
// pages of links, the way a run does: the pages are read and noted, their
// facts sorted into the file, the questions held to it, and what is still open
// is looked for in all that was read. It is for the laboratory, see
// internal/lab, and writes nothing. It tries reading, not finding: every page
// is read whatever it names, and none counts as read before, under its own link
// or another, so one the run read for other questions is noted again. Aside
// says which of them a run would not have read. A real run looks for a few
// questions at once in what it read, and here for this one alone. With whole it
// is looked for in every sentence of that, see lookThrough.
func (r Run) Try(ctx context.Context, s store.Story, items []store.Item, id int, links []string, whole bool) (Tried, error) {
	if s.Found() == nil {
		return Tried{}, fmt.Errorf("the story has no research")
	}
	res := clone(*s.Found())
	at := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.ID == id })
	if at < 0 {
		return Tried{}, fmt.Errorf("the research has no question %d", id)
	}
	var settings []string
	for _, q := range res.Questions {
		if q.OfSettings() {
			settings = append(settings, q.Text)
		}
	}
	res.Questions[at].State, res.Questions[at].Answer, res.Questions[at].Dead = store.QuestionOpen, nil, 0
	var picks []pick
	for _, l := range links {
		if l = clean(l); l != "" {
			picks = append(picks, pick{lead: store.Lead{Link: l, Why: FromWeb, Step: 1, For: []int{id}}, question: id})
		}
	}
	read := func(l string) bool {
		return slices.ContainsFunc(picks, func(p pick) bool { return p.lead.Link == l })
	}
	leads := map[string]store.Lead{}
	for _, p := range picks {
		leads[p.lead.Link] = p.lead
	}
	for i := range res.Trail {
		t := &res.Trail[i]
		if t.Print = ""; read(t.Link) && t.Lead != nil {
			lead := *t.Lead
			lead.Link = t.Link
			leads[t.Link] = lead
		}
	}
	res.Trail = slices.DeleteFunc(res.Trail, func(t store.Read) bool { return read(t.Link) })
	before := len(res.Trail)
	st := newState(&res, s, items, settings, r.Archive.usage)
	near := maps.Clone(st.near)
	for _, p := range picks {
		st.near[p.lead.Link] = true
	}
	// Only the pages given are read, never a link left from before.
	res.Frontier = nil
	var out Tried
	if len(picks) > 0 {
		t, err := r.turn(ctx, st, picks, maxTurns, false)
		if err != nil {
			return Tried{}, err
		}
		if t.Unsorted {
			out.Wrong = append(out.Wrong, "its sorting of the facts")
		}
		if t.Unplanned {
			out.Wrong = append(out.Wrong, "its check of the questions")
		}
	} else if _, err := r.check(ctx, st); err != nil {
		return Tried{}, err
	}
	out.Read = slices.Clone(res.Trail[before:])
	q := st.question(id)
	was := q.State
	q.State = store.QuestionOpen
	tried := st.near
	st.near = near
	for _, page := range st.had {
		if !st.aboutStory(leads[page.Link], page) {
			out.Aside = append(out.Aside, page.Link)
		}
	}
	st.near, q.State = tried, was
	if st.stated(*q) && q.State != store.QuestionAnswered {
		// One page is enough once a run ends, see state.end.
		st.closeStated(q)
	}
	if q.State != store.QuestionAnswered {
		q.State = store.QuestionOpen
		for i := range res.Questions {
			if o := &res.Questions[i]; o.ID != id && o.State != store.QuestionAnswered {
				o.State = store.QuestionAside
			}
		}
		var c Counts
		if whole {
			looks, by, err := r.lookThrough(ctx, st, *q)
			if out.Looks, c.AgainFailed = looks, err != nil; by != nil {
				st.answeredBy(id, *by)
				c.Again++
			}
		} else {
			r.lookAgain(ctx, st, &c, 1)
		}
		if err := ctx.Err(); err != nil {
			return Tried{}, err
		}
		q = st.question(id)
		if out.Again = c.Again > 0; c.AgainFailed {
			out.Wrong = append(out.Wrong, "its look through what was read")
		}
	}
	if q.State == store.QuestionAnswered {
		for _, f := range res.Facts {
			if slices.Contains(q.Answer, f.ID) {
				out.Answer = append(out.Answer, f)
			}
		}
	}
	return out, nil
}
