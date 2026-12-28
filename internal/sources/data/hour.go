package data

import (
	"math"
	"time"
)

// A week held against the week before hides who moved a chain's number: the
// contract that made the change is one of thousands in either. In the hour the
// number jumped it stands alone. Of eight jumps of 15 to 25 December 2026,
// seven had one contract or one account behind a fifth or more of theirs, on
// Ink one made that very hour, where the weeks named an unnamed contract behind
// 14 %. growthepie gives the transactions of each hour of the last 14 days, in
// the answer the course is read from, so senders reads the blocks of the hours
// a rise or a fall began in, against those of the same hours the day before.

// A jump is measured over jumpHours, against the hours before it and the same
// hours the day before, whichever is nearer, since every chain has busy hours:
// Celo's rise of 18 December 2026 was gone against the day before. It is
// jumpLeast times those or more, and what came of it, up to the end of the days
// of the finding, is jumpMade of their change or more, or the finding is about
// something else.
const (
	jumpHours = 6
	jumpLeast = 1.3
	jumpMade  = 1. / 3
)

// hoursOf is the transactions of each hour of the chain growthepie knows by key.
func hoursOf(fetch func(string) ([]byte, error), key string) ([]point, error) {
	body, err := fetch(siteAt("growthepie.com").kinds["txcount"].address(key))
	if err != nil {
		return nil, err
	}
	return parseGrowthepieHours(body)
}

// jumpIn is the hours the number of a finding jumped in, of the days w has of
// it, and the same hours the day before, false where it did not jump, as a
// rise bit by bit, or hours does not have those days.
func jumpIn(hours []point, w windows, up bool) (windows, bool) {
	at := make(map[time.Time]float64, len(hours))
	for _, p := range hours {
		at[p.At] = p.Value
	}
	// mean is the mean of the jumpHours from t on.
	mean := func(t time.Time) (float64, bool) {
		var sum float64
		for i := range jumpHours {
			x, ok := at[t.Add(time.Duration(i)*time.Hour)]
			if !ok {
				return 0, false
			}
			sum += x
		}
		return sum / jumpHours, true
	}
	const span = jumpHours * time.Hour
	end, way := w.now.Add(w.long), 1.
	if !up {
		way = -1
	}
	least := jumpMade * math.Abs(w.moved(at))
	var from time.Time
	var most, change float64
	for t := w.now.Add(-span); !t.Add(span).After(end); t = t.Add(time.Hour) {
		is, ok := mean(t)
		was, ok2 := mean(t.Add(-span))
		usual, ok3 := mean(t.Add(-24 * time.Hour))
		if !ok || !ok2 || !ok3 || min(is, was, usual) <= 0 {
			continue
		}
		by, times := is-max(was, usual), is/max(was, usual)
		if !up {
			by, times = min(was, usual)-is, min(was, usual)/is
		}
		if by > most && times >= jumpLeast && (w.change == 0 || way*cameOf(at, t, end) >= least) {
			from, most, change = t, by, is/usual-1
		}
	}
	return windows{now: from, before: from.Add(-24 * time.Hour), long: span, change: change}, most > 0
}

// cameOf is how many more there were from t up to end than if each day had
// gone on as the one before t.
func cameOf(at map[time.Time]float64, t, end time.Time) float64 {
	var sum float64
	for h := t; h.Before(end); h = h.Add(time.Hour) {
		usual := h.Add(-24 * time.Hour)
		for !usual.Before(t) {
			usual = usual.Add(-24 * time.Hour)
		}
		if x, ok := at[h]; ok {
			sum += x - at[usual]
		}
	}
	return sum
}

// moved is how much of what the hours of w count is its change.
func (w windows) moved(at map[time.Time]float64) float64 {
	var sum float64
	for h := w.now; h.Before(w.now.Add(w.long)); h = h.Add(time.Hour) {
		sum += at[h]
	}
	return sum * w.change / (1 + w.change)
}
