package data

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// gapsAt is when the hours in testdata were recorded, ETH's on Coinbase
// and on Kraken, the hour from 12:00 still open.
var gapsAt = time.Date(2026, 12, 19, 12, 49, 0, 0, time.UTC)

// readGapsAt reads the gaps between the exchanges at now, the collection
// before a day earlier, with the waits the pacers asked for and the
// addresses asked. seen says which findings were told already.
func readGapsAt(t *testing.T, a *apis, now time.Time, m *store.Map, seen func(id string) bool) (sources.Result, []string, []time.Duration) {
	t.Helper()
	return readPacedAt(t, a, venues, now, m, seen, nil)
}

// readPacedAt reads st at now as readGapsAt does, taking its turns at
// the exchanges from paced, the read's own for nil.
func readPacedAt(t *testing.T, a *apis, st site, now time.Time, m *store.Map, seen func(id string) bool, paced *pacers) (sources.Result, []string, []time.Duration) {
	t.Helper()
	c := sources.Client()
	c.Transport = to{a.Server}
	var mu sync.Mutex
	var waits []time.Duration
	r := Reader{Client: c, Now: func() time.Time { return now }, Rand: rand.New(rand.NewPCG(1, 1)),
		Wait: func(ctx context.Context, d time.Duration) error {
			mu.Lock()
			waits = append(waits, d)
			mu.Unlock()
			return ctx.Err()
		}, paced: paced}
	a.mu.Lock()
	before := len(a.asked)
	a.mu.Unlock()
	req := sources.Request{Source: store.Source{Kind: store.KindData, Address: st.Address}, Since: now.Add(-24 * time.Hour), Map: m, Briefs: 3, Seen: seen}
	res, err := r.Read(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return res, slices.Clone(a.asked[before:]), waits
}

// krakenHoursCut is Kraken's recorded hours of ETH with the closes of
// the hours given cut by share.
func krakenHoursCut(t *testing.T, share float64, hours ...time.Time) string {
	t.Helper()
	var v struct {
		Error  []string                   `json:"error"`
		Result map[string]json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(fixture(t, krakenHours("ETH-USD")), &v); err != nil {
		t.Fatal(err)
	}
	var rows [][]any
	if err := json.Unmarshal(v.Result["ETH/USD"], &rows); err != nil {
		t.Fatal(err)
	}
	cut := 0
	for _, r := range rows {
		at := time.Unix(int64(r[0].(float64)), 0).UTC()
		if !slices.ContainsFunc(hours, at.Equal) {
			continue
		}
		x, err := strconv.ParseFloat(r[4].(string), 64)
		if err != nil {
			t.Fatal(err)
		}
		r[4] = strconv.FormatFloat(x*(1-share), 'f', 2, 64)
		cut++
	}
	if cut != len(hours) {
		t.Fatalf("%d of the hours %v are recorded", cut, hours)
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	v.Result["ETH/USD"] = b
	doc, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// The gap between any two of Coinbase, Kraken and Binance is read hourly
// for the assets two or more list, only on those that trade a million
// dollars a day of it, and a gap of two hours or more running that came
// since the collection before is told once, with both prices and both
// exchanges' pages, so a reader can check it on either.
func TestAGapBetweenExchangesIsToldOnceItHolds(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, waits := readGapsAt(t, a, gapsAt, nil, nil)
	m := res.Map
	if len(m.Places) < 20 || !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Kind == "gap" && p.Subject == "ETH-USD" }) {
		t.Fatalf("%d assets on both exchanges: %+v", len(m.Places), m.Places)
	}
	var coinbaseCalls, usdtCalls, krakenCalls, binanceCalls int
	for _, address := range asked {
		switch {
		case strings.Contains(address, "/"+usdtProduct+"/candles?granularity=3600"):
			usdtCalls++
		case strings.Contains(address, "/candles?granularity=3600"):
			coinbaseCalls++
		case strings.HasSuffix(address, "&interval=60"):
			krakenCalls++
		case strings.Contains(address, "/klines?") && strings.Contains(address, "&interval=1h&"):
			binanceCalls++
		}
	}
	// Of the assets two exchanges list, ETH, ENA, UNI, WLD and AAVE
	// traded $1M or more on all three when the tickers were recorded,
	// CAP on Coinbase and Kraken, and STRK and AERO on Coinbase and
	// Binance. USDT's hours are read once.
	if krakenCalls != 6 || binanceCalls != 7 || coinbaseCalls != 3*8 || usdtCalls != 3 || len(res.Walk) != 8 {
		t.Errorf("%d assets read from Kraken, %d from Binance, %d calls to Coinbase, %d of USDT, %d visited: %v", krakenCalls, binanceCalls, coinbaseCalls, usdtCalls, len(res.Walk), asked)
	}
	// Kraken's ticker is asked first, then its hours, a second apart.
	if slices.Max(waits) != time.Duration(krakenCalls)*kraken.venue.every {
		t.Errorf("waits up to %s for %d calls to Kraken", slices.Max(waits), krakenCalls+1)
	}
	if len(res.Items) != 0 {
		t.Errorf("a gap is told where the closes are the same: %+v", res.Items)
	}

	// Kraken's ETH 3 % under Coinbase's for three hours this morning.
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour, hour.Add(time.Hour), hour.Add(2*time.Hour))}
	a.mu.Unlock()
	res, _, _ = readGapsAt(t, a, gapsAt, m, nil)
	if len(res.Items) != 1 {
		t.Fatalf("%d findings: %+v", len(res.Items), res.Items)
	}
	it := res.Items[0]
	want := store.Item{Author: "ETH", Kind: "finding", Place: "gap/ETH-USD", Section: "defi",
		At: hour.Add(3 * time.Hour), URL: "https://www.coinbase.com/price/eth", Links: []string{"https://www.kraken.com/convert/eth/usd"},
		Title: "ETH up to 3.0 % cheaper on Kraken than on Coinbase for 3 hours"}
	if it.Author != want.Author || it.Kind != want.Kind || it.Place != want.Place || it.Section != want.Section || !it.At.Equal(want.At) ||
		it.URL != want.URL || !slices.Equal(it.Links, want.Links) || it.Title != want.Title {
		t.Errorf("the finding is %+v", it)
	}
	if !strings.HasPrefix(it.Text, "From 07:00 on 19 December 2026 to 10:00 on 19 December 2026 UTC, ETH's hourly closes on Kraken stood up to 3.0 % under Coinbase's: $1,") ||
		!strings.HasSuffix(it.Text, "No gap as wide lasted two hours in the 30 days before.") {
		t.Errorf("the finding says %q", it.Text)
	}
	// The hours read start gapHours before the open one, 12:00.
	if first := math.Log10(hour.Sub(time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)).Hours()) + 0.03; math.Abs(it.Stands-first) > 0.01 {
		t.Errorf("the first gap in 30 days stands %.2f, not %.2f", it.Stands, first)
	}

	told := func(id string) bool { return id == it.ID }
	if res, _, _ := readGapsAt(t, a, gapsAt, m, told); len(res.Items) != 0 {
		t.Errorf("a gap told is told again: %+v", res.Items)
	}
	if res, _, _ := readGapsAt(t, a, gapsAt.Add(24*time.Hour), m, nil); len(res.Items) != 0 {
		t.Errorf("a gap from before the collection before is told: %+v", res.Items)
	}

	// A second gap no wider than the first in the hours read is no
	// rarity.
	later := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour.Add(-48*time.Hour), hour.Add(-47*time.Hour), later, later.Add(time.Hour))}
	a.mu.Unlock()
	if res, _, _ := readGapsAt(t, a, gapsAt, m, nil); len(res.Items) != 0 {
		t.Errorf("a gap as wide as one two days before is told: %+v", res.Items)
	}

	// An exchange that cannot be read is left out, and the other two are
	// still compared.
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour, hour.Add(time.Hour), hour.Add(2*time.Hour))}
	a.broken = map[string]int{binanceTicker: http.StatusUnavailableForLegalReasons}
	a.mu.Unlock()
	res, asked, _ = readGapsAt(t, a, gapsAt, m, nil)
	if len(res.Items) != 1 || res.Items[0].ID != it.ID || slices.ContainsFunc(asked, func(address string) bool { return strings.Contains(address, "/klines?") }) {
		t.Errorf("with Binance refused, %+v", res.Items)
	}
	a.mu.Lock()
	a.broken = nil
	a.mu.Unlock()

	// One hour apart is a trade gone stale, not a gap.
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour)}
	a.mu.Unlock()
	if res, _, _ := readGapsAt(t, a, gapsAt, m, nil); len(res.Items) != 0 {
		t.Errorf("one hour apart is told: %+v", res.Items)
	}
}

// A gap is hours running apart by gapLeast or more: an hour missing from
// either exchange ends it, and its widest hour is its own.
func TestGapsAreHoursRunning(t *testing.T) {
	hour := func(h int) time.Time { return time.Date(2026, 12, 1, h, 0, 0, 0, time.UTC) }
	at := []time.Time{hour(0), hour(1), hour(2), hour(3), hour(5), hour(6), hour(8), hour(9), hour(10), hour(12), hour(13), hour(15)}
	a := []float64{100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100}
	b := []float64{100, 98, 97, 100, 98, 98, 99.5, 98, 100, 100, 98, 98}
	got := gaps(at, a, b)
	// Hours 13 and 15 are apart but not running: 14 is missing.
	if len(got) != 2 {
		t.Fatalf("%d gaps: %+v", len(got), got)
	}
	if g := got[0]; !g.first.Equal(hour(1)) || !g.last.Equal(hour(2)) || g.hours != 2 || !g.peak.Equal(hour(2)) || g.b != 97 {
		t.Errorf("the first gap is %+v", g)
	}
	// Hours 5 and 6 run, 4 is missing. 8 is under gapLeast apart, and 9
	// alone is one hour.
	if g := got[1]; !g.first.Equal(hour(5)) || g.hours != 2 {
		t.Errorf("the second gap is %+v", g)
	}
	if g := gaps(at[6:], a[6:], b[6:]); len(g) != 0 {
		t.Errorf("one hour is a gap: %+v", g)
	}
	// The second gap as wide in the hours before stands lower than the
	// first.
	first, second := got[1].stands(nil, hour(0)), got[1].stands(got[:1], hour(0))
	if !(second < first) || math.Abs(first-(math.Log10(5)+0.02/0.99)) > 0.001 {
		t.Errorf("the first gap stands %.2f, the second %.2f", first, second)
	}
}

// Kraken is asked at one pace by its own site and by the gaps between
// exchanges, read side by side, so together they keep to its limit.
func TestTheExchangesAreAskedAtOnePaceBySites(t *testing.T) {
	t.Parallel()
	a := serve(t)
	shared := &pacers{}
	// The map's lists are read once in 20 briefs, unpaced, and so is
	// Kraken's list of pairs, about once a day, but the gaps read
	// Kraken's ticker at each collection, at its pace.
	krakens := func(asked []string, ticker bool) int {
		n := 0
		for _, address := range asked {
			if strings.HasPrefix(address, "https://api.kraken.com/") && address != krakenPairs && (ticker || address != krakenTicker) {
				n++
			}
		}
		return n
	}
	first, asked, _ := readPacedAt(t, a, kraken, gapsAt, nil, nil, shared)
	before := krakens(asked, false)
	m, _, _ := readPacedAt(t, a, venues, gapsAt, nil, nil, &pacers{})
	_, asked, waits := readPacedAt(t, a, venues, gapsAt, m.Map, nil, shared)
	// The clock stands still, so each call to Kraken waits a second more
	// than the one before, after every call Kraken's own site made.
	// Without the shared pacer, the last would wait 6 s.
	if n := before + krakens(asked, true); first.Map == nil || slices.Max(waits) != time.Duration(n-1)*time.Second {
		t.Errorf("the last of %d calls to Kraken, %d of them by its own site, waits %s", n, before, slices.Max(waits))
	}
}

// Binance's closes are in USDT, so each is turned into dollars by what
// USDT closed at in dollars on Coinbase that hour: with USDT 3 % under
// the dollar for three hours and Binance's own closes as recorded,
// Binance's ETH was 3 % cheaper in dollars, and the finding says its
// price in both, as Binance's chart shows it in USDT.
func TestBinancesClosesAreComparedInDollars(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readGapsAt(t, a, gapsAt, nil, nil)
	if len(res.Items) != 0 {
		t.Fatalf("a gap is told where the closes are the same: %+v", res.Items)
	}
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	cut := []time.Time{hour, hour.Add(time.Hour), hour.Add(2 * time.Hour)}
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		if !strings.Contains(address, "/"+usdtProduct+"/candles?") {
			return 0, "", false
		}
		b, err := hoursAsked(t, coinbaseUSDTFile, address)
		if err != nil {
			return http.StatusInternalServerError, "", true
		}
		var rows [][]float64
		if err := json.Unmarshal(b, &rows); err != nil {
			return http.StatusInternalServerError, "", true
		}
		for _, r := range rows {
			if slices.ContainsFunc(cut, time.Unix(int64(r[0]), 0).Equal) {
				r[4] *= 0.97
			}
		}
		b, _ = json.Marshal(rows)
		return 0, string(b), true
	}
	a.mu.Unlock()
	res, _, _ = readGapsAt(t, a, gapsAt, res.Map, nil)
	// Every asset is given ETH's recorded closes, so each of the 7 read
	// on Binance holds the same gap.
	i := slices.IndexFunc(res.Items, func(it store.Item) bool { return it.Place == "gap/ETH-USD" })
	if len(res.Items) != 7 || i < 0 {
		t.Fatalf("%d findings: %+v", len(res.Items), res.Items)
	}
	it := res.Items[i]
	if it.Title != "ETH up to 3.0 % cheaper on Binance than on Coinbase for 3 hours" || it.URL != "https://www.coinbase.com/price/eth" ||
		!slices.Equal(it.Links, []string{"https://www.binance.com/en/trade/ETH_USDT"}) {
		t.Errorf("the finding is %+v", it)
	}
	// Binance's own close of the widest hour, in USDT, is in the text as
	// recorded, beside its price in dollars.
	var closes [][]any
	if err := json.Unmarshal(fixture(t, binanceHours("ETH-USD", time.Time{}, time.Time{})), &closes); err != nil {
		t.Fatal(err)
	}
	said := false
	for _, c := range closes {
		if x, err := strconv.ParseFloat(c[4].(string), 64); err == nil && slices.ContainsFunc(cut, time.UnixMilli(int64(c[0].(float64))).Equal) &&
			strings.Contains(it.Text, "("+amount(x, PriceUSDT)+")") {
			said = true
		}
	}
	if !said || !strings.Contains(it.Text, "ETH's hourly closes on Binance stood up to 3.0 % under Coinbase's: $1,") {
		t.Errorf("the finding says %q", it.Text)
	}
}
