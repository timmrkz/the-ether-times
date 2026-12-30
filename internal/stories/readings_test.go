package stories

import (
	"testing"
	"time"

	"ethertimes/internal/store"
)

// Two readings agree or disagree only of one thing, one measure and the same
// days. Whatever else differs, nobody can tell, and it is no contradiction.
func TestTwoReadingsAreHeldAgainstEachOther(t *testing.T) {
	t.Parallel()
	last := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	fees := store.Number{Of: "Alpha Fund", What: "fees on Ethereum", Much: "$1.73 million", To: last, Days: 30}
	for name, c := range map[string]struct {
		change func(n *store.Number)
		want   Agreement
	}{
		"the same":                       {func(*store.Number) {}, AgreeSame},
		"read at another hour":           {func(n *store.Number) { n.To = last.Add(13 * time.Hour) }, AgreeSame},
		"said rounded":                   {func(n *store.Number) { n.Much = "$1.7 million" }, AgreeSame},
		"written out":                    {func(n *store.Number) { n.Much = "$1,730,000" }, AgreeSame},
		"another amount":                 {func(n *store.Number) { n.Much = "$1.28 million" }, AgreeNot},
		"a little more, put right since": {func(n *store.Number) { n.Much = "$1.74 million" }, AgreeNot},
		"another thing's":                {func(n *store.Number) { n.Of, n.Much = "Omega Trust", "$1.28 million" }, AgreeUnknown},
		"nobody's":                       {func(n *store.Number) { n.Of = "" }, AgreeUnknown},
		"another measure":                {func(n *store.Number) { n.What = "value locked on Ethereum" }, AgreeUnknown},
		"over other days":                {func(n *store.Number) { n.Days, n.Much = 7, "$0.4 million" }, AgreeUnknown},
		"to the day after":               {func(n *store.Number) { n.To, n.Much = last.AddDate(0, 0, 1), "$1.8 million" }, AgreeUnknown},
		"a year before":                  {func(n *store.Number) { n.To = last.AddDate(-1, 0, 0) }, AgreeUnknown},
		"of no day":                      {func(n *store.Number) { n.To = time.Time{} }, AgreeUnknown},
		"in ETH":                         {func(n *store.Number) { n.Much = "1.73 million ETH" }, AgreeUnknown},
		"in percent":                     {func(n *store.Number) { n.Much = "1.73%" }, AgreeUnknown},
		"no amount":                      {func(n *store.Number) { n.Much = "" }, AgreeUnknown},
	} {
		other := fees
		c.change(&other)
		if got, back := Agree(fees, other), Agree(other, fees); got != c.want || back != c.want {
			t.Errorf("%s: %q and %q say %d, and %d the other way round, want %d", name, fees.Words(), other.Words(), got, back, c.want)
		}
	}
}
