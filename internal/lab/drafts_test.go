package lab

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// The test takes the stories in the latest briefs that were researched the way there was,
// and leaves out the others.
func TestTheDraftsTestTakesStoriesResearchedBefore(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return day })
	if err != nil {
		t.Fatal(err)
	}
	found := func(taken bool) *store.Research {
		return &store.Research{Facts: []store.Fact{{ID: 1, Quote: "It is live."}}, Trail: []store.Read{{Link: "https://a.example/", Taken: taken}}}
	}
	drafts := []store.Draft{{Headline: "It is live"}}
	var ids []string
	for i := range 3 {
		b, err := st.NewBrief(day.AddDate(0, 0, i), day.AddDate(0, 0, i-1))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Stories = []store.Story{
				{ID: "old", Research: found(false), Drafts: drafts},
				{ID: "new", Research: found(true), Drafts: drafts},
				{ID: "undrafted", Research: found(false)},
				{ID: "unread", Drafts: drafts},
				{ID: store.OwnPrefix + "typed", Research: found(false), Drafts: drafts},
				{ID: "rejected", Research: found(false), Drafts: drafts},
			}
			b.Order = []string{"old", "new", "undrafted", "unread", store.OwnPrefix + "typed"}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	cases := Ready([]Test{pairs}, st)[0].Cases
	if len(cases) != 2 || cases[0].Brief != ids[2] || cases[1].Brief != ids[1] || cases[0].Story != "old" || cases[1].Story != "old" || cases[0].No == cases[1].No {
		t.Errorf("the cases are %+v", cases)
	}
	if again := Ready([]Test{pairs}, st)[0].Cases; again[0] != cases[0] {
		t.Errorf("read again the first case is %+v, was %+v", again[0], cases[0])
	}
}

// An outcome holds the drafts of both sides and which of them is new, and one side is not
// always first.
func TestTheDraftsOfBothSidesAreKept(t *testing.T) {
	t.Parallel()
	had, fresh := []Wording{{Headline: "Before"}}, []Wording{{Headline: "After"}}
	firsts := map[int]int{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		l := &Lab{Drafts: func(context.Context, Case) (Pair, error) { return Pair{Had: had, New: fresh, Pages: 7}, nil }}
		o, err := pairs.Try(t.Context(), l, Asked{Case: Case{Story: id}, Story: store.Story{ID: id}})
		if err != nil || o.Came != Told || o.Said != "1 before, 1 new, 7 pages" {
			t.Fatalf("the outcome is %+v, %v", o, err)
		}
		side := map[int][]Wording{1: o.Sides.First, 2: o.Sides.Second}
		if side[o.Sides.New][0].Headline != "After" || side[3-o.Sides.New][0].Headline != "Before" {
			t.Errorf("%s: %+v names the wrong side", id, o.Sides)
		}
		firsts[o.Sides.New]++
	}
	if firsts[1] == 0 || firsts[2] == 0 {
		t.Errorf("the new drafts stand first %d times and second %d", firsts[1], firsts[2])
	}
	none := &Lab{Drafts: func(context.Context, Case) (Pair, error) { return Pair{Had: had, Without: "nothing found"}, nil }}
	if o, err := pairs.Try(t.Context(), none, Asked{}); err != nil || o.Came != Whole || o.Why != "nothing found" {
		t.Errorf("with no new drafts the outcome is %+v, %v", o, err)
	}
	fails := &Lab{Drafts: func(context.Context, Case) (Pair, error) { return Pair{}, errors.New("no model") }}
	if _, err := pairs.Try(t.Context(), fails, Asked{}); err == nil {
		t.Error("a story that could not be drafted is no failure")
	}
}
