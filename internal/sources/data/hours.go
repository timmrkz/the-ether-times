package data

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"ethertimes/internal/store"
)

// An exchange that gives hourly closes keeps a year of them for each
// asset on its map, beside the daily closes, and a move of an hour or of
// 4 hours that came on no day, or on few, of the year before is told, as
// Tim asked on 18 December 2026 for spans "from an hour". On Coinbase,
// which gives a year of hours, the call that brings a day's new hours
// also brings the day's close, so the hours cost no call a day the daily
// closes did not. Kraken gives only its newest 30 days, so its hours are
// kept as they come, a few a collection, see hoursDue. See the decision
// record 2026-12-18-prices-read-from-exchanges.md, Later: the hours and
// Later: Kraken's hours.

// hoursKept is the hours of closes kept of each asset: a year before
// the day a move told is on, and that day.
const hoursKept = (year + 1) * 24

// hourSpans are the hours a move is measured over.
var hourSpans = []int{1, 4}

// hoursKey is the key of a place's hourly closes on its map.
func hoursKey(p store.Place) string { return "hours:" + p.Key() }

// growHours is the hourly closes of product kept, with the hours it
// lacks up to the last one closed before now, asked of the venue
// through fetch most hours a call: from the hour after its last, or
// for none kept, hoursKept back. A venue that gives only its recent
// hours is asked once, from its most hours back at the earliest, and
// hours kept that end before those are left, as the hours between
// would be a gap. An hour with no trade has the close of the one
// before, and only the last hoursKept are kept. An exchange that has
// no hours of the product gives a series of none. A call that fails
// ends the asking, and the hours read till then come with its error.
func (v venue) growHours(fetch func(address string) ([]byte, error), k kind, product string, kept store.Series, now time.Time) (store.Series, error) {
	open := now.UTC().Truncate(time.Hour)
	first := open.Add(-hoursKept * time.Hour)
	if kept.Step != time.Hour {
		kept = store.Series{}
	}
	closes := map[time.Time]float64{}
	for i, x := range kept.Values {
		if t := kept.Day(i); !t.Before(first) && t.Before(open) {
			closes[t] = x
		}
	}
	from := first
	if n := len(kept.Values); n > 0 && kept.Day(n).After(first) && !kept.Day(n).After(open) {
		from = kept.Day(n)
	}
	most := time.Duration(v.most) * time.Hour
	if newest := open.Add(-most); v.recent && from.Before(newest) {
		from = newest
		clear(closes)
	}
	for t := from; t.Before(open); t = t.Add(most) {
		to := t.Add(most)
		if to.After(open) {
			to = open
		}
		doc, err := fetch(v.hours(product, t, to.Add(-time.Second)))
		if err == nil {
			var got []point
			if got, err = k.parse(doc); errors.Is(err, errNoSeries) {
				err = nil
			}
			for _, p := range got {
				if !p.At.Before(t) && p.At.Before(to) && p.At.Equal(p.At.Truncate(time.Hour)) {
					closes[p.At] = p.Value
				}
			}
		}
		if err != nil {
			// The hours are asked oldest first, so what was read runs
			// unbroken from the first and the next read goes on from it.
			s, _ := hourly(closes)
			return s, err
		}
	}
	return hourly(closes)
}

// hoursDue is the places of a venue that gives only its recent hours
// whose hours a collection asks for, see venue.recent, by what they
// risk, in this order:
//   - hours kept that would lose an hour if not asked now, the oldest
//     first,
//   - hours kept whose asset's range since they end, in ranges, with
//     their last 4 closes, could hold a move that stands out, see
//     mostHour, or whose range does not reach back to their end, the
//     most first,
//   - hours kept that would lose an hour within a week, the oldest
//     first,
//   - none kept, or hours kept that end before the venue's recent ones,
//     the oldest first,
//   - and, only with room left, hours kept that end before today, the
//     oldest first, so calm assets are asked long before they run out.
//
// As many are asked as calls of the venue fit in room beside its call
// for every product's range, one at least of the first four: the
// collection then waits no longer for them, or a call longer when it
// has no room, and the rest are asked at the collections after.
func (v venue) hoursDue(places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time, room time.Duration) map[string]bool {
	open := now.UTC().Truncate(time.Hour)
	newest := open.Add(-time.Duration(v.most) * time.Hour)
	today := day(open)
	type ask struct {
		key  string
		rank int
		by   float64
	}
	var asks []ask
	for _, p := range places {
		h := kept[hoursKey(p)]
		var end time.Time
		if n := len(h.Values); n > 0 && h.Step == time.Hour {
			end = h.Day(n)
		}
		oldest := float64(end.Unix())
		switch {
		case end.IsZero() || end.Before(newest):
			asks = append(asks, ask{key: p.Key(), rank: 3, by: oldest})
			continue
		case end.Before(newest.Add(24 * time.Hour)):
			asks = append(asks, ask{key: p.Key(), rank: 0, by: oldest})
			continue
		}
		if most := rangeMost(h, ranges[p.Key()], end, today); most >= priceBar {
			asks = append(asks, ask{key: p.Key(), rank: 1, by: -most})
			continue
		}
		switch {
		case end.Before(newest.Add(7 * 24 * time.Hour)):
			asks = append(asks, ask{key: p.Key(), rank: 2, by: oldest})
		case end.Before(today):
			asks = append(asks, ask{key: p.Key(), rank: 4, by: oldest})
		}
	}
	slices.SortStableFunc(asks, func(a, b ask) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		return cmp.Compare(a.by, b.by)
	})
	calls := int(room/v.every) - 1
	due := map[string]bool{}
	for _, a := range asks {
		if len(due) >= max(calls, 1) || a.rank == 4 && len(due) >= calls {
			break
		}
		due[a.key] = true
	}
	return due
}

// rangeMost is how strongly a move could stand out in the hours after
// the hours kept h end, at end, by the asset's range r since: a move
// that ends after end begins at the earliest 4 hours before it, so the
// last 4 closes kept count with the range, see mostHour. A range that
// does not reach back to end, a collection having missed a day, could
// hold anything, and stands out without end.
func rangeMost(h store.Series, r store.Range, end, today time.Time) float64 {
	if hoursDays(h, today) < historyLeast {
		return 0
	}
	if r.From.IsZero() || r.From.After(end) {
		return math.Inf(1)
	}
	low, high := r.Low, r.High
	for _, c := range h.Values[max(len(h.Values)-slices.Max(hourSpans), 0):] {
		low, high = min(low, c), max(high, c)
	}
	return mostHour(h, low, high, today)
}

// ranged is the range of an asset r, as kept since its hours end, with
// the ticker's lowest and highest of the 24 hours to now, t, or the
// ticker's alone when r ends before those 24 hours: r then no longer
// reaches back to the hours' end, and rangeMost reads that.
func ranged(r store.Range, t tick, now time.Time) store.Range {
	if !(t.low > 0) || !(t.high >= t.low) {
		return r
	}
	if from := now.Add(-24 * time.Hour); r.From.IsZero() || r.To.Before(from) {
		return store.Range{From: from, To: now, Low: t.low, High: t.high}
	}
	return store.Range{From: r.From, To: now, Low: min(r.Low, t.low), High: max(r.High, t.high)}
}

// rangeFrom is the range an asset starts with once its hours h are read
// to their end: its last close, and the ticker's range t of the 24 hours
// to now where it gave one, which holds the hours since the end.
func rangeFrom(h store.Series, t tick, now time.Time) store.Range {
	n := len(h.Values)
	last := h.Values[n-1]
	r := store.Range{From: h.Day(n), To: h.Day(n), Low: last, High: last}
	if t.low > 0 && t.high >= t.low {
		r.To, r.Low, r.High = now, min(last, t.low), max(last, t.high)
	}
	return r
}

// hoursDays is how many days of the year before today the hours h hold.
func hoursDays(h store.Series, today time.Time) int {
	if h.Step != time.Hour || len(h.Values) == 0 {
		return 0
	}
	return min(int(today.Sub(day(h.First))/(24*time.Hour)), year)
}

// mostHour is how strongly a move of an hour or of 4 hours could stand
// out today in an asset whose price ranged from low to high, by its
// hours kept h: no larger than the range, and as rare at most as a move
// as large is in h. 0 when h holds fewer than historyLeast days, as
// such a move counts by itself alone, short of priceBar, or when the
// range is unknown.
func mostHour(h store.Series, low, high float64, today time.Time) float64 {
	of := hoursDays(h, today)
	if of < historyLeast || !(low > 0) || !(high >= low) {
		return 0
	}
	first := today.AddDate(0, 0, -year)
	most := 0.0
	for _, size := range []float64{high/low - 1, low/high - 1} {
		if math.Abs(size) < leastMove {
			continue
		}
		for _, span := range hourSpans {
			seen := map[time.Time]bool{}
			for j := span; j < len(h.Values); j++ {
				d := day(h.Day(j))
				if d.Before(first) || !d.Before(today) {
					continue
				}
				if c, ok := change(h.Values, j, span); ok && (c > 0) == (size > 0) && math.Abs(c) >= math.Abs(size) {
					seen[d] = true
				}
			}
			most = max(most, math.Log10(float64(of)/float64(len(seen)+1))+min(math.Abs(size), 1))
		}
	}
	return most
}

// hourly is the closes by their hour as a series from the first to the
// last, an hour with none taking the close before it. The series ends
// at the last close the exchange gave, so an hour it had not given yet
// is asked again rather than kept as the hour before.
func hourly(closes map[time.Time]float64) (store.Series, error) {
	if len(closes) == 0 {
		return store.Series{}, nil
	}
	hours := slices.SortedFunc(maps.Keys(closes), func(a, b time.Time) int { return a.Compare(b) })
	start, last := hours[0], hours[len(hours)-1]
	values := make([]float64, last.Sub(start)/time.Hour+1)
	for i := range values {
		c, ok := closes[start.Add(time.Duration(i)*time.Hour)]
		if !ok {
			c = values[i-1]
		}
		values[i] = c
	}
	return store.Series{Unit: Price, First: start, Step: time.Hour, Values: values}, nil
}

// hoursFrom is the moment the hour moves a collection tells end after:
// Since's hour, or the end of the hours kept h if that is earlier, by a
// day at most. On Coinbase the hours grow only at the first collection
// of a day, so a move in the hours after it is told at the next day's,
// and on Kraken when they are due, see hoursDue.
func hoursFrom(h store.Series, since time.Time) time.Time {
	from := since.UTC().Truncate(time.Hour)
	if n := len(h.Values); n > 0 && h.Step == time.Hour {
		if end := h.Day(n); end.Before(from) && !end.Before(from.Add(-24*time.Hour)) {
			return end
		}
	}
	return from
}

// dayCloses is the close of every day of the hourly closes h, the close
// of its last hour, by the day.
func dayCloses(h store.Series) map[time.Time]float64 {
	out := map[time.Time]float64{}
	for i, x := range h.Values {
		if t := h.Day(i); t.Hour() == 23 {
			out[day(t)] = x
		}
	}
	return out
}

// An hourMove is a move of an asset's price over hours hours to the
// moment at, the end of its last hour: its change, a share of the close
// before, the closes before and after it, and on how many days of the
// of days before its own a move as large came the same way.
type hourMove struct {
	at            time.Time
	hours         int
	change        float64
	before, after float64
	days, of      int
}

// strongestHour is the move over each of hourSpans in the hourly closes s
// that ends from the moment from on, is leastMove or more, and stands
// out most, the newest of those that stand out as much, leaving out a
// move told already.
func strongestHour(s store.Series, from time.Time, told func(hourMove) bool) (hourMove, bool) {
	var best hourMove
	most, found := 0.0, false
	if s.Step != time.Hour {
		return best, false
	}
	v := s.Values
	for i := len(v) - 1; i >= 0 && s.Day(i+1).After(from); i-- {
		for _, span := range hourSpans {
			c, ok := change(v, i, span)
			if !ok || math.Abs(c) < leastMove || outdone(v, i, span, c) {
				continue
			}
			m := hourMove{at: s.Day(i + 1), hours: span, change: c, before: v[i-span], after: v[i]}
			m.days, m.of = hourTimes(s, i, span, c)
			if told(m) {
				continue
			}
			if x := m.stands(); !found || x > most {
				best, most, found = m, x, true
			}
		}
	}
	return best, found
}

// outdone says a move over span hours the same way as c, larger, or as
// large and earlier, ended within a day of the hour i of v: c is then
// part of that fall or rise, which is news once, at its largest.
func outdone(v []float64, i, span int, c float64) bool {
	for j := max(i-24, span); j <= min(i+24, len(v)-1); j++ {
		p, ok := change(v, j, span)
		if j == i || !ok || (p > 0) != (c > 0) {
			continue
		}
		if math.Abs(p) > math.Abs(c) || math.Abs(p) == math.Abs(c) && j < i {
			return true
		}
	}
	return false
}

// hourTimes is on how many days of the year before the day of the hour
// i of s a move over span hours as large as c came the same way, and
// how many days of closes that year holds. A move that ends inside the
// span of i is no part of its past.
func hourTimes(s store.Series, i, span int, c float64) (days, of int) {
	today := day(s.Day(i))
	lo := max(span, i-year*24)
	seen := map[time.Time]bool{}
	for j := lo; j <= i-span; j++ {
		p, ok := change(s.Values, j, span)
		if !ok || (p > 0) != (c > 0) || math.Abs(p) < math.Abs(c) {
			continue
		}
		if d := day(s.Day(j)); d.Before(today) {
			seen[d] = true
		}
	}
	return len(seen), int(today.Sub(day(s.Day(lo))) / (24 * time.Hour))
}

// stands is how strongly the move stands out, as a gap between
// exchanges does: the powers of ten of one in how many days of the year
// before a move as large came, counting this one, so the first in a
// year stands 2.56 and one seen on 9 days before it 1.56, and the move
// adds itself, as a day's move does. With fewer than historyLeast days
// before it the move alone counts.
func (h hourMove) stands() float64 {
	moved := min(math.Abs(h.change), 1)
	if h.of < historyLeast {
		return moved
	}
	return math.Log10(float64(h.of)/float64(h.days+1)) + moved
}

// item is the move as a finding of the asset of the series ser on the
// exchange named venue, keeping the daily closes of the asset, daily, up
// to the day before it. Its ID is the page, the hours and the moment,
// so the same move is one item however often it is read.
func (h hourMove) item(ser series, venue string, daily store.Series) store.Item {
	sum := sha256.Sum256([]byte(ser.Address + "\nhour\n" + strconv.Itoa(h.hours) + "\n" + h.at.Format(time.RFC3339)))
	end := len(daily.Values)
	for end > 0 && !daily.Day(end-1).Before(day(h.at)) {
		end--
	}
	from := max(end-Kept, 0)
	kept := store.Series{Unit: daily.Unit, First: daily.Day(from), Values: slices.Clone(daily.Values[from:end])}
	way, what := "up", "rise"
	if h.change < 0 {
		way, what = "down", "fall"
	}
	moved := "rose"
	if h.change < 0 {
		moved = "fell"
	}
	text := fmt.Sprintf("%s %s %s on %s, from %s to %s, in the %s to %s UTC on %s. A %s this large over %s came on %s of the %d days before.",
		ser.Name, moved, percent(math.Abs(h.change)), venue, price(h.before), price(h.after), hoursSpan(h.hours, false),
		h.at.Format("15:04"), h.at.Format("2 January 2006"), what, hoursSpan(h.hours, true), daysName(h.days), h.of)
	if h.of < historyLeast {
		text = fmt.Sprintf("%s %s %s on %s, from %s to %s, in the %s to %s UTC on %s.",
			ser.Name, moved, percent(math.Abs(h.change)), venue, price(h.before), price(h.after), hoursSpan(h.hours, false),
			h.at.Format("15:04"), h.at.Format("2 January 2006"))
	}
	it := store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: ser.Name,
		At:     h.at,
		URL:    ser.Page,
		Title:  fmt.Sprintf("%s %s %s in %s", ser.Name, way, percent(math.Abs(h.change)), hoursSpan(h.hours, true)),
		Text:   text,
		Kind:   "finding",
		Stands: h.stands(),
	}
	if len(kept.Values) > 0 {
		it.Series = &kept
	}
	return it
}

// hoursSpan names a span of hours: "an hour" or "4 hours" as a span,
// "hour" or "4 hours" after "the".
func hoursSpan(hours int, a bool) string {
	switch {
	case hours == 1 && a:
		return "an hour"
	case hours == 1:
		return "hour"
	}
	return strconv.Itoa(hours) + " hours"
}

// daysName says n days in words, "no day", "one day" or "5 days".
func daysName(n int) string {
	switch n {
	case 0:
		return "no day"
	case 1:
		return "one day"
	}
	return strconv.Itoa(n) + " days"
}
