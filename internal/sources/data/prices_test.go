package data

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// noWait is a Reader's Wait that holds nothing, so a test asks an
// exchange as fast as the recorded APIs answer.
func noWait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

// pricesAt is when the answers of Coinbase and of DefiLlama's assets were
// recorded, and pricesSince the start of the window read from them: ETH
// fell to its lowest on 4 December 2026.
var (
	pricesAt    = time.Date(2026, 12, 18, 13, 32, 0, 0, time.UTC)
	pricesSince = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
)

// readCoinbase reads Coinbase from the recorded APIs at now, from the map
// m, and gives what it found, the addresses it asked and the waits it
// kept between them.
func readCoinbase(t *testing.T, a *apis, now time.Time, m *store.Map) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readVenue(t, a, coinbase, now, m)
}

// readVenue is readCoinbase for the venue st.
func readVenue(t *testing.T, a *apis, st site, now time.Time, m *store.Map) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readSeen(t, a, st, now, m, nil)
}

// readSeen is readVenue with the items told already, seen, with room
// for every call, so a history is read whole at once.
func readSeen(t *testing.T, a *apis, st site, now time.Time, m *store.Map, seen func(id string) bool) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readRoom(t, a, st, now, m, seen, plenty)
}

// plenty is room for every call a venue's history takes.
const plenty = time.Hour

// readRoom is readSeen with the time the collection's slowest other
// source takes, room.
func readRoom(t *testing.T, a *apis, st site, now time.Time, m *store.Map, seen func(id string) bool, room time.Duration) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readClock(t, a, st, func() time.Time { return now }, m, seen, room)
}

// readClock is readRoom with a clock of the test's, now.
func readClock(t *testing.T, a *apis, st site, now func() time.Time, m *store.Map, seen func(id string) bool, room time.Duration) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readIn(t, a, st, now, m, seen, sources.NewRoom(room, now))
}

// readIn is readClock in a room of the test's, which it can then ask.
func readIn(t *testing.T, a *apis, st site, now func() time.Time, m *store.Map, seen func(id string) bool, room *sources.Room) (sources.Result, []string, []time.Duration) {
	t.Helper()
	c := sources.Client()
	c.Transport = to{a.Server}
	var mu sync.Mutex
	var waits []time.Duration
	r := Reader{Client: c, Now: now, Rand: rand.New(rand.NewPCG(1, 1)),
		Wait: func(ctx context.Context, d time.Duration) error {
			mu.Lock()
			waits = append(waits, d)
			mu.Unlock()
			return ctx.Err()
		}}
	a.mu.Lock()
	before := len(a.asked)
	a.mu.Unlock()
	req := sources.Request{Source: store.Source{Kind: store.KindData, Address: st.Address}, Since: pricesSince, Map: m, Briefs: 3, Seen: seen, Room: room}
	res, err := r.Read(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return res, slices.Clone(a.asked[before:]), waits
}

// hourCalls is how many calls of asked are for hourly candles.
func hourCalls(asked []string) int {
	n := 0
	for _, a := range asked {
		if strings.Contains(a, "granularity=3600") || strings.Contains(a, "interval=60&") || strings.HasSuffix(a, "interval=60") || strings.Contains(a, "&interval=1h&") {
			n++
		}
	}
	return n
}

// candleCalls is how many of the addresses asked an exchange for
// candles.
func candleCalls(asked []string) int {
	n := 0
	for _, a := range asked {
		if strings.Contains(a, "/candles?") || strings.Contains(a, "/OHLC?") || strings.Contains(a, "/klines?") {
			n++
		}
	}
	return n
}

// Coinbase is read for every asset DefiLlama counts as Ethereum's that it
// lists: the first time each asset's whole history, a call for every 300
// days, and its hours of the last year, a call for every 300 hours, then
// only the hours a collection lacks, which hold the day it lacks, and
// none on a day already read. Its calls keep apart under Coinbase's
// limit, and ETH's fall to its lowest on 4 December is told. Once that
// is told, its fall of 9 % in the 4 hours to 01:00 UTC on 5 December is,
// one finding an asset at a time, both linked to its page on Coinbase.
func TestPricesAreKeptAndOnlyTheMissingDaysAsked(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, waits := readCoinbase(t, a, pricesAt, nil)
	m := res.Map
	if len(m.Places) < 30 {
		t.Fatalf("%d assets mapped: %+v", len(m.Places), m.Places)
	}
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}.Key()
	if !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == eth }) {
		t.Fatalf("ETH is not mapped: %+v", m.Places)
	}
	last := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	lastHour := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	for _, p := range m.Places {
		s, h := m.Series[p.Key()], m.Series[hoursKey(p)]
		if !p.Visited || p.Failed != "" || len(s.Values) != 730 || !s.Day(len(s.Values)-1).Equal(last) {
			t.Errorf("%s: %+v, %d days to %s", p.Name, p, len(s.Values), s.Day(len(s.Values)-1))
		}
		// The recorded year begins on 9 December 2025, inside the year
		// asked for.
		if h.Step != time.Hour || len(h.Values) < 8000 || len(h.Values) > hoursKept || !h.Day(len(h.Values)-1).Equal(lastHour) {
			t.Errorf("%s: %d hours to %s", p.Name, len(h.Values), h.Day(len(h.Values)-1))
		}
	}
	// Two years of days are three calls of 300 days at most, the last
	// giving fewer than half, so none goes further back, and a year and
	// a day of hours 30 calls of 300.
	calls := candleCalls(asked)
	if calls != 33*len(m.Places) {
		t.Errorf("%d calls for candles, want %d", calls, 33*len(m.Places))
	}
	// Each asset is asked for its own product, the recorded answer
	// being ETH's whatever is asked.
	for _, p := range m.Places {
		if n := candleCalls(slices.DeleteFunc(slices.Clone(asked), func(a string) bool { return !strings.Contains(a, "/products/"+p.Subject+"/") })); n != 33 {
			t.Errorf("%s asked for its candles %d times", p.Subject, n)
		}
	}
	if len(waits) != calls-1 || slices.Max(waits) != time.Duration(calls-1)*coinbase.venue.every {
		t.Errorf("%d waits up to %s for %d calls", len(waits), slices.Max(waits), calls)
	}
	ethItem := func(res sources.Result) *store.Item {
		t.Helper()
		var told *store.Item
		for i, it := range res.Items {
			if it.Kind != "finding" || it.Section != "defi" || it.Stands < priceBar || !strings.HasPrefix(it.URL, "https://www.coingecko.com/en/coins/") {
				t.Errorf("item %+v", it)
			}
			if it.Place == eth && told != nil {
				t.Errorf("ETH told twice: %q and %q", told.Title, it.Title)
			}
			if it.Place == eth {
				told = &res.Items[i]
			}
		}
		return told
	}
	low := ethItem(res)
	if low == nil || low.URL != "https://www.coingecko.com/en/coins/ethereum" || !strings.Contains(low.Title, "ETH") || !strings.Contains(low.Text, "4 December 2026") {
		t.Fatalf("ETH's low is not told: %+v", low)
	}

	// Later the same day every day is read already: nothing is asked.
	// With the low told, the fall in 4 hours stands out most.
	res, asked, _ = readSeen(t, a, coinbase, pricesAt.Add(6*time.Hour), m, func(id string) bool { return id == low.ID })
	if len(asked) != 0 {
		t.Errorf("asked %v with every day read", asked)
	}
	hour := ethItem(res)
	if hour == nil || hour.URL != "https://www.coingecko.com/en/coins/ethereum" || hour.Title != "ETH down 9 % in 4 hours" ||
		hour.Text != "ETH fell 9 % on Coinbase, from $1,535.56 to $1,392.50, in the 4 hours to 01:00 UTC on 5 December 2026. A fall this large over 4 hours came on no day of the 353 days before. The median of the 37 assets of Ethereum on Coinbase over the same time: -9 %. Over all markets it went from $1,535.56 to $1,392.50 in that time, -9 %, by the prices DefiLlama keeps." ||
		!hour.At.Equal(time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC)) || hour.Series == nil || !hour.Series.Day(len(hour.Series.Values)-1).Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("ETH's fall in 4 hours is not told: %+v", hour)
	}
	if want := math.Log10(353) + 1 - 1392.50/1535.56; math.Abs(hour.Stands-want) > 0.001 || hour.Stands >= low.Stands {
		t.Errorf("the fall in 4 hours stands %.3f, want %.3f, under the low's %.3f", hour.Stands, want, low.Stands)
	}
	// With both told, no other 4 hours of the same fall are told, only
	// the next leg down, 12 hours later, the largest fall in an hour of
	// the year.
	res, _, _ = readSeen(t, a, coinbase, pricesAt.Add(6*time.Hour), m, func(id string) bool { return id == low.ID || id == hour.ID })
	if next := ethItem(res); next == nil || next.Title != "ETH down 7 % in an hour" || !next.At.Equal(time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC)) {
		t.Errorf("after the fall in 4 hours, told %+v", next)
	}
	// The next day each asset is asked for the hours it lacks, whose
	// last of 18 December closes the day, and DefiLlama for nothing,
	// since the map is not due.
	res, asked, _ = readCoinbase(t, a, pricesAt.AddDate(0, 0, 1), res.Map)
	if len(asked) != len(m.Places) || candleCalls(asked) != len(asked) {
		t.Errorf("asked %d addresses the next day: %v", len(asked), asked)
	}
	for _, address := range asked {
		if !strings.Contains(address, "granularity=3600&start=2026-12-18T13:00:00Z&end=2026-12-19T12:59:59Z") {
			t.Errorf("asked %s, want only the hours since", address)
		}
	}
	s, h := res.Map.Series[eth], res.Map.Series[hoursKey(store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"})]
	if i := int(time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC).Sub(h.First) / time.Hour); len(s.Values) != 731 || s.Values[730] != h.Values[i] {
		t.Errorf("ETH has %d days, the last %v, its hour to midnight %v", len(s.Values), s.Values[len(s.Values)-1], h.Values[i])
	}
	if !h.Day(len(h.Values) - 1).Equal(lastHour.AddDate(0, 0, 1)) {
		t.Errorf("ETH's hours end at %s", h.Day(len(h.Values)-1))
	}
	// A day on, ETH's hours cannot be read: its day is asked by itself,
	// and the hours it had are kept, but for the day gone out of the year.
	a.mu.Lock()
	a.broken = map[string]int{"https://api.exchange.coinbase.com/products/ETH-USD/candles?granularity=3600&start=2026-12-19T13:00:00Z&end=2026-12-20T12:59:59Z": http.StatusBadGateway}
	a.mu.Unlock()
	res, asked, _ = readCoinbase(t, a, pricesAt.AddDate(0, 0, 2), res.Map)
	if !slices.Contains(asked, "https://api.exchange.coinbase.com/products/ETH-USD/candles?granularity=86400&start=2026-12-19T00:00:00Z&end=2026-12-19T00:00:00Z") {
		t.Errorf("ETH's day is not asked by itself: %v", asked)
	}
	for _, p := range res.Map.Places {
		if p.Failed != "" {
			t.Errorf("%s failed: %s", p.Name, p.Failed)
		}
	}
	if got := res.Map.Series[hoursKey(store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"})]; len(got.Values) != len(h.Values)-24 {
		t.Errorf("ETH's hours went from %d to %d", len(h.Values), len(got.Values))
	}
}

// sawtooth is a price that rises 12 % in a day every tenth day and eases
// back over the nine after, for days days.
func sawtooth(days int) store.Series {
	v := make([]float64, days)
	x := 100.0
	for i := range v {
		if i%10 == 0 {
			x *= 1.12
		} else {
			x /= math.Pow(1.12, 1.0/9)
		}
		v[i] = x
	}
	return store.Series{First: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Unit: Price, Values: v}
}

// A price that often jumps 12 % in a day and never falls as far: a fall
// of 12 % is rare and told, the same rise is not, since rises and falls
// are counted apart, as Tim asked on 18 December 2026. Counted together,
// the fall would look as common as the rises.
func TestRisesAndFallsAreCountedApart(t *testing.T) {
	daily := prices
	daily.spans = []int{1}
	s := sawtooth(800)
	i := len(s.Values) - 1
	s.Values[i] = s.Values[i-1] * 0.88
	fall, ok := move(s.Values, i, daily)
	if !ok || fall.Change > 0 || fall.Days != 1 {
		t.Fatalf("a fall of 12 %% is no rare move: %+v %v", fall, ok)
	}
	fall.Series, fall.rules, fall.Day = s, daily, s.Day(i)
	together := daily
	together.apart = false
	if _, ok := move(s.Values, i, together); ok {
		t.Error("counted with the rises, the fall is rare")
	}
	if x := fall.stands(0); x < priceBar {
		t.Errorf("the fall stands %.2f, under the bar %.1f", x, priceBar)
	}
	if !strings.Contains(textOf(fall, "A token"), "A fall this large") {
		t.Errorf("a fall is told as %q", textOf(fall, "A token"))
	}
	s.Values = slices.Clone(s.Values)
	s.Values[i] = s.Values[i-1] * 1.12
	if rise, ok := move(s.Values, i, daily); ok {
		t.Errorf("a rise as common as every tenth day is rare: %+v", rise)
	}
}

// ethDays is ETH's daily closes on Coinbase, as recorded.
func ethDays(t testing.TB) store.Series {
	t.Helper()
	points, err := parseCoinbaseCandles(fixture(t, coinbaseCandles("ETH-USD", time.Time{}, time.Time{})))
	if err != nil {
		t.Fatal(err)
	}
	return Daily(points, Price)
}

// ETH's days of double digits are told on the day itself, the one-day
// span weighed beside the week and the 30 days, though a fall of the 30
// days was told days before: a fall of 14.9 % on 5 February 2026 and a
// rise of 17.5 % on 19 August 2026. A finding told already gives way to
// the next that stands out most.
func TestADaysCrashIsToldOnItsDay(t *testing.T) {
	all := ethDays(t)
	for _, tc := range []struct {
		day    time.Time
		change float64
	}{
		{time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC), -0.149},
		{time.Date(2026, 8, 19, 0, 0, 0, 0, time.UTC), 0.175},
	} {
		s := all
		s.Values = s.Values[:int(tc.day.Sub(s.First)/(24*time.Hour))+1]
		none := func(Finding) bool { return false }
		f, ok := strongest(s, tc.day, prices, none)
		if !ok || f.Rule != RuleMove || f.Days != 1 || math.Abs(f.Change-tc.change) > 0.001 || f.stands(0) < priceBar {
			t.Errorf("%s: %+v, standing %.2f", tc.day.Format(time.DateOnly), f, f.stands(0))
		}
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	low, ok := strongest(all, from, prices, func(Finding) bool { return false })
	if !ok || !low.Day.Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the strongest of December is %+v", low)
	}
	next, ok := strongest(all, from, prices, func(f Finding) bool { return f.Day.Equal(low.Day) && f.Rule == low.Rule })
	if ok && next.Day.Equal(low.Day) && next.Rule == low.Rule {
		t.Errorf("the low told already is given again: %+v", next)
	}
}

// fromFixture is fetch for remapPrices: each address's recorded answer,
// cut the way the site keeps it, and for DefiLlama's prices the recorded
// answer changed by change.
func fromFixture(t *testing.T, change func([]byte) []byte) func(string) ([]byte, error) {
	return func(address string) ([]byte, error) {
		doc := fixture(t, address)
		if k, ok := coinbase.kept[address]; ok {
			return k.cut(doc)
		}
		if strings.HasPrefix(address, llamaPrices) {
			return change(doc), nil
		}
		return doc, nil
	}
}

// The assets are ETH, the tokens of the apps that hold most of what they
// hold on Ethereum and the chains on it, and the tokens of those chains:
// never an exchange's, a bridge's or another chain's. An asset whose
// symbol Coinbase lists at a price far from DefiLlama's is another
// token of that symbol and is not read.
func TestAssetsAreEthereumsAndPricedAlike(t *testing.T) {
	fetch := fromFixture(t, func(doc []byte) []byte { return doc })
	assets, err := ethereumAssets(mustFetch(t, fetch, llamaAll), mustFetch(t, fetch, llamaChains), mustFetch(t, fetch, llamaChainTokens), mustFetch(t, fetch, ethbeatProjects))
	if err != nil {
		t.Fatal(err)
	}
	for id, symbol := range map[string]string{"ethereum": "ETH", "aave": "AAVE", "lido-dao": "LDO", "arbitrum": "ARB", "optimism": "OP", "mantle": "MNT"} {
		if assets[id].symbol != symbol {
			t.Errorf("%s is %+v, want %s", id, assets[id], symbol)
		}
	}
	for _, id := range []string{"okb", "solana", "binancecoin", "axelar", "wormhole"} {
		if a, ok := assets[id]; ok {
			t.Errorf("%s is an asset of Ethereum: %+v", id, a)
		}
	}
	// Movement left Ethereum for a chain of its own and DefiLlama still has
	// it as a layer 2, Bitget's token is Morph's by DefiLlama too, and Lisk,
	// Blast and Degen Chain ended. Of the layer 2s that run, ETHBEAT names
	// Mode's token and not MegaETH's, which bears its name.
	for _, id := range []string{"movement", "bitget-token", "lisk", "blast", "degen-base"} {
		if a, ok := assets[id]; ok {
			t.Errorf("%s is no layer 2's token, and is an asset of Ethereum: %+v", id, a)
		}
	}
	for id, symbol := range map[string]string{"mode": "MODE", "starknet": "STRK", "megaeth": "MEGA", "zora": "ZORA"} {
		if assets[id].symbol != symbol {
			t.Errorf("%s is %+v, want %s", id, assets[id], symbol)
		}
	}
	m := &store.Map{}
	if err := coinbase.remapPrices(fetch, m, 3); err != nil {
		t.Fatal(err)
	}
	aave := store.Place{Kind: "price", Subject: "AAVE-USD", Name: "AAVE"}.Key()
	if !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == aave }) {
		t.Fatalf("AAVE is not mapped: %+v", m.Places)
	}
	// DefiLlama's AAVE at twice its price: Coinbase's AAVE is not it.
	doubled := fromFixture(t, func(doc []byte) []byte {
		var v struct {
			Coins map[string]map[string]float64 `json:"coins"`
		}
		if err := decode(doc, &v); err != nil {
			t.Fatal(err)
		}
		v.Coins["coingecko:aave"]["price"] *= 2
		return mustJSON(t, v)
	})
	before := len(m.Places)
	if err := coinbase.remapPrices(doubled, m, 4); err != nil {
		t.Fatal(err)
	}
	if len(m.Places) != before-1 || slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == aave }) {
		t.Errorf("AAVE priced apart is mapped, %d places of %d", len(m.Places), before)
	}
}

func mustFetch(t *testing.T, fetch func(string) ([]byte, error), address string) []byte {
	t.Helper()
	doc, err := fetch(address)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// Calls asked of a venue from several goroutines at once each take a
// moment of their own, every apart, whatever their order.
func TestAPacerKeepsCallsApart(t *testing.T) {
	now := pricesAt
	var mu sync.Mutex
	var waits []time.Duration
	p := &pacer{every: time.Second / 8}
	clock := func() time.Time { return now }
	wait := func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		return ctx.Err()
	}
	var wg sync.WaitGroup
	for range 9 {
		wg.Go(func() {
			if err := p.take(context.Background(), clock, wait); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	slices.Sort(waits)
	for i, d := range waits {
		if d != time.Duration(i+1)*p.every {
			t.Fatalf("waits %v", waits)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.take(ctx, clock, wait); err == nil {
		t.Error("a call ended before its moment is taken")
	}
}

// FuzzPriceAnswers feeds every reader of the answers an exchange's assets
// are made from bytes no API would send: Coinbase's last day of every
// product, Kraken's ticker, list of pairs and opens, Binance's last 24
// hours and day of every product, DefiLlama's
// protocols, index and prices. What they read are
// products, symbols and IDs the reader can ask for, and prices.
func FuzzPriceAnswers(f *testing.F) {
	for _, address := range []string{coinbase.venue.stats, llamaAll, llamaChains, llamaChainTokens, llamaPrices, krakenTicker, krakenPairs, krakenTicker + "?pair=ETH/USD", binanceTicker, binanceOpensAddress([]string{"ETH-USD"})} {
		b := fixture(f, address)
		f.Add(b[:min(len(b), 4096)])
	}
	f.Add([]byte(`{"ETH-USD":{"stats_24hour":{"last":"1e308","volume":"5"}},"X-USD":{"stats_24hour":{"last":"NaN","volume":"1"}}}`))
	f.Add([]byte(`[{"name":"A","symbol":"A","gecko_id":"a","category":"Dexs","tvl":2e8,"chainTvls":{"Ethereum":2e8,"Ethereum-borrowed":1e9}}]`))
	// The answer beside the bytes is two pairs of Kraken's, so each run
	// reads a few hundred bytes, not the whole recorded list.
	pairs := []byte(`{"error":[],"result":{"XETHZUSD":{"wsname":"ETH/USD","quote":"ZUSD","status":"online"},"AAVEUSD":{"wsname":"AAVE/USD","quote":"ZUSD","status":"online"}}}`)
	ticker := []byte(`{"error":[],"result":{"XETHZUSD":{"c":["1485.9","3.2"],"v":["10","35887.1"],"o":"1435.43"},"AAVEUSD":{"c":["93.6","1"],"v":["5","900"],"o":"91.6"}}}`)
	f.Add(pairs)
	f.Add(ticker)
	// A range whose low is above its high is no range.
	f.Add([]byte(`{"error":[],"result":{"ETH/USD":{"c":["2","1"],"v":["1","1"],"o":"2","l":["1","9"],"h":["1","2"]}}}`))
	// A cross is ticked by its own name on each exchange.
	f.Add([]byte(`{"error":[],"result":{"ETH/BTC":{"c":["0.03","1"],"v":["1","1"],"o":"0.03","l":["0.029","0.029"],"h":["0.031","0.031"]}}}`))
	f.Add([]byte(`[{"symbol":"ETHBTC","openPrice":"0.03100000"},{"symbol":"ETHUSDT","openPrice":"2950.1"}]`))
	// traded is a product the reader asks a ticker for: one against the
	// dollar, or a cross.
	traded := func(name string) bool {
		return product.MatchString(name) || slices.ContainsFunc(crosses, func(p store.Place) bool { return p.Subject == name })
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		if q, err := coinbaseQuotes(doc); err == nil {
			for symbol, x := range q {
				if !product.MatchString(x.product) || !strings.HasPrefix(x.product, symbol+"-") || !(x.last > 0) || x.last > maxValue {
					t.Fatalf("quote %s %+v", symbol, x)
				}
			}
		}
		// Kraken's quotes are read from two answers, each given the bytes
		// in turn beside the other's recorded answer.
		for _, q := range []func() (map[string]quote, error){
			func() (map[string]quote, error) { return krakenQuotes(doc, pairs) },
			func() (map[string]quote, error) { return krakenQuotes(ticker, doc) },
		} {
			if got, err := q(); err == nil {
				for symbol, x := range got {
					if !product.MatchString(x.product) || x.product != symbol+"-USD" || !(x.last > 0) || x.last > maxValue {
						t.Fatalf("quote %s %+v", symbol, x)
					}
				}
			}
		}
		// What a site keeps of Kraken's list of pairs reads as the list
		// itself does.
		if cut, err := krakenPairsCut(doc); err == nil {
			whole, err1 := krakenQuotes(ticker, doc)
			kept, err2 := krakenQuotes(ticker, cut)
			if (err1 == nil) != (err2 == nil) || !maps.Equal(whole, kept) {
				t.Fatalf("the list of pairs reads %v, %v, and kept %v, %v", whole, err1, kept, err2)
			}
		}
		if q, err := binanceQuotes(doc); err == nil {
			for symbol, x := range q {
				if !product.MatchString(x.product) || x.product != symbol+"-USD" || !(x.last > 0) || x.last > maxValue {
					t.Fatalf("quote %s %+v", symbol, x)
				}
			}
		}
		if ticks, err := binanceTicks(doc); err == nil {
			for name, x := range ticks {
				ok := func(v float64) bool { return v == 0 || v > 0 && v <= maxValue }
				if !traded(name) || !ok(x.open) || x.low != 0 || x.high != 0 {
					t.Fatalf("tick %s %+v", name, x)
				}
			}
		}
		if ticks, err := krakenTicks(doc); err == nil {
			for name, x := range ticks {
				ok := func(v float64) bool { return v == 0 || v > 0 && v <= maxValue }
				if !traded(name) || !ok(x.open) || !ok(x.low) || !ok(x.high) || x.low > x.high {
					t.Fatalf("tick %s %+v", name, x)
				}
			}
		}
		if p, err := parseLlamaPrices(doc); err == nil {
			for _, x := range p {
				if !(x > 0) || x > maxValue {
					t.Fatalf("price %v", x)
				}
			}
		}
		cut, err := protocolsCut(doc)
		if err != nil {
			cut = doc
		}
		index, err := assetsIndexCut(doc)
		if err != nil {
			index = doc
		}
		// What is kept of ETHBEAT's projects reads as they do.
		if kept, err := runningCut(doc); err == nil {
			if _, err := layerTokens(kept); err != nil {
				t.Fatalf("what is kept of ETHBEAT's projects cannot be read: %v", err)
			}
		}
		if assets, err := ethereumAssets(cut, index, doc, doc); err == nil {
			for id, a := range assets {
				if id != a.gecko || !gecko.MatchString(a.gecko) || !symbolOK.MatchString(a.symbol) || a.name == "" {
					t.Fatalf("asset %+v", a)
				}
			}
		}
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Kraken is read for the assets it lists the same way, but for its
// history: it gives only an asset's newest 720 days, so the first read
// with room for it asks once an asset and starts there. A day later its
// ticker says what every asset opened at today, yesterday's close, in
// one call, and no asset asks for its days. When that call fails, each
// asks for its own. Its hours, only its newest 720, are asked a few a
// collection, as many as fit in the time the slowest other source
// takes, and calm ones only with room.
func TestKrakenAsksOnceADayForEveryAsset(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, waits := readVenue(t, a, kraken, pricesAt, nil)
	m := res.Map
	if len(m.Places) < 30 {
		t.Fatalf("%d assets mapped: %+v", len(m.Places), m.Places)
	}
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}.Key()
	last := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	for _, p := range m.Places {
		s := m.Series[p.Key()]
		if p.Failed != "" || len(s.Values) < 700 || !s.Day(len(s.Values)-1).Equal(last) {
			t.Errorf("%s: %+v, %d days to %s", p.Name, p, len(s.Values), s.Day(len(s.Values)-1))
		}
	}
	hours := hourCalls(asked)
	if days := candleCalls(asked) - hours; days != len(m.Places) || hours != len(m.Places) || len(asked) != days+hours+9 {
		t.Errorf("%d calls for days of %d assets, %d for hours, %d in all: %v", days, len(m.Places), hours, len(asked), asked)
	}
	aave := m.Places[0]
	if h := m.Series[hoursKey(aave)]; aave.Name != "AAVE" || len(h.Values) < 600 || !h.Day(len(h.Values)).Equal(pricesAt.Truncate(time.Hour)) {
		t.Errorf("%s's hours: %d to %s", aave.Name, len(h.Values), h.Day(len(h.Values)))
	}
	if slices.Max(waits) != time.Duration(2*len(m.Places))*kraken.venue.every {
		t.Errorf("waits up to %s for %d calls", slices.Max(waits), 2*len(m.Places)+2)
	}
	if !slices.ContainsFunc(res.Items, func(it store.Item) bool {
		return it.Place == eth && it.URL == "https://www.coingecko.com/en/coins/ethereum"
	}) {
		t.Errorf("ETH's low is not told: %+v", res.Items)
	}

	next := pricesAt.AddDate(0, 0, 1)
	// With no room, the ticker alone: every asset's hours are calm.
	day, asked, _ := readRoom(t, a, kraken, next, m, nil, 0)
	if len(asked) != 1 || !strings.HasPrefix(asked[0], krakenTicker+"?pair=") {
		t.Fatalf("the next day asked %v", asked)
	}
	s := day.Map.Series[eth]
	if n := len(s.Values); !s.Day(n-1).Equal(last.AddDate(0, 0, 1)) || s.Values[n-1] != 1435.43 {
		t.Errorf("ETH's 18 December is %v on %s", s.Values[n-1], s.Day(n-1))
	}
	// With room for every asset, ETH's hours are read the day it lacks
	// too, and its day still closes at the ticker's open, not at its
	// last hour's close, $1,435.42.
	wide, _, _ := readRoom(t, a, kraken, next, m, nil, 100*kraken.venue.every)
	if s := wide.Map.Series[eth]; s.Values[len(s.Values)-1] != 1435.43 || len(wide.Map.Series["hours:"+eth].Values) == 0 {
		t.Errorf("with ETH's hours read, its 18 December is %v", s.Values[len(s.Values)-1])
	}
	// With room for 4 calls, the ticker and 3 assets' calm hours.
	_, asked, _ = readRoom(t, a, kraken, next, day.Map, nil, 4*kraken.venue.every)
	if hourCalls(asked) != 3 || len(asked) != 4 {
		t.Errorf("with room for 4, the next day asked %v", asked)
	}

	// 25 days on, the hours kept run out in 5. With no room they are read
	// all the same, two days' share of the assets, and the one call the
	// history gets with no room is one more. The lowest cut-off on calls
	// cuts none of them, and all but the history's one are counted in it.
	on, late := readHeld(t, a, kraken, pricesAt.AddDate(0, 0, 25), m, 1, 0)
	if on.More || on.Calls != len(late)-1 {
		t.Errorf("25 days on, %d calls of %d counted, more left %v", on.Calls, len(late), on.More)
	}
	if share := (len(m.Places) + 22) / 23; hourCalls(late) != 2*share+1 {
		t.Errorf("25 days on, with no room, %d assets' hours asked, want %d", hourCalls(late), 2*share+1)
	}

	a.mu.Lock()
	a.broken = map[string]int{asked[0]: http.StatusBadGateway}
	a.mu.Unlock()
	// Each asset asks for its own day, before any hours are read.
	_, asked, _ = readRoom(t, a, kraken, next, m, nil, 2*kraken.venue.every)
	if calls := candleCalls(asked) - hourCalls(asked); calls != len(m.Places) || hourCalls(asked) != 1 {
		t.Errorf("with the ticker down, %d calls for days of %d assets, %d for hours", calls, len(m.Places), hourCalls(asked))
	}

	// Kraken refuses the whole list for one pair it no longer knows: the
	// assets ask for their candles this once, and the next collection
	// reads the map again, which leaves the pair out.
	a.mu.Lock()
	a.broken, a.refused = nil, map[string]string{asked[0]: `{"error":["EQuery:Unknown asset pair"]}`}
	a.mu.Unlock()
	refused, asked, _ := readRoom(t, a, kraken, next, m, nil, 2*kraken.venue.every)
	if calls := candleCalls(asked) - hourCalls(asked); calls != len(m.Places) || refused.Map.Mapped != -1 {
		t.Errorf("with a pair refused, %d calls for candles of %d assets, mapped at %d", calls, len(m.Places), refused.Map.Mapped)
	}
	_, asked, _ = readVenue(t, a, kraken, next, refused.Map)
	if !slices.Contains(asked, krakenPairs) {
		t.Errorf("the collection after a pair was refused did not read Kraken's pairs again: %v", asked)
	}
}

// september is the last day of September 2026, where the made-up prices
// of the calendar's tests end before their October.
var september = time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

// toSeptember is a price calm around level from first to september.
func toSeptember(level float64) []float64 {
	return calm(int(september.Sub(first)/(24*time.Hour))+1, level, 0.01)
}

// october is v, which ends on september, with October 2026 after it,
// sliding by fall a little every day.
func october(v []float64, fall float64) store.Series {
	for range 31 {
		v = append(v, v[len(v)-1]*math.Pow(1+fall, 1.0/31))
	}
	return store.Series{First: first, Unit: Price, Values: v}
}

// monthly is a price calm to september sliding through October 2026 by
// fall, and, with before, the same slide in the October a year before,
// climbing back through November 2025.
func monthly(fall float64, before bool) store.Series {
	v := toSeptember(80)
	if before {
		from := int(time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC).Sub(first) / (24 * time.Hour))
		for d := range 61 {
			share := float64(d+1) / 31
			if d >= 31 {
				share = float64(61-d-1) / 30
			}
			v[from+d] *= math.Pow(1+fall, share)
		}
	}
	return october(v, fall)
}

// A price that slides a quarter down through October is told on 31
// October as the fall of its calendar month, as Tim asked on 18 December
// 2026 for spans up to a quarter, and not on a day before. The rolling
// spans tell such a slide on the day it first becomes rare, at that
// day's size, and hold back while it goes on, so only the month tells
// how far it went. The text names the day the month is measured from,
// so a reader finds both closes on the exchange's chart.
func TestACalendarMonthsFallIsToldOnItsLastDay(t *testing.T) {
	s := monthly(-0.25, false)
	i := len(s.Values) - 1
	if !s.Day(i).Equal(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the series ends on %s", s.Day(i).Format(time.DateOnly))
	}
	if f, ok := calendarMove(s, i-1, RuleMonth); ok {
		t.Errorf("30 October is told as a month: %+v", f)
	}
	f, ok := notableOn(s, i, prices)
	if !ok || f.Rule != RuleMonth || f.Days != 31 || math.Abs(f.Change+0.25) > 0.001 {
		t.Fatalf("31 October finds %+v, %v", f, ok)
	}
	f.Series, f.rules, f.Day = s, prices, s.Day(i)
	if x := f.stands(0); x < priceBar {
		t.Errorf("the month stands %.2f, under the bar %.1f", x, priceBar)
	}
	if got, want := f.title("A token"), "A token down 25 % in October 2026"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}
	text := textOf(f, "A token")
	for _, want := range []string{
		"On 30 September 2026, the end of September 2026: $",
		"A fall this large over 31 days came never in the",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text %q says nothing like %q", text, want)
		}
	}
}

// A month is held against every 31 days of the two years before, as a
// rolling move is: a fall as large the October before makes it no news,
// and a rise as large before does not make a fall common, since rises and
// falls are counted apart.
func TestACalendarMonthIsAsRareAsEverySpanOfItsDays(t *testing.T) {
	s := monthly(-0.25, true)
	i := len(s.Values) - 1
	f, ok := calendarMove(s, i, RuleMonth)
	if !ok {
		t.Fatal("October 2026 is no month's move")
	}
	f.Series, f.rules, f.Day = s, prices, s.Day(i)
	if n, _ := times(s.Values, i, f.Days, f.Change, prices); n != 1 {
		t.Errorf("a fall as large came %d times, want once", n)
	}
	if x := f.stands(0); x >= priceBar {
		t.Errorf("a fall that came once before stands %.2f, over the bar %.1f", x, priceBar)
	}
	if n, _ := times(s.Values, i, f.Days, 0.25, prices); n != 1 {
		t.Errorf("the rise of November 2025 counts %d times for a rise of 25 %%", n)
	}
}

// A month's fall that ends above the lows of the 30 days before it
// breaks out of nothing, so it counts half and is not told, though no
// fall as large came before: the price climbed from $55 in the last days
// of September and October took it back to $60.
func TestACalendarMonthInsideItsRangeIsNotTold(t *testing.T) {
	v := toSeptember(55)
	for d := range 10 {
		v[len(v)-10+d] = 55 + 25*float64(d+1)/10
	}
	s := october(v, -0.25)
	i := len(s.Values) - 1
	f, ok := calendarMove(s, i, RuleMonth)
	if !ok {
		t.Fatal("October 2026 is no month's move")
	}
	f.Series, f.rules, f.Day = s, prices, s.Day(i)
	if n, _ := times(s.Values, i, f.Days, f.Change, prices); n != 0 {
		t.Fatalf("a fall as large came %d times before", n)
	}
	if x, half := f.stands(0), (0.25-math.Log10(rarest))/2; math.Abs(x-half) > 0.001 || x >= priceBar {
		t.Errorf("the month stands %.2f, want %.2f, under the bar %.1f", x, half, priceBar)
	}
}

// A calendar month and quarter end on their last day, and are named the
// way a reader says them.
func TestCalendarPeriodsEndOnTheirLastDay(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		day   time.Time
		rule  string
		start time.Time
		name  string
	}{
		{day(time.February, 28), RuleMonth, day(time.February, 1), "February 2026"},
		{day(time.November, 30), RuleMonth, day(time.November, 1), "November 2026"},
		{day(time.November, 29), RuleMonth, time.Time{}, ""},
		{day(time.December, 31), RuleQuarter, day(time.October, 1), "Q4 2026"},
		{day(time.March, 31), RuleQuarter, day(time.January, 1), "Q1 2026"},
		{day(time.November, 30), RuleQuarter, time.Time{}, ""},
	} {
		start, ok := periodStart(tc.day, tc.rule)
		if ok != !tc.start.IsZero() || !start.Equal(tc.start) {
			t.Errorf("%s %s starts %s, %v, want %s", tc.rule, tc.day.Format(time.DateOnly), start.Format(time.DateOnly), ok, tc.start.Format(time.DateOnly))
		}
		if ok && periodName(tc.day, tc.rule) != tc.name {
			t.Errorf("%s %s is named %q, want %q", tc.rule, tc.day.Format(time.DateOnly), periodName(tc.day, tc.rule), tc.name)
		}
	}
}

// ETH as recorded rose 71 % in the third quarter of 2026, more than in
// any calendar quarter before, but it rose 137 % over the 92 days from
// 21 April to 22 July 2025, so the quarter is no news. November 2026's fall of 26 %
// came a year after one almost as large, and is no news either.
func TestETHsQuarterIsHeldAgainstEvery92Days(t *testing.T) {
	all := ethDays(t)
	for _, tc := range []struct {
		day  time.Time
		rule string
	}{
		{time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), RuleQuarter},
		{time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), RuleMonth},
	} {
		i := int(tc.day.Sub(all.First) / (24 * time.Hour))
		f, ok := calendarMove(all, i, tc.rule)
		f.Series, f.rules, f.Day = all, prices, tc.day
		if !ok {
			t.Fatalf("%s is no move", tc.day.Format(time.DateOnly))
		}
		if n, _ := times(all.Values, i, f.Days, f.Change, prices); n == 0 || f.stands(0) >= priceBar {
			t.Errorf("%s %+.0f %% came %d times before and stands %.2f", tc.day.Format(time.DateOnly), f.Change*100, n, f.stands(0))
		}
	}
}

// How long a venue's read takes once every asset is up to date and no
// room is left, what most collections ask: Coinbase, Kraken and Binance
// against the recorded APIs, each at the hour they were recorded, with
// no wait between calls.
func BenchmarkAnUpToDateRead(b *testing.B) {
	for _, st := range []site{coinbase, kraken, binance} {
		a := serve(b)
		at := pricesAt
		if st.Name == binance.Name {
			at = binanceAt
		}
		read := func(m *store.Map, room time.Duration) *store.Map {
			c := sources.Client()
			c.Transport = to{a.Server}
			r := Reader{Client: c, Now: func() time.Time { return at }, Rand: rand.New(rand.NewPCG(1, 1)),
				Wait: func(ctx context.Context, d time.Duration) error { return ctx.Err() }}
			req := sources.Request{Source: store.Source{Kind: store.KindData, Address: st.Address}, Since: pricesSince, Map: m, Briefs: 3, Room: sources.NewRoom(room, r.Now)}
			res, err := r.Read(context.Background(), req)
			if err != nil {
				b.Fatal(err)
			}
			return res.Map
		}
		m := read(nil, plenty)
		b.Run(st.Name, func(b *testing.B) {
			for b.Loop() {
				read(m, 0)
			}
		})
	}
}

// How long the price rules take to find the strongest move of ETH's last
// 30 days as recorded, with the calendar months and quarters and without.
func BenchmarkPriceFindings(b *testing.B) {
	s := ethDays(b)
	from := s.Day(len(s.Values) - 30)
	none := func(Finding) bool { return false }
	without := prices
	without.calendar = false
	for _, r := range []struct {
		name  string
		rules rules
	}{{"without", without}, {"with", prices}} {
		b.Run(r.name, func(b *testing.B) {
			for b.Loop() {
				strongest(s, from, r.rules, none)
			}
		})
	}
}

// A venue's history is read a little at each collection, the newest
// first, as the user asked on 19 December 2026: with no room a collection
// asks one call of it, with room as many calls as fit, an asset's days
// read back to its listing before the next asset's, and its hours after
// every asset's days. No asset is told from while its days are still
// being read, since a history read in part could tell a record that is
// none, and once all is read the collections tell what the whole read
// tells.
func TestHistoryIsReadALittleAtEachCollection(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, _ := readRoom(t, a, coinbase, pricesAt, nil, nil, 0)
	m := res.Map
	if candleCalls(asked) != 1 || len(res.Items) != 0 {
		t.Fatalf("with no room, %d calls for candles told %d items", candleCalls(asked), len(res.Items))
	}
	first := m.Places[0]
	if s := m.Series[first.Key()]; len(m.Series) != 1 || s.Whole || len(s.Values) != 299 {
		t.Fatalf("after one call, %d series, %s has %d days, whole %v", len(m.Series), first.Name, len(s.Values), s.Whole)
	}
	room := 10 * time.Second
	calls := int(room / coinbase.venue.every)
	reads := 1
	for whole := false; !whole; reads++ {
		if reads > 100 {
			t.Fatal("the history is not whole after 100 collections")
		}
		res, asked, _ = readRoom(t, a, coinbase, pricesAt, m, nil, room)
		m = res.Map
		if n := candleCalls(asked); n > calls {
			t.Fatalf("collection %d asked %d calls with room for %d", reads, n, calls)
		}
		whole = true
		for _, p := range m.Places {
			s, h := m.Series[p.Key()], m.Series[hoursKey(p)]
			if len(s.Values) == 0 || !s.Whole || len(h.Values) == 0 || !h.Whole {
				whole = false
			}
			if len(h.Values) > 0 && slices.ContainsFunc(m.Places, func(q store.Place) bool { d := m.Series[q.Key()]; return len(d.Values) == 0 || !d.Whole }) {
				t.Fatalf("collection %d read %s's hours before every asset's days", reads, p.Name)
			}
		}
		for _, it := range res.Items {
			if s := m.Series[it.Place]; !s.Whole {
				t.Errorf("collection %d told %q from days still being read", reads, it.Title)
			}
		}
	}
	// 37 assets' 3 calls of days and 30 of hours, in calls of 80.
	if want := (len(m.Places)*33 + calls - 1) / calls; reads < want || reads > want+2 {
		t.Errorf("the history took %d collections, want about %d", reads, want)
	}
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}.Key()
	if s := m.Series[eth]; len(s.Values) != 730 {
		t.Errorf("ETH has %d days", len(s.Values))
	}
	res, _, _ = readRoom(t, a, coinbase, pricesAt, m, nil, 0)
	if !slices.ContainsFunc(res.Items, func(it store.Item) bool { return it.Place == eth && strings.Contains(it.Text, "4 December 2026") }) {
		t.Errorf("once whole, ETH's low is not told: %+v", res.Items)
	}
}

// asking is the addresses of asked that hold part.
func asking(asked []string, part string) []string {
	return slices.DeleteFunc(slices.Clone(asked), func(a string) bool { return !strings.Contains(a, part) })
}

// A call that fails is asked once at a collection, not again in every
// round the room leaves, so a failing exchange costs one call, as it did
// when the history was read at once.
func TestAFailedCallIsAskedOnceACollection(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readSeen(t, a, coinbase, pricesAt, nil, nil)
	m := res.Map
	m.Series = maps.Clone(m.Series)
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}
	delete(m.Series, hoursKey(eth))
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		return http.StatusBadGateway, "", strings.Contains(address, "/products/ETH-USD/candles?granularity=3600")
	}
	a.mu.Unlock()
	_, asked, _ := readRoom(t, a, coinbase, pricesAt, m, nil, 10*time.Second)
	if n := hourCalls(asking(asked, "/products/ETH-USD/")); n != 1 {
		t.Errorf("ETH's hours, failing, were asked %d times at one collection", n)
	}
}

// An asset the exchange has no candles of yet, listed today, is asked
// once and then comes after the rest, so with no room the one call of
// each collection goes on to the others' histories.
func TestAnAssetWithNoCandlesHoldsNoOtherBack(t *testing.T) {
	t.Parallel()
	a := serve(t)
	var gone string
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		if !strings.Contains(address, "/candles?granularity=86400") {
			return 0, "", false
		}
		if gone == "" {
			gone = strings.SplitN(strings.TrimPrefix(address, "https://api.exchange.coinbase.com/products/"), "/", 2)[0]
		}
		return 0, "[]", strings.Contains(address, "/products/"+gone+"/")
	}
	a.mu.Unlock()
	res, _, _ := readRoom(t, a, coinbase, pricesAt, nil, nil, 0)
	m := res.Map
	for c := 2; c <= 4; c++ {
		var asked []string
		res, asked, _ = readRoom(t, a, coinbase, pricesAt, m, nil, 0)
		m = res.Map
		if n := candleCalls(asking(asked, "/products/"+gone+"/")); n != 0 {
			t.Errorf("collection %d asked %s, which has no candles, %d times", c, gone, n)
		}
	}
	read := 0
	for _, p := range m.Places {
		if len(m.Series[p.Key()].Values) > 0 {
			read++
		}
	}
	if read == 0 {
		t.Errorf("after %s gave no candles, 3 collections read no other asset's days", gone)
	}
}

// With no room, one call a collection, an asset's history is read whole
// before the next asset's is begun, so it is told from as soon as it
// can be.
func TestAHistoryIsReadWholeBeforeTheNext(t *testing.T) {
	t.Parallel()
	a := serve(t)
	var m *store.Map
	whole := 0
	for c := 1; c <= 8; c++ {
		res, _, _ := readRoom(t, a, coinbase, pricesAt, m, nil, 0)
		m = res.Map
		var partly []string
		whole = 0
		for _, p := range m.Places {
			s := m.Series[p.Key()]
			switch {
			case len(s.Values) > 0 && !s.Whole:
				partly = append(partly, p.Name)
			case s.Whole:
				whole++
			}
		}
		if len(partly) > 1 {
			t.Fatalf("collection %d left %v each read in part", c, partly)
		}
	}
	if whole < 2 {
		t.Errorf("8 calls read %d assets' histories whole", whole)
	}
}

// A history kept by a build from before Whole was written has no mark,
// and a build that drops it writes the map without it. Such a history
// is read back once more, one call, to know it is whole, and is told
// from again at the same collection when the room allows.
func TestAHistoryWithoutItsMarkIsReadBackOnce(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readSeen(t, a, coinbase, pricesAt, nil, nil)
	m := res.Map
	m.Series = maps.Clone(m.Series)
	for key, s := range m.Series {
		s.Whole = false
		m.Series[key] = s
	}
	room := 10 * time.Second
	res, asked, _ := readRoom(t, a, coinbase, pricesAt, m, nil, room)
	m = res.Map
	if n := candleCalls(asked); n > 2*len(m.Places) || n > int(room/coinbase.venue.every) {
		t.Errorf("knowing %d assets' histories whole again took %d calls", len(m.Places), n)
	}
	for _, p := range m.Places {
		if !m.Series[p.Key()].Whole || !m.Series[hoursKey(p)].Whole {
			t.Errorf("%s is not known whole after one collection", p.Name)
		}
	}
	eth := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}.Key()
	if !slices.ContainsFunc(res.Items, func(it store.Item) bool { return it.Place == eth && strings.Contains(it.Text, "4 December 2026") }) {
		t.Errorf("ETH's low is not told once known whole: %+v", res.Items)
	}
}

// ETH against bitcoin is read on every exchange as a place of its own
// kind, cross, in bitcoin, with the page of the pair on each exchange, so
// a move of ETH in bitcoin is told apart from its move in dollars. The
// gap between exchanges compares no cross.
func TestETHAgainstBitcoinIsReadOnEveryExchange(t *testing.T) {
	t.Parallel()
	a := serve(t)
	for _, tc := range []struct {
		st   site
		at   time.Time
		asks string
	}{
		{coinbase, pricesAt, "https://api.exchange.coinbase.com/products/ETH-BTC/candles?granularity=86400"},
		{kraken, pricesAt, "https://api.kraken.com/0/public/OHLC?pair=ETH%2FBTC&interval=1440"},
		{binance, binanceAt, binanceAPI + "klines?symbol=ETHBTC&interval=1d"},
	} {
		t.Run(tc.st.Name, func(t *testing.T) {
			t.Parallel()
			m, err := mapRecorded(t, tc.st, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(m.Places, func(p store.Place) bool { return p.Subject == "ETH-BTC" })
			if i < 0 {
				t.Fatalf("no ETH/BTC on the map: %+v", m.Places)
			}
			p := m.Places[i]
			if p.Kind != "cross" || p.Name != "ETH/BTC" {
				t.Errorf("%+v", p)
			}
			// Read alone, its days are asked and kept in bitcoin.
			one := &store.Map{Mapped: 3, Version: tc.st.version, Places: []store.Place{p}}
			res, asked, _ := readVenue(t, a, tc.st, tc.at, one)
			s := res.Map.Series[p.Key()]
			if p := res.Map.Places[0]; p.Failed != "" || s.Unit != PriceBTC || len(s.Values) < 700 || slices.Max(s.Values) > 0.1 {
				t.Errorf("%+v: %d days in %s up to %v", p, len(s.Values), s.Unit, slices.Max(s.Values))
			}
			if !slices.ContainsFunc(asked, func(u string) bool { return strings.HasPrefix(u, tc.asks) }) {
				t.Errorf("asked %v, want %s", asked, tc.asks)
			}
			// ETH rose 10 % against bitcoin on 19 August 2026, a rise
			// in a day seen about once a year. Read from the day before,
			// it is told in bitcoin.
			r := Reader{Client: sources.Client(), Now: func() time.Time { return tc.at }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
			r.Client.Transport = to{a.Server}
			since := time.Date(2026, 8, 18, 12, 0, 0, 0, time.UTC)
			got, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: tc.st.Address}, Since: since, Map: res.Map, Briefs: 3, Room: sources.NewRoom(plenty, r.Now)})
			if err != nil {
				t.Fatal(err)
			}
			i = slices.IndexFunc(got.Items, func(it store.Item) bool { return it.Place == p.Key() })
			if i < 0 {
				t.Fatalf("ETH/BTC's rise is not told: %+v", got.Items)
			}
			it := got.Items[i]
			if !strings.HasPrefix(it.Title, "ETH/BTC up ") || it.URL != "https://www.coingecko.com/en/coins/ethereum/btc" || !strings.Contains(it.Text, " BTC") || strings.Contains(it.Text, "$") || it.Stands < priceBar {
				t.Errorf("%+v", it)
			}
			if about := store.PlaceAbout(it.Place); about != "eth-btc" {
				t.Errorf("ETH/BTC is about %q, the same as ETH's in dollars", about)
			}
		})
	}
	// The gap between exchanges compares assets in dollars alone.
	m, err := mapRecorded(t, venues, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Places) == 0 || slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Subject == "ETH-BTC" }) {
		t.Errorf("the gaps compare %+v", m.Places)
	}
}

// A round number an exchange's asset passed is told while it is news, by
// the day it was passed, and not a day longer, whatever the day read.
func TestAnExchangesRoundNumberTooOldForTheBriefIsNotTold(t *testing.T) {
	t.Parallel()
	raw, err := testdata.ReadFile("testdata/coinbase-candles.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]float64
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	passed := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for _, r := range rows {
		if int64(r[0]) >= passed.Unix() {
			r[4] = 12_000
		}
	}
	candles, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		return 0, string(candles), strings.Contains(address, "/products/ETH-USD/candles?granularity=86400")
	}
	a.past = func(string, time.Time) float64 { return 12_000 }
	for _, tc := range []struct {
		name  string
		fresh time.Time
		told  bool
	}{{"its last day as news", passed, true}, {"the day after", passed.AddDate(0, 0, 1), false}} {
		r := a.reader(1)
		r.Now = func() time.Time { return pricesAt }
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: coinbase.Address},
			Since: pricesSince, Fresh: tc.fresh, Briefs: 3, Room: sources.NewRoom(plenty, r.Now)})
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(res.Items, func(it store.Item) bool { return it.At.Equal(passed) }) != tc.told {
			t.Errorf("on %s ETH's round number is told: %v, %+v", tc.name, !tc.told, res.Items)
		}
	}
}
