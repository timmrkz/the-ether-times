package stories

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// A Span is the days on which something was or will be so, the first and the last as
// midnight UTC. A side that nothing says is zero: "since 3 December" has no last day,
// "by 14 August" no first. Both zero is no day known, never the day of the page: a
// page tells today of what happened last week, as the user said on 30 December 2026.
type Span struct{ From, To time.Time }

// Known says that the span has a day at all.
func (s Span) Known() bool { return !s.From.IsZero() || !s.To.IsZero() }

// Apart says that no day can be in both, so what is told of one is not told of the
// other. Of a side nobody knows it says nothing.
func (s Span) Apart(o Span) bool {
	before := func(a, b Span) bool { return !a.To.IsZero() && !b.From.IsZero() && a.To.Before(b.From) }
	return before(s, o) || before(o, s)
}

// Within narrows s by another time said of the same thing, "on Monday, 28 December".
// Two that share no day are two things, and the first stands.
func (s Span) Within(o Span) Span {
	if s.Apart(o) {
		return s
	}
	if s.From.IsZero() || o.From.After(s.From) {
		s.From = o.From
	}
	if s.To.IsZero() || !o.To.IsZero() && o.To.Before(s.To) {
		s.To = o.To
	}
	return s
}

const (
	countName   = `(\d{1,3}|an?|one|two|three|four|five|six|seven|eight|nine|ten|twelve)`
	weekdayName = `(monday|tuesday|wednesday|thursday|friday|saturday|sunday)`
	daySuffix   = `(?:st|nd|rd|th)?`
	yearAfter   = `(?:,?\s+(20\d\d)\b)?`
)

var (
	timeCounts = strings.Fields("a one two three four five six seven eight nine ten eleven twelve")
	weekdays   = strings.Fields("sunday monday tuesday wednesday thursday friday saturday")
)

// timeSaid is one way of saying when. of reads a match of it, the groups in small
// letters, told on the day told, and ahead says that what it is of is still to come.
type timeSaid struct {
	is *regexp.Regexp
	of func(m []string, told time.Time, ahead bool) Span
}

// timesSaid are those the app reads, the one that says most first: of two that share
// words the first is meant, "14 December 2026" before "December 2026".
var timesSaid = []timeSaid{
	{regexp.MustCompile(`\b(20\d\d)-(\d\d)-(\d\d)(?:T\d|\b)`), func(m []string, _ time.Time, _ bool) Span {
		return dayAlone(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]))
	}},
	{regexp.MustCompile(`(?i)\b(\d{1,2})` + daySuffix + `(?:\s+of)?\s+` + monthName + `\b\.?` + yearAfter), func(m []string, told time.Time, ahead bool) Span {
		return dayOfYear(monthOf(m[2]), atoi(m[1]), 0, atoi(m[3]), told, ahead)
	}},
	{regexp.MustCompile(`(?i)\b` + monthName + `\b\.?\s+(\d{1,2})` + daySuffix + `(?:\s*(?:[-–]|to)\s*(\d{1,2})` + daySuffix + `)?\b` + yearAfter), func(m []string, told time.Time, ahead bool) Span {
		return dayOfYear(monthOf(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), told, ahead)
	}},
	{regexp.MustCompile(`(?i)\b` + monthName + `\b\.?,?\s+(?:of\s+)?(20\d\d)\b`), func(m []string, _ time.Time, _ bool) Span {
		return wholeMonths(atoi(m[2]), monthOf(m[1]), 1)
	}},
	{regexp.MustCompile(`(?i)\b(?:q([1-4])|(first|second|third|fourth)[ -]quarter)(?:\s+(?:of\s+)?(20\d\d))?\b`), func(m []string, told time.Time, ahead bool) Span {
		n := atoi(m[1])
		if n == 0 {
			n = 1 + slices.Index([]string{"first", "second", "third", "fourth"}, m[2])
		}
		return nearestYear(atoi(m[3]), told, ahead, func(year int) Span { return wholeMonths(year, time.Month(3*n-2), 3) })
	}},
	{regexp.MustCompile(`(?i)\b(today|tonight|yesterday|tomorrow)\b`), func(m []string, told time.Time, _ bool) Span {
		return daysFrom(told, map[string]int{"yesterday": -1, "tomorrow": 1}[m[1]], 1)
	}},
	{regexp.MustCompile(`(?i)\b(?:(last|past|next|this)\s+)?` + weekdayName + `\b`), func(m []string, told time.Time, ahead bool) Span {
		back := (int(told.Weekday()) - slices.Index(weekdays, m[2]) + 7) % 7
		if ahead || m[1] == "next" {
			return daysFrom(told, (7-back)%7, 1)
		}
		return daysFrom(told, -back, 1)
	}},
	{regexp.MustCompile(`(?i)\b` + countName + `\s+(day|week|month|year)s?\s+ago\b`), func(m []string, told time.Time, _ bool) Span {
		return agoOf(countOf(m[1]), m[2], told)
	}},
	{regexp.MustCompile(`(?i)\b(?:last|past|previous)\s+(?:` + countName + `\s+)?(hour|day|week|month|year)s?\b`), func(m []string, told time.Time, _ bool) Span {
		n := countOf(m[1])
		switch {
		case told.IsZero():
			return Span{}
		case m[2] == "hour":
			return Span{told.AddDate(0, 0, -max(1, n/24)), told}
		case m[1] != "":
			return Span{agoOf(n, m[2], told).From, told}
		}
		return unitOf(m[2], told, -1)
	}},
	{regexp.MustCompile(`(?i)\b(this|next)\s+(week|month|year)\b`), func(m []string, told time.Time, _ bool) Span {
		return unitOf(m[2], told, map[string]int{"next": 1}[m[1]])
	}},
	// A month alone has its capital, else it may be the verb: "may", "march".
	{regexp.MustCompile(`\b(January|February|March|April|May|June|July|August|September|October|November|December)\b`), func(m []string, told time.Time, ahead bool) Span {
		return nearestYear(0, told, ahead, func(year int) Span { return wholeMonths(year, monthOf(m[1]), 1) })
	}},
	{regexp.MustCompile(`\b(20[0-4]\d)\b`), func(m []string, _ time.Time, _ bool) Span { return wholeMonths(atoi(m[1]), time.January, 12) }},
}

var (
	fromThen = regexp.MustCompile(`(?i)\b(?:since|from|after|starting|beginning)\s+(?:on\s+|in\s+|the\s+|early\s+|late\s+)*$`)
	// upTo ends a time only where one began: a launch moved to March is of March.
	upTo   = regexp.MustCompile(`(?i)\bto\s+$`)
	toThen = regexp.MustCompile(`(?i)\b(?:by|until|till|before|through)\s+(?:the\s+)?(?:end\s+of\s+)?$`)
)

// SpanOf is the days the words of text from the byte from to the byte to name, in a
// text told on the day told, zero where nobody knows that. ahead says that what they
// are said of is still to come, which places a day without its year, and a Friday.
//
// It reads the text and not the words alone: what comes right before a day says if it
// begins or ends a time, and words cut a little short still name the whole day.
func SpanOf(text string, from, to int, told time.Time, ahead bool) Span {
	if !told.IsZero() {
		told = told.UTC().Truncate(24 * time.Hour)
	}
	var out Span
	var had [][]int
	for _, t := range timesSaid {
		for _, at := range t.is.FindAllStringSubmatchIndex(text, -1) {
			if slices.ContainsFunc(had, func(h []int) bool { return at[0] < h[1] && h[0] < at[1] }) {
				continue
			}
			had = append(had, at[:2])
			if at[1] <= from || to <= at[0] {
				continue
			}
			m := make([]string, len(at)/2)
			for i := range m {
				if at[2*i] >= 0 {
					m[i] = strings.ToLower(text[at[2*i]:at[2*i+1]])
				}
			}
			s := t.of(m, told, ahead)
			if !s.Known() {
				continue
			}
			switch before := text[:at[0]]; {
			case fromThen.MatchString(before):
				s.To = time.Time{}
			case toThen.MatchString(before) || upTo.MatchString(before) && !out.From.IsZero() && out.To.IsZero():
				s.From = time.Time{}
			}
			if !out.Known() {
				out = s
			} else {
				out = out.Within(s)
			}
		}
	}
	return out
}

// monthOf is the month name says, in small letters, its first three being enough.
func monthOf(name string) time.Month { return time.Month(strings.Index(months, name[:3])/3 + 1) }

// countOf is the number a text writes as digits or as a word, 1 for none.
func countOf(word string) int {
	if n := atoi(word); n > 0 {
		return n
	}
	return max(1, slices.Index(timeCounts, word))
}

// dayAlone is one day, none where the month has no such day.
func dayAlone(year int, month time.Month, day int) Span {
	on := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if on.Month() != month || on.Day() != day {
		return Span{}
	}
	return Span{on, on}
}

// dayOfYear is a day of a month, or the days to last of it, in the year said or else
// the one nearest to when it was told.
func dayOfYear(month time.Month, day, last, year int, told time.Time, ahead bool) Span {
	return nearestYear(year, told, ahead, func(year int) Span {
		s := dayAlone(year, month, day)
		if end := dayAlone(year, month, last); last > day && s.Known() && end.Known() {
			s.To = end.To
		}
		return s
	})
}

// nearestYear is of in the year said, or where none is, in the one that puts it nearest
// to when it was told: the last one for what is done, the next for what is to come.
// Without either, nobody can say the year.
func nearestYear(year int, told time.Time, ahead bool, of func(year int) Span) Span {
	switch {
	case year > 0:
		return of(year)
	case told.IsZero():
		return Span{}
	}
	s := of(told.Year())
	switch {
	case ahead && s.Known() && s.To.Before(told):
		return of(told.Year() + 1)
	// A page a day ahead of us is still of today.
	case !ahead && s.From.After(told.AddDate(0, 0, 1)):
		return of(told.Year() - 1)
	}
	return s
}

// wholeMonths is n whole months from the first of one.
func wholeMonths(year int, month time.Month, n int) Span {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return Span{first, first.AddDate(0, n, -1)}
}

// daysFrom is n days from the day off days after told.
func daysFrom(told time.Time, off, n int) Span {
	if told.IsZero() {
		return Span{}
	}
	first := told.AddDate(0, 0, off)
	return Span{first, first.AddDate(0, 0, n-1)}
}

// unitOf is the week, month or year off ones after that of told, a week from Monday.
func unitOf(unit string, told time.Time, off int) Span {
	switch {
	case told.IsZero():
		return Span{}
	case unit == "year":
		return wholeMonths(told.Year()+off, time.January, 12)
	case unit == "month":
		return wholeMonths(told.Year(), told.Month()+time.Month(off), 1)
	case unit == "week":
		return daysFrom(told, 7*off-(int(told.Weekday())+6)%7, 7)
	}
	return daysFrom(told, off, 1)
}

// agoOf is the day, or the whole month or year, n units before told.
func agoOf(n int, unit string, told time.Time) Span {
	switch {
	case told.IsZero():
		return Span{}
	case unit == "day":
		return daysFrom(told, -n, 1)
	case unit == "week":
		return daysFrom(told, -7*n, 1)
	}
	return unitOf(unit, told, -n)
}
