package grammar

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// stretch is the words of one time, from one to before another, "Friday, May 2,
// 2025" or "the last seven days" without its "the". The parser reads all of them as the
// one word stand, and head is the word that stands there in the tree.
type stretch struct {
	from, to, head int
	stand          string
}

var (
	clock   = regexp.MustCompile(`^\d{1,2}(:\d\d){1,2}([ap]m)?$|^\d{1,2}[ap]m$`)
	zone    = regexp.MustCompile(`^[A-Z]{2,4}$`)
	dayOf   = regexp.MustCompile(`^([12]?\d|3[01]|0\d)(st|nd|rd|th)?$`)
	quarter = regexp.MustCompile(`^(Q[1-4]|H[12])$`)
)

func month(w string) bool {
	return w[0] < 'a' && is(w, "January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December",
		"Jan", "Feb", "Mar", "Apr", "Jun", "Jul", "Aug", "Sep", "Sept", "Oct", "Nov", "Dec")
}

func weekday(w string) bool {
	return is(w, "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday")
}

func unitOfTime(w string) bool {
	return is(w, "minute", "minutes", "hour", "hours", "day", "days", "week", "weeks", "month", "months", "quarter", "quarters", "year", "years", "decade", "decades")
}

func countsTime(w string) bool {
	return numeral.MatchString(w) || is(w, "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "twelve", "few", "several", "couple")
}

// times are the times a text names, in their order, none over another. A time has a
// form of its own, whatever stands around it, so it is found by its form and the
// parser is asked only what it belongs to.
func times(w []string) []stretch {
	var out []stretch
	for i := 0; i < len(w); {
		s, ok := timeAt(w, i)
		if !ok {
			i++
			continue
		}
		// "10:15 UTC on March 4", "4 March 2025 at 10:15 UTC" are one.
		if j := s.to; j+1 < len(w) && is(w[j], "on", "at", ",") {
			if and, ok := timeAt(w, j+1); ok && (s.stand == "noon") != (and.stand == "noon") {
				if s.stand == "noon" {
					s.head, s.stand = and.head, and.stand
				}
				s.to = and.to
			}
		}
		out = append(out, s)
		i = s.to
	}
	return out
}

// opensTime are the words a time can begin with, besides one with a digit, so the forms are
// tried only where one of them stands.
var opensTime = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`last past next previous coming following a an two three four five six seven eight nine
		ten twelve few several couple minute minutes hour hours day days week weeks month months quarter quarters year
		years decade decades today yesterday tomorrow this monday tuesday wednesday thursday friday saturday sunday end
		start beginning middle first second third fourth early late mid january february march april may june july august
		september october november december jan feb mar apr jun jul aug sep sept oct nov dec`) {
		out[w] = true
	}
	return out
}()

func timeAt(w []string, i int) (stretch, bool) {
	if !strings.ContainsAny(w[i], "0123456789") && !opensTime[strings.ToLower(w[i])] {
		return stretch{}, false
	}
	at := func(j int) string {
		if j < 0 || j >= len(w) {
			return " "
		}
		return w[j]
	}
	before := at(i - 1)
	// "the last seven days", "past week", "hours ago", "two weeks earlier".
	j := i
	if is(at(j), "last", "past", "next", "previous", "coming", "following") {
		if j++; countsTime(at(j)) {
			j++
		}
		if unitOfTime(at(j)) {
			return stretch{i, j + 1, j, "week"}, true
		}
	}
	if j = i; countsTime(at(j)) || is(at(j), "a", "an") {
		j++
	}
	if unitOfTime(at(j)) && (is(at(j+1), "ago", "earlier") || (j > i || is(before, "the")) && is(at(j+1), "before") && is(at(j+2), ",", ".", " ", ")")) {
		return stretch{i, j + 2, j, "yesterday"}, true
	}
	// "today", "this week", "Monday".
	switch {
	case is(at(i), "today", "yesterday", "tomorrow") && at(i+1) != "'s":
		return stretch{i, i + 1, i, "today"}, true
	case is(at(i), "this") && is(at(i+1), "week", "month", "quarter", "year"):
		return stretch{i, i + 2, i + 1, "today"}, true
	case weekday(at(i)) && !month(at(i+1)) && (at(i+1) != "," || !month(at(i+2)) && !dayOf.MatchString(at(i+2))):
		return stretch{i, i + 1, i, "Monday"}, true
	}
	// "10:15 UTC".
	if clock.MatchString(at(i)) {
		to := i + 1
		if zone.MatchString(at(to)) {
			to++
		}
		return stretch{i, to, i, "noon"}, true
	}
	// "the end of", "early", "Monday," belong to the day behind them.
	j = i
	switch {
	case is(at(j), "end", "start", "beginning", "middle") && is(at(j+1), "of"):
		j += 2
	case is(at(j), "first", "second", "third", "fourth") && is(at(j+1), "half", "quarter", "week") && is(at(j+2), "of"):
		if j += 3; is(at(j), "next", "last", "this") && is(at(j+1), "year", "month") {
			return stretch{i, j + 2, j + 1, "December"}, true
		}
	case is(at(j), "early", "late", "mid"):
		if j++; at(j) == "-" {
			j++
		}
	case weekday(at(j)):
		if j++; at(j) == "," {
			j++
		}
	}
	date, ok := dateAt(at, j)
	switch {
	case !ok:
		return stretch{}, false
	case j == i && date.to == i+1 && year(at(i)):
		// A year alone is one behind "in", and in "Act of 2026" it is a name's.
		if !is(before, "in", "since", "by", "until", "from", "before", "after", "during", "through", "to", "for") {
			return stretch{}, false
		}
	case date.to == j+1 && is(at(j), "May", "March") && j == i && !is(before, "in", "since", "by", "until", "from", "before", "after", "during", "through", "to", "last", "this", "next", "of"):
		return stretch{}, false
	}
	date.from = i
	return date, true
}

// dateAt is the day, month, quarter or year that begins at i.
func dateAt(at func(int) string, i int) (stretch, bool) {
	s := stretch{i, i, i, "December"}
	comma := func(j int) int { // the year behind it, with a comma or none
		if at(j) == "," && year(at(j+1)) {
			return j + 2
		}
		if year(at(j)) {
			return j + 1
		}
		return j
	}
	switch {
	case month(at(i)):
		s.to = i + 1
		if !dayOf.MatchString(at(s.to)) {
			s.to = comma(s.to)
			return s, true
		}
		s.to++
		if is(at(s.to), "and", "to", "-") && dayOf.MatchString(at(s.to+1)) && !month(at(s.to+2)) && !unitOfTime(at(s.to+2)) {
			s.to += 2 // "May 2 and 4, 2025"
		}
		s.to = comma(s.to)
		return s, true
	case dayOf.MatchString(at(i)) && (month(at(i+1)) && !dayOf.MatchString(at(i+2)) || is(at(i+1), "of") && month(at(i+2))):
		s.head = i + 1
		if !month(at(i + 1)) {
			s.head++
		}
		s.to = comma(s.head + 1)
		return s, true
	case quarter.MatchString(at(i)):
		s.to = comma(i + 1)
		return s, true
	case year(at(i)):
		s.to = i + 1
		return s, true
	}
	return stretch{}, false
}

// folded is w with one word for each time, and the place in w of each of its words.
// "As of" before a time is said as "on", and one that stands alone gets an "on", whose
// place is none: "lost $20 million Friday" is lost on Friday.
func folded(w []string, all []stretch) (short []string, from []int) {
	for i := 0; i < len(w); i++ {
		if len(all) > 0 && all[0].from == i {
			if n := len(short); n > 1 && is(short[n-1], "of") && is(short[n-2], "as") {
				short, from = append(short[:n-2], "On"), from[:n-1]
			}
			stand := all[0].stand
			switch {
			case alone(w, all[0]):
				short, from = append(short, "on"), append(from, none)
			case beforeThing(w, all[0]):
				stand = "recent"
			}
			short, from = append(short, stand), append(from, all[0].head)
			if n := all[0].to; all[0].from < 2 && n < len(w) && !closes(w[n]) && stand != "recent" && strings.ContainsFunc(w[n][:1], unicode.IsLetter) {
				short, from = append(short, ","), append(from, none) // "In May banks struck"
			}
			i, all = all[0].to-1, all[1:]
			continue
		}
		short, from = append(short, w[i]), append(from, i)
	}
	return short, from
}

// beforeThing says that a time stands before the thing it is of, "the May 2 release",
// where it is read as "the recent release".
func beforeThing(w []string, x stretch) bool {
	return x.from > 0 && x.to < len(w) && is(w[x.from-1], "the", "a", "an", "'s", "its", "their", "his", "her", "this", "that") &&
		!closes(w[x.to]) && strings.ContainsFunc(w[x.to][:1], unicode.IsLetter)
}

// closes says that a word can't be a thing a time stands before.
func closes(w string) bool {
	return is(w, ".", ",", ";", "!", "?", ")", "to", "in", "on", "at", "by", "from", "after", "before", "for", "with", "through", "and", "or", "but", "as", "when", "while", "that", "under", "over", "against")
}

// alone says that a time stands by itself where a small word could stand before it, and
// is no part of a thing, "the May 2 release".
func alone(w []string, x stretch) bool {
	if x.from == 0 || is(w[x.from-1], "the", "a", "an", "'s", "its", "their", "his", "her", "this", "that", "of", "and", "or", "to", "not", "(", ",", "-", ":", ")",
		"in", "on", "at", "by", "since", "until", "till", "from", "before", "after", "during", "through", "over", "for", "within", "between", "around", "about", "as", "into", "with", "than", "last", "next", "every", "each") {
		return false
	}
	return x.to == len(w) || closes(w[x.to])
}

// unfolded is the tree of a folded text over the words it was folded from. The other
// words of a time hang on the one that stood for it.
func unfolded(t *tree, w []string, all []stretch, from []int, k *taker) *tree {
	n := len(w)
	s := sentence{words: w, tags: make([]string, n), heads: make([]int, n), labels: make([]string, n), past: make([]bool, n)}
	named := make([]float32, n)
	for i := range w {
		s.heads[i] = none - 1
	}
	root := none
	for i, j := range from {
		if j < 0 {
			continue
		}
		s.tags[j], s.labels[j], s.past[j], named[j] = t.tags[i], t.labels[i], t.past[i], k.named[i]
		h := t.heads[i]
		for h >= 0 && from[h] < 0 {
			h = t.heads[h] // it hangs on the "on" or the comma put in at a time
		}
		switch {
		case h >= 0:
			s.heads[j] = from[h]
		case root < 0:
			root, s.heads[j], s.labels[j] = j, none, "root"
		default: // the word put in was the root, and the first that hung on it stands for it
			s.heads[j] = root
		}
	}
	for _, x := range all {
		s.tags[x.head] = "PROPN"
		for i := x.from; i < x.to; i++ {
			if i == x.head {
				continue
			}
			s.heads[i], s.labels[i], s.tags[i], named[i] = x.head, "flat", "X", named[x.head]
			switch {
			case is(w[i], ",", "-"):
				s.labels[i], s.tags[i] = "punct", "PUNCT"
			case w[i][0] >= '0' && w[i][0] <= '9':
				s.labels[i], s.tags[i] = "nummod", "NUM"
			}
		}
	}
	// Nothing hangs on a time: "As of March 3, volume rose" is about the volume.
	for _, i := range from {
		if i < 0 || s.heads[i] < 0 || is(s.labels[i], "case", "det", "punct", "fixed", "advmod") {
			continue
		}
		x, ok := inTime(all, s.heads[i])
		if _, time := inTime(all, i); !ok || time || s.heads[x.head] < 0 {
			continue
		}
		up := s.heads[x.head]
		if is(s.labels[i], "appos", "conj") && x.head < i && i < up && !slices.ContainsFunc(from, func(j int) bool { return j >= 0 && s.heads[j] == up && is(s.labels[j], "nsubj", "nsubj:pass") }) {
			s.labels[i] = "nsubj"
		}
		s.heads[i] = up
	}
	for i := range w {
		if s.heads[i] < none { // the "of" of "as of"
			s.heads[i], s.labels[i], s.tags[i] = i-1, "fixed", "ADP"
		}
	}
	k.named = named
	out := grow(s)
	out.times = all
	return out
}

// timeWith is the time the word at i belongs to.
func (t *tree) timeWith(i int) (stretch, bool) { return inTime(t.times, i) }

func inTime(all []stretch, i int) (stretch, bool) {
	at, ok := slices.BinarySearchFunc(all, i, func(s stretch, i int) int {
		switch {
		case s.to <= i:
			return -1
		case s.from > i:
			return 1
		}
		return 0
	})
	if !ok {
		return stretch{}, false
	}
	return all[at], true
}

func (s stretch) words() []int {
	out := make([]int, 0, s.to-s.from)
	for i := s.from; i < s.to; i++ {
		out = append(out, i)
	}
	return out
}

// dated puts each time of the text into the claim it tells the time of, on its act, or on
// the thing it stands before: "the May 2 exploit" says when the exploit was.
func (t *tree) dated(all []claim) {
	for _, x := range t.times {
		if t.has(x.head, "not") {
			continue // "on March 3, not on May 4"
		}
		c, on := whose(all, x), Whole
		if beforeThing(t.words, x) {
			c, on = t.dates(all, x)
		}
		if c >= 0 {
			all[c].places = append(all[c].places, filled{part: t.preposition(x.head), on: on, head: x.head, span: x.words(), when: true})
		}
	}
}

// dateBehind says that a time follows the word at i, so the "on" of "moved on Monday" is
// the time's and not the verb's.
func (t *tree) dateBehind(i int) bool {
	_, ok := t.timeWith(i + 1)
	return ok
}

// dates is the place a time that stands before a thing belongs to and its claim, -1 where
// no fact holds that thing. The day of an exploit is no day of what was done after it.
func (t *tree) dates(all []claim, x stretch) (c, on int) {
	thing := t.heads[x.head]
	for c := range all {
		if on := slices.IndexFunc(all[c].places, func(p filled) bool { return slices.Contains(p.span, thing) }); on >= 0 {
			return c, on
		}
	}
	return none, Whole
}

// whose is the claim any other time belongs to, -1 for none: that of the last act in front of it,
// else of the first behind. Rules that asked the tree instead brought too little on
// sentences they had never seen, see the decision record.
func whose(all []claim, x stretch) int {
	front, behind := none, none
	for c := range all {
		v := all[c].verb
		switch {
		case v == none:
		case v < x.from && (front < 0 || v > all[front].verb):
			front = c
		case v >= x.to && (behind < 0 || v < all[behind].verb):
			behind = c
		}
	}
	if front >= 0 {
		return front
	}
	return behind
}
