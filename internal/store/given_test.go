package store

import (
	"slices"
	"testing"
	"time"
)

func TestWhatIsGivenIsFoundOnlyWhole(t *testing.T) {
	t.Parallel()
	n := Given{Is: "$1.28 million"}
	k := Given{Is: "21.3"}
	b := Given{Is: "Base"}
	for text, want := range map[string][]Given{
		"It paid $1.28 million, 11th.":          {n},
		"It paid $1.28 million.":                {n},
		"It paid $11.28 million.":               nil,
		"It paid $1.28 billion.":                nil,
		"It was 21.3.":                          {k},
		"It was 21.35 or 121.3 or 7,21.3.":      nil,
		"It was 121.3, then 21.3, after 21.34.": {k},
		"It runs on Base, by Coinbase.":         {b},
		"Coinbase runs Baseline.":               nil,
		"":                                      nil,
	} {
		if got := GivenIn(text, []Given{n, k, b, n}); !slices.Equal(got, want) {
			t.Errorf("%q has %+v, want %+v", text, got, want)
		}
	}
}

// The days of what is given are said as a reader needs them, and one whose site
// gives no day names none.
func TestWhatIsGivenSaysItsDays(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for want, n := range map[string]Given{
		"in the 30 days to 28 December 2026": {To: day, Days: 30},
		"on 28 December 2026":                {To: day},
		"in the last 30 days":                {Days: 30},
		"":                                   {},
	} {
		if got := n.When(); got != want {
			t.Errorf("%+v is of %q, want %q", n, got, want)
		}
	}
}
