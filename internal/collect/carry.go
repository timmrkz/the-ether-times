package collect

import (
	"errors"
	"path"
	"slices"

	"ethertimes/internal/store"
)

// carry takes into the open brief each post Tim bookmarked that one of the
// briefs before it, as far back as store.FreshDays, took in too late to use,
// as one published during a Collect, and says how many.
//
// Nothing else of an earlier brief comes along by itself. A number of a
// dashboard did until 27 December 2026, for up to five briefs, and Tim said
// then that an old number is not to be reported again on a new day: only a
// new reading is. One he or the app put into Queued goes along with its
// story, see store.OpenBrief. See
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
func (c *Collector) carry(open store.Brief) (int, error) {
	ids, err := c.Store.Briefs()
	if err != nil {
		return 0, err
	}
	// What is done with: an item the open brief has, and one a brief used,
	// see store.Brief.Used.
	done := map[string]bool{}
	for _, it := range open.Items {
		done[it.ID] = true
	}
	var before []store.Brief
	for i := len(ids) - 1; i >= 0 && len(before) < store.FreshDays; i-- {
		if ids[i] == open.ID {
			continue
		}
		b, err := c.Store.Brief(ids[i])
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return 0, err
		}
		before = append(before, b)
		for id := range b.Used() {
			done[id] = true
		}
	}
	var left []store.Item
	bookmarked := 0
	for _, b := range before {
		answered := map[string]bool{}
		for _, it := range b.Items {
			// A post that came into a later brief too counts by its mark
			// there alone, the newest brief first, which goes once its story
			// was taken in.
			if done[it.ID] {
				continue
			}
			done[it.ID] = true
			if it.Bookmarked && !it.Forgotten() {
				left, bookmarked = append(left, it), bookmarked+1
				answered[path.Base(it.Continues)] = true
			}
		}
		// The post a bookmark answers goes along with it. The two are held
		// against each other by the post's number: a link to a post read a
		// Collect later than its reply names no account.
		for _, it := range b.Items {
			if it.Answered && answered[path.Base(it.URL)] && !it.Forgotten() {
				left = append(left, it)
			}
		}
	}
	if len(left) == 0 {
		return 0, nil
	}
	return bookmarked, c.Store.UpdateBrief(open.ID, func(b *store.Brief) error {
		for _, it := range left {
			if !slices.ContainsFunc(b.Items, func(in store.Item) bool { return in.ID == it.ID }) {
				b.Items = append(b.Items, it)
			}
		}
		return nil
	})
}
