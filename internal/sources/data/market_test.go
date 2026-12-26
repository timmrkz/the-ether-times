package data

import (
	"encoding/json"
	"math"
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
	a.past = func(coin string, at time.Time) float64 {
		if coin == "aave" && at.Unix() > halved {
			return pastPrice(coin, at) / 2
		}
		return pastPrice(coin, at)
	}
	res, _, _ := readCoinbase(t, a, pricesAt, nil)
	var titles, texts []string
	for _, it := range res.Items {
		titles, texts = append(titles, it.Title), append(texts, it.Text)
	}
	if want := []string{"ETH at a record low of $1,413.68", "AAVE down 50 % in a day"}; !slices.Equal(titles, want) {
		t.Fatalf("told %q, want %q", titles, want)
	}
	for i, want := range []string{
		"The median of the 37 assets of Ethereum on Coinbase over the same time: -42 %.",
		"The median of the 37 assets of Ethereum on Coinbase over the same time: -1 %.",
	} {
		if !strings.Contains(texts[i], want+" Over all markets it ") {
			t.Errorf("%q says %q, want it to say %q and the price of all markets", titles[i], texts[i], want)
		}
	}
	// Both were never seen in the two years before, 2.86. AAVE halved, 0.5
	// more, and a token's price is told 0.85 lower, so it is weighed by the
	// week beside a layer 2's numbers, where ETH's is not.
	for i, want := range []float64{2.86, 2.52} {
		if got := res.Items[i].Stands; math.Abs(got-want) > 0.005 {
			t.Errorf("%q stands %.2f, want %.2f", titles[i], got, want)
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

// On a day the market's fall explains the falls of three tokens or more,
// ETH's own is told though it stands out less than any story of a price
// must, or nothing would say the market fell, as on 20 November 2026.
// Here ETH's price crashed twice before, so its fall is not rare. A day
// that holds no token back leaves it untold.
func TestAMarketsFallIsToldThoughETHsIsNotRare(t *testing.T) {
	t.Parallel()
	raw, err := testdata.ReadFile("testdata/coinbase-candles.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]float64
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		switch time.Unix(int64(r[0]), 0).UTC().Format(time.DateOnly) {
		case "2026-06-01", "2026-06-02", "2026-06-03", "2026-03-01", "2026-03-02", "2026-03-03":
			r[4] /= 2.5
		}
	}
	eth, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	read := func(seen func(id string) bool) []store.Item {
		a := serve(t)
		a.instead = func(address string) (int, string, bool) {
			if strings.Contains(address, "/products/ETH-USD/candles?granularity=3600") {
				return 404, "", true
			}
			return 0, string(eth), strings.Contains(address, "/products/ETH-USD/candles?granularity=86400")
		}
		res, _, _ := readSeen(t, a, coinbase, pricesAt, nil, seen)
		return res.Items
	}
	got := read(nil)
	if len(got) != 1 || got[0].Title != "ETH down 12 % in a day" || got[0].Stands >= priceBar {
		t.Fatalf("told %+v, want ETH's fall alone, under the bar", got)
	}
	// The tokens' findings are told already, and ETH's is not.
	if got := read(func(id string) bool { return id != got[0].ID }); len(got) != 0 {
		t.Errorf("with no token held back, told %+v", got)
	}
}

// A record names no days, so a token's own fall to one is told by its
// last day too: alone and large, it is news though the market fell all
// month, and small it is the market's.
func TestATokenThatCrashesAloneToARecordIsItsOwn(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	// series is a token at 100 that moved by month in the days to the
	// last but one, and by last on the last.
	series := func(month, last float64) store.Series {
		s := store.Series{First: first}
		for i := range quiet {
			s.Values = append(s.Values, 100*(1+month*float64(i)/float64(quiet-1)))
		}
		s.Values = append(s.Values, s.Values[quiet-1]*(1+last))
		return s
	}
	var m market
	for range marketLeast {
		m = append(m, series(-0.18, 0))
	}
	for _, c := range []struct {
		name        string
		month, last float64
		want        bool
	}{
		{"a crash alone after a month it held", 0, -0.15, true},
		{"a crash alone after a month it fell with the market", -0.18, -0.15, true},
		{"a small fall after a month it fell with the market", -0.18, -0.02, false},
	} {
		s := series(c.month, c.last)
		if got := m.ownDays(Finding{Rule: RuleRecord, At: quiet, Series: s}); got != c.want {
			t.Errorf("%s: own %v, want %v", c.name, got, c.want)
		}
	}
}

// Kraken's hours are read for a few assets at a Collect, so a move of
// hours is held against the days it was in, today's by the exchange's
// last prices, when they are too few to say how the market moved.
func TestAFewAssetsHoursAreHeldAgainstTheDays(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	var days market
	for range marketLeast {
		days = append(days, upTo(store.Series{First: today.AddDate(0, 0, -2), Values: []float64{100, 100}}, today, 83))
	}
	hours := market{{First: today, Step: time.Hour, Values: []float64{100, 100, 100, 100, 100, 83}}}
	fell := func(c float64) hourMove { return hourMove{at: today.Add(6 * time.Hour), hours: 4, change: c} }
	if hours.ownHours(fell(-0.17), days) {
		t.Error("a fall as large as the market's that day is the token's own")
	}
	if !hours.ownHours(fell(-0.40), days) {
		t.Error("a fall mostly its own is the market's")
	}
	// A series that ends before yesterday takes no price of today.
	old := store.Series{First: today.AddDate(0, 0, -5), Values: []float64{100}}
	if got := upTo(old, today, 83); len(got.Values) != 1 {
		t.Errorf("a series that ends on %v took today's price: %v", old.First, got.Values)
	}
}
