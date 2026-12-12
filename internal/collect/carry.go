package collect

import (
	"slices"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Carried is how many briefs a finding is offered in at most, the one it
// came in counted: a week of briefs, as many as a story that ran covers
// the news after it, stories.Recent.
const Carried = 7

// carry offers the findings of the last briefs, before, the newest first,
// again in the open brief,
// and says how many. A number that stood out is news for a week, not
// only on its day, so one no brief ran and Tim did not reject comes
// back, to be grouped and judged with that day's news, in at most
// Carried briefs, the one it came in first. See
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
//
// A brief is only made once the one before it went out, so the briefs
// before the open one are all out, and a finding still offered is in
// every brief from its first on: one in the Carried-th brief before the
// open one was offered Carried times. Which items a brief used is the
// brief's to say, Brief.Used.
func (c *Collector) carry(open store.Brief, before []store.Brief) (int, error) {
	before = before[:min(len(before), Carried)]
	// What is done with: a finding the open brief has, one a brief ran,
	// or whose story Tim rejected or that covers a story that ran with
	// nothing new, and one that came in too long ago.
	done := map[string]bool{}
	for _, it := range open.Items {
		done[it.ID] = true
	}
	for k, b := range before {
		if k == Carried-1 {
			for _, it := range b.Items {
				done[it.ID] = true
			}
			continue
		}
		for id := range b.Used() {
			done[id] = true
		}
	}
	var offered []store.Item
	for _, b := range before {
		for _, it := range b.Items {
			if it.Kind == "finding" && !done[it.ID] {
				done[it.ID] = true
				offered = append(offered, it)
			}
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

// last is the briefs before the open one, the newest first, at most n.
func (c *Collector) last(open store.Brief, n int) ([]store.Brief, error) {
	ids, err := c.Store.Briefs()
	if err != nil {
		return nil, err
	}
	var out []store.Brief
	for i := len(ids) - 1; i >= 0 && len(out) < n; i-- {
		if ids[i] == open.ID {
			continue
		}
		b, err := c.Store.Brief(ids[i])
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// learn is how the findings of each kind of place of each source fared
// in the briefs before, which all went out: how many were offered, each
// once however many briefs carried it, and how many ran in a story of
// a brief. A walk draws by it, see sources.Request.Ran.
func learn(before []store.Brief) map[int64]map[string]sources.Tally {
	type seen struct {
		source int64
		place  string
		ran    bool
	}
	findings := map[string]*seen{}
	for _, b := range before {
		ran := map[string]bool{}
		for _, s := range b.Stories {
			if slices.Contains(b.Order, s.ID) {
				for _, id := range s.Items {
					ran[id] = true
				}
			}
		}
		for _, it := range b.Items {
			if it.Kind != "finding" || it.Place == "" {
				continue
			}
			f := findings[it.ID]
			if f == nil {
				f = &seen{source: it.Source, place: it.Place}
				findings[it.ID] = f
			}
			f.ran = f.ran || ran[it.ID]
		}
	}
	out := map[int64]map[string]sources.Tally{}
	for _, f := range findings {
		if out[f.source] == nil {
			out[f.source] = map[string]sources.Tally{}
		}
		t := out[f.source][f.place]
		t.Offered++
		if f.ran {
			t.Ran++
		}
		out[f.source][f.place] = t
	}
	return out
}
