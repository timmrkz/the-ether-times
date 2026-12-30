package stories

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// A number the app read off a dashboard itself is the one thing in a story it
// knows whole: whose it is, what it counts and over which days, see
// store.Number. A draft now and then joins the parts wrongly: Invesco USTB was
// given BlackRock BUIDL's fees of the month before, and 30 days' fees were told as
// those of 28 December, report of 29 December 2026, and the model that checks
// the facts let both through.
//
// So where a sentence tells such a number and nothing in its draft says whose or
// over which days, the model that puts sentences right is asked about it, and
// told both. That is all code does here. It takes no sentence out and marks none
// in red, since it can't tell that OP Mainnet is Optimism, or that the same
// number counts something else, and a sentence that goes may leave the next
// one false.

// readings is what the app knows whole of the numbers of a story: numbers, every one
// it has, and own, whom the story's own findings are about, empty for a story of
// news, whose names about has. facts is what research found, since a page may
// give the same number to somebody else and be right.
type readings struct {
	numbers      []store.Number
	own          []string
	about, facts string
}

// readingsOf is the numbers the app knows whole of s: those of its findings and those
// of the facts research kept, which may be of an earlier story's finding.
func readingsOf(s store.Story, items map[string]store.Item) readings {
	k := readings{about: s.Headline}
	for _, id := range s.Told() {
		it := items[id]
		k.about += "\n" + it.Title
		if len(it.Numbers) > 0 {
			k.own = append(k.own, it.Numbers[0].Of)
			k.numbers = append(k.numbers, it.Numbers...)
		}
	}
	if found := s.Found(); found != nil {
		for _, f := range found.Facts {
			k.numbers = append(k.numbers, f.Numbers...)
			k.facts += "\n" + f.Before + "\n" + f.Quote
		}
	}
	return k
}

// of is the numbers known whole that are a, with all its digits: $1.3 million is
// as well somebody else's $1.34 million as this one's $1.28 million.
func (k readings) of(a amount) []store.Number {
	var out []store.Number
	for _, n := range k.numbers {
		if of := amounts(n.Much); len(of) == 1 && of[0] == a && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// bent is every number the first amount of text may be that text looks to tell as
// another's or as of one day, none where anything speaks for the sentence.
// before is what its draft says before it, its headline too, and sources what it
// was written from.
func (k readings) bent(before, text, sources string) []store.Number {
	said := before + "\n" + text
	for _, a := range amounts(text) {
		is := k.of(a)
		if len(is) == 0 {
			continue
		}
		lines := linesWith(sources+"\n"+k.facts, a)
		// A line that names none of them is somebody else's word of the number, and
		// it may be another one that happens to be the same.
		if slices.ContainsFunc(lines, func(l string) bool {
			return !slices.ContainsFunc(is, func(n store.Number) bool { return namesIt(l, n.Of) })
		}) {
			continue
		}
		named := slices.ContainsFunc(is, func(n store.Number) bool { return k.itsOwn(n) || namesIt(said, n.Of) })
		ofADay := !aSpan.MatchString(said) &&
			!slices.ContainsFunc(is, func(n store.Number) bool { return n.Days < 2 }) &&
			slices.ContainsFunc(is, func(n store.Number) bool { return onItsLastDay(text, n) }) &&
			!slices.ContainsFunc(lines, func(l string) bool { return !aSpan.MatchString(l) })
		if !named || ofADay {
			return is
		}
	}
	return nil
}

// itsOwn says n is of what the story is about, or that nobody knows whose it is,
// so a sentence need not name them.
func (k readings) itsOwn(n store.Number) bool {
	if len(k.own) == 0 {
		return n.Of == "" || namesIt(k.about, n.Of)
	}
	return n.Of == "" || slices.Contains(k.own, n.Of)
}

// namesIt says text has a word of name, so "Aave" names Aave V3. It takes more
// for named than it should, Ondo Yield Assets where a line speaks of assets.
func namesIt(text, name string) bool {
	words := Words(text)
	return slices.ContainsFunc(Words(name), func(w string) bool { return slices.Contains(words, w) })
}

// linesWith is the sentences of sources that have the amount a, or it with more of
// its digits.
func linesWith(sources string, a amount) []string {
	return slices.DeleteFunc(Sentences(sources), func(s string) bool {
		return !slices.ContainsFunc(amounts(s), func(o amount) bool { return a.percent == o.percent && shorterSaid(a.value, o.value) })
	})
}

// aSpan is the words that say a number adds up many days, or changed over them.
var aSpan = regexp.MustCompile(`(?i)\b(?:week(?:s|ly)?|month(?:s|ly)?|\d+d|(?:\d+|two|three|six|seven|ten|fourteen|thirty|ninety)[\s-]days?|period|span|since)\b`)

// onItsLastDay says text tells something "on" the last day of n, or on the day
// after, when it was read. Any other day is of something else in the sentence.
func onItsLastDay(text string, n store.Number) bool {
	return slices.ContainsFunc(daysIn(text), func(d dayIn) bool {
		return onDay.MatchString(text[:d.from]) && (d.on == dayOf(n.To) || d.on == dayOf(n.To.AddDate(0, 0, 1)))
	})
}

func dayOf(t time.Time) monthDay { return monthDay{t.Month(), t.Day()} }

// before is what the draft of the sentence of c at i says before it, its headline
// first, and all of a headline's blurb.
func (c factCheck) before(i int) string {
	var out []string
	for j, s := range c.all {
		if s.draft != c.all[i].draft || j == i {
			continue
		}
		if s.headline {
			out = append([]string{s.text}, out...)
		} else if j < i || c.all[i].headline {
			out = append(out, s.text)
		}
	}
	return strings.Join(out, "\n")
}

// bends is the numbers text, in the place of the sentence of c at i, looks to
// bend, see readings.bent.
func (c factCheck) bends(i int, text string) []store.Number {
	return c.readings.bent(c.before(i), text, c.sources)
}

// surely is what the app knows of the numbers in the sentences at the places of
// at that look bent, for the one who puts them right, "" for none.
func (c factCheck) surely(at []int) string {
	var w strings.Builder
	for _, i := range at {
		for _, n := range c.bends(i, c.all[i].text) {
			w.WriteString("\n- For sentence " + strconv.Itoa(i+1) + ": " + n.Words() + ".")
		}
	}
	if w.Len() == 0 {
		return ""
	}
	return "\nThe app read these numbers off a dashboard itself. Where a sentence tells one of them, this is whose it is and of which days. Where it tells another number that is the same, it stays as it is:" + w.String()
}
