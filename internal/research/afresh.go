package research

import (
	"context"
	"slices"

	"ethertimes/internal/store"
)

// Afresh is what research found of s, a story of a brief of items, with all that a run of
// this build would have kept of it, for a test of the Laboratory that drafts a
// story of some days ago the way it is drafted today: whom the page of each fact
// never names, which facts are of other matters, see Run.Apart, and the
// background written from the rest. pages are those the story's runs read, and
// it reads no other and asks no question again.
func (r Run) Afresh(ctx context.Context, s store.Story, items []store.Item, pages []store.ResearchPage) (store.Research, error) {
	items = slices.DeleteFunc(slices.Clone(items), func(it store.Item) bool { return !slices.Contains(s.Told(), it.ID) })
	res := clone(*s.Found())
	st := newState(&res, s, items, nil, nil)
	st.recall(pages)
	// newState opens the questions for a run, and here none comes.
	res.Questions = slices.Clone(s.Research.Questions)
	res.Untold = true
	var c Counts
	err := r.tell(ctx, st, &c)
	return res, err
}
