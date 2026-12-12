package collect

import (
	"context"
	"fmt"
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
		return sources.Result{Items: []store.Item{finding("waits"), finding("ran"), finding("rejected"), finding("repeats"),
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
	if got := ids(first); len(got) != 5 {
		t.Fatalf("the first brief has %v", got)
	}
	// A second collection into the same brief offers nothing twice.
	if got := ids(collect()); len(got) != 5 {
		t.Fatalf("a second collection into the brief makes it %v", got)
	}
	send(first)
	for n := 2; n <= stories.Recent; n++ {
		b := collect()
		if got := ids(b); !slices.Equal(got, []string{"waits"}) {
			t.Fatalf("brief %d has %v, want only the finding no brief ran", n, got)
		}
		send(b)
	}
	if got := ids(collect()); len(got) != 0 {
		t.Errorf("brief %d, after %d briefs offered it, has %v", stories.Recent+1, stories.Recent, got)
	}
}

// BenchmarkCarry is what a collection spends on the briefs before the
// open one: seven of them read, of 300 items each, one a finding.
func BenchmarkCarry(b *testing.B) {
	at := start
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		b.Fatal(err)
	}
	for n := range stories.Recent {
		br, err := st.OpenBrief(at)
		if err != nil {
			b.Fatal(err)
		}
		err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
			for i := range 300 {
				it := store.Item{ID: fmt.Sprintf("%d-%d", n, i), Kind: "post", URL: "https://example.org/" + fmt.Sprint(i), Text: strings.Repeat("words ", 80), At: at}
				if i == 0 {
					it.Kind, it.Series = "finding", &store.Series{Unit: "usd", First: at, Values: make([]float64, 366)}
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
		if _, err := col.carry(open); err != nil {
			b.Fatal(err)
		}
	}
}
