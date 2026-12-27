package lab

import (
	"context"
	"errors"
	"fmt"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The ways a story is drafted: from every fact research kept, as it is, and
// from those of the pages that are about the story, see stories.OwnFacts, with
// the background written again from them.
const (
	asIs    = "as it is"
	ownOnly = "its own facts"
)

// ownFacts drafts the story of c in both ways. The report carries the drafts,
// and whoever wrote the test counts in how many of each way a draft tells of
// something else. The page shows none.
func ownFacts(ctx context.Context, l *Lab, s asked, _ Case) (Outcome, error) {
	o := Outcome{}
	kept, apart, err := stories.OwnFacts(ctx, l.Embed, s.items, s.story)
	if err != nil {
		return o, err
	}
	o.Apart = apart
	o.Said = fmt.Sprintf("%d of %d facts", len(s.story.Research.Facts)-len(kept.Facts), len(s.story.Research.Facts))
	if len(apart) == 0 {
		o.Came = Whole
		return o, nil
	}
	if len(kept.Facts) > 0 {
		told, fits, err := research.Run{Model: l.Model, Now: l.Store.Now}.Tell(ctx, kept)
		if err != nil {
			return o, err
		}
		if !fits {
			return o, errors.New("the language model wrote no background from the facts left")
		}
		kept = told
	}
	for _, w := range []struct {
		name     string
		research *store.Research
	}{{asIs, s.story.Research}, {ownOnly, &kept}} {
		began, story := l.Store.Now(), s.story
		story.Research = w.research
		drafts, err := l.Draft(ctx, s.brief, story, s.day)
		if err != nil {
			return o, err
		}
		o.Ways = append(o.Ways, Way{Name: w.name, Background: w.research.Background, Drafts: drafts, Ms: l.Store.Now().Sub(began).Milliseconds()})
	}
	o.Came = Told
	return o, nil
}
