package data

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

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
	r.Now = func() time.Time { return lastRecorded }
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
		!strings.HasPrefix(it.Text, "Weekly options volume on Derive was $487 million in the 7 days to 14 December 2026. 30 days before: $1.04 billion, -53 %. It is 67 % under its record: $1.47 billion in the 7 days to 21 September 2026.") ||
		it.URL != "https://defillama.com/protocol/derive" || it.Section != "defi" || it.Place != "notional/" {
		t.Errorf("finding %+v", it)
	}
	keptApart(t, it.Text, it.Numbers)
}

// Derive's weekly volume often doubles in a week, so a move the rules
// alone would tell is not told unless it stands out past its bar. With
// its answer cut at 11 December 2026, the newest the rules find is its
// rise of 139 % in the week to 9 December, which a chart with no bar
// tells and Derive's does not. Nor does Derive's bring its week's move,
// which in a surge would be told again on every day of it.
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
	unbarred.kinds = maps.Clone(derive.kinds)
	k := unbarred.kinds["notional"]
	k.bar = 0
	unbarred.kinds["notional"] = k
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

// Derive's open interest is V2's and V3's added: on 6 October 2026, the
// day V3 began, V2's last value of 1 and V3's first of $2.236 billion,
// and on 16 December, the newest day the walk's move is read on, V3's
// alone, $1.392 billion.
func TestDeriveOpenInterestJoinsV2AndV3(t *testing.T) {
	fetch := func(address string) ([]byte, error) { return fixture(t, address), nil }
	unbarred := derive
	unbarred.kinds = maps.Clone(derive.kinds)
	k := unbarred.kinds["open-interest"]
	k.bar = 0
	unbarred.kinds["open-interest"] = k
	_, mv, err := unbarred.visit(fetch, store.Place{Kind: "open-interest", Name: "Options open interest on Derive"}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), lastRecorded)
	if err != nil || mv == nil {
		t.Fatalf("%+v, %v", mv, err)
	}
	s := mv.bring().item.Series
	at := func(d time.Time) float64 {
		i := int(d.Sub(s.First) / (24 * time.Hour))
		if i < 0 || i >= len(s.Values) {
			t.Fatalf("the series %s to %d days later holds no %s", s.First, len(s.Values), d)
		}
		return s.Values[i]
	}
	if s.First.After(time.Date(2025, 12, 17, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("the series starts %s, after V2's year", s.First)
	}
	if v := at(time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)); v != 2_236_000_001 {
		t.Errorf("6 October: %v", v)
	}
	if v := s.Values[len(s.Values)-1]; v != 1_392_249_025 {
		t.Errorf("the newest day: %v", v)
	}
}
