package data

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// mapRecorded is the map st makes again of m, or of none, from the
// recorded answers, each cut as a site keeps it, with the addresses of
// broken failing. Only the lists are read, no asset's prices.
func mapRecorded(t *testing.T, st site, m *store.Map, broken map[string]bool) (*store.Map, error) {
	t.Helper()
	cuts := map[string]keep{}
	for _, s := range []site{coinbase, kraken, binance, venues} {
		maps.Copy(cuts, s.kept)
	}
	fetch := func(address string) ([]byte, error) {
		name, ok := answer(address)
		if !ok || broken[address] {
			return nil, fmt.Errorf("%s answered 503", address)
		}
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			return nil, err
		}
		if k, ok := cuts[address]; ok && k.cut != nil {
			return k.cut(b)
		}
		return b, nil
	}
	if m == nil {
		m = &store.Map{Mapped: -1}
	}
	return m, st.remap(fetch, m, 3)
}

// pegs is the coins held at a dollar of a map, by their names.
func pegs(m *store.Map) []string {
	var out []string
	for _, p := range m.Places {
		if p.Kind == "peg" {
			out = append(out, p.Name)
		}
	}
	slices.Sort(out)
	return out
}

// Every coin held at a dollar with $500 million or more on Ethereum is
// mapped on each exchange that trades it against the dollar, as a place
// of its own kind, by the symbol the exchange gives it and named as its
// issuer writes it: three on Coinbase and eight on Kraken in the
// recorded answers. Binance trades every coin against USDT, so it maps
// none, and the gap between exchanges compares none.
func TestCoinsHeldAtADollarAreMapped(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		st    site
		coins []string
	}{
		{coinbase, []string{"USD1", "USDS", "USDT"}},
		{kraken, []string{"DAI", "PYUSD", "RLUSD", "USD1", "USDC", "USDS", "USDT", "USDe"}},
		{binance, nil},
		{venues, nil},
	} {
		m, err := mapRecorded(t, tc.st, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.st.Name, err)
		}
		if got := pegs(m); !slices.Equal(got, tc.coins) {
			t.Errorf("%s maps the coins %q, want %q", tc.st.Name, got, tc.coins)
		}
		for _, p := range m.Places {
			if p.Kind == "peg" && p.Subject != strings.ToUpper(p.Name)+"-USD" {
				t.Errorf("%s: %+v", tc.st.Name, p)
			}
		}
	}
	// A coin is read as an asset is, its days kept in dollars, and in the
	// calm weeks recorded it is told nowhere off its peg.
	usdt := store.Place{Kind: "peg", Subject: "USDT-USD", Name: "USDT"}
	res, _, _ := readVenue(t, serve(t), coinbase, pricesAt, &store.Map{Mapped: 3, Version: coinbase.version, Places: []store.Place{usdt}})
	if s := res.Map.Series[usdt.Key()]; res.Map.Places[0].Failed != "" || s.Unit != Price || len(s.Values) < 700 || len(res.Items) != 0 {
		t.Errorf("%+v, %d days in %s, told %+v", res.Map.Places[0], len(s.Values), s.Unit, res.Items)
	}
}

// When DefiLlama's list of stablecoins cannot be read, an exchange still
// maps its assets, keeps the coins it mapped before, and says why. A coin
// already on the map is kept however far off its dollar it trades, since
// that is the news, where a coin new to it is taken only near its
// dollar, so a token sharing its symbol is never read for it.
func TestCoinsAreKeptWhenTheirListCannotBeRead(t *testing.T) {
	t.Parallel()
	down := map[string]bool{llamaStableList: true}
	m, err := mapRecorded(t, kraken, nil, down)
	if err != nil {
		t.Fatalf("the assets are not mapped without the stablecoins: %v", err)
	}
	if len(m.Places) < 40 || len(pegs(m)) != 0 || !strings.Contains(m.Unmapped, "stablecoins could not be read") {
		t.Errorf("%d places, coins %q, unmapped %q", len(m.Places), pegs(m), m.Unmapped)
	}
	m.Places = append(m.Places, store.Place{Kind: "peg", Subject: "USDC-USD", Name: "USDC", Seen: 2, Visited: true})
	m, err = mapRecorded(t, kraken, m, down)
	if i := slices.IndexFunc(m.Places, func(p store.Place) bool { return p.Kind == "peg" }); err != nil || i < 0 || m.Places[i].Subject != "USDC-USD" || m.Places[i].Seen != 2 || !m.Places[i].Visited {
		t.Errorf("the coins of the map before are not kept: %+v, %v", m.Places, err)
	}
	// With the list read again, the map is whole.
	m, err = mapRecorded(t, kraken, m, nil)
	if err != nil || len(pegs(m)) != 8 || m.Unmapped != "" {
		t.Errorf("coins %q, unmapped %q, %v", pegs(m), m.Unmapped, err)
	}
	b, err := testdata.ReadFile("testdata/" + recorded[llamaStableList])
	if err != nil {
		t.Fatal(err)
	}
	cut, err := pegsCut(b)
	if err != nil {
		t.Fatal(err)
	}
	// Each coin links its page on CoinGecko, by the list's own ID.
	for _, p := range m.Places {
		if want := map[string]string{"USDT": "https://www.coingecko.com/en/coins/tether", "USDC": "https://www.coingecko.com/en/coins/usd-coin"}[p.Name]; p.Kind == "peg" && want != "" && p.Page != want {
			t.Errorf("%s links %q, want %q", p.Name, p.Page, want)
		}
	}
	// USDC trading at 70 cents: new to the map it is left out, kept on
	// it it stays.
	quotes := map[string]quote{"USDC": {product: "USDC-USD", last: 0.7}, "USDT": {product: "USDT-USD", last: 0.999}}
	none := func(string) bool { return false }
	got, err := pegPlaces(cut, quotes, none)
	if err != nil || len(got) != 1 || got[0].Name != "USDT" {
		t.Errorf("new to the map: %+v, %v", got, err)
	}
	got, err = pegPlaces(cut, quotes, func(product string) bool { return product == "USDC-USD" })
	if err != nil || len(got) != 2 {
		t.Errorf("kept on the map: %+v, %v", got, err)
	}
}

// When USDC lost its peg on 10 and 11 March 2023, DAI went with it, since
// USDC backed much of it: it closed at $0.9699 on Coinbase on 11 March,
// farther under its dollar than on any day of the year before, and all
// markets together had it at $0.9669. It is told in dollars to the hundredth
// of a cent, linking DAI's page on CoinGecko, and the day after, 0.63 %
// under, is ordinary trading and not told.
func TestACoinOffItsPegIsTold(t *testing.T) {
	t.Parallel()
	a := serveDAI(t)
	a.past = func(coin string, at time.Time) float64 {
		if coin == "dai" && at.Equal(time.Date(2023, 3, 12, 0, 0, 0, 0, time.UTC)) {
			return 0.966877
		}
		return 0
	}
	m := &store.Map{Mapped: 3, Version: coinbase.version, Places: []store.Place{{Kind: "peg", Subject: "DAI-USD", Name: "DAI", Page: "https://www.coingecko.com/en/coins/dai"}}}
	res := readDAI(t, a, m, nil)
	if len(res.Items) != 1 {
		t.Fatalf("%d items, want DAI under its peg: %+v", len(res.Items), res.Items)
	}
	first := res.Items[0]
	if first.Title != "DAI at $0.9699, 3.01 % under its dollar peg" ||
		first.Text != "DAI closed at $0.9699 on Coinbase on 11 March 2023, 3.01 % under the dollar it is held at. A close this far under came on no day of the 365 days before. Over all markets it stood at $0.9669 then, by the prices DefiLlama keeps." ||
		first.URL != "https://www.coingecko.com/en/coins/dai" || first.Place != "peg/DAI-USD" || first.Stands < priceBar || first.Series == nil {
		t.Fatalf("%+v", first)
	}
	keptApart(t, first.Text, first.Numbers)
	// Both prices are DAI's, at the close of the same day.
	for _, n := range first.Numbers {
		if n.Of != "DAI" || !n.To.Equal(time.Date(2023, 3, 11, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%+v is kept, want DAI's on 11 March 2023", n)
		}
	}
	// What research reads of it says the closes before to the hundredth
	// of a cent too, as the title does.
	if told, _ := Told(first); !strings.Contains(told, "DAI stood at $0.9998.") || !strings.Contains(told, "about where it stood a week before, on 3 March 2023, at $0.9998") {
		t.Errorf("research reads %q", told)
	}
	if res = readDAI(t, a, res.Map, func(id string) bool { return id == first.ID }); len(res.Items) != 0 {
		t.Errorf("with 11 March told, told %+v", res.Items)
	}
}

// readDAI reads Coinbase from the APIs a from 10 March 2023 on, as of the
// year after.
func readDAI(t *testing.T, a *apis, m *store.Map, seen func(string) bool) sources.Result {
	t.Helper()
	c := sources.Client()
	c.Transport = to{a.Server}
	r := Reader{Client: c, Now: func() time.Time { return time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC) }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: coinbase.Address}, Since: time.Date(2023, 3, 10, 12, 0, 0, 0, time.UTC), Map: m, Briefs: 3, Seen: seen, Room: sources.NewRoom(plenty, r.Now)})
	if err != nil {
		t.Fatal(err)
	}
	return res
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
		o, ok := strongestOff(s, store.Series{}, s.First, 0.005, func(o offPeg) bool { return slices.Contains(told, o.at) })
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
	// An exchange that gives a month of hours, as Kraken does, keeps a
	// year of them only after a year. Until then an hour is counted
	// against the closes of the days, and the hour to 19:00 on 12 March
	// is the first in a year as far over: it clears the bar.
	b, err = testdata.ReadFile("testdata/coinbase-usdt-2023.json")
	if err != nil {
		t.Fatal(err)
	}
	points, err := parseCoinbaseCandles(b)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := strongestOff(s, Daily(points, Price), s.First, 0.005, func(offPeg) bool { return false })
	if !ok || !o.at.Equal(want[0]) || o.days != 0 || o.of != year || o.stands() < priceBar {
		t.Errorf("against a year of days the hour %+v stands %.3f", o, o.stands())
	}
}

// A break that deepens on a day already told is told again once it is
// twice as far off, so the story says how far the coin fell, and a close
// nearer the dollar than one told that day is not told again.
func TestABreakThatDeepensIsToldAgain(t *testing.T) {
	t.Parallel()
	d := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
	days := store.Series{Unit: Price, First: d.AddDate(0, 0, -400), Values: slices.Repeat([]float64{1}, 400)}
	// hours is a year of calm hours and the hours of the day d, closes.
	hours := func(closes ...float64) store.Series {
		h := store.Series{Unit: Price, Step: time.Hour, First: days.First, Values: slices.Repeat([]float64{1}, 400*24)}
		h.Values = append(h.Values, closes...)
		return h
	}
	ser := series{Address: coinbasePage("USDC-USD"), Name: "USDC", Page: coinbasePage("USDC-USD"), Unit: Price}
	told := map[string]bool{}
	find := func(h store.Series) (store.Item, bool) {
		f, ok := pegFound(days, h, d, d, ser, "Kraken", func(id string) bool { return told[id] })
		if ok {
			told[f.item.ID] = true
		}
		return f.item, ok
	}
	calm := slices.Repeat([]float64{1}, 11)
	// 2.90 % under in the hour to 12:00 is ordinary trading, and 3.10 % is
	// not.
	if it, ok := find(hours(append(slices.Clone(calm), 0.971)...)); ok {
		t.Errorf("told %q", it.Title)
	}
	it, ok := find(hours(append(slices.Clone(calm), 0.969)...))
	if !ok || it.Title != "USDC at $0.9690, 3.10 % under its dollar peg" {
		t.Fatalf("%v %q", ok, it.Title)
	}
	// 4 % under an hour later is no farther by a step.
	if it, ok := find(hours(append(slices.Clone(calm), 0.969, 0.96)...)); ok {
		t.Errorf("told again at %q", it.Title)
	}
	// 10 % under in the hour to 21:00 is told.
	later := append(append(slices.Clone(calm), 0.969, 0.96), slices.Repeat([]float64{0.95}, 8)...)
	later = append(later, 0.90)
	it, ok = find(hours(later...))
	if !ok || it.Title != "USDC at $0.9000, 10.00 % under its dollar peg" {
		t.Fatalf("%v %q", ok, it.Title)
	}
	// The day's close at 5 % under, nearer the dollar than its hour told,
	// is not.
	closed := days
	closed.Values = append(slices.Clone(days.Values), 0.95)
	if it, ok := pegFound(closed, hours(later...), d, d, ser, "Kraken", func(id string) bool { return told[id] }); ok {
		t.Errorf("told again at %q", it.item.Title)
	}
}

// DefiLlama's list of stablecoins is outside bytes. What a site keeps of
// it holds only coins held at the dollar with pegSupply or more on
// Ethereum, and the places made of it are coins the exchange trades
// against the dollar, once each, by a symbol that can be asked for and
// a name that can stand in a title.
func FuzzStablecoinList(f *testing.F) {
	b := fixture(f, llamaStableList)
	f.Add(b[:min(len(b), 4096)])
	f.Add([]byte(`{"peggedAssets":[{"symbol":"USDe","name":"Ethena USDe","pegType":"peggedUSD","chainCirculating":{"Ethereum":{"current":{"peggedUSD":6e9}}}},{"symbol":"usde","pegType":"peggedUSD","chainCirculating":{"Ethereum":{"current":{"peggedUSD":1e9}}}}]}`))
	f.Add([]byte(`{"peggedAssets":[{"symbol":"ı","pegType":"peggedUSD","chainCirculating":{"Ethereum":{"current":{"peggedUSD":1e309}}}},{"symbol":"EURC","pegType":"peggedEUR","chainCirculating":{"Ethereum":{"current":{"peggedUSD":1e9}}}}]}`))
	quotes := map[string]quote{"USDE": {product: "USDE-USD", last: 1}, "USDT": {product: "USDT-USD", last: 0.5}, "I": {product: "I-USD", last: 1}}
	f.Fuzz(func(t *testing.T, doc []byte) {
		cut, err := pegsCut(doc)
		if err != nil {
			return
		}
		var coins []pegged
		if err := json.Unmarshal(cut, &coins); err != nil || len(coins) == 0 {
			t.Fatalf("kept %q: %v", cut, err)
		}
		for _, c := range coins {
			if !(c.Supply >= pegSupply) || c.Supply > maxValue {
				t.Fatalf("kept %+v", c)
			}
		}
		for _, had := range []func(string) bool{func(string) bool { return false }, func(string) bool { return true }} {
			places, err := pegPlaces(cut, quotes, had)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for _, p := range places {
				q, ok := quotes[strings.ToUpper(p.Name)]
				if p.Kind != "peg" || !ok || p.Subject != q.product || seen[p.Subject] || !pegName.MatchString(p.Name) || !had(p.Subject) && q.last != 1 {
					t.Fatalf("place %+v of %q", p, cut)
				}
				seen[p.Subject] = true
			}
		}
	})
}
