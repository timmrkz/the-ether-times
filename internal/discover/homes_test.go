package discover

import (
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A maker is counted by its name, however the model wrote it around the
// name, and a name that is only "the team" is no maker.
func TestAMakerIsCountedByItsName(t *testing.T) {
	for name, want := range map[string]string{
		"Gattaca":              "gattaca",
		"the Gattaca team":     "gattaca",
		"The Lighthouse Team.": "lighthouse",
		"Sigma Prime":          "sigma prime",
		"LambdaClass (Lambda)": "lambdaclass lambda",
		"the team":             "",
		"  ":                   "",
		"Teamwork Labs":        "teamwork labs",
	} {
		if got := makerKey(name); got != want {
			t.Errorf("%q counts as %q, want %q", name, got, want)
		}
	}
}

// A maker's own site is searched for once: a search that found it has
// done its work, even one the user removed what it found of, and one that
// found none is not asked again, however long ago it was. A paused one is
// not asked.
func TestAMakersSiteIsSearchedForOnce(t *testing.T) {
	asked := time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC)
	searches := []store.Search{{Key: "a", Way: store.SearchStory, Maker: "Gattaca"}, {Key: "b", Way: store.SearchStory, Maker: "Gattaca"}}
	keys := func(have []store.Source, looked map[string]time.Time, paused map[string]bool) []string {
		var out []string
		for _, a := range homeAsk(searches, have, looked, paused, MaxOrigins) {
			out = append(out, a.story)
		}
		return out
	}
	if got := keys(nil, nil, nil); !slices.Equal(got, []string{"home gattaca"}) {
		t.Errorf("asked %v, want Gattaca's home", got)
	}
	if got := keys(nil, nil, map[string]bool{"home gattaca": true}); len(got) != 0 {
		t.Errorf("asked %v, want none while paused", got)
	}
	if got := keys([]store.Source{{Search: "home gattaca", State: store.Removed}}, nil, nil); len(got) != 0 {
		t.Errorf("asked %v, want none once it found a home, even one removed", got)
	}
	looked := map[string]time.Time{originKey("home gattaca"): asked}
	forget(looked, asked.Add(90*24*time.Hour))
	if got := keys(nil, looked, nil); len(got) != 0 {
		t.Errorf("asked %v again after 90 days, want the search that found nothing left alone", got)
	}
}

// Searches lists a maker's search as next.
func TestSearchesListsAMakersSearch(t *testing.T) {
	t.Parallel()
	next := func(f *Finder) bool {
		list, err := f.Searches()
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(list.Rows, func(r Row) bool { return r.Way == store.SearchHome && r.Next })
	}
	m := &modelStandIn{openings: map[string]string{}, verdicts: map[string]stories.Verdict{}}
	f, _, _, _ := homes(t, m)
	if !next(f) {
		t.Error("Gattaca's home is not listed as next")
	}
}

// A maker research named for kept stories counts as the stories'
// searches name one, and a story whose search named the same maker
// counts once.
func TestTheMakersResearchNamedCountForTheirHomes(t *testing.T) {
	a, b := story("a"), story("b")
	a.story.Research = &store.Research{Maker: "The Gattaca team"}
	b.story.Research = &store.Research{Maker: "Gattaca"}
	searches := []store.Search{{Key: "a", Way: store.SearchStory, Maker: "Gattaca"}}
	got := researchedMakers([]keptStory{a, b}, searches)
	if len(got) != 1 || got[0].Key != "b" || got[0].Maker != "Gattaca" {
		t.Fatalf("researched makers %+v, want only b's, since a's search named it", got)
	}
	asks := homeAsk(append(searches, got...), nil, nil, nil, MaxOrigins)
	if len(asks) != 1 || asks[0].story != "home gattaca" {
		t.Errorf("asked %+v, want Gattaca's home, made by two stories", asks)
	}
}
