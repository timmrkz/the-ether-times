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

// A maker's search waits in briefs, as the user's own do: asked, it is
// due again once store.ProbationBriefs briefs went out since, however
// many days that is, and when it was asked outlives the month a story's
// search is kept. A paused one, or one that found a source, is not
// asked.
func TestAMakersSearchWaitsInBriefsAndNotOnceItFoundAHome(t *testing.T) {
	asked := time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC)
	searches := []store.Search{{Key: "a", Way: store.SearchStory, Maker: "Gattaca"}, {Key: "b", Way: store.SearchStory, Maker: "Gattaca"}}
	looked := map[string]time.Time{originKey("home gattaca"): asked}
	sent := make([]time.Time, store.ProbationBriefs-1)
	for i := range sent {
		sent[i] = asked.Add(time.Duration(i+1) * 24 * time.Hour)
	}
	keys := func(have []store.Source, paused map[string]bool) []string {
		var out []string
		for _, a := range homeAsk(searches, have, looked, sent, paused, MaxOrigins) {
			out = append(out, a.story)
		}
		return out
	}
	if got := keys(nil, nil); len(got) != 0 {
		t.Errorf("asked %v after %d briefs, want none before %d", got, len(sent), store.ProbationBriefs)
	}
	sent = append(sent, asked.Add(60*24*time.Hour))
	if got := keys(nil, nil); !slices.Equal(got, []string{"home gattaca"}) {
		t.Errorf("asked %v after %d briefs, want Gattaca's home", got, len(sent))
	}
	if got := keys(nil, map[string]bool{"home gattaca": true}); len(got) != 0 {
		t.Errorf("asked %v, want none while paused", got)
	}
	if got := keys([]store.Source{{Search: "home gattaca", State: store.Removed}}, nil); len(got) != 0 {
		t.Errorf("asked %v, want none once it found a home, even one removed", got)
	}
	forget(looked, asked.Add(90*24*time.Hour))
	if _, ok := looked[originKey("home gattaca")]; !ok {
		t.Error("when a maker's search was asked was let go of after a month")
	}
}

// Searches lists a maker's search as next only when the model is there
// to ask it.
func TestSearchesListsAMakersSearchOnlyWithTheModel(t *testing.T) {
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
		t.Error("with the model, Gattaca's home is not listed as next")
	}
	f.Model = func() stories.Model { return nil }
	if next(f) {
		t.Error("with no model, Gattaca's home is listed as next")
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
	asks := homeAsk(append(searches, got...), nil, nil, nil, nil, MaxOrigins)
	if len(asks) != 1 || asks[0].story != "home gattaca" {
		t.Errorf("asked %+v, want Gattaca's home, made by two stories", asks)
	}
}
