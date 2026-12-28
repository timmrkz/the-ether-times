package stories

import (
	"context"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// Trial is a round of drafts of s, a story of the item told, as Write would
// have written it on day in the brief id, and keeps none of them, for a test of
// the Laboratory that drafts one story in two ways. s is the story as the test
// wants it read, its research above all, so its drafts so far and the user's
// own words for it are left out, and out of the blurbs they published too: with
// the blurb that went out among its examples, a drafting would only copy it.
func (e *Editor) Trial(ctx context.Context, id string, s store.Story, told store.Item, day time.Time) ([]store.Draft, error) {
	if e.Model == nil {
		return nil, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return nil, err
	}
	b.Stories = slices.DeleteFunc(slices.Clone(b.Stories), func(o store.Story) bool { return o.ID == s.ID })
	b.Items = append(slices.Clone(b.Items), told)
	in, err := e.reading(id, b)
	if err != nil {
		return nil, err
	}
	in.today = day
	s.Drafts, s.HandEdit, s.Edits = nil, nil, nil
	set := e.settings()
	var r Result
	read, err := e.wanted(ctx, named(s, in.tags), s.Note, &r)
	if err != nil {
		return nil, err
	}
	drafts, err := e.round(ctx, set, set.variants, &r, nil, func(angles []Angle) Ask {
		return DraftAsk(read, set.brief, set.style, in.blurbs, angles, set.words, in.today, in.items, in.names, s.Note, nil)
	})
	if err != nil {
		return nil, err
	}
	drafts = e.checked(ctx, &r, drafts, func(drafts []store.Draft) factCheck {
		return BackedCheck(read, drafts, in.items, in.names, s.Note, nil)
	})
	return drafts, context.Cause(ctx)
}
