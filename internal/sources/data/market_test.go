package data

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A fall of the whole market is one story, ETH's, not one for every
// token, issue 291: every asset of the recorded Coinbase fell as ETH did
// on 4 December 2026, but AAVE, which halved again four days later while
// the market rose. ETH's fall is told, and says how the market moved,
// AAVE's own is told, and no other token's is.
func TestAFallOfTheWholeMarketIsOneStory(t *testing.T) {
	t.Parallel()
	a := serve(t)
	raw, err := testdata.ReadFile("testdata/coinbase-candles.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]float64
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	halved := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC).Unix()
	for _, r := range rows {
		if int64(r[0]) >= halved {
			r[4] /= 2
		}
	}
	aave, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	a.instead = func(address string) (int, string, bool) {
		own := strings.Contains(address, "/products/AAVE-USD/candles?granularity=86400")
		return 0, string(aave), own
	}
	res, _, _ := readCoinbase(t, a, pricesAt, nil)
	var titles, texts []string
	for _, it := range res.Items {
		titles, texts = append(titles, it.Title), append(texts, it.Text)
	}
	if want := []string{"AAVE down 50 % in a day", "ETH at a record low of $1,413.68"}; !slices.Equal(titles, want) {
		t.Fatalf("told %q, want %q", titles, want)
	}
	for i, want := range []string{
		"The median of the 39 assets of Ethereum on Coinbase over the same time: -1 %.",
		"The median of the 39 assets of Ethereum on Coinbase over the same time: -42 %.",
	} {
		if !strings.HasSuffix(texts[i], want) {
			t.Errorf("%q says %q, want it to end %q", titles[i], texts[i], want)
		}
	}
}

// Most of a token's move is its own when the market moved by less than
// half as much, as growth, or the other way. The market is the middle of
// its assets, so one token's crash moves nobody else's, and with fewer
// than marketLeast assets priced at both ends nothing is held against
// it.
func TestATokensMoveIsHeldAgainstTheMarket(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	// of is n assets that each moved by c in the day from from, and one
	// that crashed.
	of := func(n int, c float64) market {
		m := market{{First: from, Values: []float64{10, 1}}}
		for range n {
			m = append(m, store.Series{First: from, Values: []float64{100, 100 * (1 + c)}})
		}
		return m
	}
	cases := []struct {
		name   string
		market market
		change float64
		want   bool
	}{
		{"a fall no larger than the market's, SKY on 4 December 2026", of(20, -0.17), -0.17, false},
		{"a fall mostly the market's, APE that day", of(20, -0.17), -0.27, false},
		{"a fall mostly its own", of(20, -0.17), -0.35, true},
		{"a rise as the market fell, STRK in that week", of(20, -0.18), 1.10, true},
		{"a fall as the market rose", of(20, 0.17), -0.17, true},
		{"a rise no larger than the market's", of(20, 0.2), 0.2, false},
		{"a rise mostly the market's", of(20, 0.2), 0.4, false},
		{"a rise mostly its own", of(20, 0.2), 0.5, true},
		{"the market stood still", of(20, 0), -0.08, true},
		{"nine assets are no market", of(8, -0.17), -0.17, true},
		{"ten are", of(9, -0.17), -0.17, false},
	}
	for _, c := range cases {
		if got := c.market.own(c.change, from, from.AddDate(0, 0, 1)); got != c.want {
			t.Errorf("%s: own %v, want %v", c.name, got, c.want)
		}
	}
	// An asset with no price at one of the two moments is no part of it.
	m := of(9, -0.17)
	if _, n, ok := m.move(from, from.AddDate(0, 0, 2)); ok || n != 0 {
		t.Errorf("the market moved to a day nobody has, over %d assets", n)
	}
	if _, n, ok := m.move(from.AddDate(0, 0, -1), from); ok || n != 0 {
		t.Errorf("the market moved from a day nobody has, over %d assets", n)
	}
	if got := of(8, -0.17).said("Coinbase", from, from.AddDate(0, 0, 1)); got != "" {
		t.Errorf("nine assets say %q", got)
	}
}
