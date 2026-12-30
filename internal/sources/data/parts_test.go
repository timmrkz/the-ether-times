package data

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// amountSaid is an amount in a text: dollars, coins, gas, and a count written
// short.
var amountSaid = regexp.MustCompile(`\$\d[\d.,]*\d(?: (?:million|billion))?|\b\d(?:[\d.,]*\d)?(?:k\b| million(?: ETH)?| billion| ETH\b| gwei| USDT)`)

// noReading is where a text states an amount that is where nothing stood: a round
// number that was passed, a rule of Ethereum's, and how much more it became.
var noReading = regexp.MustCompile(`never (?:over|under) [^.]*|passed \S+ (?:million|billion)?|started from \S+ \S+|rewards, up to \S+ ETH|[+-]\d\S* ETH`)

// keptApart fails when a number kept of text is not one it writes, or stands with
// no owner or no word for what is counted, and when text states an amount that is
// not kept: whoever adds a reader that tells a number and keeps no parts of it
// sees it here.
func keptApart(t *testing.T, text string, numbers []store.Number) {
	t.Helper()
	left := text
	for _, n := range numbers {
		if n.Of == "" || n.What == "" || len(store.NumbersIn(text, []store.Number{n})) != 1 {
			t.Errorf("%+v is kept of %q", n, text)
		}
		left = strings.ReplaceAll(left, n.Much, "")
	}
	if lost := amountSaid.FindAllString(noReading.ReplaceAllString(left, ""), -1); len(numbers) == 0 || len(lost) > 0 {
		t.Errorf("%q is told and kept with no parts, of %q", lost, text)
	}
}

// Every line a reader writes keeps the parts of its numbers.
func TestWhatIsWrittenIsKept(t *testing.T) {
	t.Parallel()
	var p parts
	c := p.of("Ink", "Weekly transactions on Ink")
	if c.on("5 million", askedOn, week) != "5 million" || (counter{}).on("4 million", askedOn, week) != "4 million" {
		t.Error("a number is not written as it was given")
	}
	c.as(aUsualDay).on("1 million", askedOn, 0)
	want := []store.Number{
		{Of: "Ink", What: "transactions on Ink", Much: "5 million", To: askedOn, Days: week},
		{Of: "Ink", What: "transactions on Ink", Much: "1 million", To: askedOn, As: aUsualDay},
	}
	// A mean says so beside what is counted, and one day of it does not.
	means := p.of("Ink", "Throughput of Ink, weekly average")
	means.on("3 Mgas/s", askedOn, 0)
	means.as("").on("4 Mgas/s", askedOn, 0)
	want = append(want, store.Number{Of: "Ink", What: "Throughput of Ink", Much: "3 Mgas/s", To: askedOn, As: aWeeksMean}, store.Number{Of: "Ink", What: "Throughput of Ink", Much: "4 Mgas/s", To: askedOn})
	if !slices.Equal(p.numbers, want) {
		t.Errorf("kept %+v, want %+v", p.numbers, want)
	}
}
