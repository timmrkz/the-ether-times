package stories

import (
	"context"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// Trial is a round of drafts of s, a story of the brief id, as Write would
// have written it on day, and keeps none of them, for a test of the
// Laboratory that drafts one story in several ways. s is the story as the test
// wants it read, its research above all, so its drafts so far and the user's
// own words for it are left out, and out of the blurbs they published too: with
// the blurb that went out among its examples, a drafting would only copy it.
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
