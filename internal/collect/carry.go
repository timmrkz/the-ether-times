package collect

import (
	"errors"
	"maps"
	"slices"

	"ethertimes/internal/store"
)

// carry offers the findings of the last briefs again in the open brief,
// and says how many. A number that stood out is news for some days, not
// only on its day, so one no brief ran and Tim did not reject comes
// back, to be grouped and judged with that day's news, in at most
// store.Carried briefs, the one it came in first, and in two when it hardly
// stood out. One Tim wrote a note on and left out does not, see
// store.Passed. One of a place a
// brief held, in the store.Carried briefs before the one it came in or
// since, is no news: it was shown once, at the foot, see
// stories.byNumbers, and does not come back, and nor does one whose
// numbers are store.FreshDays old, store.Brief.Old, or a share of a top
// that moved less than Tim takes, see store.Bars. See
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
//
// A brief is only made once the one before it went out or its day was
// over, see store.Brief.Over, so the briefs before the open one are all
// done with, and a finding still offered is in
// every brief from its first on: one in the store.Carried-th brief before the
// open one was offered store.Carried times. Which items a brief used is the
// brief's to say, Brief.Used.
func (c *Collector) carry(open store.Brief, bars store.Bars) (int, error) {
	ids, err := c.Store.Briefs()
	if err != nil {
		return 0, err
	}
	var before []store.Brief
	for i := len(ids) - 1; i >= 0 && len(before) < store.Carried; i-- {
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
	}
	// What is done with: a finding the open brief has, one a brief ran,
	// or whose story Tim rejected or that covers a story that ran with
	// nothing new, and one that came in too long ago.
	done := map[string]bool{}
	for _, it := range open.Items {
		done[it.ID] = true
	}
	for k, b := range before {
		if k == store.Carried-1 {
			for _, it := range b.Items {
				done[it.ID] = true
			}
			continue
		}
		for id := range b.Used() {
			done[id] = true
		}
	}
	maps.Copy(done, store.Passed(before))
	since, err := c.Store.RanPlaces(open.ID, store.Carried)
	if err != nil {
		return 0, err
	}
	var offered []store.Item
	// newer is the items of the briefs after b: a post Tim bookmarked
	// that came into a later brief counts by its mark there alone, which
	// goes once its story was taken in.
	newer := map[string]bool{}
	for _, b := range before {
		ran, err := c.Store.RanPlaces(b.ID, store.Carried)
		if err != nil {
			return 0, err
		}
		for _, it := range b.Items {
			// A finding of a brief long gone has had its words taken out,
			// see store.Forget, and is nothing to offer again.
			// Nor is one store.FreshDays old, as Tim asked on 21 December
			// 2026, whichever brief it came in.
			if it.Bookmarked && !newer[it.ID] && !done[it.ID] && !it.Forgotten() {
				// A post Tim bookmarked that a brief took in too late to
				// use, as one published during a Collect, still counts.
				done[it.ID] = true
				offered = append(offered, it)
				continue
			}
			if it.Kind == "finding" && !done[it.ID] && !it.Forgotten() && !ran[it.Place] && !since[it.Place] && !open.Old(it.At) && !bars.Under(it) {
				done[it.ID] = true
				offered = append(offered, it)
			}
		}
		for _, it := range b.Items {
			newer[it.ID] = true
		}
	}
	if len(offered) == 0 {
		return 0, nil
	}
	return len(offered), c.Store.UpdateBrief(open.ID, func(b *store.Brief) error {
		for _, it := range offered {
			if !slices.ContainsFunc(b.Items, func(in store.Item) bool { return in.ID == it.ID }) {
				b.Items = append(b.Items, it)
			}
		}
		return nil
	})
}
