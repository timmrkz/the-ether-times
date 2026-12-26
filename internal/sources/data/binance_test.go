package data

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/sources"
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
// with room for it, each span asked in milliseconds, both ends counted.
// A day later each asset's hours kept give the day it lacks, the close
// Binance's chart shows, so no daily candles and no call of opens are
// asked, and every call is one the room counted. An asset whose hours
// are not kept takes its day from the one call of opens.
func TestBinanceIsReadLikeTheOtherExchanges(t *testing.T) {
	t.Parallel()
	a := serve(t)
	before := binanceAt.Add(-24 * time.Hour)
	res, asked, _ := readRoom(t, a, binance, before, nil, nil, 0)
	if n := candleCalls(asked); n != 1 {
		t.Errorf("with no room, Binance was asked %d calls of candles", n)
	}
	for _, address := range asked {
		if !strings.HasPrefix(address, binanceAPI) && !strings.HasPrefix(address, "https://api.llama.fi/") && !strings.HasPrefix(address, "https://coins.llama.fi/") && address != ethbeatProjects {
			t.Errorf("Binance's read asked %s", address)
		}
	}
	// 37 assets against USDT, and ETH against bitcoin.
	if len(res.Map.Places) != 38 {
		t.Errorf("Binance lists %d of Ethereum's assets", len(res.Map.Places))
	}
	res, asked, _ = readSeen(t, a, binance, before, res.Map, nil)
	today, open := day(before), before.Truncate(time.Hour)
	for _, want := range []string{
		binanceAPI + "klines?symbol=ETHUSDT&interval=1d&limit=1000&startTime=" + ms(today.AddDate(0, 0, -999)) + "&endTime=" + ms(today),
		binanceAPI + "klines?symbol=ETHUSDT&interval=1h&limit=1000&startTime=" + ms(open.Add(-1000*time.Hour)) + "&endTime=" + ms(open.Add(-time.Second)),
	} {
		if !slices.Contains(asked, want) {
			t.Errorf("Binance was not asked %s", want)
		}
	}
	m := res.Map
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}
	days, hours := m.Series[eth.Key()], m.Series[hoursKey(eth)]
	if len(days.Values) != 998 || !days.Whole || !days.Day(len(days.Values)).Equal(today) || days.Unit != PriceUSDT {
		t.Errorf("ETH has %d days to %s, whole %v, in %s", len(days.Values), days.Day(len(days.Values)), days.Whole, days.Unit)
	}
	if len(hours.Values) != 975 || !hours.Whole || hours.Unit != PriceUSDT {
		t.Errorf("ETH has %d hours, whole %v, in %s", len(hours.Values), hours.Whole, hours.Unit)
	}
	for _, it := range res.Items {
		own, all, _ := strings.Cut(it.Text, "Over all markets")
		if !strings.HasPrefix(it.URL, "https://www.coingecko.com/en/coins/") || strings.Contains(own, "$") || !strings.Contains(all, "$") {
			t.Errorf("%q links to %s and says %q", it.Title, it.URL, it.Text)
		}
	}
	res, asked, _ = readRoom(t, a, binance, binanceAt, m, nil, 0)
	opens := asking(asked, "/ticker/tradingDay?")
	if len(opens) != 0 || hourCalls(asked) != len(m.Places) || candleCalls(asked) != hourCalls(asked) {
		t.Errorf("a day later, %d calls of opens, %d of hours and %d of daily candles", len(opens), hourCalls(asked), candleCalls(asked)-hourCalls(asked))
	}
	if s := res.Map.Series[eth.Key()]; len(s.Values) != len(days.Values)+1 || s.Values[len(s.Values)-1] != 1564.01 {
		t.Errorf("a day later, ETH has %d days, the last %v", len(s.Values), s.Values[len(s.Values)-1])
	}
	m.Series = maps.Clone(m.Series)
	delete(m.Series, hoursKey(eth))
	_, asked, _ = readRoom(t, a, binance, binanceAt, m, nil, 0)
	if opens := asking(asked, "/ticker/tradingDay?"); len(opens) != 1 || !strings.HasSuffix(opens[0], url.QueryEscape(`["ETHUSDT"]`)) {
		t.Errorf("with ETH's hours not kept, asked for opens %v", opens)
	}
}

// ms is the moment t as Binance is asked for it, in milliseconds.
func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// A price on Binance is in USDT, and its texts say so, as its chart does.
func TestBinancesPricesAreSaidInUSDT(t *testing.T) {
	if got := amount(1552.517, PriceUSDT); got != "1,552.52 USDT" {
		t.Errorf("a price in USDT is said %q", got)
	}
	if got := amount(1552.517, Price); got != "$1,552.52" {
		t.Errorf("a price in dollars is said %q", got)
	}
}

// Once Binance says its limit of requests is spent, a 429, the rest of
// the collection asks it nothing more, since Binance bans an address for
// longer each time it is asked on.
func TestALimitSpentEndsTheCalls(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readSeen(t, a, binance, binanceAt, nil, nil)
	m := res.Map
	m.Series = maps.Clone(m.Series)
	for _, p := range m.Places {
		delete(m.Series, hoursKey(p))
	}
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		return http.StatusTooManyRequests, "", strings.Contains(address, "&interval=1h&")
	}
	a.mu.Unlock()
	_, asked, _ := readRoom(t, a, binance, binanceAt, m, nil, plenty)
	if n := hourCalls(asked); n > pricesAtOnce {
		t.Errorf("after a 429, Binance was asked %d calls of hours", n)
	}
}

// The history is read only while the collection's room lasts, though
// the exchange answers slower than its pace, and what was read is kept,
// with no asset failed, for the next collection to go on from. Here each
// call of candles takes a second of the room.
func TestTheRoomEndsTheFill(t *testing.T) {
	t.Parallel()
	a := serve(t)
	var calls atomic.Int64
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		if strings.Contains(address, "/klines?") {
			calls.Add(1)
		}
		return 0, "", false
	}
	a.mu.Unlock()
	clock := func() time.Time { return binanceAt.Add(time.Duration(calls.Load()) * time.Second) }
	const lasts = 10 * time.Second
	room := sources.NewRoom(lasts, clock)
	res, asked, _ := readIn(t, a, binance, clock, nil, nil, room)
	if n := candleCalls(asked); n == 0 || n > int(lasts/time.Second)+1+pricesAtOnce {
		t.Errorf("with %v of room and a second a call, Binance was asked %d calls of candles", lasts, n)
	}
	// All the time went into the history, and the room says so: the
	// collection gives no other source room for it.
	if want := time.Duration(calls.Load()) * time.Second; room.Filled() != want {
		t.Errorf("the room was filled for %s, want %s", room.Filled(), want)
	}
	for _, v := range res.Walk {
		if v.Failed != "" {
			t.Errorf("%s failed: %s", v.Name, v.Failed)
		}
	}
	read := 0
	for _, s := range res.Map.Series {
		if len(s.Values) > 0 {
			read++
		}
	}
	if read == 0 {
		t.Error("what was read in the room was not kept")
	}
}
