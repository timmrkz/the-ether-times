package stories

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/grammar"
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

// within is the days in both s and o, which share one.
func (s Span) within(o Span) Span {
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
// letters, told on the day told.
type timeSaid struct {
	is *regexp.Regexp
	of func(m []string, told time.Time, is grammar.Time) Span
}

// ofMonth says that it is read only where a text names a month, which most do not.
func (t timeSaid) ofMonth() bool { return strings.Contains(t.is.String(), monthName) }

// timesSaid are those the app reads, the one that says most first: of two that share
// words the first is meant, "14 December 2026" before "December 2026".
var timesSaid = []timeSaid{
	{regexp.MustCompile(`\b(20\d\d)-(\d\d)-(\d\d)(?:T\d|\b)`), func(m []string, _ time.Time, _ grammar.Time) Span {
		return dayAlone(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]))
	}},
	// "7 to 10 December", and "December 28 to 3 January". Two days with an "and" are
	// joined only by a "between", and a dash with a space may part an issue's number
	// from its day.
	{regexp.MustCompile(`(?i)\b(?:between\s+(?:` + monthName + `\b\.?\s+)?(?:the\s+)?([12]?\d|3[01])` + daySuffix + `\s+and\s+|(?:` + monthName + `\b\.?\s+)?([12]?\d|3[01])` + daySuffix + `(?:\s+(?:to|through)\s+|[-–]))(?:the\s+)?(\d{1,2})` + daySuffix + `(?:\s+of)?\s+` + monthName + `\b\.?` + yearAfter), func(m []string, told time.Time, is grammar.Time) Span {
		month := monthOf(m[6])
		end := dayOfYear(month, atoi(m[5]), 0, atoi(m[7]), told, is)
		if first := cmp.Or(m[1], m[3]); first != "" {
			month = monthOf(first)
		}
		return end.since(month, atoi(cmp.Or(m[2], m[4])))
	}},
	{regexp.MustCompile(`(?i)\b(\d{1,2})` + daySuffix + `(?:\s+of)?\s+` + monthName + `\b\.?` + yearAfter), func(m []string, told time.Time, is grammar.Time) Span {
		return dayOfYear(monthOf(m[2]), atoi(m[1]), 0, atoi(m[3]), told, is)
	}},
	{regexp.MustCompile(`(?i)\bbetween\s+` + monthName + `\b\.?\s+(\d{1,2})` + daySuffix + `\s+and\s+(?:the\s+)?(\d{1,2})` + daySuffix + `\b` + yearAfter), monthFirst},
	{regexp.MustCompile(`(?i)\b` + monthName + `\b\.?\s+(\d{1,2})` + daySuffix + `(?:\s*(?:[-–]|to|through)\s*(?:the\s+)?(\d{1,2})` + daySuffix + `)?\b` + yearAfter), monthFirst},
	{regexp.MustCompile(`(?i)\b` + monthName + `\b\.?,?\s+(?:of\s+)?(20\d\d)\b`), func(m []string, _ time.Time, _ grammar.Time) Span {
		return wholeMonths(atoi(m[2]), monthOf(m[1]), 1)
	}},
	{regexp.MustCompile(`(?i)\b(?:q([1-4])|(first|second|third|fourth)[ -]quarter)(?:\s+(?:of\s+)?(20\d\d))?\b`), func(m []string, told time.Time, is grammar.Time) Span {
		n := atoi(m[1])
		if n == 0 {
			n = 1 + slices.Index([]string{"first", "second", "third", "fourth"}, m[2])
		}
		return nearestYear(atoi(m[3]), told, is, func(year int) Span { return wholeMonths(year, time.Month(3*n-2), 3) })
	}},
	{regexp.MustCompile(`(?i)\b(today|tonight|yesterday|tomorrow)\b`), func(m []string, told time.Time, _ grammar.Time) Span {
		return daysFrom(told, map[string]int{"yesterday": -1, "tomorrow": 1}[m[1]], 1)
	}},
	{regexp.MustCompile(`(?i)\b(?:(last|past|next|this)\s+)?` + weekdayName + `\b`), func(m []string, told time.Time, is grammar.Time) Span {
		back := (int(told.Weekday()) - slices.Index(weekdays, m[2]) + 7) % 7
		if is == grammar.Coming || m[1] == "next" {
			return daysFrom(told, (7-back)%7, 1)
		}
		return daysFrom(told, -back, 1)
	}},
	{regexp.MustCompile(`(?i)\b` + countName + `\s+(day|week|month|year)s?\s+ago\b`), func(m []string, told time.Time, _ grammar.Time) Span {
		return agoOf(countOf(m[1]), m[2], told)
	}},
	{regexp.MustCompile(`(?i)\b(?:last|past|previous)\s+(?:` + countName + `\s+)?(hour|day|week|month|year)s?\b`), func(m []string, told time.Time, _ grammar.Time) Span {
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
	{regexp.MustCompile(`(?i)\b(this|next)\s+(week|month|year)\b`), func(m []string, told time.Time, _ grammar.Time) Span {
		return unitOf(m[2], told, map[string]int{"next": 1}[m[1]])
	}},
	// A month alone has its capital, else it may be the verb: "may", "march".
	{regexp.MustCompile(`\b(January|February|March|April|May|June|July|August|September|October|November|December)\b`), func(m []string, told time.Time, is grammar.Time) Span {
		return nearestYear(0, told, is, func(year int) Span { return wholeMonths(year, monthOf(m[1]), 1) })
	}},
	{regexp.MustCompile(`\b(20[0-4]\d)\b`), func(m []string, _ time.Time, _ grammar.Time) Span { return wholeMonths(atoi(m[1]), time.January, 12) }},
}

var (
	fromThen = regexp.MustCompile(`(?i)\b(?:since|(from|between)|after|starting|beginning)\s+(?:on\s+|in\s+|the\s+|early\s+|late\s+)*$`)
	// upTo joins the end of a time to where it began, "from Oct. 30 to Nov. 30". Alone it
	// ends none: a launch moved to March is of March.
	upTo   = regexp.MustCompile(`(?i)^\s*(?:to|through|until|till|and|[-–])\s+$`)
	toThen = regexp.MustCompile(`(?i)\b(?:by|until|till|before|through|ahead\s+of)\s+(?:the\s+)?(?:end\s+of\s+)?$`)
	// twoDays is a time of two joined days, which a "from" or a "between" leaves its end.
	twoDays = regexp.MustCompile(`(?i)\d` + daySuffix + `(?:\s+(?:to|through|and)\s+|\s*[-–]\s*)(?:the\s+)?\d`)
	// clockOr is a number that is no day of a month: a time of day, or money.
	clockOr   = regexp.MustCompile(`(?i)\b\d{1,2}:\d\d|(?:\b(?:and|to|through)\s+|[-–]\s*)\d{1,2}\s*[ap]\.?m\b|[$€£]\d[\d.,]*`)
	yearSaid  = regexp.MustCompile(`\b20\d\d\b`)
	monthSaid = regexp.MustCompile(`(?i)\b` + monthName + `\b`)
)

// A Time is a time a text names, from the byte At to the byte End.
type Time struct {
	Span
	At, End int
	// rank is its place in timesSaid: a day written out says more than a Monday.
	rank int
}

// TimesIn is every time text names, in its order, in a text told on the day told, zero
// where nobody knows that. is says whether what it is said of is done or still to come,
// which places a day without its year, and a Friday. Of neither, "the deadline is
// January 8", the nearest is meant. From one day to another is one time.
func TimesIn(text string, told time.Time, is grammar.Time) []Time {
	if !told.IsZero() {
		told = told.UTC().Truncate(24 * time.Hour)
	}
	var said []Time
	months := monthSaid.MatchString(text)
	if months {
		text = clockOr.ReplaceAllStringFunc(text, func(no string) string {
			return strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return 'x'
				}
				return r
			}, no)
		})
	}
	for rank, t := range timesSaid {
		if !months && t.ofMonth() {
			continue
		}
		for _, at := range t.is.FindAllStringSubmatchIndex(text, -1) {
			if slices.ContainsFunc(said, func(h Time) bool { return h.Meets(at[0], at[1]) }) {
				continue
			}
			m := make([]string, len(at)/2)
			for i := range m {
				if at[2*i] >= 0 {
					m[i] = strings.ToLower(text[at[2*i]:at[2*i+1]])
				}
			}
			// The word before two days says how they are read, as any word before a time.
			if strings.HasPrefix(strings.ToLower(text[at[0]:at[1]]), "between") {
				at[0] += len("between ")
			}
			said = append(said, Time{t.of(m, told, is), at[0], at[1], rank})
		}
	}
	slices.SortFunc(said, func(a, b Time) int { return cmp.Compare(a.At, b.At) })
	var out []Time
	for _, s := range said {
		if !s.Known() {
			continue
		}
		before := text[:s.At]
		if n := len(out); n > 0 && upTo.MatchString(text[out[n-1].End:s.At]) && out[n-1].To.IsZero() {
			from, began := out[n-1].From, text[out[n-1].At:out[n-1].End]
			if monthSaid.MatchString(began) && !yearSaid.MatchString(began) && monthSaid.MatchString(text[s.At:s.End]) && yearSaid.MatchString(text[s.At:s.End]) {
				from = s.since(from.Month(), from.Day()).From
			}
			if !s.To.Before(from) {
				out[n-1].From, out[n-1].To, out[n-1].End = from, s.To, s.End
				continue
			}
		}
		then := fromThen.FindStringSubmatch(before)
		switch {
		case then != nil && then[1] != "" && !s.From.Equal(s.To) && twoDays.MatchString(text[s.At:s.End]):
		case then != nil:
			s.To = time.Time{}
		case toThen.MatchString(before):
			s.From = time.Time{}
		}
		out = append(out, s)
	}
	return out
}

// Meets says that t shares a byte with the words from the byte from to the byte to, and
// so names them whole where they were cut a little short.
func (t Time) Meets(from, to int) bool { return t.At < to && from < t.End }

// SpanOf is the days that times, all said of one thing, leave: "on Monday, 28 December"
// is that day. Of two that share no day the one written out more stands.
func SpanOf(times []Time) Span {
	var out Time
	for _, t := range times {
		switch {
		case !out.Known(), out.Apart(t.Span) && t.rank < out.rank:
			out = t
		case !out.Apart(t.Span):
			out.Span = out.within(t.Span)
		}
	}
	return out.Span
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
func dayOfYear(month time.Month, day, last, year int, told time.Time, is grammar.Time) Span {
	return nearestYear(year, told, is, func(year int) Span {
		s := dayAlone(year, month, day)
		if end := dayAlone(year, month, last); last > day && s.Known() && end.Known() {
			s.To = end.To
		}
		return s
	})
}

// monthFirst reads "December 7" and "December 7 to 10".
func monthFirst(m []string, told time.Time, is grammar.Time) Span {
	return dayOfYear(monthOf(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), told, is)
}

// since is s from the last such day of month before its end, or s where month has none:
// "28 to 3 January" began in December.
func (s Span) since(month time.Month, day int) Span {
	if !s.Known() {
		return s
	}
	on := time.Date(s.To.Year(), month, day, 0, 0, 0, 0, time.UTC)
	switch {
	case !on.After(s.To):
	case month == s.To.Month():
		on = time.Date(s.To.Year(), month-1, day, 0, 0, 0, 0, time.UTC)
	default:
		on = time.Date(s.To.Year()-1, month, day, 0, 0, 0, 0, time.UTC)
	}
	if on.Day() != day {
		return s
	}
	return Span{on, s.To}
}

// nearestYear is of in the year said, or where none is, in the one that puts it nearest
// to when it was told: the last one for what is done, the next for what is to come.
// Without either, nobody can say the year.
func nearestYear(year int, told time.Time, is grammar.Time, of func(year int) Span) Span {
	const half = 183 * 24 * time.Hour
	switch {
	case year > 0:
		return of(year)
	case told.IsZero():
		return Span{}
	}
	s := of(told.Year())
	if !s.Known() {
		return s
	}
	switch gone, off := told.Sub(s.To), s.From.Sub(told); {
	case is == grammar.Coming && gone > 0, is != grammar.Done && gone > half:
		return of(told.Year() + 1)
	// A page a few days older than its last word is still of now.
	case is == grammar.Done && off > 7*24*time.Hour, off > half:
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
