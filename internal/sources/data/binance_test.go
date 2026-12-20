package data

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// binanceAt is when Binance's answers were recorded.
var binanceAt = time.Date(2026, 12, 20, 11, 46, 0, 0, time.UTC)

// Binance's products are those against USDT that traded in the last 24
// hours, named as on the other exchanges, ETH-USD: a product no longer
// traded, whose last 24 hours ended long ago, and one against another
// coin are none.
func TestBinanceListsWhatTradesAgainstUSDT(t *testing.T) {
	q, err := binanceQuotes(fixture(t, binanceTicker))
	if err != nil {
		t.Fatal(err)
	}
	if eth := q["ETH"]; eth.product != "ETH-USD" || !(eth.last > 1000) || !(eth.volume > 1e8) {
		t.Errorf("ETH is %+v", eth)
	}
	for _, gone := range []string{"EOS", "VEN", "BCC"} {
		if x, ok := q[gone]; ok {
			t.Errorf("%s, no longer traded, is listed: %+v", gone, x)
		}
	}
	for symbol, x := range q {
		if x.product != symbol+"-USD" || !product.MatchString(x.product) {
			t.Errorf("%s is listed as %+v", symbol, x)
		}
	}
	ticks, err := binanceTicks(fixture(t, binanceOpensAddress([]string{"ETH-USD"})))
	if err != nil {
		t.Fatal(err)
	}
	if eth := ticks["ETH-USD"]; eth.open != 1564.01 || eth.low != 0 || eth.high != 0 {
		t.Errorf("ETH's day is %+v", eth)
	}
	if got := binancePage("ETH-USD"); got != "https://www.binance.com/en/trade/ETH_USDT" {
		t.Errorf("ETH's page is %s", got)
	}
}

// Binance is read like the other exchanges, from its public market data
// alone: its history a call at a time with no room, back to the listing
// with room for it, and a day later what every asset opened at, in one
// call, which fills the day each lacks with no daily candles asked.
func TestBinanceIsReadLikeTheOtherExchanges(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, _ := readRoom(t, a, binance, binanceAt, nil, nil, 0)
	if n := candleCalls(asked); n != 1 {
		t.Errorf("with no room, Binance was asked %d calls of candles", n)
	}
	for _, address := range asked {
		if !strings.HasPrefix(address, binanceAPI) && !strings.HasPrefix(address, "https://api.llama.fi/") && !strings.HasPrefix(address, "https://coins.llama.fi/") {
			t.Errorf("Binance's read asked %s", address)
		}
	}
	if len(res.Map.Places) != 40 {
		t.Errorf("Binance lists %d of Ethereum's assets", len(res.Map.Places))
	}
	res, _, _ = readSeen(t, a, binance, binanceAt, res.Map, nil)
	m := res.Map
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}
	days, hours := m.Series[eth.Key()], m.Series[hoursKey(eth)]
	if len(days.Values) != 999 || !days.Whole || !days.Day(len(days.Values)).Equal(day(binanceAt)) {
		t.Errorf("ETH has %d days to %s, whole %v", len(days.Values), days.Day(len(days.Values)), days.Whole)
	}
	if len(hours.Values) < 990 || !hours.Whole {
		t.Errorf("ETH has %d hours, whole %v", len(hours.Values), hours.Whole)
	}
	for _, it := range res.Items {
		if !strings.HasPrefix(it.URL, "https://www.binance.com/en/trade/") {
			t.Errorf("%q links to %s", it.Title, it.URL)
		}
	}
	next := binanceAt.Add(24 * time.Hour)
	res, asked, _ = readRoom(t, a, binance, next, m, nil, 0)
	opens := slices.DeleteFunc(slices.Clone(asked), func(a string) bool { return !strings.Contains(a, "/ticker/tradingDay?") })
	if len(opens) != 1 || candleCalls(asked) != hourCalls(asked) {
		t.Errorf("a day later, %d calls of the day's opens and %d of daily candles", len(opens), candleCalls(asked)-hourCalls(asked))
	}
	if s := res.Map.Series[eth.Key()]; len(s.Values) != len(days.Values)+1 || s.Values[len(s.Values)-1] != 1564.01 {
		t.Errorf("a day later, ETH has %d days, the last %v", len(s.Values), s.Values[len(s.Values)-1])
	}
}
