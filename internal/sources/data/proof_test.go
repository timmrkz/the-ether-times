package data

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// pastPrice is the stand-in for the price of all markets: a dollar for a
// coin held at one, and for every other asset ETH's close recorded on
// Coinbase in the hour, or the day, that ended then, as every asset's
// recorded candles are ETH's. 0 for a moment none was recorded at.
func pastPrice(coin string, at time.Time) float64 {
	if slices.Contains([]string{"tether", "usd-coin", "dai", "usds", "usd1-wlfi", "paypal-usd", "ripple-usd", "ethena-usde"}, coin) {
		return 1
	}
	return ethPast()[at.Unix()]
}

var ethPast = sync.OnceValue(func() map[int64]float64 {
	out := map[int64]float64{}
	for _, f := range []struct {
		name string
		span int64
	}{{"coinbase-candles.json", 24 * 3600}, {coinbaseHoursFile, 3600}} {
		b, err := testdata.ReadFile("testdata/" + f.name)
		var rows [][]float64
		if err == nil {
			err = json.Unmarshal(b, &rows)
		}
		if err != nil {
			panic(err)
		}
		for _, r := range rows {
			out[int64(r[0])+f.span] = r[4]
		}
	}
	return out
})

// pastAnswer is DefiLlama's answer to address by the prices past.
func pastAnswer(t testing.TB, address string, past func(coin string, at time.Time) float64) []byte {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Error(err)
		return nil
	}
	var asked map[string][]int64
	if err := json.Unmarshal([]byte(u.Query().Get("coins")), &asked); err != nil {
		t.Errorf("asked %s: %v", address, err)
	}
	coins := map[string]any{}
	for id, moments := range asked {
		var prices []map[string]float64
		for _, at := range moments {
			if p := past(strings.TrimPrefix(id, "coingecko:"), time.Unix(at, 0).UTC()); p > 0 {
				prices = append(prices, map[string]float64{"timestamp": float64(at), "price": p})
			}
		}
		coins[id] = map[string]any{"prices": prices}
	}
	b, err := json.Marshal(map[string]any{"coins": coins})
	if err != nil {
		t.Error(err)
	}
	return b
}

// What one exchange's closes say is told only when the price of all markets
// says it too, by DefiLlama's own answer of 26 December 2026: Kraken's USDS
// at $1.0290 that day stood at $1.0000 everywhere else, and DAI's 3 % under
// its dollar on 11 March 2023 was so on every market.
func TestAPriceIsToldOnceAllMarketsShowIt(t *testing.T) {
	t.Parallel()
	recorded, err := testdata.ReadFile("testdata/llama-past.json")
	if err != nil {
		t.Fatal(err)
	}
	usds := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	dai := time.Date(2023, 3, 12, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		claim claim
		text  string
		why   string
	}{
		{"one exchange's hour alone", claim{gecko: "usds", to: usds, before: 1, after: 1.029, unit: PricePeg}, "", "all markets together had it at 1.0000163644974565, and not at 1.029"},
		{"a coin off its dollar everywhere", claim{gecko: "dai", to: dai, before: 1, after: 0.9699, unit: PricePeg}, " Over all markets it stood at $0.9669 then, by the prices DefiLlama keeps.", ""},
		{"a rise everywhere", claim{gecko: "movement", from: time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC), to: time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC), before: 0.0036, after: 0.0051, unit: Price}, " Over all markets it went from ", ""},
		{"a fall where all markets rose", claim{gecko: "movement", from: time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC), to: time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC), before: 0.0051, after: 0.0036, unit: Price}, "", "all markets together had it at 0.005"},
		{"a record price nobody else had", claim{gecko: "usds", to: usds, after: 1.1, unit: Price}, "", "all markets together had it at 1.0000"},
		{"a round number passed everywhere", claim{gecko: "usds", to: usds, after: 1.01, unit: Price}, " Over all markets it stood at $1.00 then", ""},
		{"a coin only half as far off everywhere", claim{gecko: "dai", to: dai, before: 1, after: 0.95, unit: PricePeg}, "", "all markets together had it at 0.96"},
		{"a coin near its dollar everywhere", claim{gecko: "dai", to: dai, before: 1, after: 0.965, least: 0.034, unit: PricePeg}, "", "all markets together had it at 0.96"},
		{"a coin with no price then", claim{gecko: "usds", to: usds.AddDate(0, 0, 1), before: 1, after: 1.05, unit: PricePeg}, "", "all markets together have no price then"},
		{"a coin CoinGecko does not name", claim{to: usds, before: 1, after: 1.05, unit: PricePeg}, "", "all markets together have no price then"},
	} {
		f := found{item: store.Item{ID: tc.name, Text: "Told."}, claim: &tc.claim}
		why := prove(func(string) ([]byte, error) { return recorded, nil }, []*found{&f})[tc.name]
		if tc.why == "" && why != "" || !strings.HasPrefix(why, tc.why) || !strings.HasPrefix(f.item.Text, "Told."+tc.text) || tc.text == "" && f.item.Text != "Told." {
			t.Errorf("%s: not told since %q, says %q", tc.name, why, f.item.Text)
		}
	}
	// One call asks for every moment of every coin, and a price that could
	// not be asked for tells nothing, but for what rests on none.
	asked := 0
	a := found{item: store.Item{ID: "a"}, claim: &claim{gecko: "usds", to: usds, before: 1, after: 1.029}}
	b := found{item: store.Item{ID: "b"}, claim: &claim{gecko: "dai", to: dai, before: 1, after: 0.96}}
	c := found{item: store.Item{ID: "c"}}
	why := prove(func(address string) ([]byte, error) {
		asked++
		if u, err := url.Parse(address); err != nil || u.Query().Get("coins") != `{"coingecko:dai":[1678579200],"coingecko:usds":[1798293600]}` {
			t.Errorf("asked %s", address)
		}
		return nil, errors.New("503")
	}, []*found{&a, &b, &c})
	if asked != 1 || !strings.Contains(why["a"], "503") || !strings.Contains(why["b"], "503") || why["c"] != "" {
		t.Errorf("%d calls, not told since %v", asked, why)
	}
}

// Collected, a coin's false alarm on one exchange is not told and the log
// has why, where the same close on every market is.
func TestACoinOffOnOneExchangeAloneIsNotTold(t *testing.T) {
	t.Parallel()
	dai := store.Place{Kind: "peg", Subject: "DAI-USD", Name: "DAI", Page: "https://www.coingecko.com/en/coins/dai"}
	for _, tc := range []struct {
		all  float64
		told bool
	}{{0.9669, true}, {0.999, false}} {
		a := serveDAI(t)
		a.past = func(coin string, at time.Time) float64 {
			if coin == "dai" && at.Equal(time.Date(2023, 3, 12, 0, 0, 0, 0, time.UTC)) {
				return tc.all
			}
			return 0
		}
		res := readDAI(t, a, &store.Map{Mapped: 3, Version: coinbase.version, Places: []store.Place{dai}}, nil)
		if (len(res.Items) == 1) != tc.told || len(res.Walk) != 1 || (res.Walk[0].Unproved == "") != tc.told || res.Walk[0].Findings != len(res.Items) {
			t.Errorf("all markets at %v: told %+v, visits %+v", tc.all, res.Items, res.Walk)
		}
	}
}

// DefiLlama's prices are outside bytes: whatever they say, a price taken
// from them is above nothing and of a coin and a moment asked for.
func FuzzPastPrices(f *testing.F) {
	b, err := testdata.ReadFile("testdata/llama-past.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(b)
	f.Add([]byte(`{"coins":{"coingecko:usds":{"prices":[{"timestamp":1798293600,"price":-1},{"timestamp":-9223372036854775808,"price":1e308}]}}}`))
	to := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	claims := []claim{{gecko: "usds", to: to, before: 1, after: 1.03, unit: PricePeg}, {gecko: "movement", from: to.Add(-time.Hour), to: to, before: 1, after: 2, unit: Price}}
	f.Fuzz(func(t *testing.T, doc []byte) {
		past, err := parsePast(doc, claims)
		if err != nil {
			return
		}
		for id, prices := range past {
			for at, p := range prices {
				if id != "usds" && id != "movement" || at != to.Unix() && at != to.Add(-time.Hour).Unix() || !(p > 0) || p > maxValue {
					t.Fatalf("%s at %d is %v", id, at, p)
				}
			}
		}
		for _, c := range claims {
			if backed, before, after, _ := c.held(past); backed && (math.IsNaN(before) || math.IsNaN(after) || c.text(before, after, counter{}) == "") {
				t.Fatalf("%+v backed by %v and %v", c, before, after)
			}
		}
	})
}

// serveDAI is the recorded APIs with DAI's days in dollars on Coinbase from
// 4 May 2021 to 31 December 2023, recorded on 26 December 2026, and no
// hours, and readDAI reads them from 10 March 2023 on.
func serveDAI(t *testing.T) *apis {
	t.Helper()
	b, err := testdata.ReadFile("testdata/coinbase-dai-2023.json")
	if err != nil {
		t.Fatal(err)
	}
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		switch {
		case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/DAI-USD/candles?granularity=86400"):
			return 0, string(b), true
		case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/"):
			return http.StatusNotFound, "", true
		}
		return 0, "", false
	}
	return a
}
