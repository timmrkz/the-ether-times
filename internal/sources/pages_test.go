package sources

import (
	"errors"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A list read back to its cursor ends by what the pages say, never by a
// count of pages, and a source that answers every page with the same
// one ends at its second page, review of issue 217.
func TestBackEndsByWhatThePagesSay(t *testing.T) {
	from := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	newer, older := from.Add(time.Hour), from.Add(-time.Hour)
	page := func(oldest time.Time, more bool, keys ...string) Paged {
		return Paged{Keys: keys, Oldest: oldest, More: more}
	}
	for _, c := range []struct {
		name  string
		from  time.Time
		pages []Paged
		reads int
	}{
		{"the source has no next page", from, []Paged{page(newer, false, "a")}, 1},
		{"a page reaches back to the cursor", from, []Paged{page(newer, true, "a"), page(older, true, "b")}, 2},
		{"a page that only reaches the cursor", from, []Paged{page(from, true, "a")}, 1},
		{"the same page again", from, []Paged{page(newer, true, "a", "b"), page(newer, true, "a", "b")}, 2},
		{"an empty page", from, []Paged{page(newer, true, "a"), page(time.Time{}, true)}, 2},
		{"one new on a page of old ones", from, []Paged{page(newer, true, "a", "b"), page(newer, true, "b", "c"), page(older, true, "d")}, 3},
		{"no cursor and no window", time.Time{}, []Paged{page(newer, true, "a")}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			reads := 0
			_, err := Back(c.from, 0, func(n int) (Paged, error) {
				if n != reads {
					t.Fatalf("asked page %d after %d reads", n, reads)
				}
				reads++
				if n >= len(c.pages) {
					t.Fatalf("asked page %d, past the end", n)
				}
				return c.pages[n], nil
			})
			if err != nil || reads != c.reads {
				t.Errorf("%d reads, %v, want %d", reads, err, c.reads)
			}
		})
	}
	broke := errors.New("broke")
	if _, err := Back(from, 0, func(int) (Paged, error) { return Paged{More: true, Oldest: newer, Keys: []string{"a"}}, broke }); !errors.Is(err, broke) {
		t.Errorf("a page that failed gave %v", err)
	}
}

func TestOnceOldestFirst(t *testing.T) {
	at := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	items := []store.Item{{ID: "c", At: at.Add(2)}, {ID: "b", At: at.Add(1)}, {ID: "b", At: at.Add(1)}, {ID: "a", At: at}}
	var ids []string
	for _, it := range OnceOldestFirst(items, Itself) {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"a", "b", "c"}) {
		t.Errorf("%q, want a, b, c", ids)
	}
}

// A list read back stops once its pages hold the source's cut-off, and
// says it cut only when there was more to read, Tim's circuit breaker of
// 19 December 2026.
func TestBackStopsAtTheCutOff(t *testing.T) {
	from := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	newer := from.Add(time.Hour)
	page := func(more bool, news int, keys ...string) Paged {
		return Paged{Keys: keys, Oldest: newer, More: more, New: news}
	}
	for _, c := range []struct {
		name  string
		most  int
		pages []Paged
		reads int
		cut   bool
	}{
		{"held the cut-off with more to read", 3, []Paged{page(true, 2, "a", "b"), page(true, 2, "c", "d"), page(true, 2, "e")}, 2, true},
		{"held it on the last page", 3, []Paged{page(true, 2, "a", "b"), page(false, 2, "c", "d")}, 2, false},
		{"no cut-off", 0, []Paged{page(true, 2, "a", "b"), page(false, 2, "c", "d")}, 2, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			reads := 0
			cut, err := Back(from, c.most, func(n int) (Paged, error) {
				reads++
				return c.pages[n], nil
			})
			if err != nil || reads != c.reads || cut != c.cut {
				t.Errorf("%d reads, cut %v, %v: want %d reads, cut %v", reads, cut, err, c.reads, c.cut)
			}
		})
	}
}
