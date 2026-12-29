package data

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/store"
)

// Daily is points as one value a day, from the day of the first to the day
// of the last, in unit: the last value given on each day, and a day none
// was given the value of the day before. A series a value every few hours
// becomes the value it ended each day with.
func Daily(points []point, unit string) store.Series {
	if len(points) == 0 {
		return store.Series{Unit: unit}
	}
	points = slices.Clone(points)
	slices.SortStableFunc(points, func(a, b point) int { return a.At.Compare(b.At) })
	first := day(points[0].At)
	n := int(day(points[len(points)-1].At).Sub(first)/(24*time.Hour)) + 1
	values := make([]float64, n)
	set := make([]bool, n)
	for _, p := range points {
		i := int(day(p.At).Sub(first) / (24 * time.Hour))
		values[i], set[i] = p.Value, true
	}
	for i := 1; i < n; i++ {
		if !set[i] {
			values[i] = values[i-1]
		}
	}
	return store.Series{Unit: unit, First: first, Values: values}
}

// The ways a flow, a number counted anew each day, is made a series:
// the sum of the last week, or its average a day. A single day of volume
// or fees jumps by half from one day to the next, and a week says what
// changed.
const (
	Sum  = "sum"
	Mean = "mean"
)

// Week is s as the sum, or the average a day, of each day and the six
// before it, from its seventh day on.
func Week(s store.Series, how string) store.Series {
	if len(s.Values) < week {
		return store.Series{Unit: s.Unit, First: s.First}
	}
	out := make([]float64, 0, len(s.Values)-week+1)
	sum := 0.0
	for i, v := range s.Values {
		sum += v
		if i >= week {
			sum -= s.Values[i-week]
		}
		if i >= week-1 {
			x := sum
			if how == Mean {
				x /= week
			}
			out = append(out, x)
		}
	}
	return store.Series{Unit: s.Unit, First: s.Day(week - 1), Values: out}
}

func day(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// The rules, as a finding names them.
const (
	RuleMilestone = "milestone"
	RuleRecord    = "record"
	RuleMove      = "move"
	RuleYear      = "year"
	// RuleMonth and RuleQuarter are a move over a calendar month or
	// quarter, told on its last day, see calendarMove.
	RuleMonth   = "month"
	RuleQuarter = "quarter"
	// RuleWeek is no rule a series breaks: the move of its last week, the
	// largest of a walk that found nothing standing out, which the walk
	// brings so every collection has a number for the judge to weigh, as
	// Tim chose on 13 December 2026.
	RuleWeek = "week"
	// RuleTurn is a number that grew over every span of days for a
	// while and now shrank over one, or the other way, see turnOn.
	RuleTurn = "turn"
)

// The numbers the rules go by, see the decision record
// 2026-12-12-stories-told-by-numbers.md.
const (
	// year is the days of a year, which a record of a year looks back,
	// and the fewest days of history a rule needs before it says
	// anything: a series a few months old sets a record every week.
	year = 365
	// quiet is the days a record must come after the last one, so a
	// series that rises every day is a record once, when it breaks out.
	quiet = 30
	// moveBack is the days of the series' own changes a move is compared
	// with, and rare the share of them it must be larger than.
	moveBack = 730
	rare     = 0.95
	// leastMove is the smallest change that can be a rare move at all,
	// so a series that hardly moves is not news for moving a little.
	leastMove = 0.05
	// overFor is the days a series must have been over a round number
	// before falling back under it is news.
	overFor = 30
	// sinceLeast is the fewest days back a "since" says anything.
	sinceLeast = 60
	// week is the days a flow is summed or averaged over, see Week.
	week = 7
	// Kept is the days of the series a finding keeps for the judge.
	Kept = year + 1
)

// moves are the spans of days a move is measured over, and their names.
var moves = []struct {
	days int
	name string
}{{1, "a day"}, {7, "a week"}, {30, "30 days"}}

// rules are how the rules read a kind of series: the spans of days a
// move is measured over, the longest last, whether its rises and falls
// are counted apart, whether its newest value is final, and whether a
// finding is weighed by the size of its number.
type rules struct {
	spans []int
	// apart counts a move only against moves the same way, as Tim
	// asked of prices on 18 December 2026: a fall is rarer than a rise.
	apart bool
	// settled says the newest value is final, a day closed on an
	// exchange, where a dashboard still revises its newest day.
	settled bool
	// unweighed leaves out the weight of a number's size: every asset
	// whose price is read passed a size floor already.
	unweighed bool
	// everySpan weighs a move over each span and keeps the one that
	// stands out most, so a day's crash is not hidden by a month's fall
	// told days before.
	everySpan bool
	// calendar weighs too, on the last day of a calendar month or
	// quarter, its move from the last day of the one before, as Tim
	// asked of prices on 18 December 2026, spans "to a quarter".
	calendar bool
	// from is the least number a move may start from, so a series that
	// was near nothing does not rise by millions of percent. 0 for any.
	from float64
	// start is the least number a move that is told may start from, 0 for
	// any, where the history it is held against keeps every move: a chart
	// tells no move from under its floor, as it tells none that ends
	// there, see site.chart. Phala's 8 operations a week growing to 1,049
	// was a rise of 13012 %, queued on 23 December 2026 as the data story
	// that stood out most.
	start float64
	// rises says only a number that rose is news: a record high, a
	// year's high, a round number passed, a rise. A share of a target
	// falls the day a fork raises the target, which says nothing of
	// demand, and a base fee falls as a spike passes. A walk brings no
	// move of its week, which is no spike either.
	rises bool
	// top is the share of the year before a move whose highest values
	// the value it reached must be among, so a rise that ends where the
	// number often stood is no news. 0 for any. It follows the level
	// the number keeps, where from is a fixed number.
	top float64
	// round makes the round numbers a milestone passes the multiples of
	// round, where 0 leaves them 1, 2 or 5 times a power of ten. ETH's
	// supply passes a whole million about once a year.
	round float64
	// turn is the days of a span over which a number that grew for
	// quiet days in a row now shrank, or the other way, is news. 0 for
	// none.
	turn int
}

// moves says the rules r measure a move of v over days ending on i:
// they have a span to measure it over, and it starts from at least
// r.from and r.start.
func (r rules) moves(v []float64, i, days int) bool {
	_, ok := r.change(v, i, days)
	return len(r.spans) > 0 && ok && v[i-days] >= r.start
}

// history is the fewest of a series' own moves a move is held against
// by the rules r: a year's, or with r.from as few as historyLeast, since
// a series that sat under r.from for months has no moves in them.
func (r rules) history() int {
	if r.from > 0 {
		return historyLeast
	}
	return year
}

// change is change by the rules r: none from a number under r.from,
// neither a move nor a move of the history it is held against.
func (r rules) change(v []float64, i, days int) (float64, bool) {
	if i-days >= 0 && v[i-days] < r.from {
		return 0, false
	}
	return change(v, i, days)
}

// dashboard is how the rules read a dashboard's numbers, and prices how
// they read an asset's daily closes on an exchange, see the decision
// record 2026-12-18-prices-read-from-exchanges.md.
var (
	dashboard = rules{spans: []int{7, 30}}
	prices    = rules{spans: []int{1, 7, 30}, apart: true, settled: true, unweighed: true, everySpan: true, calendar: true}
)

// Finding is what stands out in a series on one day.
type Finding struct {
	Rule string
	// Day is the day it is about, and At the index of that day in Series.
	Day time.Time
	At  int
	// Up says the number rose: a record high, a rise, a round number
	// passed. Down is the opposite.
	Up bool
	// Change is the move, a share of the value before it, for a move, and
	// Days the days it took. Round is the round number of a milestone.
	Change float64
	Days   int
	Round  float64
	// Series is the series it was found in.
	Series store.Series
	// rules are how the series was read.
	rules rules
}

// Notable is the newest finding of s on a day from the day from on, if
// one stands out, see the decision record. The last value of s is never
// one: a dashboard still revises its newest day. On one day a milestone
// goes before a record, a record before a move, and a move before a
// record of a year.
func Notable(s store.Series, from time.Time) (Finding, bool) {
	return notable(s, from, dashboard)
}

// notable is Notable by the rules r: with r.settled the last value of s
// may be one.
func notable(s store.Series, from time.Time, r rules) (Finding, bool) {
	start, last := days(s, from, r)
	for i := last; i >= start; i-- {
		if f, ok := notableOn(s, i, r); ok {
			f.Day, f.Series, f.rules = s.Day(f.At), s, r
			return f, true
		}
	}
	return Finding{}, false
}

// strongest is the finding of s on a day from the day from on that stands
// out most by the rules r and is not told already, the newest of those
// that stand out as much, where notable gives the newest. A day closed
// on an exchange is final, so a move a few days back is told even when a
// smaller one came after.
func strongest(s store.Series, from time.Time, r rules, told func(Finding) bool) (Finding, bool) {
	start, last := days(s, from, r)
	var best Finding
	most, found := 0.0, false
	for i := last; i >= start; i-- {
		f, ok := notableOn(s, i, r)
		if !ok {
			continue
		}
		f.Day, f.Series, f.rules = s.Day(f.At), s, r
		if told(f) {
			continue
		}
		if x := f.stands(0); !found || x > most {
			best, most, found = f, x, true
		}
	}
	return best, found
}

// days is the first and the last index of s the rules r read from the
// day from on: never the first year, which nothing is compared with,
// and the last value only when it is final.
func days(s store.Series, from time.Time, r rules) (start, last int) {
	last = len(s.Values) - 2
	if r.settled {
		last++
	}
	return max(int(day(from).Sub(s.First)/(24*time.Hour)), year), last
}

// notableOn is what stands out on day i of s, by the rules' order. A
// milestone is about the day the round number was passed, the one before
// i, and i says it held.
func notableOn(s store.Series, i int, r rules) (Finding, bool) {
	f, ok := anyOn(s, i, r)
	if ok && r.rises && !f.Up {
		return Finding{}, false
	}
	return f, ok
}

// anyOn is notableOn, a fall too.
func anyOn(s store.Series, i int, r rules) (Finding, bool) {
	v := s.Values
	if f, ok := milestone(v, i, r.round); ok {
		return f, true
	}
	if up, ok := record(v, 0, i); ok && !recordIn(v, 0, i, up) {
		return Finding{Rule: RuleRecord, At: i, Up: up}, true
	}
	if f, ok := turnOn(v, i, r.turn); ok {
		return f, true
	}
	if f, ok := moveOn(s, i, r); ok {
		return f, true
	}
	if up, ok := record(v, i-year, i); ok && !recordIn(v, i-year, i, up) {
		return Finding{Rule: RuleYear, At: i, Up: up}, true
	}
	return Finding{}, false
}

// record says v[i] is higher, or lower, than every value of v from the
// index from to i, and which. A low of 0 is no record: a series that
// starts at nothing has been at nothing before.
func record(v []float64, from, i int) (up, ok bool) {
	before := v[max(from, 0):i]
	if len(before) == 0 {
		return false, false
	}
	switch {
	case v[i] > slices.Max(before):
		return true, true
	case v[i] < slices.Min(before) && v[i] > 0:
		return false, true
	}
	return false, false
}

// recordIn says a record the same way, up or down, of the same span was
// set in the quiet days before i.
func recordIn(v []float64, from, i int, up bool) bool {
	for j := i - quiet; j < i; j++ {
		if u, ok := record(v, from-(i-j), j); ok && u == up {
			return true
		}
	}
	return false
}

// move is a change of v over a span of r ending on i larger than the
// share rare of the series' own changes over that span in the moveBack
// days before, those the same way when r counts them apart, and than
// leastMove. The longer span goes first, since it says more.
func move(v []float64, i int, r rules) (Finding, bool) {
	for k := len(r.spans) - 1; k >= 0; k-- {
		if f, ok := moveOver(v, i, r.spans[k], r); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// moveOver is move over the span of days alone.
func moveOver(v []float64, i, days int, r rules) (Finding, bool) {
	c, ok := r.change(v, i, days)
	if !ok || v[i-days] < r.start || math.Abs(c) < leastMove {
		return Finding{}, false
	}
	var past []float64
	for j := max(i-moveBack, days); j < i; j++ {
		if p, ok := r.change(v, j, days); ok {
			if r.apart && (p > 0) != (c > 0) {
				p = 0
			}
			past = append(past, math.Abs(p))
		}
	}
	if len(past) < r.history() {
		return Finding{}, false
	}
	slices.Sort(past)
	if math.Abs(c) > past[int(rare*float64(len(past)))] {
		return Finding{Rule: RuleMove, At: i, Up: c > 0, Change: c, Days: days}, true
	}
	return Finding{}, false
}

// moveOn is the move on day i of s by the rules r that is news: with
// r.everySpan the one of its spans that stands out most, where a
// dashboard takes the longest.
func moveOn(s store.Series, i int, r rules) (Finding, bool) {
	v := s.Values
	if !r.reached(v, i) {
		return Finding{}, false
	}
	if !r.everySpan {
		if f, ok := move(v, i, r); ok && !moveIn(v, i, f, r) {
			return f, true
		}
		return Finding{}, false
	}
	var best Finding
	most, found := 0.0, false
	for _, days := range r.spans {
		f, ok := moveOver(v, i, days, r)
		if !ok || moveIn(v, i, f, r) {
			continue
		}
		f.Series, f.rules = s, r
		if x := f.stands(0); !found || x > most {
			best, most, found = f, x, true
		}
	}
	if !r.calendar {
		return best, found
	}
	for _, rule := range []string{RuleMonth, RuleQuarter} {
		f, ok := calendarMove(s, i, rule)
		if !ok {
			continue
		}
		f.Series, f.rules = s, r
		if x := f.stands(0); !found || x > most {
			best, most, found = f, x, true
		}
	}
	return best, found
}

// reached says v[i] is among the highest share r.top of the values of
// the year before it, or r.top is 0.
func (r rules) reached(v []float64, i int) bool {
	before := v[max(i-year, 0):i]
	if r.top <= 0 || len(before) == 0 {
		return true
	}
	sorted := slices.Sorted(slices.Values(before))
	highest := max(1, int(float64(len(sorted))*r.top))
	return v[i] >= sorted[len(sorted)-min(highest, len(sorted))]
}

// calendarMove is the move of s over the calendar month, or quarter, by
// rule, that day i is the last of: from the close of the last day of the
// one before, leastMove or more.
func calendarMove(s store.Series, i int, rule string) (Finding, bool) {
	start, ok := periodStart(s.Day(i), rule)
	if !ok {
		return Finding{}, false
	}
	days := int(s.Day(i).Sub(start)/(24*time.Hour)) + 1
	c, ok := change(s.Values, i, days)
	if !ok || math.Abs(c) < leastMove {
		return Finding{}, false
	}
	return Finding{Rule: rule, At: i, Up: c > 0, Change: c, Days: days}, true
}

// periodStart is the first day of the calendar month, or quarter, by
// rule, whose last day is d, and false when d is no such last day.
func periodStart(d time.Time, rule string) (time.Time, bool) {
	next := d.AddDate(0, 0, 1)
	months := 1
	if rule == RuleQuarter {
		months = 3
	}
	if next.Day() != 1 || (next.Month()-1)%time.Month(months) != 0 {
		return time.Time{}, false
	}
	return next.AddDate(0, -months, 0), true
}

// moveIn says the same move, over the same span and the same way, was
// rare on one of the quiet days before i, so a move is news on the day it
// became rare, not on every day it stays so. A move of one day is its
// own day's, so each day of a crash is told by itself.
func moveIn(v []float64, i int, f Finding, r rules) bool {
	if f.Days == 1 {
		return false
	}
	for j := i - week; j < i; j++ {
		g, ok := move(v, j, r)
		if r.everySpan {
			g, ok = moveOver(v, j, f.Days, r)
		}
		if ok && g.Days == f.Days && g.Up == f.Up {
			return true
		}
	}
	return false
}

// weekLeast is the least move of a week a walk brings, as a share, so
// no title says a number went up 0 %.
const weekLeast = 0.01

// weekMove is the move of s over its last week, to its last day but one,
// since a dashboard still revises its newest day, and whether it has one.
func weekMove(s store.Series) (Finding, bool) {
	i := len(s.Values) - 2
	c, ok := change(s.Values, i, week)
	if !ok || math.Abs(c) < weekLeast {
		return Finding{}, false
	}
	return Finding{Rule: RuleWeek, At: i, Day: s.Day(i), Up: c > 0, Change: c, Days: week, Series: s}, true
}

// change is the change of v from days before i to i, as a share of the
// value it started at, and whether there is one.
func change(v []float64, i, days int) (float64, bool) {
	if i-days < 0 || v[i-days] <= 0 {
		return 0, false
	}
	return v[i]/v[i-days] - 1, true
}

// milestone is a round number passed on the day before i and still passed
// on i: one the series was never over before, or one it was over for the
// overFor days before and has fallen back under.
// With step, a round number is a multiple of step.
func milestone(v []float64, i int, step float64) (Finding, bool) {
	if i < 2 {
		return Finding{}, false
	}
	under, over := roundUnder, roundOver
	if step > 0 {
		under = func(x float64) float64 { return math.Floor(x/step) * step }
		over = func(x float64) float64 { return (math.Floor(x/step) + 1) * step }
	}
	low := min(v[i-1], v[i])
	if m := under(low); m > 0 && slices.Max(v[:i-1]) < m {
		return Finding{Rule: RuleMilestone, At: i - 1, Up: true, Round: m}, true
	}
	high := max(v[i-1], v[i])
	m := over(high)
	if m <= 0 || i-1-overFor < 0 || slices.Min(v[i-1-overFor:i-1]) < m {
		return Finding{}, false
	}
	return Finding{Rule: RuleMilestone, At: i - 1, Up: false, Round: m}, true
}

// turnOn is a turn on day i over a span of days: v shrank over the span
// ending on i and grew over each of the quiet spans ending on the days
// before, or grew and shrank over each, so a number that wavers around
// no change is news once it has gone one way for a month. Up says it
// grows again.
func turnOn(v []float64, i, days int) (Finding, bool) {
	if days <= 0 || i-quiet-days < 0 {
		return Finding{}, false
	}
	shrank := func(j int) bool { return v[j] < v[j-days] }
	now := shrank(i)
	for j := i - quiet; j < i; j++ {
		if shrank(j) == now {
			return Finding{}, false
		}
	}
	c, ok := change(v, i, days)
	if !ok {
		return Finding{}, false
	}
	return Finding{Rule: RuleTurn, At: i, Up: !now, Days: days, Change: c}, true
}

// roundUnder is the largest round number at most x, 1, 2 or 5 times a
// power of ten, 0 for none.
func roundUnder(x float64) float64 {
	if x < 1 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(x)))
	for _, m := range []float64{5, 2, 1} {
		if m*p <= x {
			return m * p
		}
	}
	return p
}

// roundOver is the smallest round number over x, 0 for none.
func roundOver(x float64) float64 {
	if x < 1 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(x)))
	for _, m := range []float64{1, 2, 5, 10} {
		if m*p > x {
			return m * p
		}
	}
	return 10 * p
}

// Item is the finding as an item of the series s: its title says it in a
// line, its text the numbers and what the history says of them, its link
// the dashboard's page, and it keeps the year of the series up to its day.
// Its ID is the series, the rule and the day, so the same finding is one
// item however often it is read.
func (f Finding) Item(s series) store.Item {
	sum := sha256.Sum256([]byte(s.Address + "\n" + f.Rule + "\n" + f.Day.Format(time.DateOnly)))
	from := max(f.At+1-Kept, 0)
	read := f.Series.Values[:f.At+1]
	kept := store.Series{Unit: f.Series.Unit, First: f.Series.Day(from), Values: slices.Clone(read[from:]), Highest: slices.Max(read), Lowest: slices.Min(read)}
	text, numbers := f.text(s)
	it := store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: s.Name,
		About:  s.About,
		At:     f.Day,
		URL:    s.Page,
		Title:  f.title(s.Name),
		Text:   text,
		Kind:   "finding",
		Series: &kept,
		Stands: f.stands(s.floor()),
		Quiet:  !f.Up && !s.Either,

		Numbers: numbers,
	}
	if f.Days == week && (f.Rule == RuleMove || f.Rule == RuleWeek) {
		it.Measure, it.Moved = store.MeasureWeek, math.Abs(f.Change)
	}
	return it
}

// claim is what a finding in an asset's daily closes says of the asset whose
// page on CoinGecko is page. A day closes at its end.
func (f Finding) claim(page string) *claim {
	c := claim{gecko: geckoOf(page), to: f.Day.AddDate(0, 0, 1), after: f.Series.Values[f.At], unit: Price}
	if f.Days > 0 {
		c.from, c.before = c.to.AddDate(0, 0, -f.Days), f.Series.Values[f.At-f.Days]
	}
	return &c
}

// How a finding in a chart stands out, see stands.
const (
	// rarest is the least share of days a move can be said to happen
	// on, so a move larger than any before is not without end.
	rarest = 1.0 / moveBack
	// historyLeast is the fewest days of a series' own moves a move is
	// held against: with fewer, how rare it is cannot be said.
	historyLeast = 90
	// rangeBack is the days before a move's span whose range it must
	// leave to break out of it.
	rangeBack = 30
	// sizeSpan is how many powers of ten over its floor a number grows
	// before its size adds nothing more.
	sizeSpan = 4
)

// stands is how strongly f stands out, from its series alone, as Tim
// chose on 16 December 2026. For a move: how rare it is in the series'
// own history, as the powers of ten of one in how many spans of the
// move it comes, 1.3 for a week's move seen once in 20 weeks and 1.7
// for one seen once a year. A record, a round
// number or a year's high or low is rare by its rule. Either is weighed
// by its number's size over floor, the least a finding may be about,
// from half for a number at its floor to whole for one sizeSpan powers
// of ten over it. A move then adds itself, 1 for a doubling or more, as
// Tim chose on 16 December 2026: a large percent is news to him even on
// a series that often moves that much, or one too young to say.
//
// The whole is halved when the number stays inside the range of the month
// before the move, so a rebound counts half its percent too. After the
// crash of 5 December 2026 the fees of Aave V3 stood 131 % up in a week
// and were lower than ten days before, and a rebound after a crash is as
// large as the crash was.
func (f Finding) stands(floor float64) float64 {
	v, i := f.Series.Values, f.At
	rare := rarest
	breaks := true
	moved := 0.0
	switch f.Rule {
	case RuleMilestone, RuleYear, RuleTurn:
		rare = 1.0 / year
	case RuleMove, RuleWeek, RuleMonth, RuleQuarter:
		// A calendar month or quarter is held against every span of
		// its days before, not only the months or quarters, so it is
		// as rare as a rolling move would be.
		moved = min(math.Abs(f.Change), 1)
		_, back := f.inside()
		breaks = !back
		n, of := times(v, i, f.Days, f.Change, f.rules)
		if of < historyLeast {
			// Too young to say how rare: the move alone counts.
			rare = 1
			break
		}
		rare = max(float64(n*f.Days)/float64(of), rarest)
	}
	score := -math.Log10(rare)
	if !f.rules.unweighed {
		score *= weigh(v[i], floor)
	}
	score += moved
	if !breaks {
		score /= 2
	}
	return score
}

// takesBack says the move f takes back one the other way: the number stood
// as high as now, for a rise, or as low, for a fall, in the rangeBack days
// before the move began. It gives the day it stood highest, or lowest, by
// its index in the series. A number of which only a rise is news, the base
// fee, spikes and falls back each time, and a spike undoes no fall.
func (f Finding) takesBack() (int, bool) {
	j, ok := f.inside()
	return j, ok && !f.rules.rises
}

// inside says the number stayed inside the range of the rangeBack days
// before the move f, and the day it stood furthest the way it moved.
func (f Finding) inside() (int, bool) {
	switch f.Rule {
	case RuleMove, RuleWeek, RuleMonth, RuleQuarter:
	default:
		return 0, false
	}
	v, from := f.Series.Values, max(f.At-f.Days-rangeBack, 0)
	before := v[from : f.At-f.Days+1]
	if f.Up {
		at := slices.Index(before, slices.Max(before))
		return from + at, before[at] >= v[f.At]
	}
	at := slices.Index(before, slices.Min(before))
	return from + at, before[at] <= v[f.At]
}

// weigh is how much a number x weighs by its size over floor, from half
// at its floor to whole sizeSpan powers of ten over it.
func weigh(x, floor float64) float64 {
	size := 0.0
	if floor > 0 && x > floor {
		size = min(math.Log10(x/floor)/sizeSpan, 1)
	}
	return 0.5 + 0.5*size
}

// times is how many times a move over days as large as change came in
// the days of v before i's own span, up to moveBack of them, and in how
// many days, by the rules r. With r.apart, only a move the same way as
// change counts, and none starts under r.from. A move is counted once,
// however many days it stayed as large, so a step seen once a year
// counts once a year, and the days of the move at i are none of its
// past, so a move stands the same on whichever day of its span it is
// read.
func times(v []float64, i, days int, c float64, r rules) (n, of int) {
	was := false
	for j := max(i-moveBack, days); j <= i-days; j++ {
		p, ok := r.change(v, j, days)
		if !ok {
			was = false
			continue
		}
		of++
		large := math.Abs(p) >= math.Abs(c) && (!r.apart || (p > 0) == (c > 0))
		if large && !was {
			n++
		}
		was = large
	}
	return n, of
}

// timesName says n times in words, "never", "once", "twice" or "5 times".
func timesName(n int) string {
	switch n {
	case 0:
		return "never"
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", n)
}

// after is what the title of a move says when it takes back one the other
// way, so a rebound never reads as growth.
func (f Finding) after() string {
	if _, back := f.takesBack(); !back {
		return ""
	}
	if f.Up {
		return ", after a fall"
	}
	return ", after a rise"
}

// title says the finding in a line.
func (f Finding) title(name string) string {
	v := f.Series.Values[f.At]
	unit := f.Series.Unit
	switch f.Rule {
	case RuleMilestone:
		if f.Up {
			return fmt.Sprintf("%s passes %s for the first time", name, amount(f.Round, unit))
		}
		return fmt.Sprintf("%s falls back under %s", name, amount(f.Round, unit))
	case RuleRecord:
		if f.Up {
			return fmt.Sprintf("%s at a record %s", name, amount(v, unit))
		}
		return fmt.Sprintf("%s at a record low of %s", name, amount(v, unit))
	case RuleMove, RuleWeek:
		way := "up"
		if !f.Up {
			way = "down"
		}
		return fmt.Sprintf("%s %s %s in %s%s", name, way, percent(math.Abs(f.Change)), spanName(f.Days), f.after())
	case RuleMonth, RuleQuarter:
		way := "up"
		if !f.Up {
			way = "down"
		}
		return fmt.Sprintf("%s %s %s in %s%s", name, way, percent(math.Abs(f.Change)), periodName(f.Day, f.Rule), f.after())
	case RuleTurn:
		if f.Up {
			return fmt.Sprintf("%s grows over %s again", name, spanName(f.Days))
		}
		return fmt.Sprintf("%s shrinks over %s", name, spanName(f.Days))
	}
	if f.Up {
		return fmt.Sprintf("%s at its highest in a year, %s", name, amount(v, unit))
	}
	return fmt.Sprintf("%s at its lowest in a year, %s", name, amount(v, unit))
}

// text says the numbers of the finding's day and what the history says.
// A move tells the one span it was measured over: a week, 30 days and a
// year told side by side can point opposite ways, and then one draft tells
// a fall and another a rise, as the drafts of a list did in the report of
// 18 December 2026. What stands beside it says how the two go together, a
// fall it takes back and a year before it stands far from, see beside.
//
// It gives every number it writes apart too, see store.Number. A week's sum is
// said to be of the 7 days to its day and never of that day: "Ink recorded 7.82
// million transactions on December 15" was written off these words as they were
// until 30 December 2026, "Weekly transactions on Ink was 7.82 million on 15
// December 2026".
func (f Finding) text(s series) (string, []store.Number) {
	v, i, unit := f.Series.Values, f.At, f.Series.Unit
	var numbers []store.Number
	// of keeps apart the number much of the day j, and when is its days in words.
	of := func(j int, much string) string {
		n := store.Number{Of: s.About, What: s.Name, Much: much, To: f.Series.Day(j)}
		if s.Flow == Sum {
			n.Days = week
		}
		numbers = append(numbers, n)
		return n.When()
	}
	told := func(j int) string {
		much := amount(v[j], unit)
		of(j, much)
		return much
	}
	var b strings.Builder
	was := amount(v[i], unit)
	if f.Rule == RuleMilestone && unit == ETH && was == amount(f.Round, unit) {
		// 14,986,444 ETH fell under 15 million, and three figures say
		// it was 15 million.
		was = amount(v[i], ETHWhole)
	}
	fmt.Fprintf(&b, "%s was %s %s.", s.Name, was, of(i, was))
	if f.Rule == RuleMove || f.Rule == RuleWeek {
		if c, ok := change(v, i, f.Days); ok {
			fmt.Fprintf(&b, " %s: %s, %s.", beforeName(f.Days), told(i-f.Days), signed(c))
		}
	}
	if j, ok := f.takesBack(); ok {
		gone := "fallen"
		if !f.Up {
			gone = "risen"
		}
		was := amount(v[j], unit)
		fmt.Fprintf(&b, " Before that it had %s from %s %s.", gone, was, of(j, was))
	}
	b.WriteString(f.beside(told))
	if f.Rule == RuleTurn {
		// The difference of the two as said, so the three numbers add up.
		fmt.Fprintf(&b, " %s: %s, %s.", beforeName(f.Days), told(i-f.Days), signedAmount(math.Round(v[i])-math.Round(v[i-f.Days]), unit))
		verb := "shrank"
		if f.Up {
			verb = "grew"
		}
		if j, ok := lastTurned(v, i, f.Days, !f.Up); ok {
			fmt.Fprintf(&b, " The first time it %s over %s since %s.", verb, spanName(f.Days), f.Series.Day(j).Format("January 2006"))
		} else {
			fmt.Fprintf(&b, " The first time in the days read, from %s.", f.Series.First.Format("2 January 2006"))
		}
	}
	calendar := f.Rule == RuleMonth || f.Rule == RuleQuarter
	if c, ok := change(v, i, f.Days); calendar && ok {
		end := f.Series.Day(i - f.Days)
		fmt.Fprintf(&b, " On %s, the end of %s: %s, %s.", end.Format("2 January 2006"), periodName(end, f.Rule), told(i-f.Days), signed(c))
	}
	if since, ok := last(v, i, f.Up); ok && i-since >= sinceLeast {
		way := "highest"
		if !f.Up {
			way = "lowest"
		}
		fmt.Fprintf(&b, " The %s since %s.", way, f.Series.Day(since).Format("January 2006"))
	}
	top := slices.Index(v[:i+1], slices.Max(v[:i+1]))
	record := amount(v[top], unit)
	fmt.Fprintf(&b, " %s: %s %s.", ofRecord(v[i], v[top]), record, of(top, record))
	if f.Rule == RuleMove || f.Rule == RuleWeek || calendar {
		n, of := times(v, i, f.Days, f.Change, f.rules)
		what := "move"
		switch {
		case f.rules.apart && f.Up:
			what = "rise"
		case f.rules.apart:
			what = "fall"
		}
		if f.rules.from > 0 {
			// The days counted are those whose span started from
			// f.rules.from, spread over the moveBack days before.
			since := f.Series.Day(max(i-moveBack, f.Days)).Format("January 2006")
			fmt.Fprintf(&b, " A %s this large over %s came %s since %s, in the %d days it started from %s or more.", what, spanName(f.Days), timesName(n), since, of, amount(f.rules.from, unit))
		} else {
			fmt.Fprintf(&b, " A %s this large over %s came %s in the %d days before.", what, spanName(f.Days), timesName(n), of)
		}
		if n >= oftenLeast && n*often >= of {
			b.WriteString(" So it is nothing rare for this number.")
		}
	}
	if f.Rule == RuleMilestone && f.Up {
		fmt.Fprintf(&b, " It was never over %s before.", amount(f.Round, unit))
		// How often a step is passed: the day it passed the one before.
		if step := f.rules.round; step > 0 {
			if j := slices.IndexFunc(v[:i], func(x float64) bool { return x >= f.Round-step }); j >= 0 && f.Round-step > 0 {
				// To the month: a day of the series before ultrasound.money's
				// Merge is a moment of the day, not its end.
				fmt.Fprintf(&b, " It passed %s in %s.", amount(f.Round-step, unit), f.Series.Day(j).Format("January 2006"))
			}
		}
	}
	return b.String(), numbers
}

// ofRecord names a series' record beside its number now, and how far under it
// that is. Told the two numbers alone, drafts of December 2026 had $35 million
// near a record of $802 million, and 7 million operations near 23 million.
func ofRecord(now, record float64) string {
	switch under := 1 - now/record; {
	case under < besideLeast || math.IsNaN(under):
		return "Its record"
	case under > 0.99:
		return "It is less than 1 % of its record"
	default:
		return "It is " + percent(under) + " under its record"
	}
}

// A move is nothing rare when at least oftenLeast as large came before, one
// every often days or more. Weekly operations on Gnosis Chain up 88 % in 30
// days came 5 times in two years, and was their highest since 2023.
const (
	oftenLeast = 5
	often      = 60
)

// besideLeast is the least a number must have changed over a span for the
// span to be told beside a finding.
const besideLeast = 0.1

// beside is what f's number did over the 30 days and the year before, which
// says how much a finding means: a record a tenth over the month before, or
// one twice as high. A record, a round number and a year's high or low tell
// only what went their own way, and a move the year alone, with "still" where
// it went the other way, so nothing it says can be read as its opposite. told is
// the number of a day as text writes it, kept apart too.
func (f Finding) beside(told func(day int) string) string {
	if f.rules.rises {
		// A spike stands beside days near nothing: 24245 % says nothing.
		return ""
	}
	v, i := f.Series.Values, f.At
	var b strings.Builder
	move := false
	spans := []struct {
		days int
		name string
	}{{30, "30 days"}, {year, "A year"}}
	switch f.Rule {
	case RuleMove, RuleWeek:
		spans, move = spans[1:], true
	case RuleMilestone, RuleRecord, RuleYear:
	default:
		return ""
	}
	for _, s := range spans {
		c, ok := change(v, i, s.days)
		if !ok || math.Abs(c) < besideLeast {
			continue
		}
		switch same := (c > 0) == f.Up; {
		case same:
			fmt.Fprintf(&b, " %s before: %s, %s.", s.name, told(i-s.days), signed(c))
		case move && c > 0:
			fmt.Fprintf(&b, " It is still %s higher than a year before, when it was %s.", percent(c), told(i-s.days))
		case move:
			fmt.Fprintf(&b, " It is still %s lower than a year before, when it was %s.", percent(-c), told(i-s.days))
		}
	}
	return b.String()
}

// lastTurned is the last day before the quiet days before i on which v
// shrank over a span of days, or grew when shrank is false, and whether
// there was one.
func lastTurned(v []float64, i, days int, shrank bool) (int, bool) {
	for j := i - quiet - 1; j >= days; j-- {
		if (v[j] < v[j-days]) == shrank {
			return j, true
		}
	}
	return 0, false
}

// signedAmount says x in its unit with its sign, +84,355 ETH.
func signedAmount(x float64, unit string) string {
	if x > 0 {
		return "+" + amount(x, unit)
	}
	return amount(x, unit)
}

// last is the last day before i the series was as high as v[i], or as
// low, when up is false, and whether it ever was.
func last(v []float64, i int, up bool) (int, bool) {
	for j := i - 1; j >= 0; j-- {
		if up && v[j] >= v[i] || !up && v[j] <= v[i] && v[j] > 0 {
			return j, true
		}
	}
	return 0, false
}

// beforeName names the day a span of days back, "A week before".
func beforeName(days int) string {
	switch days {
	case 1:
		return "A day before"
	case 7:
		return "A week before"
	}
	return fmt.Sprintf("%d days before", days)
}

// periodName names the calendar month, or quarter, by rule, that d is
// in: "November 2026" or "Q4 2026".
func periodName(d time.Time, rule string) string {
	if rule == RuleQuarter {
		return fmt.Sprintf("Q%d %d", (d.Month()-1)/3+1, d.Year())
	}
	return d.Format("January 2006")
}

func spanName(days int) string {
	for _, m := range moves {
		if m.days == days {
			return m.name
		}
	}
	return fmt.Sprintf("%d days", days)
}

// amount says x in its unit, in words a reader takes in at once:
// $129.6 billion, 1.42 million, and a number in the hundreds of
// thousands to the nearest thousand with a k, 335k, see num.InK.
func amount(x float64, unit string) string {
	switch unit {
	case Price:
		return price(x)
	case PriceUSDT:
		return strings.TrimPrefix(price(x), "$") + " USDT"
	case PriceBTC:
		return strings.TrimPrefix(price(x), "$") + " BTC"
	case PricePeg:
		return pricePeg(x)
	case PegETH:
		return pegETH(x)
	case GB:
		if math.Abs(x) >= 999.5 {
			return num.Figures(x/1000) + " TB"
		}
		return num.Figures(x) + " GB"
	case MGas:
		return num.Figures(x) + " Mgas/s"
	case ETH:
		if math.Abs(x) >= 999.5 {
			return num.Words(x) + " ETH"
		}
		if x > 0 && x < 0.01 {
			// Two figures, 0.0043 ETH, so a quiet week never reads 0.
			return twoFigures(x) + " ETH"
		}
		return num.Figures(x) + " ETH"
	case ETHWhole:
		if x != 0 && math.Mod(x, 1e6) == 0 {
			// A round number a milestone passes, 122 million ETH.
			return num.Words(x) + " ETH"
		}
		return num.Thousands(int(math.Round(x))) + " ETH"
	case Gwei:
		if x > 0 && x < 0.1 {
			return twoFigures(x) + " gwei"
		}
		return num.Figures(x) + " gwei"
	case Percent:
		return num.Figures(x) + " %"
	}
	sign := ""
	if unit == USD {
		sign = "$"
	}
	return sign + num.Words(x)
}

// twoFigures says x, between 0 and 1, to two figures, 0.0043.
func twoFigures(x float64) string {
	return strconv.FormatFloat(x, 'f', 1-int(math.Floor(math.Log10(x))), 64)
}

// price says a price in dollars to the cent, $2,931.50, and one under a
// dollar to four figures, $0.07924, so a token worth cents never reads
// $0.
func price(x float64) string {
	if x >= 1 {
		cents := math.Round(x * 100)
		return "$" + num.Thousands(int(math.Floor(cents/100))) + fmt.Sprintf(".%02.0f", math.Mod(cents, 100))
	}
	if x <= 0 {
		return "$0"
	}
	return "$" + strconv.FormatFloat(x, 'f', 3-int(math.Floor(math.Log10(x))), 64)
}

// percent is a share as a whole percent, and signed the same with its
// sign, +0 for a move that rounds to none.
func percent(x float64) string { return fmt.Sprintf("%.0f %%", 100*x) }

func signed(x float64) string {
	if x < -0.005 {
		return "-" + percent(-x)
	}
	return "+" + percent(math.Abs(x))
}
