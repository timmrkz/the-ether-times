package data

import (
	"cmp"
	"maps"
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

// ask is what one asset is missing on a venue, its hours or its days, in
// at most calls calls, with its rank by what is at stake, see asks.
type ask struct {
	key    string
	hours  bool
	rank   int
	failed bool
	by     float64
	calls  int
	// end is where the recent hours kept end, zero for anything else.
	end time.Time
}

// The ranks of what is asked, the first most at stake, see asks.
const (
	rankLost  = iota // hours kept lose one if not asked now
	rankNews         // hours that could hold a move that stands out
	rankWeek         // hours kept lose one within a week
	rankDays         // daily closes not read back to the listing
	rankHours        // hours not read back a year, or none kept
	rankCalm         // recent hours that end before today
)

// asks is what places are missing at a collection, by what is at stake,
// in this order:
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
func (v venue) asks(places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time, skip map[string]bool) []ask {
	open := now.UTC().Truncate(time.Hour)
	newest := open.Add(-time.Duration(v.most) * time.Hour)
	today := day(open)
	var asks []ask
	historyCalls := 1
	if v.older {
		historyCalls = historyMost
	}
	for _, p := range places {
		failed := p.Failed != ""
		d := kept[p.Key()]
		if n := len(d.Values); !skip[p.Key()] && (n == 0 || !d.Whole && v.older) {
			asks = append(asks, ask{key: p.Key(), rank: rankDays, failed: failed, by: -float64(n), calls: historyCalls})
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
				asks = append(asks, ask{key: p.Key(), hours: true, rank: rankHours, failed: failed, by: -float64(len(h.Values)), calls: v.hoursCalls()})
			}
			continue
		}
		oldest := float64(end.Unix())
		switch {
		case end.IsZero() || end.Before(newest):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: rankHours, failed: failed, by: oldest, calls: 1})
			continue
		case end.Before(newest.Add(24 * time.Hour)):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: rankLost, by: oldest, calls: 1, end: end})
			continue
		}
		if most := rangeMost(h, ranges[p.Key()], end, today); most >= priceBar {
			asks = append(asks, ask{key: p.Key(), hours: true, rank: rankNews, by: -most, calls: 1, end: end})
			continue
		}
		switch {
		case end.Before(newest.Add(weekLeft)):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: rankWeek, by: oldest, calls: 1, end: end})
		case end.Before(today):
			asks = append(asks, ask{key: p.Key(), hours: true, rank: rankCalm, by: oldest, calls: 1, end: end})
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
	return asks
}

// plan is the calls each asset of places may make in the room, see fill
// and asks: calls at most, and at first one at least while anything but
// calm hours is missing, so the history fills with no room too.
func (v venue) plan(places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time, calls int, first bool, skip map[string]bool) map[string]fill {
	asks := v.asks(places, kept, ranges, now, skip)
	if first && len(asks) > 0 && asks[0].rank < rankCalm {
		calls = max(calls, 1)
	}
	return planned(asks, calls)
}

// weekLeft is how long before an asset's recent hours would lose one they
// are read, so a week with no collection loses none.
const weekLeft = 7 * 24 * time.Hour

// keep is the assets of a venue that gives only its recent hours whose
// hours are read at a collection whatever its room, one call each: hours
// the venue no longer gives can never be read again, so they are no work
// that can wait.
//
// They are read as late as they can be: share assets a day are enough to
// read each once in the days the venue gives less a week, so of the
// assets by when their hours end, the first i are due once share a day
// would no longer reach them in time. At most two days' share are read
// at once, but for the assets that would lose an hour now. With them come
// as many whose hours could hold news, the most first. With one call a
// collection, 33 of 61 assets would have lost hours within 90 days of two
// collections a day.
func (v venue) keep(places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time) map[string]fill {
	if !v.recent || v.hours == nil {
		return nil
	}
	var news, due []ask
	lost := 0
	for _, a := range v.asks(places, kept, ranges, now, nil) {
		if a.end.IsZero() {
			continue
		}
		due = append(due, a)
		switch a.rank {
		case rankLost:
			lost++
		case rankNews:
			news = append(news, a)
		}
	}
	slices.SortStableFunc(due, func(a, b ask) int { return a.end.Compare(b.end) })
	gives := time.Duration(v.most)*time.Hour - weekLeft
	days := max(1, int(gives/(24*time.Hour)))
	share := (len(places) + days - 1) / days
	need := 0
	for i, a := range due {
		left := max(0, int(a.end.Add(gives).Sub(now)/(24*time.Hour)))
		need = max(need, i+1-share*left)
	}
	out := planned(due, max(lost, min(need, 2*share)))
	maps.Copy(out, planned(news, share))
	return out
}

// planned is the first calls calls of asks, by asset.
func planned(asks []ask, calls int) map[string]fill {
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
// the assets of places up to date, by what was kept before: keeps, the
// recent hours read whatever the room, see keep, the venue's one call
// for the products it gives today, see venue.opened, and a call for each
// other asset a day behind, for its new hours or days.
func (v venue) room(places []store.Place, kept map[string]store.Series, today time.Time, room time.Duration, keeps int) int {
	must, opens := keeps, false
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
