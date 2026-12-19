package stories

import (
	"slices"

	"ethertimes/internal/store"
)

// Grouping joins two stories when a tie reaches from one to the other,
// see Plan, and a story nobody touched joins the other, see
// store.Brief.Touched. See
// docs/decisions/2026-12-15-stories-grouped-by-ties.md.

// keeper is the story of a group the others join: one Tim touched, else
// the one with the most items, else the first of the brief. named is
// every story a line of the log names, see store.Log.Named.
func keeper(b *store.Brief, group []string, named map[string]bool) int {
	touched := func(s *store.Story) bool { return named[s.ID] || b.Touched(s.ID) }
	best := -1
	for i := range b.Stories {
		s := &b.Stories[i]
		if !slices.Contains(group, s.ID) {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		k := &b.Stories[best]
		if !touched(k) && (touched(s) || len(s.Items) > len(k.Items)) {
			best = i
		}
	}
	return best
}

// Join puts the items of the story gone into the story keep and takes
// gone out of the brief and its order, and says whether it did: only
// when both are there, Tim kept neither apart from the other, and nobody
// touched gone, by what the brief and
// the log, named, say, see store.Brief.Touched. A story Tim acted on
// keeps its ID, its items and what Tim did, so Undo always finds it, and
// it only ever takes others in. keep is judged again, since its items
// changed, see Judged, and when nobody touched it either, its drafts go,
// so the drafting writes it afresh from all its items, see ToDraft.
func Join(b *store.Brief, keep, gone string, named map[string]bool) bool {
	k := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == keep })
	g := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == gone })
	if k < 0 || g < 0 || k == g || named[gone] || b.Touched(gone) || slices.Contains(b.Stories[k].Apart, gone) || slices.Contains(b.Stories[g].Apart, keep) {
		return false
	}
	for _, id := range b.Stories[g].Items {
		if !slices.Contains(b.Stories[k].Items, id) {
			b.Stories[k].Items = append(b.Stories[k].Items, id)
		}
	}
	if !named[keep] && !b.Touched(keep) {
		b.Stories[k].Drafts = nil
	}
	b.Stories = slices.Delete(b.Stories, g, g+1)
	b.Order = slices.DeleteFunc(b.Order, func(id string) bool { return id == gone })
	return true
}

// Joined is a story joined to another that tells the same news, for the
// log: the story that went and the one it went into. Only IDs, so a
// wrong join can be traced in a report, as a repeat can.
type Joined struct {
	Story string `json:"story"`
	Into  string `json:"into"`
}

// followJoined heads each story others joined by the newest finding of
// the place its headline names, see followFinding, once for all the
// joins of a grouping, so the items are looked up once.
func followJoined(b *store.Brief, joins []Joined) {
	if len(joins) == 0 {
		return
	}
	items := make(map[string]store.Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	for _, j := range joins {
		if i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == j.Into }); i >= 0 {
			followFinding(&b.Stories[i], items)
		}
	}
}
