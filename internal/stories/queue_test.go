package stories

import (
	"fmt"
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
