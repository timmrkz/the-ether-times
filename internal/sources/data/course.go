package data

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// A finding compares two weeks, or two days a week apart, and says
// nothing of what lies between. ZKsync Era's 78 % more active addresses
// in the week to 20 December 2026 were one day, the 18th, with 10,212
// against 2,282 on a usual one, and Titan Builder's 236 % more fees one
// block of that same day. Told as growth, both were wrong in all but the
// number, and nobody could look up why: of the 62 moves of the 18 to 24
// December whose days could be read, 21 were one day, 11 a step and 10 a
// return to usual. So the course says which it was, in numbers alone,
// and the day it broke says which news to read, see research.Run. It
// never says why.

// The shapes of a course. The days of a flow, a number counted anew each
// day, are held against the usual day, and those of a level, like value
// secured, against the day before.
const (
	// CourseDay is one day that made most of the change, and CourseBefore
	// one such day that the week before counts.
	CourseDay    = "one_day"
	CourseBefore = "one_day_before"
	// CourseStep is a change from one day on, which stayed.
	CourseStep = "step"
	// CourseBack is a return to usual from a time that was not.
	CourseBack = "back"
	// CourseSpread is a change no one day made.
	CourseSpread = "spread"
)

// The usual day of a flow is the middle one of usualDays, those before
// its last week. A day is much of a change from dayMuch of it on. One day
// made a change when it is dayShare of it or more
// and dayAlone times any other, and a change is a return to usual when
// the time before was off the usual by backShare of it. A step has held
// for stepLeast to stepMost days, each past all of the stepBefore days
// before the first.
const (
	usualDays  = 28
	dayShare   = 0.5
	dayMuch    = 1. / 3
	dayAlone   = 2
	backShare  = 0.6
	stepLeast  = 3
	stepMost   = 14
	stepBefore = 14
	monthDays  = 30
)

// Course is how the number of a finding moved, day by day: its shape,
// what it says of it, in whole sentences with the numbers and days, and
// the day it broke, zero when no one day did. Its zero value is a number
// whose days could not be read.
type Course struct {
	Shape, Text string
	Day         time.Time
	// up says the number broke upwards on Day.
	up bool
	// end is the last day of a flow's move, and change how far Day was off
	// the same day a week before, 0.5 for half as much again, where one day
	// made the move: what senders holds a chain's blocks against.
	end    time.Time
	change float64
}

// siteAt is the site on that host, with no www, nil for one the reader does not know.
func siteAt(host string) *site {
	i := slices.IndexFunc(sites, func(s site) bool {
		return strings.TrimPrefix(strings.TrimPrefix(s.Address, "https://"), "www.") == host
	})
	if i < 0 {
		return nil
	}
	return &sites[i]
}

// placeSubject is what a finding's place may be about for its chart to
// be asked again: a key, a slug or a name as every index gives them, and
// nothing for a place that is the only one of its kind.
var placeSubject = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+()_ -]{0,79}$`)

// courseOf is the course of the change m of a place of that kind on
// that host. A level's days are the finding's own series. A flow's
// series is of weeks, so its chart is asked for the days, one call. A
// list, and the base fee, whose hours say more, see spikeBreakdown, have
// none. The answer is untrusted, read by the parser every Collect reads
// it with.
func courseOf(fetch func(address string) ([]byte, error), host, kind, subject string, m asked) Course {
	s := siteAt(host)
	if s == nil || subject != "" && !placeSubject.MatchString(subject) {
		return Course{}
	}
	k, ok := s.kinds[kind]
	if !ok || !k.chart() || kind == "base_fee" {
		return Course{}
	}
	if k.flow == "" {
		if m.series == nil || m.series.Step > 0 {
			return Course{}
		}
		at, ok := endOf(*m.series, m, false)
		if !ok {
			return Course{}
		}
		return levelCourse(*m.series, at, m.days, counter{})
	}
	if k.with != nil {
		return Course{}
	}
	body, err := fetch(k.address(subject))
	if err != nil {
		return Course{}
	}
	points, err := k.parse(body)
	if err != nil {
		return Course{}
	}
	return courseOfDays(Daily(points, k.unit), m)
}

// courseOfDays is courseOf for a flow whose days are read.
func courseOfDays(flow store.Series, m asked) Course {
	at, ok := endOf(flow, m, true)
	if !ok {
		return Course{}
	}
	c := flowCourse(flow, at, m.days, counter{})
	c.end = at
	if v, ok := lastDays(flow, c.Day, week+1); ok && c.Shape == CourseDay && v[0] > 0 {
		c.change = v[week]/v[0] - 1
	}
	return c
}

// changeTold is how much a finding's title says its number moved, " up
// 1,235 % in a week".
var changeTold = regexp.MustCompile(` (up|down) ([0-9][0-9,]*) %`)

// endOf is the day the move m ended on by s, a flow's days
// or a level's: the finding's own day, or the one before, where a list
// counts the days that were over when it was read. False when neither
// gives the change the title tells, since the dashboard has put its days
// right since, or counts something else: Titan Builder's fees rose 236 %
// in the week to 19 December 2026 and 311 % in the one to the 20th, the
// day it was read. A title that tells no change is taken at its day.
func endOf(s store.Series, m asked, flow bool) (time.Time, bool) {
	if !m.told {
		return m.at, true
	}
	for back := range 2 {
		at := m.at.AddDate(0, 0, -back)
		over := 1
		if flow {
			over = week
		}
		v, ok := lastDays(s, at, m.days+over)
		if !ok {
			continue
		}
		// The title rounds the change, and its numbers may be rounded.
		now, before := total(v[len(v)-over:]), total(v[:over])
		if before > 0 && math.Abs(100*(now/before-1-m.share)) <= 1 {
			return at, true
		}
	}
	return time.Time{}, false
}

// lastDays is the last n values of s to the day at, and false when it
// does not hold them all.
func lastDays(s store.Series, at time.Time, n int) ([]float64, bool) {
	end := int(day(at).Sub(day(s.First))/(24*time.Hour)) + 1
	if s.First.IsZero() || end < n || end > len(s.Values) {
		return nil, false
	}
	return s.Values[end-n : end], true
}

// longDay is the day n days before the day at, as the course writes it.
func longDay(at time.Time, n int) string {
	return day(at).AddDate(0, 0, -n).Format("2 January 2006")
}

// ways are the words for a change up or down.
func ways(up bool) (move, higher, far string) {
	if up {
		return "rise", "higher", "over"
	}
	return "fall", "lower", "under"
}

// flowCourse is the course of a flow whose days are s, between its week
// to the day at and the one days before. kept keeps the numbers it tells apart,
// each of one day.
func flowCourse(s store.Series, at time.Time, days int, kept counter) Course {
	if days != week && days != monthDays {
		return Course{}
	}
	v, ok := lastDays(s, at, days+week+usualDays)
	if !ok {
		return Course{}
	}
	n := len(v)
	now, before := v[n-week:], v[n-week-days:n-days]
	usual := usualOf(v[n-week-usualDays : n-week])
	change := total(now) - total(before)
	if change == 0 || total(before) <= 0 {
		return Course{}
	}
	// on is what a day had, back days before at, and mean what the days to it had a
	// day.
	on := func(x float64, back int) string { return kept.on(amount(x, s.Unit), day(at).AddDate(0, 0, -back), 0) }
	mean := func(x float64, back int) string {
		return kept.as(aDayOnTheMean).on(amount(x, s.Unit), day(at).AddDate(0, 0, -back), 0)
	}
	up := change > 0
	move, higher, _ := ways(up)
	// over is how far each day of a week was off the usual one the way
	// the number moved, or the other way.
	over := func(days []float64, up bool) []float64 {
		out := make([]float64, len(days))
		for i, x := range days {
			if out[i] = x - usual; !up {
				out[i] = usual - x
			}
		}
		return out
	}
	without := func(now, before float64) string {
		if before <= 0 {
			return ""
		}
		c := now/before - 1
		switch {
		case math.Abs(c) < 0.005:
			return " With a usual day in its place there would be no change."
		case c > 0:
			return " With a usual day in its place it would be a rise of " + percent(c) + "."
		}
		return " With a usual day in its place it would be a fall of " + percent(-c) + "."
	}
	if i, ok := alone(over(now, up), math.Abs(change)); ok {
		return Course{Shape: CourseDay, Day: day(at).AddDate(0, 0, i-week+1), up: up, Text: fmt.Sprintf(
			"One day made most of this %s: %s, with %s, against %s on a usual day of the four weeks before.%s",
			move, longDay(at, week-1-i), on(now[i], week-1-i), kept.as(onAUsualDay).on(amount(usual, s.Unit), at, 0), without(total(now)-now[i]+usual, total(before)))}
	}
	if i, ok := alone(over(before, !up), math.Abs(change)); ok {
		back := days + week - 1 - i
		return Course{Shape: CourseBefore, Day: day(at).AddDate(0, 0, -back), up: !up, Text: fmt.Sprintf(
			"This %s comes from one earlier day: %s, with %s, against %s on a usual day, which the week it is compared with counts.%s",
			move, longDay(at, back), on(before[i], back), kept.as(onAUsualDay).on(amount(usual, s.Unit), at, 0), without(total(now), total(before)-before[i]+usual))}
	}
	if k, ok := stepAt(v, up); ok {
		return Course{Shape: CourseStep, Day: day(at).AddDate(0, 0, 1-k), up: up, Text: fmt.Sprintf(
			"This %s came at once and stayed: every day since %s was %s than any of the %d days before it, %s a day on average against %s.",
			move, longDay(at, k-1), higher, stepBefore, mean(total(v[n-k:])/float64(k), 0), mean(total(v[n-k-stepBefore:n-k])/stepBefore, k))}
	}
	if total(over(before, !up)) >= backShare*math.Abs(change) {
		_, _, far := ways(!up)
		return Course{Shape: CourseBack, Text: fmt.Sprintf(
			"This %s is a return to usual: the week it is compared with stood far %s it, %s a day on average against %s on a usual day, and the last week had %s a day.",
			move, far, mean(total(before)/week, days), kept.as(onAUsualDay).on(amount(usual, s.Unit), at, 0), mean(total(now)/week, 0))}
	}
	text := fmt.Sprintf("No one day made this %s: it is spread over the days.", move)
	// The largest day is named where it was much of the change and at
	// least twice a usual day or half of it: ZKsync Era's
	// 78 % in the week to 23 December 2026 was half of it one day, the 18th,
	// and "spread over the days" told nobody to look there.
	off := over(now, up)
	if i := slices.Index(off, slices.Max(off)); off[i] >= dayMuch*math.Abs(change) && (now[i] >= 2*usual || now[i] <= usual/2) {
		end := "highest"
		if !up {
			end = "lowest"
		}
		text = fmt.Sprintf("No one day made all of this %s. The %s day was %s, with %s, against %s on a usual day of the four weeks before.",
			move, end, longDay(at, week-1-i), on(now[i], week-1-i), kept.as(onAUsualDay).on(amount(usual, s.Unit), at, 0))
	}
	return Course{Shape: CourseSpread, Text: text}
}

// levelCourse is the course of a level whose days are s, between the day
// at and the one days before, see flowCourse for kept.
func levelCourse(s store.Series, at time.Time, days int, kept counter) Course {
	if days == 1 {
		// The finding itself says what the day did.
		v, ok := lastDays(s, at, 2)
		if !ok {
			return Course{}
		}
		return Course{Shape: CourseDay, Day: day(at), up: v[1] > v[0]}
	}
	if days != week && days != monthDays {
		return Course{}
	}
	v, ok := lastDays(s, at, days+1+usualDays)
	if !ok {
		return Course{}
	}
	n := len(v)
	from := n - 1 - days
	change := v[n-1] - v[from]
	if change == 0 || v[from] <= 0 {
		return Course{}
	}
	up := change > 0
	move, _, _ := ways(up)
	// steps is what each day from i to j added the way of up.
	steps := func(i, j int, up bool) []float64 {
		var out []float64
		for ; i <= j; i++ {
			d := v[i] - v[i-1]
			if !up {
				d = -d
			}
			out = append(out, d)
		}
		return out
	}
	on := func(x float64, back int) string { return kept.on(amount(x, s.Unit), day(at).AddDate(0, 0, -back), 0) }
	usual := usualOf(v[:from])
	if off := v[from] - usual; math.Abs(off) >= backShare*math.Abs(change) && (off > 0) != up {
		_, _, far := ways(!up)
		c := Course{Shape: CourseBack, Text: fmt.Sprintf(
			"This %s is a return to usual: on %s, the day it is compared with, it stood at %s, far %s the %s of a usual day of the four weeks before.",
			move, longDay(at, days), on(v[from], days), far, kept.as(onAUsualDay).on(amount(usual, s.Unit), at, 0))}
		// The day it left the usual, when it did in one.
		if i, ok := alone(steps(from-week+1, from, !up), math.Abs(off)); ok {
			back := days + week - 1 - i
			c.Day, c.up = day(at).AddDate(0, 0, -back), !up
			c.Text += fmt.Sprintf(" It got there in one day, %s, from %s.", longDay(at, back), on(v[n-2-back], back+1))
		}
		return c
	}
	if i, ok := alone(steps(from+1, n-1, up), math.Abs(change)); ok {
		back := days - 1 - i
		return Course{Shape: CourseDay, Day: day(at).AddDate(0, 0, -back), up: up, Text: fmt.Sprintf(
			"One day made most of this %s: %s, from %s the day before to %s.",
			move, longDay(at, back), on(v[n-2-back], back+1), on(v[n-1-back], back))}
	}
	return Course{Shape: CourseSpread, Text: fmt.Sprintf("No one day made this %s: it is spread over the days.", move)}
}

// alone is the one of over that is dayShare of change or more and
// dayAlone times any other, and whether there is one.
func alone(over []float64, change float64) (int, bool) {
	most := 0
	for i, x := range over {
		if x > over[most] {
			most = i
		}
	}
	for i, x := range over {
		if i != most && x*dayAlone > over[most] {
			return 0, false
		}
	}
	return most, over[most] >= dayShare*change
}

// stepAt is how many days ago, counting the last, a number stepped up
// or down and stayed, see stepBefore, and whether it did.
func stepAt(v []float64, up bool) (int, bool) {
	for k := stepLeast; k <= stepMost && k+stepBefore <= len(v); k++ {
		since, before := v[len(v)-k:], v[len(v)-k-stepBefore:len(v)-k]
		if up && slices.Min(since) > slices.Max(before) || !up && slices.Max(since) < slices.Min(before) {
			return k, true
		}
	}
	return 0, false
}

// usualOf is the middle one of days.
func usualOf(days []float64) float64 { return median(slices.Sorted(slices.Values(days))) }

func total(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum
}

// Another chain broke the same day when its day was offLeast times its
// usual one or more, or as much under it, and half as far off as the
// finding's own chain in how many times. sameDayMost are named.
const (
	offLeast    = 1.5
	sameDayMost = 5
)

// sameDay says which other chains broke the way chain did on the day of
// its course, the largest first, by growthepie's days of every chain, and
// "" when chain did not break by those, or none else did. One day on many
// chains at once is one cause for all of them, and no news of the one.
func sameDay(chains chainsRead, chain string, c Course) string {
	if c.Day.IsZero() {
		return ""
	}
	type broke struct {
		name        string
		that, usual float64
	}
	// off is a chain's number that day and on its usual one, and how many
	// times it was off, over nought the way of the course.
	off := func(key string) (broke, float64) {
		that, ok := chains.byDay[key][c.Day.Format(time.DateOnly)]
		if !ok || that <= 0 {
			return broke{}, 0
		}
		var before []float64
		for i := range usualDays {
			if v, ok := chains.byDay[key][c.Day.AddDate(0, 0, -1-i).Format(time.DateOnly)]; ok {
				before = append(before, v)
			}
		}
		if len(before) < usualDays/2 {
			return broke{}, 0
		}
		usual := usualOf(before)
		if usual <= 0 {
			return broke{}, 0
		}
		times := math.Log(that / usual)
		if !c.up {
			times = -times
		}
		return broke{cmp.Or(chains.names[key], keyName(key, "_")), that, usual}, times
	}
	_, own := off(chain)
	if own < math.Log(offLeast) {
		return ""
	}
	var too []broke
	for key := range chains.byDay {
		if key == chain || growthepieSums[key] {
			continue
		}
		if b, times := off(key); times >= max(math.Log(offLeast), own/2) {
			too = append(too, b)
		}
	}
	if len(too) == 0 {
		return ""
	}
	slices.SortFunc(too, func(a, b broke) int { return cmp.Or(cmp.Compare(b.that, a.that), cmp.Compare(a.name, b.name)) })
	_, _, far := ways(c.up)
	var said []string
	for _, b := range too[:min(len(too), sameDayMost)] {
		said = append(said, fmt.Sprintf("%s, %s against %s", b.name, amount(b.that, chains.unit), amount(b.usual, chains.unit)))
	}
	return fmt.Sprintf("On %s other chains stood far %s their usual day too, by growthepie's numbers: %s.", c.Day.Format("2 January 2006"), far, strings.Join(said, ", "))
}
