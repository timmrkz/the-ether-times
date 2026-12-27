package lab

import (
	"context"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The two ways a data story is drafted.
const (
	withoutWho = "Before"
	withWho    = "After"
)

// who tries whether the drafts of a data story get better once they are handed
// who moved its number, see store.Research.Who. It asks the source of the
// number again who that was, writes drafts from the story's research as it is
// kept and from the same with who moved it, and where nobody worth naming did
// it writes none, as Write does.
var who = Test{
	Key: "who", Tab: "Who moved it",
	Name:  "Do drafts get better when they are told who moved the number?",
	Does:  "Asks for each of 5 past data stories who moved its number, and writes its drafts without it and with it, from the research it has and not from your note. Your stories stay as they are.",
	Costs: "Costs nothing.", Seconds: 150,
	Says: Words{Told: "Written", Whole: "No story yet"}, Head: "Who moved it",
	Means: "Written is a story with drafts before and after, under the table, After also with the days of the number read again. Each way is written once, so a small difference may be chance. No story yet is one whose number nobody worth naming moved, so nothing is written.",
	Cases: []Case{
		{No: 1, Brief: "2026-12-27", Story: "c485f211bb0aeea1"},
		{No: 2, Brief: "2026-12-27", Story: "2e2b920f767e77ab"},
		{No: 3, Brief: "2026-12-27", Story: "a84089a9eb637fa3-3"},
		{No: 4, Brief: "2026-12-18", Story: "c485f211bb0aeea1-2"},
		{No: 5, Brief: "2026-12-20", Story: "a84089a9eb637fa3-5"},
	},
	Try: tryWho,
}

func tryWho(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	items := make(map[string]store.Item, len(a.Items))
	for _, it := range a.Items {
		items[it.ID] = it
	}
	b := l.Behind(ctx, stories.Finding(a.Story, items))
	// The user's note was written on drafts that went wrong, so with it a story
	// would be tried as no new one is.
	a.Story.Note = ""
	before, after := *a.Story.Research, *a.Story.Research
	before.Who, before.Nobody = "", ""
	after.Who, after.Nobody = b.Who, b.Nobody
	if b.Course.Text != "" {
		after.Course, after.CourseDay = b.Course.Text, b.Course.Day
	}
	o := Outcome{Came: Told, Said: b.Who}
	if s := a.Story; b.Who == "" {
		if s.Research = &after; stories.NoStoryYet(s, items) {
			return Outcome{Came: Whole, Said: b.Nobody}, nil
		}
		o.Said = "Not known: " + b.Senders
	}
	for _, w := range []struct {
		name string
		from *store.Research
	}{{withoutWho, &before}, {withWho, &after}} {
		s := a.Story
		s.Research = w.from
		drafts, err := l.Draft(ctx, a.Brief, s, a.Day)
		if err != nil {
			return o, err
		}
		way := Way{Name: w.name}
		for _, d := range drafts {
			way.Drafts = append(way.Drafts, Written{Headline: d.Headline, Blurb: d.Blurb})
		}
		o.Ways = append(o.Ways, way)
	}
	return o, nil
}
