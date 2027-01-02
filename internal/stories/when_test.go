package stories

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/grammar"
)

// TestTimesIn: a page of Wednesday 30 December 2026 says when something was or will be.
func TestTimesIn(t *testing.T) {
	told := time.Date(2026, 12, 30, 15, 4, 0, 0, time.UTC)
	for _, c := range []struct {
		text, words string
		is          grammar.Time
		want        string
	}{
		{"It launched on 14 December 2026.", "", grammar.Done, "2026-12-14 2026-12-14"},
		{"It launched on Dec. 3.", "", grammar.Done, "2026-12-03 2026-12-03"},
		{"It launched on March 5.", "", grammar.Done, "2026-03-05 2026-03-05"},
		{"It launches on March 5.", "", grammar.Coming, "2027-03-05 2027-03-05"},
		{"It activates on January 26, 2027.", "26", grammar.Coming, "2027-01-26 2027-01-26"},
		{"The data is of 2026-12-24T09:00.", "", grammar.Done, "2026-12-24 2026-12-24"},
		{"Volume of December 14-20 doubled.", "", grammar.Done, "2026-12-14 2026-12-20"},
		{"It paused withdrawals yesterday.", "", grammar.Done, "2026-12-29 2026-12-29"},
		{"It paused withdrawals on Monday.", "", grammar.Done, "2026-12-28 2026-12-28"},
		{"The vote closes on Monday.", "", grammar.Coming, "2027-01-04 2027-01-04"},
		{"It paused on Monday, 21 December.", "", grammar.Done, "2026-12-21 2026-12-21"},
		{"It was drained two weeks ago.", "", grammar.Done, "2026-12-16 2026-12-16"},
		{"It took in $3 million in the past 30 days.", "", grammar.Done, "2026-11-30 2026-12-30"},
		{"It took in $3 million last week.", "", grammar.Done, "2026-12-21 2026-12-27"},
		{"It took in $3 million in November.", "", grammar.Done, "2026-11-01 2026-11-30"},
		{"It reported for the third quarter of 2026.", "", grammar.Done, "2026-07-01 2026-09-30"},
		{"It ships in Q1.", "", grammar.Coming, "2027-01-01 2027-03-31"},
		{"It was founded in 2019.", "", grammar.Done, "2019-01-01 2019-12-31"},
		{"It has been live since 3 December.", "", grammar.Done, "2026-12-03 -"},
		{"The CFTC has to answer by August 14, 2027.", "", grammar.Coming, "- 2027-08-14"},
		{"From January to March it lost users.", "", grammar.Done, "2026-01-01 2026-03-31"},
		{"It launched on December 3, after a hack on November 5.", "November 5", grammar.Done, "2026-11-05 2026-11-05"},
		{"The launch moved to March 5.", "", grammar.Coming, "2027-03-05 2027-03-05"},
		{"The deadline is January 8.", "", grammar.Now, "2027-01-08 2027-01-08"},
		{"It lost funds from Oct. 30 to Nov. 30.", "Nov. 30", grammar.Done, "2026-10-30 2026-11-30"},
		{"It lost funds between 5 December and 21 December 2026.", "", grammar.Done, "2026-12-05 2026-12-21"},
		// Two days joined have their end after a "from" too, the month on either side, issue 758.
		{"The vote runs December 7 to 10, 2026.", "", grammar.Coming, "2026-12-07 2026-12-10"},
		{"The vote runs from December 7 to December 10, 2026.", "", grammar.Coming, "2026-12-07 2026-12-10"},
		{"The proposal goes to a vote from December 7 to 10, 2026.", "", grammar.Coming, "2026-12-07 2026-12-10"},
		{"Voting was open from 7 to 10 December 2026.", "", grammar.Done, "2026-12-07 2026-12-10"},
		{"Voting was open from Dec. 7 through 10.", "", grammar.Done, "2026-12-07 2026-12-10"},
		{"Voting was open from the 7th to the 10th of December.", "", grammar.Done, "2026-12-07 2026-12-10"},
		{"It lost funds between December 7 and 10, 2025.", "", grammar.Done, "2025-12-07 2025-12-10"},
		{"It lost funds between 7 and 10 December 2025.", "", grammar.Done, "2025-12-07 2025-12-10"},
		{"Volume of 14-20 December doubled.", "", grammar.Done, "2026-12-14 2026-12-20"},
		{"The vote runs from December 28 to 3 January.", "", grammar.Coming, "2026-12-28 2027-01-03"},
		{"The vote runs from 28 to 3 January.", "", grammar.Coming, "2026-12-28 2027-01-03"},
		{"It has been live since December 7, 2026.", "", grammar.Done, "2026-12-07 -"},
		{"It has been live since 2026-12-07.", "", grammar.Done, "2026-12-07 -"},
		// A year after the second day is that of both, and of both months.
		{"It lost funds from December 7 to December 10, 2025.", "", grammar.Done, "2025-12-07 2025-12-10"},
		{"It lost users from November to January 2025.", "", grammar.Done, "2024-11-01 2025-01-31"},
		{"It grew from last year to March 2026.", "", grammar.Done, "2025-01-01 2026-03-31"},
		{"It lost users from December 2024 to March 2026.", "", grammar.Done, "2024-12-01 2026-03-31"},
		{"Tokens unlock from January to 2030.", "", grammar.Done, "2026-01-01 2030-12-31"},
		// A "since" has no end, a time of day and money are no day, and a second day
		// before the first is none.
		{"It has been live since December 7-10.", "", grammar.Done, "2026-12-07 -"},
		{"The pool was open between Dec. 16 and 09:30 UTC.", "", grammar.Done, "2026-12-16 -"},
		{"The pool was open between December 7 and 10:30 UTC.", "", grammar.Done, "2026-12-07 -"},
		{"The pool was open from December 7 to 10 a.m. daily.", "", grammar.Done, "2026-12-07 -"},
		{"Fees rose from $2.3 to 14 December.", "", grammar.Done, "2026-12-14 2026-12-14"},
		{"It paused between December 16 and 9 pools.", "", grammar.Done, "2026-12-16 -"},
		{"It paused on December 7 and 10 pools closed.", "", grammar.Done, "2026-12-07 2026-12-07"},
		{"Issue 12 – 14 December 2026", "", grammar.Done, "2026-12-14 2026-12-14"},
		{"Fees fell from 90 to 14 December lows.", "", grammar.Done, "2026-12-14 2026-12-14"},
		{"It may pause, and users march on.", "", grammar.Done, "- -"},
		{"It launched on February 31, 2026.", "31", grammar.Done, "- -"},
	} {
		at, end := 0, len(c.text)
		if c.words != "" {
			at = strings.Index(c.text, c.words)
			end = at + len(c.words)
		}
		times := slices.DeleteFunc(TimesIn(c.text, told, c.is), func(t Time) bool { return !t.Meets(at, end) })
		if got := spanText(SpanOf(times)); got != c.want {
			t.Errorf("%q, %q: %s, want %s", c.text, c.words, got, c.want)
		}
	}
	if got := TimesIn("It paused yesterday, on Monday and on Dec. 3.", time.Time{}, grammar.Done); len(got) > 0 {
		t.Errorf("a page of no known day says %+v, want no day", got)
	}
}

func spanText(s Span) string {
	day := func(at time.Time) string {
		if at.IsZero() {
			return "-"
		}
		return at.Format("2006-01-02")
	}
	return day(s.From) + " " + day(s.To)
}

// TestApart: a day apart is another time, and a side nobody knows says nothing.
func TestApart(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name string
		a, b Span
		want bool
	}{
		{"two days", Span{d(3), d(3)}, Span{d(4), d(4)}, true},
		{"a day of the week", Span{d(3), d(3)}, Span{d(1), d(7)}, false},
		{"since and before", Span{From: d(10)}, Span{To: d(9)}, true},
		{"nothing known", Span{}, Span{d(3), d(3)}, false},
	} {
		if c.a.Apart(c.b) != c.want || c.b.Apart(c.a) != c.want {
			t.Errorf("%s: apart is %v, want %v either way round", c.name, !c.want, c.want)
		}
	}
}
