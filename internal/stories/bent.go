package stories

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/store"
)

// A number the app read off a dashboard itself is the one thing in a story it
// knows whole: whose it is, what it counts and over which days, see
// store.Number. So where a draft tells such a number otherwise, that is no
// matter of judgement. Code sees it for sure, where the model reads over it:
// Invesco USTB was given BlackRock BUIDL's fees of the month before, and 30 days'
// fees were told as those of 28 December, report of 29 December 2026, and the
// fact check let both through.
//
// It says so only where nothing speaks for the sentence, since a right one
// changed is worse than a wrong one missed: any other line of the sources that
// has the number and says it that way, or a name or a span of days anywhere
// before it in its draft, is enough for silence.
//
// Every sentence it reads is kept with how it came out, see store.ChoiceBends:
// real mistakes of the writer, found with nobody asked, which is what a check
// that learns has too few of.

// readings is what the app knows whole of the numbers of a story: numbers, every one
// it has, and own, whom the story's own findings are about, empty for a story of
// news, whose names about has. facts is what research found besides, since a page
// may give the same number to somebody else and be right.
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

// of is the numbers known whole that a draft may tell by the amount a.
func (k readings) of(a amount) []store.Number {
	return slices.DeleteFunc(slices.Clone(k.numbers), func(n store.Number) bool { return !tellsIt(a, n) })
}

// tells says text tells a number known whole.
func (k readings) tells(text string) bool {
	return slices.ContainsFunc(amounts(text), func(a amount) bool { return len(k.of(a)) > 0 })
}

// tellsIt says a is n, whole or with fewer of its digits. Within 3 %, as same has
// it, two funds of one list are the same. A number of somebody else is known only
// by all its digits: 17,000 gas is no 17,475 operations.
func tellsIt(a amount, n store.Number) bool {
	of := amounts(n.Much)
	return len(of) == 1 && a.percent == of[0].percent && shorterSaid(a.value, of[0].value)
}

// bent is the first number that the sentence text tells as another's or as of
// other days than it is, false for a sentence that bends none. before is what its
// draft says before it, its headline too, and sources what it was written from.
func (k readings) bent(before, text, sources string) (store.Number, bool) {
	said := before + "\n" + text
	for _, a := range amounts(text) {
		is := k.of(a)
		if len(is) == 0 {
			continue
		}
		lines := linesWith(sources+"\n"+k.facts, a)
		whole := slices.ContainsFunc(is, func(n store.Number) bool { return amounts(n.Much)[0] == a })
		if whole && !slices.ContainsFunc(is, func(n store.Number) bool { return k.itsOwn(n) || namesIt(said, n.Of) }) &&
			!slices.ContainsFunc(lines, func(l string) bool {
				return !slices.ContainsFunc(is, func(n store.Number) bool { return namesIt(l, n.Of) })
			}) {
			return is[0], true
		}
		if !slices.ContainsFunc(is, func(n store.Number) bool { return n.Days < 2 }) && !aSpan.MatchString(said) && ofADay(text) &&
			!slices.ContainsFunc(lines, func(l string) bool { return !aSpan.MatchString(l) }) {
			return is[0], true
		}
	}
	return store.Number{}, false
}

// itsOwn says n is of what the story is about, or that nobody knows whose it is,
// so a sentence need not name them.
func (k readings) itsOwn(n store.Number) bool {
	if len(k.own) == 0 {
		return n.Of == "" || namesIt(k.about, n.Of)
	}
	return n.Of == "" || slices.Contains(k.own, n.Of)
}

// namesIt says text has a word of name, so "Aave" names Aave V3. It is silent on
// more than it should be, Ondo Yield Assets where a line speaks of assets, and
// never says that one who is named is not.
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

var (
	// aSpan is the words that say a number adds up many days, or changed over them.
	aSpan = regexp.MustCompile(`(?i)\b(?:week(?:s|ly)?|month(?:s|ly)?|(?:\d+|two|three|six|seven|ten|fourteen|thirty|ninety)[\s-]days?|period|span|since)\b`)
	// aDay is the words that give one to a single day.
	aDay = regexp.MustCompile(`(?i)\b(?:daily|today|yesterday|(?:in|within|over|per) (?:a |one |a single |the last )?(?:day|24 hours))\b`)
)

// ofADay says text gives what it tells to a single day.
func ofADay(text string) bool {
	return aDay.MatchString(text) || slices.ContainsFunc(daysIn(text), func(d dayIn) bool { return onDay.MatchString(text[:d.from]) })
}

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
		} else if j < i {
			out = append(out, s.text)
		}
	}
	return strings.Join(out, "\n")
}

// bends says text, in the place of the sentence of c at i, bends a number, and
// which, see readings.bent.
func (c factCheck) bends(i int, text string) (store.Number, bool) {
	return c.readings.bent(c.before(i), text, c.sources)
}

// surely is what the app knows of the numbers bent in the sentences at the places
// of at, for the one who writes them again, "" for none.
func (c factCheck) surely(at []int) string {
	var w strings.Builder
	for _, i := range at {
		if n, ok := c.bends(i, c.all[i].text); ok {
			w.WriteString("\n- Sentence " + strconv.Itoa(i+1) + ": " + n.Words() + ".")
		}
	}
	if w.Len() == 0 {
		return ""
	}
	return "\nThe app read these numbers off the dashboard itself, so whose they are and of which days is sure, and the sentence says it otherwise:" + w.String()
}

// told is which of the sentences of c bends a number the app knows whole, a
// choice for each that does, among it and those that tell theirs rightly, with
// what the model thought of each, rulings. One for a round that bends none, so
// what is learned from them sees both, and none for one that tells no such
// number.
func (c factCheck) told(rulings []ruling) []store.Choice {
	var right store.Choice
	var bent []int
	seen := map[string]bool{}
	add := func(to *store.Choice, i int) {
		r := rulings[i]
		to.Of, to.Hints = append(to.Of, store.Sentence{Page: c.story, Words: c.all[i].text}.ID()), append(to.Hints, []float64{r.wrong, r.unsaid, r.mixed})
	}
	for i, s := range c.all {
		if seen[s.text] || !c.readings.tells(s.text) {
			continue
		}
		seen[s.text] = true
		if rulings[i].bent {
			bent = append(bent, i)
		} else {
			add(&right, i)
		}
	}
	right.Kind, right.About, right.Way, right.Sure, right.By = store.ChoiceBends, c.story, bendsWay, 1, store.ChosenByCode
	if len(bent) == 0 {
		if len(right.Of) == 0 {
			return nil
		}
		return []store.Choice{right}
	}
	var out []store.Choice
	for _, i := range bent {
		one := right
		one.Of, one.Hints = slices.Clone(right.Of), slices.Clone(right.Hints)
		add(&one, i)
		one.Best = len(one.Of)
		out = append(out, one)
	}
	return out
}

// bendsWay counts the ways the hints of a store.ChoiceBends were made: how likely
// the fact check held the sentence to be wrong, to be stated by no source, and to
// mix a number up.
const bendsWay = 1

// keepTold keeps how the rounds of r told the numbers the app knows whole with the
// brief id, once their drafts are kept.
func (e *Editor) keepTold(id string, r *Result) error {
	told := r.Told
	r.Told = nil
	for i := range told {
		told[i].At = e.Store.Now()
	}
	return e.Store.AddChoices(id, told)
}
