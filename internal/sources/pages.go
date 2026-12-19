package sources

import (
	"slices"
	"time"

	"ethertimes/internal/store"
)

// Paged is what one page of a list said, as Back needs it to choose
// whether to ask for the next: every entry on it by a key of its own,
// filtered or not, when the oldest of them was made by the order the
// list is in, and whether the source says there is a next page.
type Paged struct {
	Keys   []string
	Oldest time.Time
	More   bool
}

// Back reads a list that gives its newest entries first, page after
// page from the first, 0, until a page reaches back to from, the cursor
// or the brief's window, so a busy source loses none of what is new
// since: one page of the newest moved the cursor past what the page had
// no room for, issue 217. read asks for page n and keeps what it found.
//
// It stops when the source has no next page, when a page reaches back
// to from, and when a page holds nothing it has not given before. That
// last is the end of its own: a source that ignores the page asked for,
// or gives the same cursor again, ends the read at its second page
// rather than keeping Collect reading for ever. With no from, there is
// nothing to reach back to, and only the first page is read.
func Back(from time.Time, read func(n int) (Paged, error)) error {
	seen := map[string]bool{}
	for n := 0; ; n++ {
		p, err := read(n)
		if err != nil {
			return err
		}
		fresh := false
		for _, k := range p.Keys {
			if !seen[k] {
				seen[k], fresh = true, true
			}
		}
		if !p.More || !fresh || from.IsZero() || !p.Oldest.After(from) {
			return nil
		}
	}
}

// OnceOldestFirst is xs with each item once, by its ID, in the order its
// item was made. Something new while the pages of a list were read
// moves the rest down a place, so the last of one page comes again at
// the top of the next.
func OnceOldestFirst[T any](xs []T, item func(T) store.Item) []T {
	seen := make(map[string]bool, len(xs))
	xs = slices.DeleteFunc(xs, func(x T) bool {
		id := item(x).ID
		if seen[id] {
			return true
		}
		seen[id] = true
		return false
	})
	slices.SortStableFunc(xs, func(a, b T) int { return item(a).At.Compare(item(b).At) })
	return xs
}

// Itself is an item as OnceOldestFirst reads it.
func Itself(it store.Item) store.Item { return it }
