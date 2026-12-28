package lab

import (
	"context"
	"slices"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

// The two ways a story is drafted.
const (
	withoutChain = "Before"
	withChain    = "After"
)

// chain tries whether the drafts of a story get truer once the app reads on
// the chain what the story names, an address or a transaction, or who bought
// into the fund it is about. Each story is drafted from its research as it is
// kept, without what the chain says and with it. The chain is read from the
// user's own connection, so it also shows how long that takes there.
var chain = Test{
	Key: "chain", Tab: "What the chain says",
	Name:  "Are drafts truer once the app reads on the chain what a story names?",
	Does:  "Takes 5 stories of 19 to 28 December, 4 that name an address or a transaction and 1 about a fund. Reads each on the chain and writes drafts without that and with it. Your stories stay as they are.",
	Costs: "Costs nothing.", Seconds: 120,
	Says: Words{Told: "Written", Whole: "Nothing on the chain"}, Head: "What the chain says",
	Means: "Written is a story with drafts before and after, under the table. Both are written from the research you have of it, from the same pages, After from the chain too. Read which you would rather send, and whether the amounts are those of the chain. Each way is written once, so a small difference may be chance. Nothing on the chain is a story it said nothing of, so nothing is written.",
	Cases: []Case{
		{No: 1, Brief: "2026-12-28", Story: "11ac72771bcecfea"},
		{No: 2, Brief: "2026-12-26", Story: "f6379c8173d06e64"},
		{No: 3, Brief: "2026-12-28", Story: "f15588034d5eca7b-2"},
		{No: 4, Brief: "2026-12-22", Story: "c7bc043e69b822f1"},
		{No: 5, Brief: "2026-12-19", Story: "17fb80153bdd0427"},
	},
	Try: tryChain,
}

func tryChain(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	var items []store.Item
	for _, id := range a.Story.Items {
		if i := slices.IndexFunc(a.Items, func(it store.Item) bool { return it.ID == id }); i >= 0 {
			items = append(items, a.Items[i])
		}
	}
	before := *a.Story.Research
	if l.Embed != nil && !before.NewsPicked {
		// Researched before the pages a story is written from were picked: they are
		// picked here as Write would, for both ways alike.
		pick := research.Run{
			Apart: research.Apart(l.Embed, a.Items, a.Story, func() string { return a.Story.Note }),
			Near:  research.Near(l.Embed, a.Items, a.Story),
			Pages: func() []store.ResearchPage { return l.Store.PagesOf(a.Story.ID) },
		}
		picked, _, err := pick.Pick(ctx, a.Story, items, before)
		if err != nil {
			return Outcome{}, err
		}
		before = picked
	}
	before.OnChain, before.Who = "", ""
	after := before
	o := Outcome{Came: Told}
	if i := slices.IndexFunc(items, func(it store.Item) bool { return it.Kind == "finding" }); i >= 0 {
		b := l.Behind(ctx, items[i])
		after.Who, after.Course, after.CourseDay = b.Who, b.Course.Text, b.Course.Day
		o.Said, o.Why = b.Who, b.Senders
	} else {
		after.OnChain, o.Why = l.OnChain(ctx, items, a.Story.Note)
		o.Said = after.OnChain
	}
	if o.Said == "" {
		o.Came, o.Said, o.Why = Whole, o.Why, ""
		return o, nil
	}
	o.Said += "\n(" + o.Why + ")"
	o.Why = ""
	for _, w := range []struct {
		name     string
		research store.Research
	}{{withoutChain, before}, {withChain, after}} {
		s := a.Story
		s.Research = &w.research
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
