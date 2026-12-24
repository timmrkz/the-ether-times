package store

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// berlin is an hour of a day of December 2026, in Berlin.
func berlin(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, Berlin) }

// The searches for open questions spend at most 30 percent of Exa's
// month, spread over the days left of it: what one day leaves goes to
// the days after it, and no day takes the month.
func TestOpenQuestionsKeepToTheirShareOfTheMonth(t *testing.T) {
	d := &Data{Settings: map[string]SettingValue{ExaBudget: {Value: json.RawMessage(`10`)}}, Spent: map[string]Spend{}}
	const cost, held = 7_000, 10_000
	searchAll := func(at time.Time) (n int) {
		for d.OpenHeld(PaidExa, held, 0, at) == "" {
			d.OpenSearched(cost, at)
			// Answered, so only the money can hold them.
			d.OpenAnswered(at)
			if n++; n > 1000 {
				t.Fatal("nothing holds the searches")
			}
		}
		if why := d.OpenHeld(PaidExa, held, 0, at); why != OpenShareSpent {
			t.Fatalf("held as %q, want today's share", why)
		}
		return n
	}
	// $3 over 31 days is 9.7 cents: 13 searches at 0.7 cents, the last
	// begun with a whole cent left.
	if n := searchAll(berlin(1, 9)); n != 13 {
		t.Errorf("%d searches on the first day, want 13", n)
	}
	if n := searchAll(berlin(1, 23)); n != 0 {
		t.Errorf("%d more in the same evening, want none", n)
	}
	// Nothing is searched for four weeks, so the last two days share what
	// is left, and the month ends within its $3.
	if n := searchAll(berlin(30, 9)); n != 207 {
		t.Errorf("%d searches on the 30th, want half of the $2.91 left", n)
	}
	searchAll(berlin(31, 9))
	if spent := d.OpenSpent(berlin(31, 10)); spent > 3*Micros || spent < 3*Micros-held {
		t.Errorf("the month spent %d, want just under its $3", spent)
	}
	if got := d.OpenSpent(time.Date(2027, 1, 1, 0, 5, 0, 0, Berlin)); got != 0 {
		t.Errorf("January starts with %d spent", got)
	}
}

// A search that runs now counts before its cost is known, so searches at
// once never pass a limit together, and nothing is searched for once the
// whole month is spent, by whatever search.
func TestOpenQuestionsCountTheSearchesUnderWay(t *testing.T) {
	d := &Data{Settings: map[string]SettingValue{ExaBudget: {Value: json.RawMessage(`10`)}}, Spent: map[string]Spend{}}
	at := berlin(1, 9)
	// 9.7 cents a day hold nine searches of a cent.
	if nine, ten := d.OpenHeld(PaidExa, 10_000, 8, at), d.OpenHeld(PaidExa, 10_000, 9, at); nine != "" || ten != OpenShareSpent {
		t.Errorf("a ninth search at once is held as %q and a tenth as %q, want the tenth alone held", nine, ten)
	}
	for range 20 {
		d.OpenSearched(0, berlin(1, 9))
	}
	if second, third := d.OpenHeld(PaidExa, 10_000, 1, berlin(2, 9)), d.OpenHeld(PaidExa, 10_000, 2, berlin(2, 9)); second != "" || third != OpenFewAnswered {
		t.Errorf("with few answered the second try at once is held as %q and the third as %q", second, third)
	}
	d.Spent[PaidExa] = Spend{Month: MonthOf(at), Micros: 10*Micros - 9_999}
	if why := d.OpenHeld(PaidExa, 10_000, 0, at); why != OpenMonthSpent {
		t.Errorf("with the month spent held as %q", why)
	}
}

// Once hardly any of the latest 20 searches were answered, two a day go
// on, and all of them again as soon as enough of the latest are.
func TestOpenQuestionsSlowDownWhenFewAreAnswered(t *testing.T) {
	d := &Data{Settings: map[string]SettingValue{ExaBudget: {Value: json.RawMessage(`10`)}}, Spent: map[string]Spend{}}
	search := func(day, searched, answered int) {
		for range searched {
			d.OpenSearched(7_000, berlin(day, 9))
		}
		for range answered {
			d.OpenAnswered(berlin(day, 9))
		}
	}
	search(1, 10, 0)
	search(2, 9, 0)
	if d.OpenAnswersFew() || d.OpenHeld(PaidExa, 10_000, 0, berlin(2, 10)) != "" {
		t.Error("19 searches unanswered hold the next already, want 20 first")
	}
	search(2, 1, 1)
	if why := d.OpenHeld(PaidExa, 10_000, 0, berlin(2, 10)); why != OpenFewAnswered {
		t.Errorf("one of 20 answered and held as %q, want few answered", why)
	}
	// The next day tries two and no third.
	for i := range 2 {
		if why := d.OpenHeld(PaidExa, 10_000, 0, berlin(3, 9)); why != "" {
			t.Fatalf("try %d of the next day is held as %q", i+1, why)
		}
		search(3, 1, 1)
	}
	if why := d.OpenHeld(PaidExa, 10_000, 0, berlin(3, 10)); why != "" {
		t.Errorf("three of 22 answered and still held as %q", why)
	}
	// Old answers do not carry the latest: the newest days count.
	search(4, 20, 1)
	if why := d.OpenHeld(PaidExa, 10_000, 0, berlin(4, 10)); why != OpenFewAnswered {
		t.Errorf("one of the latest 20 answered and held as %q", why)
	}
}

// Searches shows eight weeks, the last of them the seven days up to
// today, each search, answer and dollar in the week it was searched.
func TestOpenQuestionsAreCountedByWeek(t *testing.T) {
	d := &Data{}
	now := berlin(24, 14)
	// The oldest day kept, 55 days back, then one a week ago, then two
	// edges of this week. Day 56 back is dropped by the next search.
	for _, back := range []int{56, 55, 7, 6, 0} {
		d.OpenSearched(7_000, now.AddDate(0, 0, -back))
	}
	d.OpenAnswered(now.AddDate(0, 0, -7))
	d.OpenAnswered(now)
	d.OpenDrafted(now)
	// A day never searched has nothing to count on.
	d.OpenAnswered(now.AddDate(0, 0, -20))
	if len(d.OpenDays) != 4 {
		t.Errorf("%d days kept, want 4: %+v", len(d.OpenDays), d.OpenDays)
	}
	got := d.OpenByWeek(now)
	if len(got) != OpenWeeks {
		t.Fatalf("%d weeks", len(got))
	}
	empty := func(w OpenWeek) bool { return w.Searched+w.Answered+w.Drafted == 0 && w.Micros == 0 }
	if w := got[0]; w != (OpenWeek{From: "2026-10-30", To: "2026-11-05", Searched: 1, Micros: 7_000}) {
		t.Errorf("the oldest week %+v", w)
	}
	if slices.ContainsFunc(got[1:6], func(w OpenWeek) bool { return !empty(w) }) {
		t.Errorf("weeks with no search %+v", got[1:6])
	}
	if w := got[6]; w != (OpenWeek{From: "2026-12-11", To: "2026-12-17", Searched: 1, Answered: 1, Micros: 7_000}) {
		t.Errorf("last week %+v", w)
	}
	if w := got[7]; w != (OpenWeek{From: "2026-12-18", To: "2026-12-24", Searched: 2, Answered: 1, Drafted: 1, Micros: 14_000}) {
		t.Errorf("this week %+v", w)
	}
}
