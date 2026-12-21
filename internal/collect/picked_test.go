package collect

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// Each source picked is written as Sources would write it when typed: an
// X account as its kind's Recognise gives it, a feed or forum as the link
// Sources then asks, and none is listed twice.
func TestThePickedSourcesAreWrittenAsSourcesWouldAddThem(t *testing.T) {
	seen := map[string]bool{}
	for _, src := range Picked {
		key := string(src.Kind) + " " + strings.ToLower(src.Address)
		if seen[key] {
			t.Errorf("%s is listed twice", src.Address)
		}
		seen[key] = true
		got, err := kinds.Recognise(src.Address)
		if err != nil {
			t.Errorf("%s is not recognised: %v", src.Address, err)
			continue
		}
		switch {
		case got.Kind == src.Kind && got.Address == src.Address:
		case got.Kind == "" && got.Address == src.Address && kinds[src.Kind].Probe != nil:
			// Sources asks the link what it is, as it does when typed.
		default:
			t.Errorf("%s is recognised as %+v, want kind %s", src.Address, got, src.Kind)
		}
	}
}

// The sources picked are added to a folder that has none of them, once,
// and one Tim removed stays removed.
func TestThePickedSourcesAreAddedOnceAndStayRemoved(t *testing.T) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	gone := Picked[0]
	err = st.Update(func(d *store.Data) error {
		d.Started = true
		d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: gone.Kind, Address: gone.Address, State: store.Removed})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	for range 2 {
		if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
			t.Fatal(err)
		}
	}
	st.Read(func(d *store.Data) {
		for _, src := range Picked {
			n := 0
			for _, s := range d.Sources {
				if s.Kind != src.Kind || s.Address != src.Address {
					continue
				}
				n++
				want := store.Active
				if src.Kind == gone.Kind && src.Address == gone.Address {
					want = store.Removed
				}
				if s.State != want {
					t.Errorf("%s is %s, want %s", src.Address, s.State, want)
				}
			}
			if n != 1 {
				t.Errorf("%s is listed %d times, want once", src.Address, n)
			}
		}
	})
}
