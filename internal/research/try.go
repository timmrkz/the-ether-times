package research

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"ethertimes/internal/store"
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
}

// Try asks the question id of s again, on what its research knows and on the
// pages of links, the way a run does: the pages are read and noted, their
// facts sorted into the file, the questions held to it, and what is still open
// is looked for in all that was read. It is for the laboratory, see
// internal/lab, and writes nothing. It tries reading, not finding: every page
// is read whatever it names, and none counts as read before, under its own link
// or another, so one the run read for other questions is noted again. Aside
// says which of them a run would not have read. A real run looks for a few
// questions at once in what it read, and here for this one alone.
func (r Run) Try(ctx context.Context, s store.Story, items []store.Item, id int, links []string) (Tried, error) {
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
		r.lookAgain(ctx, st, &c, 1)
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
