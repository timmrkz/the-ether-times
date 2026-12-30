package data

import (
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Whatever the app reads itself and puts into words, a finding, a page of what
// is behind one or a sentence of a tool, keeps the parts of its numbers beside the
// words, see store.Number. There is one way of it: the words are written with what
// counter.on gives back, so a number that is told is one that is kept. keptApart in
// the tests fails on one that is not.
//
// Four things are told and not kept, since none is a reading of anything. A round
// number that was passed is a line and not where something stood. A share, a change
// or how many times as much is worked out of two that are kept. What a sample of
// blocks says, see senders, is reckoned. And what one transaction moved is an
// event.

// parts is the numbers of a text, taken apart as it is written.
type parts struct{ numbers []store.Number }

// of counts what of whose. A chart's name says over which days too, "Weekly
// transactions on Ink" and "Throughput of Ink, weekly average": those go where they
// belong, and what is left is what is counted, the same for a day as for a week.
func (p *parts) of(whose, what string) counter {
	what, mean := strings.CutSuffix(what, ", weekly average")
	c := counter{in: p, of: whose, what: strings.TrimPrefix(what, "Weekly ")}
	if mean {
		c.how = aWeeksMean
	}
	return c
}

// whose is whose the first of p is, "" for none.
func (p *parts) whose() string {
	if len(p.numbers) == 0 {
		return ""
	}
	return p.numbers[0].Of
}

// days is how many days the first of p adds up.
func (p *parts) days() int {
	if len(p.numbers) == 0 {
		return 0
	}
	return p.numbers[0].Days
}

// counter keeps the numbers of one thing by one measure. The zero one keeps none.
// how is how they were worked out, see store.Number.As.
type counter struct {
	in            *parts
	of, what, how string
}

// on keeps much, the number of the days days up to to added up, 0 for one as it
// stood then, and gives it back to be written. A zero to is a day nobody told.
func (c counter) on(much string, to time.Time, days int) string {
	if c.in != nil {
		c.in.numbers = append(c.in.numbers, store.Number{Of: c.of, What: c.what, Much: much, To: to, Days: days, As: c.how})
	}
	return much
}

// as is c for numbers worked out so, which are never held against c's: a usual day
// is no day, and a mean no sum. "" is a reading.
func (c counter) as(how string) counter {
	c.how = how
	return c
}

// How a number told beside a reading was worked out.
const (
	aUsualDay   = "a usual day of the four weeks before"
	aWeeksMean  = "the mean of 7 days"
	aMedianDay  = "the median day of the 30 days before"
	aMedianHour = "the median hour of the last 30 days"
)
