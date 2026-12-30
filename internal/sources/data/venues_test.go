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
// addresses asked. seen says which findings were told already. The
// hours m keeps are left out, so every hour is asked again, as the
// tests change what the exchanges answer, see readKeptAt.
func readGapsAt(t *testing.T, a *apis, now time.Time, m *store.Map, seen func(id string) bool) (sources.Result, []string, []time.Duration) {
	t.Helper()
	if m != nil {
		unkept := *m
		unkept.Series = nil
		m = &unkept
	}
	return readPacedAt(t, a, venues, now, m, seen, nil)
}

// readKeptAt is readGapsAt with the hours m keeps.
func readKeptAt(t *testing.T, a *apis, now time.Time, m *store.Map) (sources.Result, []string) {
	t.Helper()
	res, asked, _ := readPacedAt(t, a, venues, now, m, nil, nil)
	return res, asked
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
	// and CAP on Coinbase and Kraken. Binance trades STRK, AERO and
	// MORPHO too, but its recorded prices of them, from a day later, are
	// a fifth from DefiLlama's, so its rules did not take them in, and
	// they are compared on no exchange that did not. USDT's hours are
	// read once.
	if krakenCalls != 6 || binanceCalls != 5 || coinbaseCalls != 3*6 || usdtCalls != 3 || len(res.Walk) != 6 {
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
	keptApart(t, it.Text, it.Numbers)
	want := store.Item{Author: "ETH", Kind: "finding", Place: "gap/ETH-USD", Section: "defi",
		At: hour.Add(3 * time.Hour), URL: "https://www.coingecko.com/en/coins/ethereum",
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

	// A map a build from before the assets' pages were known wrote is
	// read again, so the pages are back.
	old := *m
	old.Places = slices.Clone(m.Places)
	for i := range old.Places {
		old.Places[i].Page = ""
	}
	if res, _, _ := readGapsAt(t, a, gapsAt, &old, nil); len(res.Items) != 1 || res.Items[0].URL != "https://www.coingecko.com/en/coins/ethereum" {
		t.Errorf("an old map's gap is %+v", res.Items)
	}

	told := func(id string) bool { return id == it.ID }
	if res, _, _ := readGapsAt(t, a, gapsAt, m, told); len(res.Items) != 0 {
		t.Errorf("a gap told is told again: %+v", res.Items)
	}
	if res, _, _ := readGapsAt(t, a, gapsAt.Add(24*time.Hour), m, nil); len(res.Items) != 0 {
		t.Errorf("a gap from before the collection before is told: %+v", res.Items)
	}
	// After days without a Collect, its gaps are told only while they
	// are news.
	unkept := *m
	unkept.Series = nil
	for fresh, want := range map[time.Time]int{hour: 1, hour.Add(24 * time.Hour): 0} {
		r := a.reader(1)
		r.Now = func() time.Time { return gapsAt }
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: venues.Address},
			Since: gapsAt.AddDate(0, 0, -10), Fresh: fresh, Map: &unkept, Briefs: 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != want {
			t.Errorf("news fresh from %s, %d gaps are told: %+v", fresh, len(res.Items), res.Items)
		}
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
	// The row of an asset Binance was left out of says why.
	if i := slices.IndexFunc(res.Map.Places, func(p store.Place) bool { return p.Subject == "ETH-USD" }); i < 0 || !strings.HasPrefix(res.Map.Places[i].Failed, "Binance's prices could not be read") {
		t.Errorf("with Binance refused, ETH's row says %+v", res.Map.Places)
	}
	if slices.ContainsFunc(res.Walk, func(v sources.Visit) bool { return v.Failed != "" }) {
		t.Errorf("with Binance refused, a visit failed: %+v", res.Walk)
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
	m.Map.Series = nil
	_, asked, waits := readPacedAt(t, a, venues, gapsAt, m.Map, nil, shared)
	// The clock stands still, so each call to Kraken waits a second more
	// than the one before, after every call Kraken's own site made.
	// Without the shared pacer, the last would wait 6 s.
	if n := before + krakens(asked, true); first.Map == nil || slices.Max(waits) != time.Duration(n-1)*time.Second {
		t.Errorf("the last of %d calls to Kraken, %d of them by its own site, waits %s", n, before, slices.Max(waits))
	}
}

// binanceHoursCut answers Binance's hours of product, as recorded, with
// the closes of the hours given cut by share.
func binanceHoursCut(t *testing.T, address string, share float64, hours ...time.Time) string {
	t.Helper()
	b, err := binanceAsked("binance-hours.json", address)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]any
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if slices.ContainsFunc(hours, time.UnixMilli(int64(r[0].(float64))).Equal) {
			x, err := strconv.ParseFloat(r[4].(string), 64)
			if err != nil {
				t.Fatal(err)
			}
			r[4] = strconv.FormatFloat(x*(1-share), 'f', 2, 64)
		}
	}
	b, err = json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Binance's closes are in USDT, so each is turned into dollars by what
// USDT closed at in dollars on Coinbase that hour. Binance's ETH 3 %
// under for three hours is told in dollars, with its price in USDT and
// the rate, and Coinbase's page of USDT linked, so it can be checked.
// USDT itself 3 % under the dollar for three hours, with Binance's
// closes as recorded, is no gap of any asset: Binance's own markets
// still put USDT at the dollar, so it is Tether's news or the
// exchange's, and not five assets' at once.
func TestBinancesClosesAreComparedInDollars(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readGapsAt(t, a, gapsAt, nil, nil)
	if len(res.Items) != 0 {
		t.Fatalf("a gap is told where the closes are the same: %+v", res.Items)
	}
	m := res.Map
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	cut := []time.Time{hour, hour.Add(time.Hour), hour.Add(2 * time.Hour)}
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		if strings.Contains(address, "/klines?symbol=ETHUSDT&interval=1h&") {
			return 0, binanceHoursCut(t, address, 0.03, cut...), true
		}
		// CoinGecko calls each page by a word that is not the ID.
		for _, id := range []string{"ethereum", "tether"} {
			if address == geckoCoin(id) {
				return 0, `{"id":"` + id + `","web_slug":"the-` + id + `"}`, true
			}
		}
		return 0, "", false
	}
	a.mu.Unlock()
	res, _, _ = readGapsAt(t, a, gapsAt, m, nil)
	if len(res.Items) != 1 {
		t.Fatalf("%d findings: %+v", len(res.Items), res.Items)
	}
	it := res.Items[0]
	keptApart(t, it.Text, it.Numbers)
	if it.Place != "gap/ETH-USD" || it.URL != "https://www.coingecko.com/en/coins/the-ethereum" || !strings.HasPrefix(it.Title, "ETH up to 3.0 % cheaper on Binance than on ") || !strings.HasSuffix(it.Title, " for 3 hours") ||
		!slices.Equal(it.Links, []string{"https://www.coingecko.com/en/coins/the-tether"}) {
		t.Errorf("the finding is %+v", it)
	}
	// Binance's own close of the widest hour, in USDT, is in the text,
	// beside its price in dollars and the rate that turned it.
	said := false
	for _, at := range cut {
		var rows [][]any
		_ = json.Unmarshal([]byte(binanceHoursCut(t, binanceHours("ETH-USD", at, at), 0.03, at)), &rows)
		for _, r := range rows {
			if x, err := strconv.ParseFloat(r[4].(string), 64); err == nil && strings.Contains(it.Text, "("+amount(x, PriceUSDT)+" at $0.99") {
				said = true
			}
		}
	}
	if !said || !strings.Contains(it.Text, "ETH's hourly closes on Binance stood up to 3.0 % under ") || !strings.Contains(it.Text, " a USDT on Coinbase)") {
		t.Errorf("the finding says %q", it.Text)
	}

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
	if res, _, _ := readGapsAt(t, a, gapsAt, m, nil); len(res.Items) != 0 {
		t.Errorf("USDT apart from the dollar is told as gaps of assets: %+v", res.Items)
	}
}

// One exchange apart from the others is one gap, told once, though it
// stood apart from each of them for different hours: Kraken's ETH 3 %
// under from 07:00 to 10:00, and Binance's 2.5 % under at 07:00 alone.
// Its rarity is counted over the cheapest and dearest close of every
// hour, not once for each two exchanges.
func TestOneExchangeApartIsOneGap(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, _, _ := readGapsAt(t, a, gapsAt, nil, nil)
	m := res.Map
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour, hour.Add(time.Hour), hour.Add(2*time.Hour), hour.Add(3*time.Hour))}
	a.instead = func(address string) (int, string, bool) {
		if strings.Contains(address, "/klines?symbol=ETHUSDT&interval=1h&") {
			return 0, binanceHoursCut(t, address, 0.025, hour), true
		}
		return 0, "", false
	}
	a.mu.Unlock()
	res, _, _ = readGapsAt(t, a, gapsAt, m, nil)
	if len(res.Items) != 1 || !strings.HasPrefix(res.Items[0].Title, "ETH up to 3.0 % cheaper on Kraken than on ") || !strings.HasSuffix(res.Items[0].Title, " for 4 hours") {
		t.Fatalf("%d findings: %+v", len(res.Items), res.Items)
	}
	told := res.Items[0].ID
	if res, _, _ := readGapsAt(t, a, gapsAt, m, func(id string) bool { return id == told }); len(res.Items) != 0 {
		t.Errorf("one gap is told again: %+v", res.Items)
	}
}

// An exchange whose hours of one asset cannot be read is left out of
// that asset, which is still compared on the other two, and its row
// says why. Kraken's list of pairs, beside its ticker, is kept and read
// again only about once a day.
func TestAnExchangeLeftOutIsSaid(t *testing.T) {
	t.Parallel()
	a := serve(t)
	res, asked, _ := readGapsAt(t, a, gapsAt, nil, nil)
	if n := slices.Index(asked, krakenPairs); n < 0 {
		t.Fatalf("Kraken's list of pairs was not read: %v", asked)
	}
	m := res.Map
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour, hour.Add(time.Hour), hour.Add(2*time.Hour))}
	a.instead = func(address string) (int, string, bool) {
		return http.StatusInternalServerError, "", strings.Contains(address, "/klines?symbol=ETHUSDT&")
	}
	a.mu.Unlock()
	res, asked, _ = readGapsAt(t, a, gapsAt.Add(time.Hour), m, nil)
	if len(res.Items) != 1 || !strings.HasPrefix(res.Items[0].Title, "ETH up to 3.0 % cheaper on Kraken than on Coinbase") {
		t.Errorf("with Binance's hours of ETH refused, %+v", res.Items)
	}
	i := slices.IndexFunc(res.Map.Places, func(p store.Place) bool { return p.Subject == "ETH-USD" })
	if i < 0 || !strings.HasPrefix(res.Map.Places[i].Failed, "Binance's hours could not be read") ||
		slices.ContainsFunc(res.Walk, func(v sources.Visit) bool { return v.Failed != "" }) {
		t.Errorf("with Binance's hours of ETH refused, the map %+v, the walk %+v", res.Map.Places, res.Walk)
	}
	if slices.Contains(asked, krakenPairs) {
		t.Error("Kraken's list of pairs was read again an hour later")
	}
}

// Each exchange's hours of each asset are kept, and a collection asks
// only the hours after those kept, issue 399: all 720 of them were asked
// at every collection before, about 7 s of each on Tim's Mac. A gap in
// the hours kept is still found.
func TestAnUpToDateReadAsksOnlyNewHours(t *testing.T) {
	t.Parallel()
	a := serve(t)
	hour := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	a.mu.Lock()
	a.refused = map[string]string{krakenHours("ETH-USD"): krakenHoursCut(t, 0.03, hour, hour.Add(time.Hour), hour.Add(2*time.Hour))}
	a.mu.Unlock()
	first, asked := readKeptAt(t, a, gapsAt, nil)
	calls := func(asked []string) (coinbase, kraken, binance int) {
		for _, address := range asked {
			switch {
			case strings.Contains(address, "/candles?granularity=3600"):
				coinbase++
			case strings.Contains(address, "&interval=60"):
				kraken++
			case strings.Contains(address, "/klines?") && strings.Contains(address, "&interval=1h&"):
				binance++
			}
		}
		return coinbase, kraken, binance
	}
	// Six assets, as TestAGapBetweenExchangesIsToldOnceItHolds counts:
	// three calls each of Coinbase's 300 hours, and USDT's.
	if c, k, b := calls(asked); c != 3*7 || k != 6 || b != 5 || len(first.Items) != 1 {
		t.Fatalf("the first read asked Coinbase %d times, Kraken %d, Binance %d, and found %d", c, k, b, len(first.Items))
	}
	m := first.Map
	eth := m.Series[closesKey(&kraken, "ETH-USD")]
	if len(m.Series) != 6+6+5+1 || eth.Step != time.Hour || len(eth.Values) < 700 || len(eth.Values) > gapHours {
		t.Fatalf("kept %d series, Kraken's ETH %d hours from %s", len(m.Series), len(eth.Values), eth.First)
	}

	// In the same hour nothing new has closed, and nothing is asked. The
	// exchange answers the closes as they were, and the gap is found in
	// the hours kept.
	a.mu.Lock()
	a.refused = nil
	a.mu.Unlock()
	again, asked := readKeptAt(t, a, gapsAt, m)
	if c, k, b := calls(asked); c+k+b != 0 {
		t.Errorf("an up-to-date read asked Coinbase %d times, Kraken %d, Binance %d", c, k, b)
	}
	if len(again.Items) != 1 || again.Items[0].ID != first.Items[0].ID {
		t.Errorf("the gap in the hours kept is not found again: %+v", again.Items)
	}

	// Three hours on, each exchange is asked once for each asset, from
	// the hour after its last kept, Kraken by since.
	later, asked := readKeptAt(t, a, gapsAt.Add(3*time.Hour), again.Map)
	if c, k, b := calls(asked); c != 7 || k != 6 || b != 5 {
		t.Errorf("three hours on, Coinbase was asked %d times, Kraken %d, Binance %d: %v", c, k, b, asked)
	}
	since := "&since=" + strconv.FormatInt(eth.Day(len(eth.Values)).Add(-time.Second).Unix(), 10)
	if !slices.ContainsFunc(asked, func(address string) bool {
		return strings.HasPrefix(address, krakenHours("ETH-USD")) && strings.HasSuffix(address, since)
	}) {
		t.Errorf("Kraken's ETH was not asked from the hour after the last kept, %s: %v", since, asked)
	}
	if len(later.Map.Series) != len(m.Series) {
		t.Errorf("kept %d series, want %d", len(later.Map.Series), len(m.Series))
	}

	// An exchange that fails to give an asset's hours keeps those it gave
	// before, as they were.
	key := closesKey(&kraken, "ETH-USD")
	a.mu.Lock()
	a.instead = func(address string) (int, string, bool) {
		return http.StatusBadGateway, "", strings.HasPrefix(address, krakenHours("ETH-USD"))
	}
	a.mu.Unlock()
	failed, _ := readKeptAt(t, a, gapsAt.Add(4*time.Hour), later.Map)
	if was, is := later.Map.Series[key], failed.Map.Series[key]; is.First != was.First || !slices.Equal(is.Values, was.Values) {
		t.Errorf("with Kraken's ETH hours failing, it kept %d hours from %s, want the %d from %s kept before", len(is.Values), is.First, len(was.Values), was.First)
	}
	a.mu.Lock()
	a.instead = nil
	a.mu.Unlock()

	// Ten days on, the hours kept start no earlier than the gapHours a
	// read looks at, so what is kept does not grow with every read.
	now := gapsAt.Add(240 * time.Hour)
	far, _ := readKeptAt(t, a, now, failed.Map)
	oldest := now.Truncate(time.Hour).Add(-gapHours * time.Hour)
	for k, kept := range far.Map.Series {
		if strings.HasPrefix(k, "hours:") && len(kept.Values) > 0 && kept.First.Before(oldest) {
			t.Errorf("ten days on, %s keeps hours from %s, before the first looked at, %s", k, kept.First, oldest)
		}
	}
	if len(far.Map.Series[key].Values) == 0 {
		t.Errorf("ten days on, Kraken's ETH keeps no hours")
	}
}

// faulty stands for a parser that met an answer it did not expect, on the
// goroutine that asked for it.
type faulty struct{ http.RoundTripper }

func (f faulty) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.Path, "candles") {
		panic("a parser met an answer it did not expect")
	}
	return f.RoundTripper.RoundTrip(r)
}

// A fault in the answer of one exchange reaches whoever called Read, where
// the collection fails this source alone. Raised on the goroutine that
// asked, it ended the whole app, issue 564.
func TestAFaultInAnExchangesAnswerReachesTheCaller(t *testing.T) {
	t.Parallel()
	c := sources.Client()
	c.Transport = faulty{to{serve(t).Server}}
	r := Reader{Client: c, Now: func() time.Time { return gapsAt }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	defer func() {
		fault, _ := recover().(sources.Fault)
		if fault.What != "a parser met an answer it did not expect" || !strings.Contains(fault.Stack, "faulty") {
			t.Errorf("raised %+v, want the exchange's fault and where it was", fault)
		}
	}()
	_, err := r.Read(t.Context(), sources.Request{Source: store.Source{Kind: store.KindData, Address: venues.Address}, Since: gapsAt.Add(-24 * time.Hour), Briefs: 3})
	t.Errorf("read, and gave %v", err)
}
