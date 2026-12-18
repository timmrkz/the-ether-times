package store

import (
	"slices"
	"time"
)

// Mend puts back on its own day a brief that a later day's Collect
// added to, as builds before Brief.Over let it: the newest brief, not
// sent, whose latest collection is a later day in Berlin than the day
// its ID names. Kit refused the send of Tim's brief of 17 December
// 2026, and the Collect of the 18th moved it to the 18th, report of 18
// December 2026. Mend gives the ID of the brief it split off, "" when
// there was nothing to mend. The app calls it once as it opens.
//
// A collection only ever appends, and dates an item no later than when
// it read it, so the items a later day brought start with the first
// item dated after the brief's own day: what comes before it stays, and
// the rest starts the next brief, the way BriefToCollect would have
// started it, with the stories the brief left behind took in queued on
// top. A story with items on both sides is in both, each with its own
// items, and is one story again in the next brief when it was carried.
// The next brief is written first, so a crash between the two writes
// leaves an item in both briefs, never in none.
func (s *Store) Mend() (string, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.briefIDs()
	if err != nil || len(ids) == 0 {
		return "", err
	}
	b, err := s.readBrief(ids[len(ids)-1])
	if err != nil {
		return "", err
	}
	left, next, ok := splitDays(b)
	if !ok {
		return "", nil
	}
	if next.ID, err = newID(ids, next.Window.To); err != nil {
		return "", err
	}
	next.fill()
	if err := s.writeBrief(next); err != nil {
		return "", err
	}
	if err := s.writeBrief(left); err != nil {
		return "", err
	}
	// The brief left behind is never grouped again, and the next one
	// asks the embedding model about its texts afresh, see PointsFile.
	if err := s.removePoints(left.ID); err != nil {
		return "", err
	}
	return next.ID, nil
}

// splitDays is b as it stood at the end of its own day, and the next
// brief the later days' items start, with no ID yet, when b is a brief
// Mend puts back.
func splitDays(b Brief) (left, next Brief, ok bool) {
	if b.Out() || len(b.ID) < len(time.DateOnly) {
		return b, next, false
	}
	start, err := time.ParseInLocation(time.DateOnly, b.ID[:len(time.DateOnly)], Berlin)
	if err != nil {
		return b, next, false
	}
	day := start.Format(time.DateOnly)
	if b.Day().Format(time.DateOnly) <= day {
		return b, next, false
	}
	k := slices.IndexFunc(b.Items, func(it Item) bool { return it.At.In(Berlin).Format(time.DateOnly) > day })
	if k <= 0 {
		return b, next, false
	}
	kept := map[string]bool{}
	to := b.Window.From
	for _, it := range b.Items[:k] {
		kept[it.ID] = true
		if it.At.After(to) {
			to = it.At
		}
	}
	if to.Before(start) {
		to = start
	}

	left = b
	left.Items = slices.Clone(b.Items[:k])
	left.Window.To = to
	left.Stories = nil
	var later []Story
	stays := map[string]bool{}
	for _, st := range b.Stories {
		var mine, theirs []string
		for _, id := range st.Items {
			if kept[id] {
				mine = append(mine, id)
			} else {
				theirs = append(theirs, id)
			}
		}
		if len(mine) > 0 || len(st.Items) == 0 {
			l := st
			l.Items = mine
			left.Stories = append(left.Stories, l)
			stays[st.ID] = true
		}
		if len(theirs) > 0 {
			n := st
			n.Items = theirs
			later = append(later, n)
		}
	}
	left.Order = slices.DeleteFunc(slices.Clone(b.Order), func(id string) bool { return !stays[id] })
	left.Hand = nil
	for key, hand := range b.Hand {
		if ids := slices.DeleteFunc(slices.Clone(hand), func(id string) bool { return !stays[id] }); len(ids) > 0 {
			if left.Hand == nil {
				left.Hand = map[string][]string{}
			}
			left.Hand[key] = ids
		}
	}

	next = Brief{Window: Window{From: to, To: b.Window.To}}
	carryQueued(&left, &next)
	next.Items = append(next.Items, b.Items[k:]...)
	for _, st := range later {
		if i := slices.IndexFunc(next.Stories, func(c Story) bool { return c.ID == st.ID }); i >= 0 {
			next.Stories[i].Items = append(next.Stories[i].Items, st.Items...)
			continue
		}
		next.Stories = append(next.Stories, st)
		if slices.Contains(b.Order, st.ID) {
			next.Order = append(next.Order, st.ID)
		}
	}
	for key, hand := range b.Hand {
		for _, id := range hand {
			if !stays[id] && !slices.Contains(next.Hand[key], id) {
				if next.Hand == nil {
					next.Hand = map[string][]string{}
				}
				next.Hand[key] = append(next.Hand[key], id)
			}
		}
	}
	return left, next, true
}
