package data

import (
	"math"
	"time"
)

// A week held against the week before hides who moved a chain's number: the
// rise of Ink of the week to 27 December 2026 began on the 22nd at 06:00 UTC,
// so a day and more of either week was as before. growthepie gives the
// transactions of each hour of the last 14 days, in the answer the course is
// read from, so senders reads a chain from the hour its number jumped to the
// end of the finding's days, against as long before that hour. It never tells
// the jump alone: two contracts made 38 % of Ink's first 6 hours, were gone the
// next day, and made 3 % of the rise.

// A jump is measured over jumpHours, against the hours before it and the same
// hours the day before, whichever is nearer, since every chain has busy hours:
// Celo's rise of 18 December 2026 was gone against the day before. It is
// jumpLeast times those or more, and what came of it, up to the end of the days
// of the finding, is jumpMade of their change or more, or the days say more:
// Linea's week to 24 December 2026 rose by its 18th and by its last two days.
const (
	jumpHours = 6
	jumpLeast = 1.3
	jumpMade  = 0.5
)

// countsOf is the transactions of each day and each hour of the chain growthepie
// knows by key.
func countsOf(fetch func(string) ([]byte, error), key string) (days, hours []point, err error) {
	body, err := fetch(siteAt("growthepie.com").kinds["txcount"].address(key))
	if err != nil {
		return nil, nil, err
	}
	return parseGrowthepieHours(body)
}

// movedBy is how much more there was in the days of w than in those it is held
// against, or less, and 0 where days does not have them all.
func movedBy(days []point, w windows) float64 {
	const day = 24 * time.Hour
	var by float64
	n := 0
	for _, p := range days {
		at := p.At.Truncate(day)
		if !at.Before(w.now) && at.Before(w.now.Add(w.long)) {
			by += p.Value
			n++
		}
		if !at.Before(w.before) && at.Before(w.before.Add(w.long)) {
			by -= p.Value
			n++
		}
	}
	if n != 2*int(w.long/day) {
		return 0
	}
	return math.Abs(by)
}

// jumpIn is the time from the hour the number of a finding jumped to the end of
// the days w has of it, and as long before it, at the same hours of the day. It
// is false where the number did not jump, as in a rise bit by bit, or hours does
// not have all of those.
func jumpIn(hours []point, w windows, up bool) (windows, bool) {
	at := make(map[time.Time]float64, len(hours))
	for _, p := range hours {
		at[p.At] = p.Value
	}
	// sum is how many there were from one hour up to another.
	sum := func(from, to time.Time) (float64, bool) {
		var s float64
		for h := from; h.Before(to); h = h.Add(time.Hour) {
			x, ok := at[h]
			if !ok {
				return 0, false
			}
			s += x
		}
		return s, true
	}
	const span, day = jumpHours * time.Hour, 24 * time.Hour
	end, way := w.now.Add(w.long), 1.
	if !up {
		way = -1
	}
	all, _ := sum(w.now, end)
	least := jumpMade * math.Abs(all*w.change/(1+w.change))
	var found windows
	var most float64
	for t := w.now.Add(-span); !t.Add(span).After(end); t = t.Add(time.Hour) {
		is, ok := sum(t, t.Add(span))
		was, ok2 := sum(t.Add(-span), t)
		usual, ok3 := sum(t.Add(-day), t.Add(span-day))
		if !ok || !ok2 || !ok3 || min(is, was, usual) <= 0 {
			continue
		}
		by, times := is-max(was, usual), is/max(was, usual)
		if !up {
			by, times = min(was, usual)-is, min(was, usual)/is
		}
		if by <= most || times < jumpLeast {
			continue
		}
		// As many whole days back as it takes to be over by then.
		long := end.Sub(t)
		before := t.Add(-(long + day - time.Hour).Truncate(day))
		now, ok := sum(t, end)
		then, ok2 := sum(before, before.Add(long))
		if !ok || !ok2 || then <= 0 || way*(now-then) < max(least, 1) {
			continue
		}
		most, found = by, windows{now: t, before: before, long: long, change: now/then - 1, by: math.Abs(now - then), cut: true}
	}
	return found, most > 0
}
