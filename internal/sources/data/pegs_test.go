package data

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Every coin held at a dollar with $500 million or more on Ethereum is
// read on each exchange that trades it against the dollar, as a place
// of its own kind, by the symbol the exchange gives it: three on
// Coinbase and eight on Kraken in the recorded answers. Binance trades
// every coin against USDT, so it reads none, and the gap between
// exchanges compares none. In the calm weeks recorded none is told.
func TestCoinsHeldAtADollarAreRead(t *testing.T) {
	t.Parallel()
	a := serve(t)
	for _, tc := range []struct {
		st    site
		at    time.Time
		coins []string
	}{
		{coinbase, pricesAt, []string{"USD1", "USDS", "USDT"}},
		{kraken, pricesAt, []string{"DAI", "PYUSD", "RLUSD", "USD1", "USDC", "USDE", "USDS", "USDT"}},
		{binance, binanceAt, nil},
		{venues, pricesAt, nil},
	} {
		res, _, _ := readVenue(t, a, tc.st, tc.at, nil)
		var coins []string
		for _, p := range res.Map.Places {
			if p.Kind != "peg" {
				continue
			}
			coins = append(coins, p.Name)
			if s := res.Map.Series[p.Key()]; p.Failed != "" || p.Subject != p.Name+"-USD" || s.Unit != Price || len(s.Values) < 700 {
				t.Errorf("%s: %+v, %d days", tc.st.Name, p, len(s.Values))
			}
		}
		slices.Sort(coins)
		if !slices.Equal(coins, tc.coins) {
			t.Errorf("%s reads the coins %q, want %q", tc.st.Name, coins, tc.coins)
		}
		for _, it := range res.Items {
			if store.PlaceKind(it.Place) == "peg" {
				t.Errorf("%s told %q in a calm month", tc.st.Name, it.Title)
			}
		}
	}
}

// When USDC lost its peg on 10 and 11 March 2023, dollars ran to USDT,
// which closed over its dollar on Coinbase for days: $1.0078 on 12 March,
// its farthest, and $1.0077 the day before, farther than on any day of
// the year before. Read from 10 March on, the farthest day is told first,
// and with it told the next farthest, each in dollars to the hundredth
// of a cent, linking USDT's page on Coinbase.
func TestACoinOffItsPegIsTold(t *testing.T) {
	t.Parallel()
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		switch {
		case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/USDT-USD/candles?granularity=86400"):
			// USDT's days in dollars on Coinbase from its listing on 4 May
			// 2021 to 31 December 2023, recorded on 20 December 2026.
			b, err := testdata.ReadFile("testdata/coinbase-usdt-2023.json")
			if err != nil {
				return http.StatusInternalServerError, "", true
			}
			return 0, string(b), true
		case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/"):
			return http.StatusNotFound, "", true
		}
		return 0, "", false
	}
	at := time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC)
	since := time.Date(2023, 3, 10, 12, 0, 0, 0, time.UTC)
	m := &store.Map{Mapped: 3, Version: coinbase.version, Places: []store.Place{{Kind: "peg", Subject: "USDT-USD", Name: "USDT"}}}
	read := func(m *store.Map, seen func(string) bool) sources.Result {
		t.Helper()
		c := sources.Client()
		c.Transport = to{a.Server}
		r := Reader{Client: c, Now: func() time.Time { return at }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: coinbase.Address}, Since: since, Map: m, Briefs: 3, Seen: seen, Room: plenty})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := read(m, nil)
	if len(res.Items) != 1 {
		t.Fatalf("%d items, want USDT over its peg: %+v", len(res.Items), res.Items)
	}
	first := res.Items[0]
	if first.Title != "USDT at $1.0078, 0.78 % over its dollar peg" ||
		first.Text != "USDT closed at $1.0078 on Coinbase on 12 March 2023, 0.78 % over the dollar it is held at. A close this far over came on no day of the 365 days before." ||
		first.URL != "https://www.coinbase.com/price/usdt" || first.Place != "peg/USDT-USD" || first.Stands < priceBar || first.Series == nil {
		t.Errorf("%+v", first)
	}
	res = read(res.Map, func(id string) bool { return id == first.ID })
	if len(res.Items) != 1 || !strings.Contains(res.Items[0].Text, "$1.0077 on Coinbase on 11 March 2023") {
		t.Errorf("with 12 March told, told %+v", res.Items)
	}
}

// A coin's hours are read for how far each closes from its dollar: of
// USDT's hours on Coinbase from 10 to 13 March 2023, the farthest of each
// day is the day's, the hour to 19:00 UTC on 12 March at $1.0150 the
// farthest of all, and an hour of the same day nearer the dollar is no
// finding of its own. With four days of hours before it, how rare it is
// cannot be said, so it stands for its distance alone, under the bar.
func TestACoinsHoursAreReadForHowFarTheyAreOff(t *testing.T) {
	b, err := testdata.ReadFile("testdata/coinbase-usdt-2023-hours.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]float64
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(rows, func(x, y []float64) int { return int(x[0] - y[0]) })
	s := store.Series{Unit: Price, Step: time.Hour, First: time.Unix(int64(rows[0][0]), 0).UTC()}
	for i, r := range rows {
		if want := s.First.Add(time.Duration(i) * time.Hour); !time.Unix(int64(r[0]), 0).Equal(want) {
			t.Fatalf("the recorded hours skip %s", want)
		}
		s.Values = append(s.Values, r[4])
	}
	var told []time.Time
	for {
		o, ok := strongestOff(s, s.First, func(o offPeg) bool { return slices.Contains(told, o.at) })
		if !ok {
			break
		}
		told = append(told, o.at)
		if len(told) == 1 {
			ser := series{Address: coinbasePage("USDT-USD"), Name: "USDT", Page: coinbasePage("USDT-USD"), Unit: Price}
			it := o.item(ser, "Coinbase", store.Series{Unit: Price})
			if it.Text != "USDT closed at $1.0150 on Coinbase in the hour to 19:00 UTC on 12 March 2023, 1.50 % over the dollar it is held at." || it.Stands >= priceBar || it.Stands != o.off() {
				t.Errorf("%q stands %.3f", it.Text, it.Stands)
			}
		}
	}
	want := []time.Time{time.Date(2023, 3, 12, 19, 0, 0, 0, time.UTC)}
	if len(told) != 3 || !told[0].Equal(want[0]) {
		t.Errorf("told the hours %v, want the farthest of each day off its peg, %s first", told, want[0])
	}
	for i, x := range told {
		for _, y := range told[i+1:] {
			if day(x).Equal(day(y)) {
				t.Errorf("two hours of %s told", day(x).Format(time.DateOnly))
			}
		}
	}
}
