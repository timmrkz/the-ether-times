package stories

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

// A list of a dashboard counts over days: "$1.73 million in the last 30 days"
// is a sum, and the day on its finding is the day that sum was read. On 29
// December 2026 two drafts of twelve joined the two, "On 28 December 2026, the
// fund paid $1.73 million in fees", thirty times too much for a day, and a
// third had a week's fees the same way, issue 653. The fact check called all
// three right, since the day and the number stand side by side in its sources.
//
// The finding says how many days it counts, in words the app wrote itself, so
// Go writes the days in: "In the 30 days to 28 December 2026". It knows the sum
// by its number alone, so a number is the sum only when it is written as the
// finding has it, or shorter. Nothing turns red and nobody is asked.
//
// Only findings are read. A page says such a sum in words of its own, and
// "$2.27 billion, up 25 % in the last 30 days" is none.

// Summed is the sums over days that the findings of a story tell, see In.
type Summed struct {
	sums []sum
	// percents is the per cents beside them, which say how a sum moved.
	percents []amount
}

// sum is a number counted over days, up to the day on. Of the days before
// those it has neither.
type sum struct {
	written
	days int
	on   time.Time
}

// How a finding says what a number is counted over: right after it, or at the
// head of a sentence for every number in it, see spanText in
// internal/sources/data. A list of now is counted as the finding's own is.
var (
	sumAfter   = regexp.MustCompile(`^ in the (?:last (\d+) days|\d+ days before)\b`)
	sumsOver   = regexp.MustCompile(`^The top \d+ in the last (\d+) days: `)
	sumsNow    = regexp.MustCompile(`^The top \d+ now: `)
	sumsBefore = regexp.MustCompile(`^(?:In the \d+ days|The top \d+ (?:a month|in the \d+ days)) before: `)
)

// SummedOf is the sums the findings among items tell.
func SummedOf(items []store.Item) Summed {
	var s Summed
	for _, it := range items {
		if it.Kind != "finding" {
			continue
		}
		var sums []sum
		own := 0
		for _, t := range Sentences(it.Text) {
			over, listed := 0, sumsBefore.MatchString(t)
			if m := sumsOver.FindStringSubmatch(t); m != nil {
				over, listed = atoi(m[1]), true
			} else if sumsNow.MatchString(t) {
				over, listed = own, true
			}
			for _, a := range amountsIn(t) {
				days := over
				if m := sumAfter.FindStringSubmatch(t[a.to():]); m != nil {
					days = atoi(m[1])
				} else if !listed {
					continue
				}
				own = cmp.Or(own, days)
				sums = append(sums, sum{a, days, it.At.UTC()})
			}
		}
		// A list of levels, what is locked now, sums nothing.
		if own == 0 {
			continue
		}
		s.sums = append(s.sums, sums...)
		for _, a := range amounts(it.Title + "\n" + it.Text) {
			if a.percent {
				s.percents = append(s.percents, a)
			}
		}
	}
	return s
}

// of is the sum a is, the nearest to it, and false for none. It is written as
// the finding has it or shorter, $1.7 million for $1.73 million: $1.71 million
// is another number, and so is 1.73 million of anything but dollars.
func (s Summed) of(a written) (sum, bool) {
	var found sum
	off := math.Inf(1)
	for _, t := range s.sums {
		if d := math.Abs(t.value - a.value); t.percent == a.percent && t.money() == a.money() && shorterSaid(a.value, t.value) && d < off {
			found, off = t, d
		}
	}
	return found, !math.IsInf(off, 1)
}

var (
	// aSpan is a time that a sentence names beside its day: the days of its
	// sum, or that it is of one day or of a year after all.
	aSpan = regexp.MustCompile(`(?i)\b(?:days?|daily|24h|hours?|hourly|weeks?|weekly|months?|monthly|quarter(?:ly)?|years?|yearly|annual(?:ly|i[sz]ed)?|period)\b`)
	// spanBefore is one of the days before: it says nothing of the sum it is
	// held against.
	spanBefore = regexp.MustCompile(`(?i)\b(?:(?:previous|prior|preceding|earlier)(?: (?:\d+|seven|thirty))?[- ](?:days?|weeks?|months?|period)(?:[- ](?:period|total|window))?|(?:days?|weeks?|months?) (?:before|earlier|prior|ago))\b`)
)

// owner is the amount of all that what stands from from to to in a sentence
// is said of: the last before it, or else the first after it.
func owner(all []written, from, to int) (written, bool) {
	for _, a := range slices.Backward(all) {
		if a.to() <= from {
			return a, true
		}
	}
	for _, a := range all {
		if a.from >= to {
			return a, true
		}
	}
	return written{}, false
}

// told is the sum that the sentence text tells as the day d's, and false for
// none: the day is the one the sum runs to, and no word of the sentence says
// that it is a sum.
func (s Summed) told(text string, d dayIn) (sum, bool) {
	// How far a sum moved is said of the sum, so the day is not its own.
	all := slices.DeleteFunc(amountsIn(text), func(a written) bool { return a.percent && holds(s.percents, a.amount) })
	a, ok := owner(all, d.from, d.to)
	if !ok {
		return sum{}, false
	}
	found, ok := s.of(a)
	runsTo := func(at time.Time) bool { return at.Month() == d.on.month && at.Day() == d.on.day }
	if !ok || found.days < 2 || !runsTo(found.on) && !runsTo(found.on.AddDate(0, 0, -1)) {
		return sum{}, false
	}
	rest := text
	for _, at := range slices.Backward(spanBefore.FindAllStringIndex(text, -1)) {
		if of, ok := owner(all, at[0], at[1]); ok && of != a {
			rest = rest[:at[0]] + rest[at[1]:]
		}
	}
	return found, !aSpan.MatchString(rest)
}

// In is text with every sum its sentences tell as one day's told over its days.
func (s Summed) In(text string) string {
	return s.each(text, func(t string, d dayIn, days int) string {
		// without knows that on stands before the day.
		before := strings.TrimRight(t[:d.from], " ")
		in := "in"
		if strings.HasSuffix(before, "On") {
			in = "In"
		}
		return before[:len(before)-len(in)] + fmt.Sprintf("%s the %d days to ", in, days) + t[d.from:]
	})
}

// each is text with each sentence that tells a sum over days as the day d's as
// write has it.
func (s Summed) each(text string, write func(t string, d dayIn, days int) string) string {
	if len(s.sums) == 0 {
		return text
	}
	sentences, cut := Sentences(text), false
	for i, t := range sentences {
		days := daysIn(t)
		if len(days) != 1 || without(t, days[0]) == t {
			continue
		}
		if found, ok := s.told(t, days[0]); ok {
			sentences[i], cut = write(t, days[0], found.days), true
		}
	}
	if !cut {
		return text
	}
	return strings.Join(sentences, " ")
}

// drafts is drafts with such sentences written so, each kept in Mended as it
// was, and how many they are. A headline has no room for the days, and loses
// the day.
func (s Summed) drafts(drafts []store.Draft) ([]store.Draft, int) {
	drafts = slices.Clone(drafts)
	n := 0
	for i := range drafts {
		d := &drafts[i]
		if h := s.each(d.Headline, func(t string, day dayIn, _ int) string { return without(t, day) }); h != d.Headline {
			d.Headline, d.Mended = h, wrote(d.Mended, d.Headline)
			n++
		}
		for _, t := range Sentences(d.Blurb) {
			if s.In(t) != t {
				d.Mended = wrote(d.Mended, t)
				n++
			}
		}
		d.Blurb = s.In(d.Blurb)
	}
	return drafts, n
}
