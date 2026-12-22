package data

import (
	"fmt"
	"math"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// On a day the whole market falls, every token falls with it, and each
// was told as a story of its own: over Coinbase's 38 assets the rules
// tell 26 findings of 4 December 2026 and 15 of the day after, issue
// 291. That news is one, ETH's price. So a token's finding is told only
// when most of its move is its own, and what a finding of a price says
// adds how the market moved over the same time. A token's fall is not
// held against its own past with the market's taken out: of the same 90
// days that left 26 findings of 112, and dropped a fall of 56 % in a
// month the market explained less than half of.
//
// That one story is told even on a day ETH's own fall is not rare enough
// to be, when it is why marketHeld tokens or more are not: on 20
// November 2026 seven of Coinbase's fell to a record low with the market,
// and without it nothing said so.

// marketAsset is the name of the asset whose price tells the market's
// move, so its findings are told whatever the market did.
const marketAsset = "ETH"

// marketLeast is the fewest assets with a price at both ends of a span
// whose median says how the market moved: the middle of fewer is one or
// two tokens' own news.
const marketLeast = 10

// marketHeld is how many tokens' findings the market explains away before
// ETH's own is told under priceBar: one or two may be a sector's news.
const marketHeld = 3

// A market is the prices of an exchange's assets against the dollar, all
// daily or all hourly. How it moved is its median asset's move.
type market []store.Series

// move is the market's move from one moment to another, as a share, and
// over how many assets, and false when fewer than marketLeast have a
// price at both.
func (m market) move(from, to time.Time) (c float64, of int, ok bool) {
	var all []float64
	for _, s := range m {
		if a, b := priceAt(s, from), priceAt(s, to); a > 0 && b > 0 {
			all = append(all, b/a-1)
		}
	}
	if len(all) < marketLeast {
		return 0, len(all), false
	}
	slices.Sort(all)
	return median(all), len(all), true
}

// priceAt is the value of s at t, 0 for none.
func priceAt(s store.Series, t time.Time) float64 {
	step := s.Step
	if step == 0 {
		step = 24 * time.Hour
	}
	if t.Before(s.First) {
		return 0
	}
	if i := int(t.Sub(s.First) / step); i < len(s.Values) {
		return s.Values[i]
	}
	return 0
}

// own says most of an asset's change c from one moment to another is its
// own: the market moved the other way, or by less than half as much,
// both measured as growth, so a fall and the rise that undoes it are as
// large. True when how the market moved is not known.
func (m market) own(c float64, from, to time.Time) bool {
	moved, _, ok := m.move(from, to)
	return !ok || math.Log1p(moved)/math.Log1p(c) < 0.5
}

// said is a sentence of how the market moved from one moment to another
// on the exchange named venue, or nothing when it is not known.
func (m market) said(venue string, from, to time.Time) string {
	moved, of, ok := m.move(from, to)
	if !ok {
		return ""
	}
	return fmt.Sprintf(" The median of the %d assets of Ethereum on %s over the same time: %s.", of, venue, signed(moved))
}

// span is the first and the last day the finding f is held against the
// market over: the days of its move, and for a record, a year's high or
// low or a round number passed, which name none, the quiet days in which
// none came before.
func (f Finding) span() (from, to time.Time) {
	return f.Series.Day(f.At - f.spanDays()), f.Series.Day(f.At)
}

func (f Finding) spanDays() int {
	if f.Days > 0 {
		return f.Days
	}
	return quiet
}

// ownDays is own for a finding in daily prices. A finding that names no
// days, a record, is the token's own too when the last day's move is, of
// leastMove or more: a token that falls 15 % alone to a record low is
// news though the whole market fell in the month before.
func (m market) ownDays(f Finding) bool {
	if last, ok := change(f.Series.Values, f.At, 1); ok && f.Days == 0 && math.Abs(last) >= leastMove && m.own(last, f.Series.Day(f.At-1), f.Series.Day(f.At)) {
		return true
	}
	c, ok := change(f.Series.Values, f.At, f.spanDays())
	if !ok || c == 0 {
		return true
	}
	from, to := f.span()
	return m.own(c, from, to)
}

// span is the first and the last hour of the move h, each by its start,
// as the hourly prices are kept.
func (h hourMove) span() (from, to time.Time) {
	to = h.at.Add(-time.Hour)
	return to.Add(-time.Duration(h.hours) * time.Hour), to
}

// ownHours is own for a move of hours. Kraken's hours are read for a few
// assets at a Collect, too few to say how the market moved, so then the
// move is held against days, the daily prices with today's last, over the
// days it was in.
func (m market) ownHours(h hourMove, days market) bool {
	from, to := h.span()
	if _, _, ok := m.move(from, to); !ok {
		return days.own(h.change, day(from).AddDate(0, 0, -1), day(to))
	}
	return m.own(h.change, from, to)
}

// upTo is the daily prices s with last, an exchange's last price, as the
// close of today, when s ends on the day before.
func upTo(s store.Series, today time.Time, last float64) store.Series {
	if last > 0 && len(s.Values) > 0 && s.Day(len(s.Values)).Equal(today) {
		s.Values = slices.Concat(s.Values, []float64{last})
	}
	return s
}
