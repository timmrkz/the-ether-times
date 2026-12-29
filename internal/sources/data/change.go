package data

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/store"
)

// A Change is one move of a number: whose it is, what it counts, one of the
// Counts, which way it went, 1 up and -1 down, and over how many days. Each is
// empty where it is not known. It tells whether what a tool explains is the news:
// who bought into a fund in a month is why its fees of the month rose, and not why
// one week's did, nor why more accounts hold it.
type Change struct {
	// Of is its names, what a site calls it and the site's own ID of it: two sites
	// have one chain under two IDs.
	Of, Counts []string
	Way, Days  int
}

// What a number counts, as far as a tool explains one of it. A share is one of its
// own: it shrinks as others grow.
const (
	CountsFees         = "fees"
	CountsSize         = "size"
	CountsTransactions = "transactions"
	countsShare        = "share"
	// Nothing a tool tells of a change moves one of these: a fund that was bought
	// into has as many holders as before, and one buyer more.
	countsHolders = "holders"
	countsYield   = "yield"
	countsPrice   = "price"
)

// placeCounts is what the places of a kind count, see store.Item.Place. What any
// other counts is not known here. L2BEAT's operations are the transactions of a
// chain, those bundled in one counted apart.
var placeCounts = map[string]string{
	"protocol-fees": CountsFees, "fees-list": CountsFees, "fees-category": CountsFees,
	"txcount": CountsTransactions, "project-activity": CountsTransactions,
	"price": countsPrice, "peg": countsPrice, "market_cap": countsPrice, "fdv": countsPrice,
}

// wordCounts is what a word in the title of a post says is counted.
var wordCounts = map[string]string{
	"fee": CountsFees, "tvl": CountsSize, "supply": CountsSize, "size": CountsSize, "transaction": CountsTransactions,
	"holder": countsHolders, "yield": countsYield, "apy": countsYield, "price": countsPrice,
}

var (
	// countWord is any word for what a number counts, those of wordCounts and the
	// ones that say it is none of them.
	countWord = regexp.MustCompile(`(?i)\b(?:fees?|revenue|value|tvl|supply|size|transactions?|holders?|users?|wallets?|address|addresses|yield|apy|price|volume|share)\b`)
	// boardSpan is the days a row of a list is counted over, see board.spanText.
	boardSpan = regexp.MustCompile(`\bin the (?:last )?(\d{1,3}) days\b`)
	// titleSpan is over how long a title says a number moved.
	titleSpan = regexp.MustCompile(`\bin (?:(a day)|(a week)|(a month|30 days))\b`)
)

// ChangeOf is the change it tells, read from what the app itself noted of a
// finding, and from its title, see askedOf. Of a post only what its title says
// outright is known, "holders up 40 % in a month".
func ChangeOf(it store.Item) Change {
	m := askedOf(it)
	c := Change{Days: spanIn(it.Title)}
	if m.told {
		c.Way = wayOf(m.up)
	}
	if it.Kind != "finding" {
		if at := changeTold.FindStringIndex(it.Title); at != nil {
			if words := countWord.FindAllString(it.Title[:at[0]], -1); len(words) > 0 {
				c.Counts = known(wordCounts[strings.TrimSuffix(strings.ToLower(words[len(words)-1]), "s")])
			}
		}
		return c
	}
	kind, subject, _ := strings.Cut(it.Place, "/")
	c.Counts = known(placeCounts[kind])
	if it.Measure == store.MeasureShare || strings.Contains(it.Title, "'s share of ") {
		c.Counts = []string{countsShare}
	}
	c.Of = []string{it.About, subject}
	if i := strings.Index(subject, "/"); i >= 0 {
		// A row of a list, whose text starts with its span, and which took a place
		// by growing.
		c.Of = []string{subject[i+1:]}
		if n := boardSpan.FindStringSubmatch(it.Text); c.Days == 0 && n != nil {
			c.Days, _ = strconv.Atoi(n[1])
		}
		if c.Way == 0 {
			c.Way = wayOf(m.up)
		}
	}
	return c
}

func known(counts string) []string {
	if counts == "" {
		return nil
	}
	return []string{counts}
}

func spanIn(title string) int {
	switch m := titleSpan.FindStringSubmatch(title); {
	case m == nil:
		return 0
	case m[1] != "":
		return 1
	case m[2] != "":
		return week
	}
	return monthDays
}

func wayOf(up bool) int {
	if up {
		return 1
	}
	return -1
}

// Is says c, a change a tool explains, is surely the change of, the news.
func (c Change) Is(of Change) bool {
	return c.Way != 0 && c.Way == of.Way && c.Days > 0 && c.Days == of.Days && shared(c.Of, of.Of) && shared(c.Counts, of.Counts)
}

// The ways in which a change is another one than the news, see Other.
const (
	OtherWay    = "other_way"
	OtherDays   = "other_days"
	OtherNumber = "other_number"
)

// Other is why c, a change a tool explains, is surely not of, the news, "" where it
// is or nobody can tell.
func (c Change) Other(of Change) string {
	switch {
	case c.Way*of.Way < 0:
		return OtherWay
	case c.Days > 0 && of.Days > 0 && c.Days != of.Days:
		return OtherDays
	case shared(of.Counts, []string{countsHolders, countsYield, countsPrice}):
		return OtherNumber
	}
	return ""
}

func shared(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool {
		return x != "" && slices.ContainsFunc(b, func(y string) bool { return strings.EqualFold(x, y) })
	})
}

// explaining is a with the change its sentences explain. Only where they name who
// made it is it said whose number that is, of, so no other is surely the reason.
func (a Answer) explaining(of Thing, c Change, named bool) Answer {
	if named {
		c.Of = []string{of.Name, of.Key}
	}
	for i := range a.Says {
		a.Says[i].Change = c
	}
	return a
}
