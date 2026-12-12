package collect

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A finding no brief ran and Tim did not reject is offered again in the
// briefs after it, in stories.Recent briefs at most, and one a brief ran
// or Tim rejected is not, see
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
func TestAFindingNoBriefRanIsOfferedForAWeek(t *testing.T) {
	st, c := open(t)
	series := &store.Series{Unit: "usd", First: start.AddDate(0, 0, -2), Values: []float64{1, 2, 3}}
	finding := func(id string) store.Item {
		return store.Item{ID: id, Kind: "finding", URL: "https://defillama.com/" + id, Title: id, At: start.AddDate(0, 0, -1), Series: series}
	}
	asked := 0
	once := reader(func(context.Context, sources.Request) (sources.Result, error) {
		asked++
		if asked > 1 {
			return sources.Result{Unchanged: true}, nil
		}
		return sources.Result{Items: []store.Item{finding("waits"), finding("ran"), finding("rejected"), finding("repeats"), finding("updates"),
			{ID: "news", Kind: "post", URL: "https://example.org/news", At: start}}}, nil
	})
	add(t, st, store.KindData, "series")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: once, Quiet: true}}}

	// collect collects into the next brief, and sends the one before
	// it with the story of each item, ran in it, rejected or covering a
	// story that ran.
	collect := func() store.Brief {
		t.Helper()
		res, err := col.Collect(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, err := st.Brief(res.Brief)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	send := func(b store.Brief) {
		t.Helper()
		err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Step = store.StepSent
			b.Stories = nil
			for _, it := range b.Items {
				s := store.Story{ID: "s-" + it.ID, Items: []string{it.ID}}
				switch it.ID {
				case "ran":
					b.Order = append(b.Order, s.ID)
				case "rejected":
					s.State = store.StateReject
				case "repeats":
					s.Covered = true
				case "updates":
					s.Covered, s.Update = true, true
				}
				b.Stories = append(b.Stories, s)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		c.move(24 * time.Hour)
	}
	ids := func(b store.Brief) []string {
		var out []string
		for _, it := range b.Items {
			out = append(out, it.ID)
		}
		return out
	}

	first := collect()
	if got := ids(first); len(got) != 6 {
		t.Fatalf("the first brief has %v", got)
	}
	// A second collection into the same brief offers nothing twice.
	if got := ids(collect()); len(got) != 6 {
		t.Fatalf("a second collection into the brief makes it %v", got)
	}
	send(first)
	for n := 2; n <= Carried; n++ {
		b := collect()
		if got := ids(b); !slices.Equal(got, []string{"waits", "updates"}) {
			t.Fatalf("brief %d has %v, want the finding no brief ran and the one that updates a story that ran", n, got)
		}
		send(b)
	}
	if got := ids(collect()); len(got) != 0 {
		t.Errorf("brief %d, after %d briefs offered it, has %v", Carried+1, Carried, got)
	}

	// Sources counts a finding offered in several briefs once.
	counts, err := st.SourceCounts(start.AddDate(0, 0, -30))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range counts {
		if c.Items != 6 {
			t.Errorf("Sources counts %d items of the series, want the 6 it gave", c.Items)
		}
	}
}

// A finding is offered for as many briefs as a story that ran covers the
// news after it.
func TestAFindingIsOfferedAsLongAsAStoryCovers(t *testing.T) {
	if Carried != stories.Recent {
		t.Errorf("a finding is offered in %d briefs, a story covers %d", Carried, stories.Recent)
	}
}

// BenchmarkCarry is what a collection spends on the briefs before the
// open one: twenty of them read, of 300 items each, three findings, the
// findings of seven offered again, and what the walks learn from all.
func BenchmarkCarry(b *testing.B) {
	at := start
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		b.Fatal(err)
	}
	for n := range store.ProbationBriefs {
		br, err := st.OpenBrief(at)
		if err != nil {
			b.Fatal(err)
		}
		err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
			for i := range 300 {
				it := store.Item{ID: fmt.Sprintf("%d-%d", n, i), Kind: "post", URL: "https://example.org/" + fmt.Sprint(i), Text: strings.Repeat("words ", 80), At: at}
				if i < 3 {
					it.Kind, it.Place = "finding", "protocol-fees"
				}
				br.Items = append(br.Items, it)
			}
			br.Step = store.StepSent
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
		at = at.Add(24 * time.Hour)
	}
	open, err := st.OpenBrief(at)
	if err != nil {
		b.Fatal(err)
	}
	col := &Collector{Store: st}
	for b.Loop() {
		before, err := col.last(open, store.ProbationBriefs)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := col.carry(open, before); err != nil {
			b.Fatal(err)
		}
		learn(before)
	}
}

// What a walk learns from the briefs before is how many findings of each
// kind of place of each source were offered, each once however many
// briefs carried it, and how many ran in a story of a brief. A finding
// rejected did not run, and an item that is no finding is not counted.
func TestAWalkLearnsWhichFindingsRan(t *testing.T) {
	finding := func(id string, source int64, place string) store.Item {
		return store.Item{ID: id, Source: source, Kind: "finding", Place: place}
	}
	older := store.Brief{
		Items:   []store.Item{finding("a", 1, "protocol-fees"), finding("b", 1, "protocol-fees"), finding("c", 1, "fees-list"), {ID: "p", Source: 1, Kind: "post"}},
		Stories: []store.Story{{ID: "s1", Items: []string{"a", "p"}}, {ID: "s2", Items: []string{"c"}, State: store.StateReject}},
		Order:   []string{"s1"},
	}
	newer := store.Brief{
		Items:   []store.Item{finding("b", 1, "protocol-fees"), finding("d", 2, "project-tvs")},
		Stories: []store.Story{{ID: "s3", Items: []string{"b"}}},
		Order:   []string{"s3"},
	}
	got := learn([]store.Brief{newer, older})
	want := map[int64]map[string]sources.Tally{
		1: {"protocol-fees": {Offered: 2, Ran: 2}, "fees-list": {Offered: 1, Ran: 0}},
		2: {"project-tvs": {Offered: 1, Ran: 0}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("learned %v, want %v", got, want)
	}
}
