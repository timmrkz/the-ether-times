package stories

import (
	"fmt"
	"slices"
	"testing"

	"ethertimes/internal/store"
)

// numbersBrief is a brief of data stories, one finding each, a story
// for each place given, scored by its stands as byNumbers scores it.
func numbersBrief(stories ...store.Story) *store.Brief {
	b := &store.Brief{}
	for i, s := range stories {
		it := store.Item{ID: fmt.Sprintf("i%d", i), Kind: "finding", Place: s.Headline, Stands: float64(s.Score) / 2}
		b.Items = append(b.Items, it)
		s.Items, s.Judged = []string{it.ID}, "j"
		b.Stories = append(b.Stories, s)
	}
	return b
}

// numbers is a data story about place, scored score, its finding
// standing at half its score, so a higher score stands out more.
func numbers(id, place string, score int) store.Story {
	return store.Story{ID: id, Headline: place, Score: score}
}

// After a Collect the app queues the one data story that stands out
// most, as Tim chose on 16 December 2026, and only one that scored 3 or
// more, that nobody acted on or took back, about nothing a data story in
// Queued is about, and none once five wait in Queued.
func TestTheDataStoryThatStandsOutMostIsQueued(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		brief *store.Brief
		named map[string]bool
		byApp map[string]bool
		want  string
	}{
		{"the one that stands out most", numbersBrief(numbers("base", "fees/base", 3), numbers("pancake", "volume/pancake", 4), numbers("mantle", "ops/mantle", 1)), nil, nil, "pancake"},
		{"none scored under 3", numbersBrief(numbers("convex", "fees/convex", 2), numbers("mantle", "ops/mantle", 1)), nil, nil, ""},
		{"none of a finding acted on, taken back with Z here or in a brief before", numbersBrief(numbers("pancake", "volume/pancake", 4), numbers("base", "fees/base", 3)), map[string]bool{"i0": true}, nil, "base"},
		{"none Tim acted on", func() *store.Brief {
			b := numbersBrief(numbers("pancake", "volume/pancake", 4), numbers("base", "fees/base", 3))
			b.Stories[0].State = store.StateReject
			return b
		}(), nil, nil, "base"},
		{"none about a subject a data story in Queued is about", func() *store.Brief {
			// A list's row names a layer 2 as the site shows it, a
			// chart by its slug, and both are about Base.
			b := numbersBrief(numbers("base-fees", "projects/layer2/Base", 4), numbers("base-tvl", "project-tvs/base", 4), numbers("linea", "fees/linea", 3))
			b.Stories[0].State = store.StateQueued
			return b
		}(), nil, nil, "linea"},
		{"none once five the app queued wait in Queued", fiveQueued(), nil, map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": true}, ""},
		{"five Tim queued himself do not count", fiveQueued(), nil, nil, "f"},
		{"none not about Ethereum", func() *store.Brief {
			b := numbersBrief(numbers("pancake", "volume/pancake", 4))
			b.Stories[0].Elsewhere = true
			return b
		}(), nil, nil, ""},
		{"none of less going on, however far it stands out", func() *store.Brief {
			b := numbersBrief(numbers("addresses", "daa/ethereum", 4), numbers("base", "fees/base", 3))
			b.Items[0].Quiet = true
			return b
		}(), nil, nil, "base"},
		{"none of less going on that an older build found and scored", func() *store.Brief {
			b := numbersBrief(numbers("addresses", "daa/ethereum", 4), numbers("native", "volume/native", 3))
			b.Items[0].Title = "Daily active addresses on Ethereum Mainnet, weekly average falls back under 500k"
			b.Items[1].Title = "Weekly volume on Native Swap down 1,252 % in a week"
			return b
		}(), nil, nil, ""},
		{"fewer who wait to leave staking is good news", func() *store.Brief {
			b := numbersBrief(numbers("exit", "exit-queue/ethereum", 4))
			b.Items[0].Title = "ETH waiting to exit staking down 46 % in a week"
			return b
		}(), nil, nil, "exit"},
		{"a story that tells a rise beside a fall, by the rise", func() *store.Brief {
			b := numbersBrief(numbers("base", "fees/base", 3))
			b.Items = append(b.Items, store.Item{ID: "low", Kind: "finding", Place: "fees/base", Stands: 3, Quiet: true})
			b.Stories[0].Items = append(b.Stories[0].Items, "low")
			return b
		}(), nil, nil, "base"},
		{"no news, only numbers", func() *store.Brief {
			b := numbersBrief(numbers("pancake", "volume/pancake", 4))
			b.Items[0].Kind = "post"
			return b
		}(), nil, nil, ""},
		{"none not scored yet", func() *store.Brief {
			b := numbersBrief(numbers("pancake", "volume/pancake", 4))
			b.Stories[0].Judged = ""
			return b
		}(), nil, nil, ""},
	}
	for _, c := range cases {
		if got := NumbersToQueue(c.brief, c.named, c.byApp); got != c.want {
			t.Errorf("%s: queued %q, want %q", c.name, got, c.want)
		}
	}
}

// fiveQueued is a brief of five data stories in Queued and a sixth that
// stands out most.
func fiveQueued() *store.Brief {
	b := numbersBrief(numbers("a", "fees/a", 3), numbers("b", "fees/b", 3), numbers("c", "fees/c", 3), numbers("d", "fees/d", 3), numbers("e", "fees/e", 3), numbers("f", "fees/f", 4))
	for i := range 5 {
		b.Stories[i].State = store.StateQueued
	}
	return b
}

// waiting is a story of news about id, scored score, that the app
// marked as one that can wait, its headline leaning meaning toward
// later.
func waiting(id string, score int, meaning float32) store.Story {
	return store.Story{ID: id, Headline: id, Score: score, Judged: "j", Items: []string{"n-" + id},
		Wait: &store.Wait{Of: "j", Meaning: meaning, Would: true}}
}

// A hack that can wait is among what goes to Queued however many wait
// there, and is never taken into the brief.
func TestAHackThatCanWaitIsQueuedPastFive(t *testing.T) {
	t.Parallel()
	b := newsBrief(waiting("hack", 4, 0.05), waiting("plan", 4, 0.05))
	b.Items[len(b.Items)-2] = store.Item{ID: "n-hack", Kind: "event", Title: "Panoptic V2 hacked: $404,500 lost on Ethereum"}
	if in, queue := ToTakeIn(b, nil, nil, 5); len(in) != 0 || !slices.Equal(queue, []string{"hack"}) {
		t.Errorf("took in %q and queued %q, want the hack queued", in, queue)
	}
}

// newsBrief is a brief of the stories given, each with an item of news
// of its own, and a data story, findings, about Base.
func newsBrief(ss ...store.Story) *store.Brief {
	b := numbersBrief(numbers("base", "fees/base", 4))
	for _, s := range ss {
		b.Items = append(b.Items, store.Item{ID: "n-" + s.ID, Kind: "post", Title: "News of " + s.ID})
		b.Stories = append(b.Stories, s)
	}
	return b
}

// After a Collect the app queues the stories that can wait the judge
// scored highest, as Tim chose on 16 December 2026, only those the app
// marked of their latest judgement, scored 3 or more, that nobody acted
// on or took back, and as many as fill Queued up to five it queued.
func TestTheStoriesThatCanWaitScoredHighestAreQueued(t *testing.T) {
	t.Parallel()
	with := func(s store.Story, f func(*store.Story)) store.Story {
		f(&s)
		return s
	}
	five := func(byApp bool) (*store.Brief, map[string]bool) {
		b := newsBrief(waiting("roadmap", 4, 0.05))
		app := map[string]bool{}
		for i := range 5 {
			id := fmt.Sprintf("q%d", i)
			b.Items = append(b.Items, store.Item{ID: "n-" + id, Kind: "post", Title: "News"})
			b.Stories = append(b.Stories, store.Story{ID: id, Items: []string{"n-" + id}, State: store.StateQueued})
			app[id] = byApp
		}
		return b, app
	}
	fiveApp, byApp := five(true)
	fiveTims, _ := five(false)
	cases := []struct {
		name  string
		brief *store.Brief
		acted map[string]bool
		byApp map[string]bool
		want  []string
	}{
		{"the highest scored first", newsBrief(waiting("plan", 3, 0.09), waiting("roadmap", 4, 0.03)), nil, nil, []string{"roadmap", "plan"}},
		{"of two scored the same, the one leaning further toward later first", newsBrief(waiting("plan", 4, 0.03), waiting("roadmap", 4, 0.06)), nil, nil, []string{"roadmap", "plan"}},
		{"as many as fill Queued up to five", func() *store.Brief {
			b, _ := five(true)
			b.Stories = b.Stories[:len(b.Stories)-2]
			for _, id := range []string{"plan", "draft"} {
				b.Items = append(b.Items, store.Item{ID: "n-" + id, Kind: "post", Title: "News"})
				b.Stories = append(b.Stories, waiting(id, 3, 0.05))
			}
			return b
		}(), nil, byApp, []string{"roadmap", "draft"}},
		{"none that could not wait", newsBrief(with(waiting("hack", 5, 0.05), func(s *store.Story) { s.Wait.Would = false })), nil, nil, nil},
		{"none marked of an older judgement", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Judged = "k" })), nil, nil, nil},
		{"none not marked", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Wait = nil })), nil, nil, nil},
		{"none whose post holds no words", func() *store.Brief {
			b := newsBrief(waiting("plan", 4, 0.05))
			b.Items[len(b.Items)-1] = store.Item{ID: "n-plan", Kind: "post", Text: "https://t.co/x"}
			return b
		}(), nil, nil, nil},
		{"none scored under 3", newsBrief(waiting("plan", 2, 0.05)), nil, nil, nil},
		{"none Tim acted on", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Note = "later" })), nil, nil, nil},
		{"none of an item acted on, taken back with Z here or in a brief before", newsBrief(waiting("plan", 4, 0.05), waiting("roadmap", 3, 0.05)), map[string]bool{"n-plan": true}, nil, []string{"roadmap"}},
		{"none Tim worded himself", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Mine = true })), nil, nil, nil},
		{"none of Tim's own", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.ID = store.OwnPrefix + "plan" })), nil, nil, nil},
		{"none not about Ethereum", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Elsewhere = true })), nil, nil, nil},
		{"none set aside", newsBrief(with(waiting("plan", 4, 0.05), func(s *store.Story) { s.Aside = true })), nil, nil, nil},
		{"never a data story", func() *store.Brief {
			b := newsBrief()
			b.Stories[0].Wait = &store.Wait{Of: "j", Meaning: 0.05, Would: true}
			return b
		}(), nil, nil, nil},
		{"none once five the app queued wait in Queued", fiveApp, nil, byApp, nil},
		{"five Tim queued himself do not count", fiveTims, nil, nil, []string{"roadmap"}},
		{"a hack the app queued does not count", func() *store.Brief {
			b, _ := five(true)
			b.Items[len(b.Items)-1] = store.Item{ID: "n-q4", Kind: "event", Title: "Panoptic V2 hacked: $404,500 lost on Ethereum"}
			b.Stories[len(b.Stories)-1].Score = 4
			return b
		}(), nil, byApp, []string{"roadmap"}},
		{"data stories the app queued do not count", func() *store.Brief {
			b := fiveQueued()
			b.Items = append(b.Items, store.Item{ID: "n-plan", Kind: "post", Title: "News of a plan"})
			b.Stories = append(b.Stories, waiting("plan", 3, 0.05))
			return b
		}(), nil, map[string]bool{"a": true, "b": true, "c": true, "d": true, "e": true}, []string{"plan"}},
	}
	for _, c := range cases {
		if got := WaitsToQueue(c.brief, c.acted, c.byApp); !slices.Equal(got, c.want) {
			t.Errorf("%s: queued %q, want %q", c.name, got, c.want)
		}
	}
}
