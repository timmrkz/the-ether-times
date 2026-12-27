package stories

import (
	"context"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// Trial is a round of drafts of s, a story of the brief id, as Write would
// have written it on day, and keeps none of them, for a test of the
// Laboratory that drafts one story in two ways. s is the story as the test
// wants it read, so its drafts so far and the user's own words for it are left
// out, and out of the blurbs they published too: with the blurb that went out
// among its examples, a drafting would only copy it.
func (e *Editor) Trial(ctx context.Context, id string, s store.Story, day time.Time) ([]store.Draft, error) {
	if e.Model == nil {
		return nil, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return nil, err
	}
	b.Stories = slices.DeleteFunc(slices.Clone(b.Stories), func(o store.Story) bool { return o.ID == s.ID })
	in, err := e.reading(id, b)
	if err != nil {
		return nil, err
	}
	in.today = day
	s.Drafts, s.HandEdit, s.Edits = nil, nil, nil
	if nothingSaid(s, in.items, s.Note) {
		return nil, ErrNothingSaid
	}
	set := e.settings()
	var r Result
	_, drafts, err := e.written(ctx, s, in, set, set.variants, s.Note, s.Note, nil, &r)
	if err == nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return drafts, err
}

// An Answer is a sentence of a page that answers a question of a story.
type Answer struct {
	Question string
	Fact     store.Fact
}

// Handed is s with answers among what research found, each under its question,
// and one for each draft that has nothing to tell beside the news yet, see
// noted and joinRule. s itself is unchanged.
func Handed(s store.Story, answers []Answer) store.Story {
	r := store.Research{}
	if s.Research = heeded(s); s.Research != nil {
		r = *s.Research
	}
	r.Facts, r.Bridges, r.Questions = slices.Clone(r.Facts), slices.Clone(r.Bridges), slices.Clone(r.Questions)
	fact, question := 0, 0
	for _, f := range r.Facts {
		fact = max(fact, f.ID)
	}
	for _, q := range r.Questions {
		question = max(question, q.ID)
	}
	noting := len(noted(s)) > 0
	for _, a := range answers {
		fact++
		a.Fact.ID = fact
		r.Facts = append(r.Facts, a.Fact)
		at := slices.IndexFunc(r.Questions, func(q store.Question) bool { return q.Text == a.Question })
		if at < 0 {
			question++
			at = len(r.Questions)
			r.Questions = append(r.Questions, store.Question{ID: question, Text: a.Question, Own: true})
		}
		// Where the sources answer the user's note, the drafts tell answers
		// and no bridges, so this is one of them.
		q := &r.Questions[at]
		q.State, q.Answer, q.Note = store.QuestionAnswered, []int{fact}, q.Note || noting
		if !noting {
			r.Bridges = append(r.Bridges, store.Bridge{Words: cut(a.Fact.Words(), notedLong), Page: a.Fact.Page})
		}
	}
	s.Research = &r
	return s
}
