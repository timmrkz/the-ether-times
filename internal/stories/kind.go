package stories

import (
	"slices"

	"ethertimes/internal/store"
)

// Where a story came from, see KindOf. A story is of one kind, as Tim
// asked on 22 December 2026: the kind says where it came from, not what
// it is about, so one with a post he bookmarked on X is a bookmark, told
// from numbers or not.
const (
	KindNews = "news"
	// KindData is a story told from a dashboard's numbers, its items the
	// findings of a walk.
	KindData = "data"
	// KindBookmark is a story with a post Tim bookmarked on X.
	KindBookmark = "bookmark"
)

// KindOf is where s came from by its items, and marks says a source is
// Tim's bookmarks on X.
func KindOf(s *store.Story, items []*store.Item, marks func(source int64) bool) string {
	kind := KindNews
	for _, it := range items {
		// The source is asked too, for a bookmark taken in before items
		// kept that they had one. The post a bookmark answers has the same
		// source and is no bookmark.
		if it.Bookmarked || it.ByBookmark || marks(it.Source) && !it.Answered {
			return KindBookmark
		}
		// A number beside the event the story tells makes it no story
		// told from a dashboard's numbers.
		if it.Kind == "finding" && (len(s.Beside) == 0 || slices.Contains(s.Told(), it.ID)) {
			kind = KindData
		}
	}
	return kind
}
