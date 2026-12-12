package store

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// A source has no map until one is written, a map written is read back
// as it was, one source's map is not another's, and a map that cannot be
// read is none, so the walk starts over instead of failing for good.
func TestAMapIsKeptForItsSource(t *testing.T) {
	files := afero.NewMemMapFs()
	s, err := Open(files, "/app", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := s.Map(7); err != nil || m.Mapped != -1 || len(m.Places) != 0 {
		t.Fatalf("no map yet gave %+v, %v", m, err)
	}
	want := Map{Mapped: 3, Places: []Place{
		{Kind: "tvl", Name: "Value locked on Ethereum"},
		{Kind: "protocol-fees", Subject: "aave-v3", Name: "Aave V3", Seen: 3, Visited: true, Failed: "down"},
	}}
	if err := s.WriteMap(7, want); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Map(7); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, %v", got, err)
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
