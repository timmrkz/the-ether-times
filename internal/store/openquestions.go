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
	// OpenWeeks is how many weeks Searches shows, and OpenDays how many
	// days a question searched for is kept for them, less than the 60 days
	// the words of its story are.
	OpenWeeks = 8
	OpenDays  = 7 * OpenWeeks
)

// openCost is what one search costs in 2026, in millionths of a dollar,
// and openSince when research began to search its open questions itself.
// They are for a row that says no cost: a build of the app older than
// the numbers writes every row again without what it cost and brought.
// Such a row gets this cost back, see OpenLost, and one from before
// openSince counts not at all, since Find sources asked it then, for
// sources.
const openCost = 7_000

var openSince = time.Date(2026, 12, 24, 0, 0, 0, 0, Berlin)

// OpenAsked keeps s, a question research left open, as searched for at,
// which cost micros. Its row is the one record of it: the numbers and
// the limits below are counted from the rows Searches lists, so they
// never say another thing than the list. The days were counted beside
// the rows once, and a build of the app that knew the rows alone kept
// those and dropped the counts, so three questions stood under a card
// that said one.
func (d *Data) OpenAsked(s Search, micros int64, at time.Time) {
	s.Way, s.Micros = SearchGap, max(micros, 0)
	d.Asked(s, at)
	if d.Looked == nil {
		d.Looked = map[string]time.Time{}
	}
	d.Looked[LookedKey(s.Key)] = at
}

// OpenCounted says whether s is a question research searched for, one
// the numbers count and Searches lists, and when it was.
func (d *Data) OpenCounted(s *Search) (at time.Time, counted bool) {
	at, asked := d.Looked[LookedKey(s.Key)]
	return at, asked && s.Way == SearchGap && (s.Micros > 0 || !at.Before(openSince))
}

// OpenLost is the questions a build of the app older than the numbers
// wrote, which kept no cost of them, nor whether they were answered and
// told, and when the first of them was searched for.
func (d *Data) OpenLost() (lost []Search, since time.Time) {
	for _, s := range d.Searches {
		at, counted := d.OpenCounted(s)
		if !counted || s.Micros > 0 {
			continue
		}
		if len(lost) == 0 || at.Before(since) {
			since = at
		}
		lost = append(lost, *s)
	}
	return lost, since
}

// OpenFound keeps what was found out again of a question of OpenLost. It
// has its cost from then on, so it is found out once.
func (d *Data) OpenFound(key string, answered, told bool) {
	if s := d.Search(key); s != nil && s.Micros == 0 {
		s.Micros, s.Answered, s.Told = openCost, s.Answered || answered, s.Told || told
	}
}

// openDay is what searching the open questions did on one day in Berlin.
// A question answered, and an answer a draft told, counts on the day it
// was searched, so a day's numbers belong together.
type openDay struct {
	day                         string
	searched, answered, drafted int
	micros                      int64
}

// openByDay is the searches for open questions by day, the newest first.
func (d *Data) openByDay() []openDay {
	var out []openDay
	for _, s := range d.Searches {
		at, counted := d.OpenCounted(s)
		if !counted {
			continue
		}
		day := DayOf(at)
		i := slices.IndexFunc(out, func(o openDay) bool { return o.day == day })
		if i < 0 {
			i, out = len(out), append(out, openDay{day: day})
		}
		o := &out[i]
		o.searched++
		o.micros += s.Micros
		if s.Answered {
			o.answered++
		}
		if s.Told {
			o.drafted++
		}
	}
	slices.SortFunc(out, func(a, b openDay) int { return strings.Compare(b.day, a.day) })
	return out
}

// OpenBudget is what the searches may spend in a month of api's budget,
// in millionths of a dollar, and OpenSpent what they spent in the month
// of at.
func (d *Data) OpenBudget(api string) int64 { return d.BudgetOf(api) * OpenPart / 100 }

// OpenSpent is what the searches spent in the month of at.
func (d *Data) OpenSpent(at time.Time) int64 {
	var spent int64
	for _, o := range d.openByDay() {
		if strings.HasPrefix(o.day, MonthOf(at)) {
			spent += o.micros
		}
	}
	return spent
}

// OpenAnswersFew says hardly any of the latest searches were answered,
// so only OpenFew a day go on. It reads whole days, the newest first,
// until they hold openLatest searches, and says no before there are as
// many.
func (d *Data) OpenAnswersFew() bool {
	searched, answered := 0, 0
	for _, o := range d.openByDay() {
		searched, answered = searched+o.searched, answered+o.answered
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
	var today openDay
	if days := d.openByDay(); len(days) > 0 && days[0].day == DayOf(at) {
		today = days[0]
	}
	if d.OpenAnswersFew() && today.searched+going >= OpenFew {
		return OpenFewAnswered
	}
	left := d.OpenBudget(api) - (d.OpenSpent(at) - today.micros)
	if left/int64(daysLeft(at))-today.micros < cost {
		return OpenShareSpent
	}
	return ""
}

// OpenWeek is seven days of the searches added up, From the first of them to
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
	for _, o := range d.openByDay() {
		ago := daysBetween(o.day, DayOf(at))
		if ago < 0 || ago >= OpenDays {
			continue
		}
		w := &out[OpenWeeks-1-ago/7]
		w.Searched, w.Answered, w.Drafted, w.Micros = w.Searched+o.searched, w.Answered+o.answered, w.Drafted+o.drafted, w.Micros+o.micros
	}
	return out
}
