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
)

// A number of a dashboard is news in the brief it came in and in no other:
// no brief of a later day has it again, whether or not one ran it, as Tim
// asked on 27 December 2026 after USDS at $1.0290 stood there two days
// running. A new reading of the same place is news again.
func TestAnOldNumberDoesNotComeBackOnANewDay(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	readings := []string{"USDS at $1.0290", "", "USDS at $1.0310"}
	day := 0
	reads := reader(func(context.Context, sources.Request) (sources.Result, error) {
		title := readings[day]
		if title == "" {
			return sources.Result{Unchanged: true}, nil
		}
		return sources.Result{Items: []store.Item{{ID: title, Kind: "finding", URL: "https://defillama.com/usds", Place: "peg/usds", Title: title, At: c.now()}}}, nil
	})
	add(t, st, store.KindData, "pegs")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: reads, Quiet: true}}}
	for ; day < len(readings); day++ {
		// Two Collects of one day keep the number in the day's brief.
		var last Result
		for range 2 {
			var err error
			if last, err = col.Collect(context.Background(), nil); err != nil {
				t.Fatal(err)
			}
		}
		var got []string
		for _, it := range items(t, st, last.Brief) {
			got = append(got, it.Title)
		}
		if want := strings.Fields(readings[day]); len(want) == 0 && len(got) != 0 || len(want) != 0 && !slices.Equal(got, []string{readings[day]}) {
			t.Errorf("the brief of day %d has %q, want %q alone", day+1, got, readings[day])
		}
		if err := st.UpdateBrief(last.Brief, func(b *store.Brief) error {
			b.Step = store.StepSent
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		c.move(24 * time.Hour)
	}
}

// Once Tim passed over ten shares of a top, the dashboards are asked only
// for one that moved further. One week's move he passed over sets no bar.
func TestSharesTimPassedOverAreNotAskedForAgain(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	var asked []store.Bars
	once := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		asked = append(asked, req.Bars)
		if len(asked) > 1 {
			return sources.Result{Unchanged: true}, nil
		}
		items := []store.Item{{ID: "week", Kind: "finding", URL: "https://defillama.com/week", Title: "week", At: start, Measure: store.MeasureWeek, Moved: 0.02}}
		for i := range 10 {
			id := fmt.Sprintf("share-%d", i)
			items = append(items, store.Item{ID: id, Kind: "finding", URL: "https://defillama.com/" + id, Title: id, At: start, Measure: store.MeasureShare, Moved: 0.05 + float64(i)/100})
		}
		return sources.Result{Items: items}, nil
	})
	add(t, st, store.KindData, "series")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: once, Quiet: true, Walks: true}}}
	first, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(first.Brief, func(b *store.Brief) error {
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || len(asked[0]) != 0 || len(asked[1]) != 1 || asked[1][store.MeasureShare] <= 0.14 || asked[1][store.MeasureShare] > 0.1401 {
		t.Errorf("the source was asked with the bars %v, want none and then a share over 14 points", asked)
	}
}

// BenchmarkCarry is what a collection spends on the briefs before the
// open one: twenty of them there, of 300 items each, three findings, and what the walks learn
// from all, from the store's index.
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
		if _, err := col.carry(open); err != nil {
			b.Fatal(err)
		}
		sent, err := st.Sent()
		if err != nil {
			b.Fatal(err)
		}
		if _, err := st.PlaceCounts(store.Proven(sent)); err != nil {
			b.Fatal(err)
		}
		if _, err := st.Bars(store.Proven(sent)); err != nil {
			b.Fatal(err)
		}
	}
}
