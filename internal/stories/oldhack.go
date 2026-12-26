package stories

import (
	"math"
	"regexp"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/store"
)

// ListedHack is one hack of a list that says on which day it happened.
type ListedHack struct {
	Name string
	On   time.Time
	Lost float64
	Page string
}

// sameLoss is how far the loss a story tells may be off the list's and be
// the same, as a share of it: $26 million is Truebit's 26.4.
const sameLoss = 0.05

// OldHacks is what a list of hacks says of the hack the item news tells, one
// fact each that names the day, for DatesToAsk: those of days before now's
// fresh ones, by what was hit, in the headline, and what was taken, together. By
// the name alone 19 of 20 were wrong, since news of a project names its old
// hack or is of another. The two together met 2 of the 3,438 stories of 14 to
// 26 December 2026, Truebit's hack of January told as new and one that goes
// on from Initia's, so the model still says whether the news is that day's,
// see HappenedAsk.
func OldHacks(news store.Item, listed []ListedHack, now time.Time) []store.Fact {
	text := news.Title + "\n" + news.Text
	said, head := amounts(text), Headline(news)
	var out []store.Fact
	for _, h := range listed {
		if h.Lost <= 0 || !h.On.Before(store.FreshFrom(now)) || !namedAs(head, h.Name) {
			continue
		}
		for _, a := range said {
			if !a.percent && math.Abs(a.value-h.Lost) <= sameLoss*h.Lost {
				out = append(out, store.Fact{Quote: "DefiLlama lists the hack of " + h.Name + " on " + h.On.Format(dayWords) + ", with $" + num.Words(h.Lost) + " taken.", Page: h.Page})
				break
			}
		}
	}
	return out
}

// SpeaksOfLoss says it tells of a hack in any words, so its day is worth
// looking for in a list of them.
func SpeaksOfLoss(it store.Item) bool { return loss.MatchString(it.Title + "\n" + it.Text) }

// namedAs says text names name as whole words, with its capitals.
func namedAs(text, name string) bool {
	return strings.Contains(text, name) && regexp.MustCompile(`(?:^|[^\pL\pN])`+regexp.QuoteMeta(name)+`(?:$|[^\pL\pN])`).MatchString(text)
}
