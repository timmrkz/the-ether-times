package store

import (
	"bytes"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// A source has no map until one is written, a map written is read back
// as it was, one source's map is not another's, and a map that cannot be
// read is none, so the walk starts over instead of failing for good.
func TestAMapIsKeptForItsSource(t *testing.T) {
	files := afero.NewMemMapFs()
	s, err := Open(files, "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := s.Map(7); err != nil || m.Mapped != -1 || len(m.Places) != 0 {
		t.Fatalf("no map yet gave %+v, %v", m, err)
	}
	want := Map{Mapped: 3, Version: 2, Unread: []string{"news"}, Unmapped: "index down", Places: []Place{
		{Kind: "tvl", Name: "Value locked on Ethereum"},
		{Kind: "protocol-fees", Subject: "aave-v3", Name: "Aave V3", Seen: 3, Visited: true, Failed: "down"},
	}}
	places := want
	want.Series = map[string]Series{"price/ETH-USD": {Unit: "price", First: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Step: time.Hour, Values: []float64{1, 2}}}
	want.Ranges = map[string]Range{"price/ETH-USD": {From: time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Low: 1, High: 3}}
	if err := s.WriteMap(7, want); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Map(7); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, %v", got, err)
	}
	// Sources reads the places alone, without the prices.
	if got, err := s.MapPlaces(7); err != nil || !reflect.DeepEqual(got, places) {
		t.Errorf("places read back %+v, %v", got, err)
	}
	if m, err := s.MapPlaces(8); err != nil || m.Mapped != -1 {
		t.Errorf("another source's places are %+v, %v", m, err)
	}
	if m, _ := s.Map(8); m.Mapped != -1 {
		t.Errorf("another source has %+v", m)
	}
	if err := afero.WriteFile(files, filepath.Join("/app", MapsDir, "7.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m, err := s.Map(7); err != nil || m.Mapped != -1 {
		t.Errorf("a broken map gave %+v, %v", m, err)
	}
	for _, broken := range []string{"{broken", "", "[]", `{"mapped":3,"places":[`, `{"mapped":3`} {
		if err := afero.WriteFile(files, filepath.Join("/app", MapsDir, "7.json"), []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if m, err := s.MapPlaces(7); err != nil || !reflect.DeepEqual(m, Map{Mapped: -1}) {
			t.Errorf("the places of the broken map %q are %+v, %v", broken, m, err)
		}
	}
}

// What a walk learns is how many findings of each kind of place of each
// source the briefs that went out offered, each once however many briefs
// carried it, and how many ran in a story of a brief. A finding rejected
// did not run, an item that is no finding is not counted, and neither is
// a brief that has not gone out, nor one before since.
func TestPlaceCountsSayWhichFindingsRan(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	finding := func(id string, source int64, place string) Item {
		return Item{ID: id, Source: source, Kind: "finding", Place: place, At: at}
	}
	brief := func(items []Item, stories []Story, order []string, out bool) {
		t.Helper()
		b, err := s.OpenBrief(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			b.Items, b.Stories, b.Order = items, stories, order
			b.Window.To = at
			if out {
				b.Step = StepSent
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		at = at.Add(24 * time.Hour)
	}
	brief([]Item{finding("old", 1, "tvl/")}, []Story{{ID: "s0", Items: []string{"old"}}}, []string{"s0"}, true)
	since := at.Add(-time.Hour)
	brief([]Item{finding("a", 1, "protocol-fees/aave-v3"), finding("b", 1, "protocol-fees/uniswap"), finding("c", 1, "fees-list//Morpho"), {ID: "p", Source: 1, Kind: "post", At: at}},
		[]Story{{ID: "s1", Items: []string{"a", "p"}}, {ID: "s2", Items: []string{"c"}, State: StateReject}}, []string{"s1"}, true)
	brief([]Item{finding("b", 1, "protocol-fees/uniswap"), finding("d", 2, "project-tvs/base")},
		[]Story{{ID: "s3", Items: []string{"b"}}}, []string{"s3"}, true)
	brief([]Item{finding("e", 2, "project-tvs/zora")}, []Story{{ID: "s4", Items: []string{"e"}}}, []string{"s4"}, false)
	got, err := s.PlaceCounts(since)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]map[string]PlaceCount{
		1: {"protocol-fees": {Offered: 2, Ran: 2}, "fees-list": {Offered: 1, Ran: 0}},
		2: {"project-tvs": {Offered: 1, Ran: 0}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counted %v, want %v", got, want)
	}
}

// RanPlaces is the places of the findings in the stories of the last
// back briefs before a brief: a finding rejected was not in a brief, a
// brief that did not go out counts as one that did, as Tim said of the
// one of 17 December 2026 that Kit refused, and a brief further back is
// not looked at.
func TestRanPlacesAreWhatTheLastBriefsHeld(t *testing.T) {
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	finding := func(id, place string) Item {
		return Item{ID: id, Source: 1, Kind: "finding", Place: place, At: at}
	}
	brief := func(items []Item, stories []Story, order []string, out bool) string {
		t.Helper()
		b, err := s.OpenBrief(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			b.Items, b.Stories, b.Order = items, stories, order
			b.Window.To = at
			if out {
				b.Step = StepSent
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		at = at.Add(24 * time.Hour)
		return b.ID
	}
	brief([]Item{finding("old", "fees/base")}, []Story{{ID: "s0", Items: []string{"old"}}}, []string{"s0"}, true)
	brief([]Item{finding("aligned", "provers-week//Aligned"), finding("gone", "fees/zora"), {ID: "p", Source: 1, Kind: "post", At: at}},
		[]Story{{ID: "s1", Items: []string{"aligned", "p"}}, {ID: "s2", Items: []string{"gone"}, State: StateReject}}, []string{"s1"}, true)
	brief([]Item{finding("bob", "fees/bob")}, []Story{{ID: "s3", Items: []string{"bob"}}}, []string{"s3"}, false)
	open := brief([]Item{finding("aligned-2", "provers-week//Aligned")}, nil, nil, false)
	for _, c := range []struct {
		back int
		want map[string]bool
	}{
		{0, map[string]bool{}},
		{1, map[string]bool{"fees/bob": true}},
		{2, map[string]bool{"fees/bob": true, "provers-week//Aligned": true}},
		{3, map[string]bool{"fees/bob": true, "provers-week//Aligned": true, "fees/base": true}},
	} {
		got, err := s.RanPlaces(open, c.back)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%d briefs back ran %v, want %v", c.back, got, c.want)
		}
	}
}

// Sources asks for the places of every site at once, again and again
// while a collection runs, so MapPlaces reads a map only as far as its
// places: what the map keeps of the site's answers, nearly all of it, is
// not read, whichever part of it stands first, and what another build
// wrote before the places is passed over.
func TestThePlacesAreReadWithoutWhatTheMapKeeps(t *testing.T) {
	files := afero.NewMemMapFs()
	s, err := Open(files, "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	want := Map{Mapped: 3, Version: 2, Places: []Place{{Kind: "tvl", Name: "Value locked"}}, Unread: []string{"news"}, Unmapped: "index down"}
	path := filepath.Join("/app", MapsDir, "7.json")
	for name, keep := range map[string]func(m *Map){
		"answers": func(m *Map) { m.Kept = map[string]Kept{"held": {}} },
		"prices":  func(m *Map) { m.Series = map[string]Series{"held": {}} },
		"ranges":  func(m *Map) { m.Ranges = map[string]Range{"held": {}} },
	} {
		full := want
		keep(&full)
		if err := s.WriteMap(7, full); err != nil {
			t.Fatal(err)
		}
		raw, err := afero.ReadFile(files, path)
		if err != nil {
			t.Fatal(err)
		}
		// What is kept is made unreadable, so reading on would fail.
		before, _, ok := bytes.Cut(raw, []byte(`"held"`))
		if !ok {
			t.Fatalf("the map keeps no %s: %s", name, raw)
		}
		raw = slices.Concat([]byte(`{"later":{"kept":[1]},`), before[1:], []byte("not read"))
		if err := afero.WriteFile(files, path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := s.MapPlaces(7); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("of a map that keeps %s, the places read are %+v, %v", name, got, err)
		}
	}
}
