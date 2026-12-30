package store

import (
	"slices"
	"testing"
	"time"
)

func TestANumberIsFoundOnlyWhole(t *testing.T) {
	t.Parallel()
	n := Number{Much: "$1.28 million"}
	k := Number{Much: "21.3"}
	for text, want := range map[string][]Number{
		"It paid $1.28 million, 11th.":          {n},
		"It paid $1.28 million.":                {n},
		"It paid $11.28 million.":               nil,
		"It paid $1.28 billion.":                nil,
		"It was 21.3.":                          {k},
		"It was 21.35 or 121.3 or 7,21.3.":      nil,
		"It was 121.3, then 21.3, after 21.34.": {k},
		"":                                      nil,
	} {
		if got := NumbersIn(text, []Number{n, k, n}); !slices.Equal(got, want) {
			t.Errorf("%q has %+v, want %+v", text, got, want)
		}
	}
}

func TestANumberIsSaidWhole(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for want, n := range map[string]Number{
		"Fund, fees on Ethereum: $2 million in the 30 days to 28 December 2026":      {Of: "Fund", What: "fees on Ethereum", Much: "$2 million", To: day, Days: 30},
		"Weekly transactions on Ink: 7.82 million in the 7 days to 28 December 2026": {Of: "Ink", What: "Weekly transactions on Ink", Much: "7.82 million", To: day, Days: 7},
		"Fund: $2 million on 28 December 2026":                                       {Of: "Fund", Much: "$2 million", To: day},
		"$2 million on 28 December 2026":                                             {Much: "$2 million", To: day},
	} {
		if got := n.Words(); got != want {
			t.Errorf("%+v is said as %q, want %q", n, got, want)
		}
	}
}
