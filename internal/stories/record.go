package stories

import (
	"regexp"
	"slices"

	"ethertimes/internal/store"
)

// A dashboard's number stands somewhere between the lowest and the highest
// it ever was, and Go has all three. "Weekly operations near 2023 record"
// stood over a blurb of a number 69 % under it, issue 645: such a headline is
// a claim about two numbers, which the model reads as words, and it called it
// right. Told in the finding's text how far under its record the number is,
// it still wrote two such headlines of twelve. So where a sentence says the number is
// near its record, Go looks at the number itself.
//
// It speaks up only where no source says that anything is near a record: a
// page may tell of another number of the same chain that is. And it has no word
// on a number that is said to be at its record, since research finds such days
// of other numbers often: "Fraxtal revenue hits record" was right in a story
// told from the fees of Base.

// heights is where the number of a data story stands: its value on the day the
// finding is about, the highest and the lowest it ever was up to then, and what
// the finding is called, title. The zero heights denies nothing.
type heights struct {
	value, highest, lowest float64
	title                  string
}

// heightsOf is where the number stands that s is told from, zero for a story of
// anything else. A finding from before Series.Highest was kept has the year it
// keeps instead, which is enough to deny a record: none is under the year's
// highest.
func heightsOf(s store.Story, items map[string]store.Item) heights {
	if !DataStory(s, items) {
		return heights{}
	}
	f := Finding(s, items)
	if f.Series == nil || len(f.Series.Values) == 0 {
		return heights{}
	}
	v := f.Series.Values
	n := heights{value: v[len(v)-1], highest: slices.Max(v), lowest: slices.Min(v), title: Headline(f)}
	if f.Series.Highest > 0 {
		n.highest, n.lowest = f.Series.Highest, f.Series.Lowest
	}
	return n
}

// nearShare is how much of a record a number has to reach to be near it. Ink's
// 7.82 million transactions of 20 December 2026 were near their 9.79 million,
// 80 %, and Fraxtal's 334,536 of the day before not near their 511,943, 65 %.
const nearShare = 0.75

// What a sentence says to have a number near its highest or its lowest ever.
// Up to four words may stand before the record, its, a new, the 2023. "Its
// highest in a year" is no record and is not read.
const (
	nearSaid   = `(?i)\b(?:near(?:s|ing)?|approach(?:es|ing)?|clos(?:e|es|er|ing) (?:in )?(?:to|on)|just (?:under|below|shy of|short of)|almost at|towards?) (?:[\w'’-]+ ){0,4}?`
	recordSaid = `(?:records?|all[- ]time|historic(?:al)?)`
)

var (
	nearHighest = regexp.MustCompile(nearSaid + `(?:records?\b|` + recordSaid + ` (?:highs?|peaks?)\b)`)
	nearLowest  = regexp.MustCompile(nearSaid + recordSaid + ` lows?\b`)
	// notNear is a sentence that says the opposite: far from near its record.
	notNear = regexp.MustCompile(`(?i)\b(?:not|nowhere|never|no longer|far from)\b`)
)

// denies says text has the number near a record that it is far from, with no
// word of such a thing in sources.
func (n heights) denies(text, sources string) bool {
	switch {
	case n.highest <= 0 || notNear.MatchString(text):
		return false
	case nearLowest.MatchString(text):
		return n.value*nearShare > n.lowest && !nearLowest.MatchString(sources)
	default:
		return nearHighest.MatchString(text) && n.value < nearShare*n.highest && !nearHighest.MatchString(sources)
	}
}

// farHeadlines is the places of at whose sentence is a headline that has the
// number near a record it is far from.
func (c factCheck) farHeadlines(at []int, rulings []ruling) []int {
	return slices.DeleteFunc(slices.Clone(at), func(i int) bool { return !c.all[i].headline || !rulings[i].far })
}
