package data

import (
	"cmp"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// An exchange's history is read a little at each collection, the newest
// first, as the user asked on 19 December 2026, "everything should fill
// gradually": a collection asks only as many calls of a venue as fit in
// the time the slowest source on another host has to take, its room, see
// sources.Room, so a first read never holds a collection up. What keeps
// an asset up to date, the days and hours since the last collection, is
// asked first, and the rest of the room goes to what is missing, see
// venue.plan and the decision record
// 2026-12-18-prices-read-from-exchanges.md, Later: history read a little
// at a time.

// fill is the calls one asset of a venue may make at a collection beyond
// those that keep it up to date: back into its daily closes, and into
// its hours, or, on a venue that gives only its recent hours, one call
// of them.
type fill struct{ days, hours int }

// hoursCalls is the most calls a year of hours takes, most hours each.
func (v venue) hoursCalls() int { return (hoursKept + v.most - 1) / v.most }

// plan is the calls each asset of places may make at a collection, see
// fill, by what is at stake, in this order:
//   - on a venue that gives only its recent hours, hours kept that would
//     lose an hour if not asked now, the oldest first,
//   - such hours whose asset's range since they end, in ranges, with
//     their last 4 closes, could hold a move that stands out, see
//     mostHour, or whose range does not reach back to their end, the
//     most first,
//   - such hours that would lose an hour within a week, the oldest first,
//   - daily closes not yet read back to the listing, the most read
//     first, then none kept, so an asset's history is read whole before
//     the next one's and it is told from sooner,
//   - hours not yet read back a year, the most read first, then none
//     kept, or on a venue that gives only its recent hours, hours ending
//     before them,
//   - and, only with room left, recent hours kept that end before
//     today, the oldest first, so calm assets are asked long before
//     they run out.
//
// Within each, an asset whose last read failed comes after the rest,
// so one the exchange no longer answers for never holds the others
// back. skip holds the keys, of days and of hours, not to ask again at
// this collection, since their last call failed or read nothing new.
// calls is planned at most, and at first one at least while anything
// but the last is missing, so the history fills with no room too.
func (v venue) plan(places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time, calls int, first bool, skip map[string]bool) map[string]fill {
	open := now.UTC().Truncate(time.Hour)
	newest := open.Add(-time.Duration(v.most) * time.Hour)
	today := day(open)
	type ask struct {
		key    string
		hours  bool
		rank   int
		failed bool
		by     float64
		calls  int
	}
	var asks []ask
	historyCalls := 1
	if v.older {
		historyCalls = historyMost
	}
	for _, p := range places {
		failed := p.Failed != ""
		d := kept[p.Key()]
		if n := len(d.Values); !skip[p.Key()] && (n == 0 || !d.Whole && v.older) {
			asks = append(asks, ask{key: p.Key(), rank: 3, failed: failed, by: -float64(n), calls: historyCalls})
		}
		if v.hours == nil || skip[hoursKey(p)] {
			continue
		}
		h := kept[hoursKey(p)]
		var end time.Time
		if n := len(h.Values); n > 0 && h.Step == time.Hour {
			end = h.Day(n)
		}
		if !v.recent {
			if end.IsZero() || !h.Whole {
				asks = append(asks, ask{key: p.Key(), hours: true, rank: 4, failed: failed, by: -float64(len(h.Values)), calls: v.hoursCalls()})
			}
			continue
		}
		oldest := float64(end.Unix())
		switch {
		case end.IsZero() || end.Before(newest):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: 4, failed: failed, by: oldest, calls: 1})
			continue
		case end.Before(newest.Add(24 * time.Hour)):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: 0, by: oldest, calls: 1})
			continue
		}
		if most := rangeMost(h, ranges[p.Key()], end, today); most >= priceBar {
			asks = append(asks, ask{key: p.Key(), hours: true, rank: 1, by: -most, calls: 1})
			continue
		}
		switch {
		case end.Before(newest.Add(7 * 24 * time.Hour)):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: 2, by: oldest, calls: 1})
		case end.Before(today):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: 5, by: oldest, calls: 1})
		}
	}
	slices.SortStableFunc(asks, func(a, b ask) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.failed != b.failed {
			if a.failed {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.by, b.by)
	})
	if first && len(asks) > 0 && asks[0].rank < 5 {
		calls = max(calls, 1)
	}
	out := map[string]fill{}
	for _, a := range asks {
		if calls <= 0 {
			break
		}
		n := min(a.calls, calls)
		f := out[a.key]
		if a.hours {
			f.hours += n
		} else {
			f.days += n
		}
		out[a.key] = f
		calls -= n
	}
	return out
}

// room is the calls of the venue that fit in room beside those that keep
// the assets of places up to date, by what was kept before: the venue's
// one call for the products it gives today, see venue.opened, and a
// call for each other asset a day behind, for its new hours or days.
func (v venue) room(places []store.Place, kept map[string]store.Series, today time.Time, room time.Duration) int {
	must, opens := 0, false
	for _, p := range places {
		if v.opened(p, kept, today) {
			opens = true
			continue
		}
		d := kept[p.Key()]
		if n := len(d.Values); n > 0 && !d.Day(n).After(today.AddDate(0, 0, -1)) {
			must++
		}
	}
	if opens {
		must++
	}
	return int(room/v.every) - must
}
