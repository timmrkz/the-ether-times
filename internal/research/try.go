package research

import (
	"context"
	"fmt"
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
}

// Try asks the question id of s again, on what its research knows and on the
// pages of links, the way a run does: the pages are read and noted, their
// facts sorted into the file, the questions held to it, and what is still open
// is looked for in all that was read. It is for the laboratory, see
// internal/lab, and writes nothing. The pages count as found by a search for
// the question, and as not read before, so one the run read for other
// questions is noted again. A real run looks for a few questions at once in
// what it read, and here for this one alone.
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
	res.Trail = slices.DeleteFunc(res.Trail, func(t store.Read) bool { return read(t.Link) })
	before := len(res.Trail)
	st := newState(&res, s, items, settings, r.Archive.usage)
	// Only the pages given are read, never a link left from before.
	res.Frontier = nil
	if len(picks) > 0 {
		if _, err := r.turn(ctx, st, picks, maxTurns, false); err != nil {
			return Tried{}, err
		}
	} else if _, err := r.check(ctx, st); err != nil {
		return Tried{}, err
	}
	out := Tried{Read: slices.Clone(res.Trail[before:])}
	q := st.question(id)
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
		out.Again = c.Again > 0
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
