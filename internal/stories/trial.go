package stories

import (
	"context"
	"errors"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// OnTrial is s, a story of the brief id, as a test of the Laboratory drafts it in
// more ways than one: with its news pointed at, the pages picked that tell it, and
// its links. The user's note and own words are left out, so the ways differ in
// what the test makes them differ in alone, and nothing is kept.
func (e *Editor) OnTrial(ctx context.Context, id string, s store.Story) (store.Story, error) {
	found := s.Found()
	if e.Model == nil || found == nil {
		return s, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return s, err
	}
	in, err := e.reading(id, b)
	if err != nil {
		return s, err
	}
	r := *found
	s.Research, s.Note = &r, ""
	s.Drafts, s.HandEdit, s.EditOf, s.Edits = nil, nil, nil, nil
	if lines := newsLines(s, in.items); len(lines) > 1 {
		if s.News, err = e.pointed(ctx, lines, DataStory(s, in.items)); err != nil {
			return s, err
		}
	}
	pages := e.Store.PagesOf(s.ID)
	if r.NewsPages, err = Nearest(ctx, e.Embed, b.Items, s, pages); err != nil && !errors.Is(err, ErrUnmeasured) {
		return s, err
	}
	r.Links, err = e.linksOf(ctx, s, News(s, in.items), pages)
	return s, err
}

// Trial is a round of drafts of s, see OnTrial, as Write would have written it on
// day in the brief id, checked against its sources, and keeps none of them. apart
// writes one draft for each of its links, tellsMost at most, each from the news,
// the pages that tell it and that one link: a draft that never sees the others
// mixes nothing of theirs in.
func (e *Editor) Trial(ctx context.Context, id string, s store.Story, day time.Time, apart bool) ([]store.Draft, error) {
	if e.Model == nil {
		return nil, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return nil, err
	}
	// With the blurb that went out among its examples a drafting would only copy
	// it.
	b.Stories = slices.DeleteFunc(slices.Clone(b.Stories), func(o store.Story) bool { return o.ID == s.ID })
	in, err := e.reading(id, b)
	if err != nil {
		return nil, err
	}
	set := e.settings()
	read, items := whole(s, in.items, e.Store.PagesOf(s.ID), nil)
	read = named(read, in.tags)
	var r Result
	write := func(s store.Story, want int, only []Angle) ([]store.Draft, error) {
		return e.round(ctx, set, want, &r, nil, func(angles []Angle) Ask {
			if only != nil {
				angles = only
			}
			return DraftAsk(s, set.brief, set.style, in.blurbs, angles, set.words, day, items, in.names, "", nil)
		})
	}
	var drafts []store.Draft
	if !apart {
		if drafts, err = write(read, set.variants, nil); err != nil {
			return nil, err
		}
	} else {
		for i, l := range read.Research.Links[:min(len(read.Research.Links), tellsMost)] {
			one, only := read, *read.Research
			only.Links = []store.Link{l}
			one.Research = &only
			more, err := write(one, 1, Angles[i:i+1])
			if err != nil {
				return nil, err
			}
			drafts = append(drafts, more...)
		}
	}
	drafts = e.onNews(ctx, &r, read, items, "", drafts)
	drafts = e.checked(ctx, &r, drafts, func(drafts []store.Draft) factCheck {
		return BackedCheck(read, drafts, items, in.names, "", nil)
	})
	return drafts, context.Cause(ctx)
}
