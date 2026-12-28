package data

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A kind of DEX is the app's own sum of the DEXs DefiLlama tags that way, so
// the app can say which of them made it move. The story of RFQ's rise of
// 219 % of 24 December 2026 did not: research looked for RFQ on the web and
// its drafts told how Kalshi takes a request for a price. The sum was
// PancakeSwap X alone, $1.66 million of the week's $1.88 million on one day.

// kindMost is the most DEXs of a kind whose days are read, a call each. A
// kind of more, like the AMMs, is told as before: what a few of its DEXs did
// is not what the kind did.
const kindMost = 8

// kindTold is the most DEXs of a kind named, and kindMade how much of the
// kind's change they have to make together to be who moved it.
const (
	kindTold = 3
	kindMade = 0.5
)

// kindMoved is what moved the kind of DEX in the finding it: how the sum
// moved day by day, which DEXs made the change, see Behind.Who, and the page
// that says what the first of them is. Everything is empty where the finding
// tells no move, a DEX's days cannot be read, or the days do not add up to
// the change the finding tells.
func kindMoved(fetch func(string) ([]byte, error), most func(string, int64) ([]byte, error), kind string, it store.Item) (c Course, who string, l looked) {
	if !rowMoved(it) || !placeSubject.MatchString(kind) {
		return Course{}, "", looked{}
	}
	var doc, tagged []byte
	var docErr, tagErr error
	atOnce(func() { doc, docErr = fetch(llamaDexsOverview) }, func() { tagged, tagErr = most(llamaTagged, llamaTaggedMost) })
	if cmp.Or(docErr, tagErr) != nil {
		return Course{}, "", looked{}
	}
	dexs, err := llamaDexsBy(doc, tagged)
	if err != nil {
		return Course{}, "", looked{}
	}
	of := slices.DeleteFunc(dexs.of[kind], func(r row) bool { return r.Month+r.MonthBefore <= 0 })
	if len(of) == 0 || len(of) > kindMost {
		return Course{}, "", looked{}
	}
	bodies := make([][]byte, len(of))
	days := make([]store.Series, len(of))
	read := make([]bool, len(of))
	var wg sources.Group
	for i, r := range of {
		wg.Go(func() {
			if !slug.MatchString(r.Slug) {
				return
			}
			body, err := fetch(splitAddress("dexs", r.Slug))
			if err != nil {
				return
			}
			s, err := parseSplit(body, []string{"Ethereum"})
			// One with no trade in the last 30 days adds nothing to the sum.
			read[i] = err == nil || errors.Is(err, errNoSeries)
			bodies[i], days[i] = body, Daily(s.days, USD)
		})
	}
	wg.Wait()
	if slices.Contains(read, false) {
		return Course{}, "", looked{}
	}
	sum := summed(days)
	over := movedDays(it)
	at, ok := endOf(sum, it, over, true)
	if !ok {
		return Course{}, "", looked{}
	}
	c = flowCourse(sum, at, over)
	c.end = at
	who, first := dexsMade(of, days, sum, at, over, c)
	if who == "" {
		return c, "", looked{}
	}
	p, project, ok := protocolBreakdown(bodies[first], of[first].Slug)
	return c, who, looked{pages: page(p, ok), project: project}
}

// summed is the series of the sum of days, from the first day of any to the
// last of all. A day one of them does not reach counts none of it.
func summed(days []store.Series) store.Series {
	by := map[time.Time]float64{}
	for _, s := range days {
		for i, v := range s.Values {
			by[s.First.AddDate(0, 0, i)] += v
		}
	}
	points := make([]point, 0, len(by))
	for d, v := range by {
		points = append(points, point{At: d, Value: v})
	}
	return Daily(points, USD)
}

// dexsMade says which of the DEXs of a kind made the change of its sum
// between the week to the day at and the one over days before, the largest
// change first, and which of them that is. It is "" where a few did not make
// it.
func dexsMade(of []row, days []store.Series, sum store.Series, at time.Time, over int, c Course) (who string, first int) {
	weeks := func(s store.Series) (now, before float64) {
		on := func(back int) float64 {
			total := 0.0
			for i := range week {
				if k := int(day(at).Sub(s.First)/(24*time.Hour)) - back - i; k >= 0 && k < len(s.Values) {
					total += s.Values[k]
				}
			}
			return total
		}
		return on(0), on(over)
	}
	now, before := weeks(sum)
	change := now - before
	type made struct {
		i           int
		now, before float64
	}
	var all []made
	for i, s := range days {
		if n, b := weeks(s); (n-b)*change > 0 {
			all = append(all, made{i, n, b})
		}
	}
	slices.SortStableFunc(all, func(a, b made) int { return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before)) })
	moved := "rise"
	if change < 0 {
		moved = "fall"
	}
	var said []string
	sofar := 0.0
	for _, m := range all[:min(kindTold, len(all))] {
		if sofar >= kindMade*math.Abs(change) {
			break
		}
		sofar += math.Abs(m.now - m.before)
		// Its own weeks are told only where it is a part. Of nearly all of the
		// change they are nearly the kind's, and a draft put $1.88 million of
		// PancakeSwap X beside the $1.87 million of all RFQ.
		share := math.Abs(m.now-m.before) / math.Abs(change)
		s := fmt.Sprintf("%s made %s", of[m.i].Name, madeOf(share, moved))
		if share < nearlyAll {
			s += fmt.Sprintf(", with %s in the 7 days to %s, against %s in the 7 days %s", amount(m.now, USD), longDay(at, 0), amount(m.before, USD), earlier(at, over))
		}
		if c.Shape == CourseDay {
			if k := int(c.Day.Sub(days[m.i].First) / (24 * time.Hour)); k >= 0 && k < len(days[m.i].Values) && 2*days[m.i].Values[k] >= m.now {
				s += fmt.Sprintf(", with %s of its volume on one day, %s", amount(days[m.i].Values[k], USD), longDay(c.Day, 0))
			}
		}
		s += "."
		said = append(said, s)
	}
	if len(said) == 0 || sofar < kindMade*math.Abs(change) {
		return "", 0
	}
	return strings.Join(said, "\n"), all[0].i
}

// earlier says which week a finding compares with, as dexsMade writes it.
func earlier(at time.Time, over int) string {
	if over == week {
		return "before"
	}
	return "to " + longDay(at, over)
}
