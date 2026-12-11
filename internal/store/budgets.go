package store

import (
	"errors"
	"fmt"
	"time"
)

// The paid APIs, each with its own monthly budget in Settings. Neynar,
// GitHub and Kit cost nothing per call, so they have none.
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

// monthOf names the month at, in Berlin.
func monthOf(at time.Time) string { return at.In(Berlin).Format("2006-01") }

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
	if !ok || s.Month != monthOf(at) {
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

// Spend counts micros against api's budget for the month of at, and
// refuses with ErrOverBudget when they do not fit, counting nothing.
// A call is asked for before it is made, so the budget is never
// crossed.
func (d *Data) Spend(api string, micros int64, at time.Time) error {
	return d.spend(api, micros, 0, at)
}

// SpendOnce is Spend for a cost paid once and not again, like looking
// an X account up, which OnCourse does not take for a rate.
func (d *Data) SpendOnce(api string, micros int64, at time.Time) error {
	return d.spend(api, micros, micros, at)
}

// OnceIn is the part of what api spent in the month of at that was paid
// once.
func (d *Data) OnceIn(api string, at time.Time) int64 {
	s, ok := d.Spent[api]
	if !ok || s.Month != monthOf(at) {
		return 0
	}
	return s.Once
}

func (d *Data) spend(api string, micros, once int64, at time.Time) error {
	if _, ok := budgetSetting[api]; !ok {
		return fmt.Errorf("%s has no budget", api)
	}
	if micros < 0 {
		return fmt.Errorf("a cost of %d cannot be spent", micros)
	}
	spent := d.SpentIn(api, at)
	if spent+micros > d.BudgetOf(api) {
		return ErrOverBudget
	}
	d.Spent[api] = Spend{Month: monthOf(at), Micros: spent + micros, Once: d.OnceIn(api, at) + once}
	return nil
}
