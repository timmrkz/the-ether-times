package store

import (
	"slices"
	"strings"
	"time"
)

// The hard limits of searching the questions research leaves open, as
// the user asked on 23 December 2026: rules and circuit breakers inside
// the app, and numbers that show what it brings and what it costs, see
// docs/decisions/2026-12-24-searching-the-questions-left-open.md.
const (
	// OpenPart is the percent of Exa's monthly budget the searches may
	// spend, so the user's own searches always keep the rest.
	OpenPart = 30
	// openLatest is how many of the latest searches the breaker reads,
	// and openLeast one in how many of them has to be answered: about one
	// in two was, by hand on 24 December 2026.
	openLatest = 20
	openLeast  = 10
	// OpenFew is how many a day are searched once fewer are answered, so
	// the app finds out by itself when they are again.
	OpenFew = 2
	// OpenWeeks is how many weeks Searches shows, and openDays how many
	// days are kept for them, and for the month's share.
	OpenWeeks = 8
	openDays  = 7 * OpenWeeks
)

// OpenDay is what searching the questions research left open did on one
// day in Berlin: counts and money, no words. A question answered, and an
// answer a draft told, counts on the day it was searched, so a day's
// numbers belong together.
type OpenDay struct {
	Day      string `json:"day"`
	Searched int    `json:"searched"`
	Answered int    `json:"answered,omitempty"`
	Drafted  int    `json:"drafted,omitempty"`
	Micros   int64  `json:"micros,omitempty"`
}

// OpenSearched counts a search for an open question that cost micros.
func (d *Data) OpenSearched(micros int64, at time.Time) {
	day := DayOf(at)
	d.OpenDays = slices.DeleteFunc(d.OpenDays, func(o OpenDay) bool { return daysBetween(o.Day, day) >= openDays })
	i := slices.IndexFunc(d.OpenDays, func(o OpenDay) bool { return o.Day == day })
	if i < 0 {
		d.OpenDays = append(d.OpenDays, OpenDay{Day: day})
		i = len(d.OpenDays) - 1
	}
	d.OpenDays[i].Searched++
	d.OpenDays[i].Micros += max(micros, 0)
}

// OpenCounted says whether a search for an open question at is one the
// days count.
func (d *Data) OpenCounted(at time.Time) bool {
	return slices.ContainsFunc(d.OpenDays, func(o OpenDay) bool { return o.Day == DayOf(at) })
}

// OpenAnswered counts the question searched at as answered by a page the
// search found, and OpenDrafted its answer as told by a draft. A search
// whose day is kept no more counts nowhere.
func (d *Data) OpenAnswered(at time.Time) { d.openCount(at, func(o *OpenDay) { o.Answered++ }) }

// OpenDrafted is OpenAnswered's second half.
func (d *Data) OpenDrafted(at time.Time) { d.openCount(at, func(o *OpenDay) { o.Drafted++ }) }

func (d *Data) openCount(at time.Time, count func(*OpenDay)) {
	if i := slices.IndexFunc(d.OpenDays, func(o OpenDay) bool { return o.Day == DayOf(at) }); i >= 0 {
		count(&d.OpenDays[i])
	}
}

// OpenBudget is what the searches may spend in a month of api's budget,
// in millionths of a dollar, and OpenSpent what they spent in the month
// of at.
func (d *Data) OpenBudget(api string) int64 { return d.BudgetOf(api) * OpenPart / 100 }

// OpenSpent is what the searches spent in the month of at.
func (d *Data) OpenSpent(at time.Time) int64 {
	var spent int64
	for _, o := range d.OpenDays {
		if o.Day[:min(len(o.Day), 7)] == MonthOf(at) {
			spent += o.Micros
		}
	}
	return spent
}

// OpenAnswersFew says hardly any of the latest searches were answered,
// so only OpenFew a day go on. It reads whole days, the newest first,
// until they hold openLatest searches, and says no before there are as
// many.
func (d *Data) OpenAnswersFew() bool {
	days := slices.Clone(d.OpenDays)
	slices.SortFunc(days, func(a, b OpenDay) int { return strings.Compare(b.Day, a.Day) })
	searched, answered := 0, 0
	for _, o := range days {
		searched, answered = searched+o.Searched, answered+o.Answered
		if searched >= openLatest {
			return answered*openLeast < searched
		}
	}
	return false
}

// Why an open question is not searched for.
const (
	// OpenShareSpent is today's part of the month's share gone.
	OpenShareSpent = "today's share is spent"
	// OpenMonthSpent is the whole month of the API gone, by every search.
	OpenMonthSpent = "the month's budget is spent"
	// OpenFewAnswered is the breaker, see OpenAnswersFew.
	OpenFewAnswered = "few were answered, and today's tries are used"
)

// OpenHeld is why no open question may be searched for at, "" when one
// may that costs up to cost of api, beside going searches that run now
// and are not counted yet. What the month's share has left is spread over
// the days left of the month, as Share spreads a budget, so one busy day
// never takes the month.
func (d *Data) OpenHeld(api string, cost int64, going int, at time.Time) string {
	cost *= int64(going) + 1
	if d.BudgetOf(api)-d.SpentIn(api, at) < cost {
		return OpenMonthSpent
	}
	var today OpenDay
	if i := slices.IndexFunc(d.OpenDays, func(o OpenDay) bool { return o.Day == DayOf(at) }); i >= 0 {
		today = d.OpenDays[i]
	}
	if d.OpenAnswersFew() && today.Searched+going >= OpenFew {
		return OpenFewAnswered
	}
	left := d.OpenBudget(api) - (d.OpenSpent(at) - today.Micros)
	if left/int64(daysLeft(at))-today.Micros < cost {
		return OpenShareSpent
	}
	return ""
}

// OpenWeek is seven days of OpenDays added up, From the first of them to
// To the last.
type OpenWeek struct {
	From     string
	To       string
	Searched int
	Answered int
	Drafted  int
	Micros   int64
}

// OpenByWeek is the last OpenWeeks weeks, the oldest first, the last of
// them the seven days up to at, so the newest is never a week that has
// only begun.
func (d *Data) OpenByWeek(at time.Time) []OpenWeek {
	out := make([]OpenWeek, OpenWeeks)
	today := at.In(Berlin)
	for i := range out {
		back := 7 * (OpenWeeks - 1 - i)
		out[i].From, out[i].To = DayOf(today.AddDate(0, 0, -back-6)), DayOf(today.AddDate(0, 0, -back))
	}
	for _, o := range d.OpenDays {
		ago := daysBetween(o.Day, DayOf(at))
		if ago < 0 || ago >= openDays {
			continue
		}
		w := &out[OpenWeeks-1-ago/7]
		w.Searched, w.Answered, w.Drafted, w.Micros = w.Searched+o.Searched, w.Answered+o.Answered, w.Drafted+o.Drafted, w.Micros+o.Micros
	}
	return out
}
