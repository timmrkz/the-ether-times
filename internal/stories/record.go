package stories

import (
	"regexp"
	"slices"

	"ethertimes/internal/store"
)

// A dashboard's number stands somewhere between the lowest and the highest
// it ever was, and Go has all three. On 27 December
// 2026 "Weekly operations near 2023 record" stood over the operations of ZKsync
// Era, 152 thousand beside a record of 13.3 million, issue 645: such a headline is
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

// nearRecord is a sentence that has a number near its highest or its lowest
// ever, with up to four words before the record, in its second group: its, a
// new, the 2023. "Its highest in a year" is no record and is not read.
var nearRecord = regexp.MustCompile(`(?i)\b(near(?:s|ing)?|approach(?:es|ing)?|clos(?:e|es|er|ing) (?:in )?(?:to|on)|just (?:under|below|shy of|short of)|almost at|towards?) ((?:[\w'’-]+ ){0,4}?)` +
	`(?:records?\b|all[- ]time (?:\w+ )?(?:highs?|lows?|peaks?|records?)\b|historic(?:al)?[- ](?:highs?|lows?|peaks?)\b|(?:highest|lowest) (?:\w+ ){0,2}(?:on record|ever)\b)`)

var (
	// aLow is a record at the other end, and aHigh one that says it is not.
	aLow  = regexp.MustCompile(`(?i)\b(?:lows?|lowest)\b`)
	aHigh = regexp.MustCompile(`(?i)\b(?:highs?|highest|peaks?)\b`)
	// aShare is what a number near a share of its record is told with, half its
	// record or a third of it, before the record.
	aShare = regexp.MustCompile(`(?i)\b(?:of|half|third|quarter|fifth|tenth)\b`)
	// notNear is a sentence that says the opposite, far from near its record,
	// or tells of another day: since nearing it, was near it.
	notNear = regexp.MustCompile(`(?i)\b(?:not|nowhere|never|no longer|far from)\b|\b(?:since|after|before|once|had|having|was|were|been|from) (?:near|approach|clos)`)
)

// denies says text has the number near a record that it is far from, with no
// word of anything near one in sources. A right sentence denied is worse than a
// wrong one that stands as the model ruled it, so it is silent on whatever
// reads two ways.
func (n heights) denies(text, sources string) bool {
	said := nearRecord.FindStringSubmatch(text)
	low, high := aLow.MatchString(text), aHigh.MatchString(text)
	if n.highest <= 0 || said == nil || low && high || aShare.MatchString(said[2]) || notNear.MatchString(text) || nearRecord.MatchString(sources) {
		return false
	}
	if low {
		return n.value*nearShare > n.lowest
	}
	return n.value < nearShare*n.highest
}

// sure is the places of at whose sentence code can put right with no word of the
// model's: a headline that has the number near a record it is far from, and a
// sentence that bends a number the app knows whole, which goes, see bent.go.
func (c factCheck) sure(at []int, rulings []ruling) []int {
	return slices.DeleteFunc(slices.Clone(at), func(i int) bool { return !rulings[i].bent && (!c.all[i].headline || !rulings[i].far) })
}
