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

// A finding no brief ran and Tim did not reject is offered again in the
// briefs after it, in store.Carried briefs at most, and one a brief ran
// or Tim rejected is not, see
// docs/decisions/2026-12-12-stories-told-by-numbers.md. Nor is one whose
// numbers are store.FreshDays old, as Tim asked on 21 December 2026.
func TestAFindingNoBriefRanIsOfferedForAWeek(t *testing.T) {
	st, c := open(t)
	series := &store.Series{Unit: "usd", First: start.AddDate(0, 0, -2), Values: []float64{1, 2, 3}}
	finding := func(id string, days int) store.Item {
		return store.Item{ID: id, Kind: "finding", URL: "https://defillama.com/" + id, Title: id, At: start.AddDate(0, 0, -days), Series: series}
	}
	asked := 0
	once := reader(func(context.Context, sources.Request) (sources.Result, error) {
		asked++
		if asked > 1 {
			return sources.Result{Unchanged: true}, nil
		}
		// Brief n is n-1 days after start, so late is n+2 days old in it.
		return sources.Result{Items: []store.Item{finding("waits", 0), finding("ran", 0), finding("rejected", 0), finding("late", 3),
			{ID: "news", Kind: "post", URL: "https://example.org/news", At: start}}}, nil
	})
	add(t, st, store.KindData, "series")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: once, Quiet: true}}}

	// collect collects into the next brief, and sends the one before
	// it with the story of each item, ran in it or rejected.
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
	for n := 2; n <= store.Carried; n++ {
		b := collect()
		want := []string{"waits"}
		if n+2 < store.FreshDays {
			want = append(want, "late")
		}
		if got := ids(b); !slices.Equal(got, want) {
			t.Fatalf("brief %d has %v, want %v", n, got, want)
		}
		send(b)
	}
	if got := ids(collect()); len(got) != 0 {
		t.Errorf("brief %d, after %d briefs offered it, has %v", store.Carried+1, store.Carried, got)
	}

	// Sources counts a finding offered in several briefs once.
	counts, err := st.SourceCounts(start.AddDate(0, 0, -30))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range counts {
		if c.Items != 5 {
			t.Errorf("Sources counts %d items of the series, want the 5 it gave", c.Items)
		}
	}
}

// What Tim is done with though no brief ran it stays away: a finding he wrote
// a note on and left out, USDS at $1.0290 with "This is false." on 26 December
// 2026, and one that hardly stands out, once two briefs had it. One worth a
// line comes back as before, and a faint one once.
func TestAFindingTimPassedForGoodIsNotOfferedAgain(t *testing.T) {
	st, c := open(t)
	brief := func(score map[string]int, note string) []string {
		t.Helper()
		b, err := st.OpenBrief(c.now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (&Collector{Store: st}).carry(b, nil); err != nil {
			t.Fatal(err)
		}
		var has []string
		err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
			if len(b.Items) == 0 && note != "" {
				for id := range score {
					b.Items = append(b.Items, store.Item{ID: id, Kind: "finding", Place: "peg/" + id, Title: id, At: start})
				}
			}
			for _, it := range b.Items {
				has = append(has, it.ID)
				s := store.Story{ID: "s-" + it.ID, Items: []string{it.ID}, Score: score[it.ID]}
				if it.ID == "noted" {
					s.Note = note
				}
				b.Stories = append(b.Stories, s)
			}
			b.Step = store.StepSent
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		c.move(24 * time.Hour)
		slices.Sort(has)
		return has
	}
	score := map[string]int{"noted": 4, "faint": store.WorthALine - 1, "stands": store.WorthALine}
	for n, want := range [][]string{{"faint", "noted", "stands"}, {"faint", "stands"}, {"stands"}} {
		note := ""
		if n == 0 {
			note = "This is false."
		}
		if got := brief(score, note); !slices.Equal(got, want) {
			t.Errorf("brief %d has %v, want %v", n+1, got, want)
		}
	}
}

// Ten shares of a top Tim passed over are not offered again, and the
// dashboards are asked from then on only for one that moved further. A
// week's move he passed over, one of a few, is still offered.
func TestSharesTimPassedOverAreNotOfferedAgain(t *testing.T) {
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
	next, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(next.Brief)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 1 || b.Items[0].ID != "week" || next.Carried != 1 {
		t.Errorf("the next brief is offered %d findings, %+v, want the week's move alone", next.Carried, b.Items)
	}
	if len(asked) != 2 || len(asked[0]) != 0 || len(asked[1]) != 1 || asked[1][store.MeasureShare] <= 0.14 || asked[1][store.MeasureShare] > 0.1401 {
		t.Errorf("the source was asked with the bars %v, want none and then a share over 14 points", asked)
	}
}

// BenchmarkCarry is what a collection spends on the briefs before the
// open one: twenty of them there, of 300 items each, three findings, the
// findings of the last seven offered again, and what the walks learn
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
		if _, err := col.carry(open, nil); err != nil {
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

// A finding whose words were taken out, see store.Forget, has nothing
// left to offer, so it is not carried into the next brief.
func TestAFindingForgottenIsNotOfferedAgain(t *testing.T) {
	st, c := open(t)
	b, err := st.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "gone", Kind: "finding", Source: 1, At: c.now(), Place: "protocol-fees/aave-v3"}}
		b.Step = store.StepSent
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c.move(24 * time.Hour)
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Carried != 0 || len(items(t, st, res.Brief)) != 0 {
		t.Errorf("a finding with no words was offered again: %+v", res)
	}
}

// A number of a place a brief that went out ran is shown once, at the
// foot, see stories.byNumbers, and not offered again: not in the briefs
// after its own, and not once the briefs that ran its place are further
// back than the open one can see, as Tim asked on 19 December 2026 when
// Aligned came back the day after it ran. A number of another place no
// brief ran is offered as before.
func TestANumberOfAPlaceThatRanIsNotOfferedAgain(t *testing.T) {
	st, c := open(t)
	col := &Collector{Store: st}
	brief := func(sent bool, items ...store.Item) store.Brief {
		t.Helper()
		b, err := st.OpenBrief(c.now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := col.carry(b, nil); err != nil {
			t.Fatal(err)
		}
		err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
			b.Items = append(b.Items, items...)
			b.Window.To = c.now()
			if sent {
				b.Step = store.StepSent
				for _, it := range items {
					if it.ID == "aligned" {
						b.Stories = []store.Story{{ID: "s-aligned", Items: []string{it.ID}}}
						b.Order = []string{"s-aligned"}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		c.move(24 * time.Hour)
		b, err = st.Brief(b.ID)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	finding := func(id, place string) store.Item {
		return store.Item{ID: id, Kind: "finding", Source: 1, Place: place, Title: id, At: c.now()}
	}
	has := func(b store.Brief, id string) bool {
		return slices.ContainsFunc(b.Items, func(it store.Item) bool { return it.ID == id })
	}
	// Aligned's number of the day before it ran was offered beside it,
	// and not in its story, and is not offered after.
	brief(true, finding("aligned-0", "provers-week//Aligned"))
	brief(true, finding("aligned", "provers-week//Aligned"))
	brief(true, finding("aligned-1", "provers-week//Aligned"), finding("base", "fees/base"))
	for n := 2; n <= store.Carried+1; n++ {
		// Aligned's new numbers keep coming, and none is offered again,
		// once the brief that ran Aligned is out of sight too.
		var items []store.Item
		if n <= store.Carried {
			items = append(items, finding(fmt.Sprint("aligned-", n), "provers-week//Aligned"))
		}
		b := brief(true, items...)
		for _, it := range b.Items {
			if strings.HasPrefix(it.ID, "aligned-") && it.ID != fmt.Sprint("aligned-", n) {
				t.Errorf("brief %d after Aligned ran offers %s again", n, it.ID)
			}
		}
		if want := n <= store.Carried; has(b, "base") != want {
			t.Errorf("brief %d offers Base's number: %v, want %v", n, has(b, "base"), want)
		}
	}
}
