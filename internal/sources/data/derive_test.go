package data

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// deriveRecorded is when Derive's answers were recorded.
var deriveRecorded = time.Date(2026, 12, 17, 16, 34, 0, 0, time.UTC)

// Derive is read through DefiLlama: both its places, its weekly options
// volume and its open interest, are visited on every walk, the open
// interest from the answers of V2 and V3 together. In the answers
// recorded, its weekly volume fell to $487 million in the week to 14
// December 2026, from $1.31 billion, after a month over $500 million,
// and a brief from 16 December is told that, linking to Derive's page on
// DefiLlama.
func TestDeriveTellsWhatItsOptionsDo(t *testing.T) {
	a := serve(t)
	r := a.reader(1)
	r.Now = func() time.Time { return deriveRecorded }
	src := store.Source{Kind: store.KindData, Address: "https://www.derive.xyz"}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC), Briefs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Map.Places) != 2 {
		t.Fatalf("the map is %+v, want its two places", res.Map.Places)
	}
	for _, p := range res.Map.Places {
		if !p.Visited || p.Failed != "" {
			t.Errorf("%+v", p)
		}
	}
	if !slices.Contains(res.Map.Unread, "Options premium") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	for _, address := range []string{deriveOIV2, deriveOIV3} {
		if !slices.Contains(a.asked, address) {
			t.Errorf("%s was not asked, only %q", address, a.asked)
		}
	}
	if len(res.Items) != 1 {
		t.Fatalf("%d findings, want 1: %+v", len(res.Items), res.Items)
	}
	it := res.Items[0]
	if it.Title != "Weekly options volume on Derive falls back under $500 million" ||
		!strings.HasPrefix(it.Text, "Weekly options volume on Derive was $487 million on 14 December 2026. A week before: $1.31 billion, -63 %.") ||
		it.URL != "https://defillama.com/protocol/derive" || it.Section != "defi" || it.Place != "notional/" {
		t.Errorf("finding %+v", it)
	}
}

// Derive's weekly volume often doubles in a week, so a move the rules
// alone would tell is not told unless it stands out past the site's bar.
// With its answer cut at 11 December 2026, the newest the rules find is
// its rise of 139 % in the week to 9 December, which a site with no bar
// tells and Derive does not, nor brings as the walk's move.
func TestDeriveTellsOnlyWhatStandsOutPastItsBar(t *testing.T) {
	var doc struct {
		Name  string       `json:"name"`
		Chart [][2]float64 `json:"totalDataChart"`
	}
	if err := json.Unmarshal(fixture(t, deriveNotional), &doc); err != nil {
		t.Fatal(err)
	}
	end := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	doc.Chart = slices.DeleteFunc(doc.Chart, func(p [2]float64) bool { return p[0] > float64(end.Unix()) })
	cut, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(string) ([]byte, error) { return cut, nil }
	place := store.Place{Kind: "notional", Name: "Weekly options volume on Derive"}
	from, now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), end.Add(12*time.Hour)
	unbarred := derive
	unbarred.bar = 0
	got, mv, err := unbarred.visit(fetch, place, from, now)
	if err != nil || len(got) != 1 || got[0].item.Title != "Weekly options volume on Derive up 139 % in a week" || mv == nil {
		t.Fatalf("with no bar: %+v, %+v, %v", got, mv, err)
	}
	got, mv, err = derive.visit(fetch, place, from, now)
	if err != nil || len(got) != 0 || mv != nil {
		t.Errorf("with Derive's bar: %+v, %+v, %v", got, mv, err)
	}
}

// Two answers of one chart are added day by day: a day in both is their
// sum, a day in one alone its value, in the order of the days, and a sum
// that is no value a series may hold is no series.
func TestTwoAnswersAddUpDayByDay(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 10, day, 0, 0, 0, 0, time.UTC) }
	got, err := added(
		[]point{{At: d(4), Value: 2250}, {At: d(5), Value: 2240}, {At: d(6), Value: 1}},
		[]point{{At: d(7), Value: 2300}, {At: d(6), Value: 2236}},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []point{{At: d(4), Value: 2250}, {At: d(5), Value: 2240}, {At: d(6), Value: 2237}, {At: d(7), Value: 2300}}
	if !slices.Equal(got, want) {
		t.Errorf("added %v, want %v", got, want)
	}
	if got, err := added([]point{{At: d(4), Value: maxValue}}, []point{{At: d(4), Value: maxValue}}); err == nil {
		t.Errorf("added %v", got)
	}
}
