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
