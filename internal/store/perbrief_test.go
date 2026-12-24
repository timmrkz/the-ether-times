package store

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
)

// What is made of a brief is made once, and again only after the brief
// was written or let go of. A brief that cannot be read is asked for
// again the next time.
func TestWhatIsMadeOfABriefIsKeptUntilItIsWritten(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	var ids []string
	for range 2 {
		b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	var made []string
	var kept PerBrief[string]
	step := func(when string, want ...string) {
		t.Helper()
		made = nil
		for _, id := range ids {
			got, err := kept.Of(s, id, func(b Brief) string { made = append(made, b.ID); return b.ID + b.Note })
			b, _ := s.Brief(id)
			if err != nil || got != id+b.Note {
				t.Errorf("%s, %s gives %q, %v, want %q", when, id, got, err, id+b.Note)
			}
		}
		if !slices.Equal(made, want) {
			t.Errorf("%s, it was made of %v, want %v", when, made, want)
		}
	}
	step("at first", ids...)
	step("asked again")
	if err := s.UpdateBrief(ids[1], func(b *Brief) error { b.Note = "a note"; return nil }); err != nil {
		t.Fatal(err)
	}
	step("with one written", ids[1])
	kept.Keep(ids[1:])
	step("with one let go of", ids[0])
	for range 2 {
		if _, err := kept.Of(s, "2026-01-01", func(Brief) string { t.Error("made of no brief"); return "" }); !errors.Is(err, ErrNoBrief) {
			t.Errorf("a brief that is not there gives %v", err)
		}
	}
}

// Whatever writes a brief while others ask for it, what is given at the
// end is made of the brief as it was written last.
func TestWhatIsMadeOfABriefIsNeverLeftBehind(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
	if err != nil {
		t.Fatal(err)
	}
	var kept PerBrief[int]
	items := func(b Brief) int { return len(b.Items) }
	var wg sync.WaitGroup
	const writers, each = 4, 10
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				err := s.UpdateBrief(b.ID, func(b *Brief) error {
					b.Items = append(b.Items, Item{ID: fmt.Sprintf("x:%d-%d", w, i), At: start.Add(time.Hour)})
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			last := 0
			for range each {
				n, err := kept.Of(s, b.ID, items)
				if err != nil || n < last {
					t.Errorf("%d items after %d, %v", n, last, err)
				}
				last = n
				kept.Keep(nil)
			}
		})
	}
	wg.Wait()
	if n, err := kept.Of(s, b.ID, items); err != nil || n != writers*each {
		t.Errorf("at the end it says %d items, %v, want %d", n, err, writers*each)
	}
}
