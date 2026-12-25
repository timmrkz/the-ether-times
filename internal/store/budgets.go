package store

import (
	"errors"
	"fmt"
	"time"
)

// The paid APIs, each with its own monthly budget in Settings. Neynar,
// GitHub and Ghost cost nothing per call, so they have none.
const (
	PaidX   = "x"
	PaidExa = "exa"
)

// budgetSetting is the setting that holds each paid API's budget.
var budgetSetting = map[string]string{PaidX: XBudget, PaidExa: ExaBudget}

// Paid lists the paid APIs in the order Settings shows them.
var Paid = []string{PaidX, PaidExa}

// Spend is what one paid API spent in one month, in millionths of a
// dollar, since X charges half a cent for a post.
type Spend struct {
	// Month is the month in Berlin, like 2026-12. A new month starts
	// from nothing.
	Month  string `json:"month"`
	Micros int64  `json:"micros"`
	// Once is the part of Micros paid once and not again, like looking
	// an X account up. It is no rate, so the month's end leaves it be.
	Once int64 `json:"once,omitempty"`
	// Day is the day in Berlin, like 2026-12-19, and DayMicros what the
	// collections spent that day, which their daily pace counts, see
	// Share and Collecting.
	Day       string `json:"day,omitempty"`
	DayMicros int64  `json:"day_micros,omitempty"`
	Newer     Newer  `json:",embed"`
}

// Micros is a dollar in millionths.
const Micros = 1_000_000

// ErrOverBudget is a call a paid API's budget has no room for. The
// collection leaves that API out until the next month.
var ErrOverBudget = errors.New("the monthly budget is spent")

// Berlin is where a month and a day start and end, and where the time
// the brief goes out is read, since Tim lives there. A machine without
// the time zone database counts in UTC.
var Berlin = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return loc
	}
	return time.UTC
}()

// MonthOf names the month at, in Berlin, the month a budget counts.
func MonthOf(at time.Time) string { return at.In(Berlin).Format("2006-01") }

// DayOf names the day at, in Berlin, the day a daily pace counts.
func DayOf(at time.Time) string { return at.In(Berlin).Format("2006-01-02") }

// OnCourse is what spent by at comes to by the end of its month in
// Berlin, at the rate of the days gone. once, the part of spent paid
// once, like an account looked up, is counted as it is and not as a
// rate, so a new account does not look like a cost every day. The first
// hour says only what was spent, since a rate from minutes means
// nothing.
func OnCourse(spent, once int64, at time.Time) int64 {
	once = min(max(once, 0), spent)
	in := at.In(Berlin)
	first := time.Date(in.Year(), in.Month(), 1, 0, 0, 0, 0, Berlin)
	gone := in.Sub(first)
	if gone < time.Hour {
		return spent
	}
	return once + int64(float64(spent-once)*float64(first.AddDate(0, 1, 0).Sub(first))/float64(gone))
}

// Budget is one paid API's budget as Settings shows it.
type Budget struct {
	API    string `json:"api"`
	Spent  int64  `json:"spent_micros"`
	Budget int64  `json:"budget_micros"`
}

// SpentIn is what api spent in the month of at.
func (d *Data) SpentIn(api string, at time.Time) int64 {
	s, ok := d.Spent[api]
	if !ok || s.Month != MonthOf(at) {
		return 0
	}
	return s.Micros
}

// BudgetOf is api's budget for a month, in millionths of a dollar.
func (d *Data) BudgetOf(api string) int64 {
	return int64(d.Int(budgetSetting[api])) * Micros
}

// Budgets lists every paid API's budget with what it spent in the month
// of at.
func (d *Data) Budgets(at time.Time) []Budget {
	out := make([]Budget, 0, len(Paid))
	for _, api := range Paid {
		out = append(out, Budget{API: api, Spent: d.SpentIn(api, at), Budget: d.BudgetOf(api)})
	}
	return out
}

// Paid counts micros paid to api in the month of at, once of them paid
// once and not again, like looking an X account up, which OnCourse does
// not take for a rate. It never refuses for the budget: the money is
// gone, and a month that shows less than was paid lets the next call
// cross the budget, issue 218. What keeps the budget is holding before
// a call, see collect.Budgets.
func (d *Data) Paid(api string, micros, once int64, at time.Time) error {
	if _, ok := budgetSetting[api]; !ok {
		return fmt.Errorf("%s has no budget", api)
	}
	if micros < 0 || once < 0 || once > micros {
		return fmt.Errorf("a cost of %d, %d of it once, cannot be counted", micros, once)
	}
	s := d.Spent[api]
	s.Month, s.Micros, s.Once = MonthOf(at), d.SpentIn(api, at)+micros, d.OnceIn(api, at)+once
	d.Spent[api] = s
	return nil
}

// Collecting counts micros of what api was paid at, counted with Paid
// too, as spent by a collection, against its day's share.
func (d *Data) Collecting(api string, micros int64, at time.Time) {
	s := d.Spent[api]
	s.Day, s.DayMicros = DayOf(at), d.SpentOn(api, at)+max(micros, 0)
	d.Spent[api] = s
}

// SpentOn is what the collections spent of api on the day of at, in
// Berlin.
func (d *Data) SpentOn(api string, at time.Time) int64 {
	s, ok := d.Spent[api]
	if !ok || s.Day != DayOf(at) {
		return 0
	}
	return s.DayMicros
}

// Share is what a collection may still spend of api on the day of at,
// the daily pace Tim chose on 19 December 2026: what the month has left
// but for what the collections spent that day, spread evenly over the
// days left of it, this one too, less what they spent that day. So the
// month lasts to its end however many sources are added at once. The
// batch of Find sources after a Collect is held to it too. A press of
// Find sources and Publish are not, since Tim starts them for one thing
// at a time, and what they spend comes off the days to come, not off
// the day's Collect.
func (d *Data) Share(api string, at time.Time) int64 {
	today := d.SpentOn(api, at)
	left := d.BudgetOf(api) - (d.SpentIn(api, at) - today)
	return max(left/int64(daysLeft(at))-today, 0)
}

// daysLeft is how many days the month of at has left in Berlin, the day
// of at too.
func daysLeft(at time.Time) int {
	in := at.In(Berlin)
	return time.Date(in.Year(), in.Month()+1, 0, 0, 0, 0, 0, Berlin).Day() - in.Day() + 1
}

// daysBetween is how many days lie from one day to another, both as
// DayOf names them, and a great many when either is no day.
func daysBetween(from, to string) int {
	a, errA := time.Parse(time.DateOnly, from)
	b, errB := time.Parse(time.DateOnly, to)
	if errA != nil || errB != nil {
		return 1 << 20
	}
	return int(b.Sub(a) / (24 * time.Hour))
}

// OnceIn is the part of what api spent in the month of at that was paid
// once.
func (d *Data) OnceIn(api string, at time.Time) int64 {
	s, ok := d.Spent[api]
	if !ok || s.Month != MonthOf(at) {
		return 0
	}
	return s.Once
}
