package lab

import (
	"context"
	"fmt"
	"time"

	"ethertimes/internal/store"
)

// The two ways a data story is drafted.
const (
	withoutHour = "Before"
	withHour    = "After"
)

// hour tries whether the drafts of a data story get better once the app reads
// who made the change from the hour its number jumped, see senders in
// sources/data. It
// takes moves of the last days and not the user's stories of them, since
// growthepie gives the hours of 14 days alone. A story of each is drafted from
// how the number moved, without who moved it and with it. The chains are read
// from the user's own connection, so it also shows how long that takes there.
var hour = Test{
	Key: "hour", Tab: "The hour it began",
	Name:  "Do drafts say why a number moved, once the app reads its chain from the hour it began?",
	Does:  "Takes the 2 moves whose drafts said something false at 18:04 on 28 December, reads the blocks of each chain from the hour it began for who made it, and writes drafts without that and with it. Your stories stay as they are.",
	Costs: "Costs nothing.", Seconds: 60,
	Says: Words{Told: "Written", Whole: "No story yet"}, Head: "What appeared",
	Means: "Written is a move with drafts before and after, under the table. Before is written from the number alone, After from the chain too, and neither from a page of the web. Read which you would rather send: whether the names are true was looked up by hand, this does not check it. Each way is written once, so a small difference may be chance. No story yet is one where nothing worth naming appeared, so nothing is written.",
	Cases: hourCases(),
	Try:   tryHour,
}

// moves are the moves of the test, by growthepie's numbers of 28 December 2026.
var moves = []struct {
	key, chain string
	day        int
	up         int
	// week is the transactions of the week, and before of the one before it.
	week, before string
}{
	{"ink", "Ink", 27, 106, "27.8 million", "13.5 million"},
	{"fraxtal", "Fraxtal", 27, 1004, "5.34 million", "483k"},
	{"optimism", "OP Mainnet", 27, 20, "17.9 million", "15 million"},
	{"zksync_era", "ZKsync Era", 24, 72, "152k", "88,400"},
	{"linea", "Linea", 24, 31, "144k", "110k"},
}

// hourCases is the two of moves whose drafts said something false in the first
// run: one account of 19 % that drives ZKsync Era, and calls told as made since
// their contract was. A case is tried on a story, and here
// that is one of the user's in name alone: its brief is where the drafting
// takes the user's blurbs and tags from.
func hourCases() []Case {
	var out []Case
	for _, no := range []int{3, 4} {
		out = append(out, Case{No: no, Brief: "2026-12-27", Story: "a84089a9eb637fa3-3"})
	}
	return out
}

func tryHour(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	m := moves[a.Case.No-1]
	day := time.Date(2026, 12, m.day, 0, 0, 0, 0, time.UTC)
	name := "Weekly transactions on " + m.chain
	finding := store.Item{
		ID: "lab:" + m.key, Kind: "finding", Author: name, At: day,
		Place: "txcount/" + m.key, URL: "https://www.growthepie.com/fundamentals/transaction-count",
		Title: fmt.Sprintf("%s up %d %% in a week", name, m.up),
		Text:  fmt.Sprintf("%s was %s on %s. A week before: %s, +%d %%.", name, m.week, day.Format("2 January 2006"), m.before, m.up),
	}
	b := l.Behind(ctx, finding)
	o := Outcome{Headline: finding.Title, Came: Told, Said: b.Who}
	if b.Who == "" {
		o.Came, o.Said = Whole, b.Nobody
		if b.Nobody == "" {
			o.Said = "Not known: " + b.Senders
		}
		return o, nil
	}
	for _, w := range []struct{ name, who string }{{withoutHour, ""}, {withHour, b.Who}} {
		s := store.Story{ID: finding.ID, Headline: finding.Title, Items: []string{finding.ID}, Research: &store.Research{Course: b.Course.Text, CourseDay: b.Course.Day, Who: w.who}}
		drafts, err := l.Draft(ctx, a.Brief, s, finding, day.AddDate(0, 0, 1))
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
