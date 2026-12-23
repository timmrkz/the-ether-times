package data

import (
	"context"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// readHeld reads st at now from the map m with a cut-off of most calls
// and room for a history.
func readHeld(t *testing.T, a *apis, st site, now time.Time, m *store.Map, most int, room time.Duration) (sources.Result, []string) {
	t.Helper()
	c := sources.Client()
	c.Transport = to{a.Server}
	r := Reader{Client: c, Now: func() time.Time { return now }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	a.mu.Lock()
	before := len(a.asked)
	a.mu.Unlock()
	res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: st.Address},
		Since: pricesSince, Map: m, Briefs: 3, Calls: most, Room: sources.NewRoom(room, func() time.Time { return now })})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return res, slices.Clone(a.asked[before:])
}

// behind is a map of st whose series end the hours before they did, as
// after that long with no Collect.
func behind(m *store.Map, hours int) *store.Map {
	out := *m
	out.Places = slices.Clone(m.Places)
	out.Series = maps.Clone(m.Series)
	for key, s := range out.Series {
		n := hours
		if s.Step != time.Hour {
			n = hours / 24
		}
		s.Values = s.Values[:len(s.Values)-n]
		out.Series[key] = s
	}
	return &out
}

// visitedBy is the places a read says it visited.
func visitedBy(res sources.Result) []string {
	var out []string
	for _, v := range res.Walk {
		out = append(out, v.Place)
	}
	return out
}

// A map read again from the site's index is not counted, so the brief a
// site is mapped anew never looks like a burst, which would leave it
// unmapped for good. And an ordinary day's work, a call for each asset
// of an exchange and for each asset on each exchange compared, is read
// whole however low the cut-off.
func TestTheIndexIsNotCountedAndADaysWorkIsNeverCut(t *testing.T) {
	t.Parallel()
	a := serve(t)
	for _, tc := range []struct {
		st  site
		now time.Time
	}{{growthepie, recordedAt}, {coinbase, pricesAt}, {venues, gapsAt}} {
		whole, _ := readHeld(t, a, tc.st, tc.now, nil, 0, plenty)
		m := behind(whole.Map, 24)
		plain, _ := readHeld(t, a, tc.st, tc.now, m, 1, 0)
		m.Mapped = -1
		again, asked := readHeld(t, a, tc.st, tc.now, m, 1, 0)
		if again.Map.Mapped == -1 || len(asked) <= again.Calls {
			t.Errorf("%s was not mapped again: %d calls, %d counted", tc.st.Name, len(asked), again.Calls)
		}
		if plain.Calls == 0 || again.Calls != plain.Calls {
			t.Errorf("%s counts %d calls with its index read and %d without", tc.st.Name, again.Calls, plain.Calls)
		}
		if plain.More || again.More {
			t.Errorf("%s left some of a day's work: %d places read", tc.st.Name, len(plain.Walk))
		}
	}
}

// The history of assets new to an exchange is filled in the room, past
// the cut-off, which it neither ends at nor counts in.
func TestTheHistoryIsNoPartOfTheCutOff(t *testing.T) {
	t.Parallel()
	a := serve(t)
	whole, _ := readHeld(t, a, coinbase, pricesAt, few(), 0, plenty)
	m := behind(whole.Map, 24)
	for _, p := range m.Places[:len(m.Places)/2] {
		delete(m.Series, p.Key())
		delete(m.Series, hoursKey(p))
	}
	const most = 14
	res, asked := readHeld(t, a, coinbase, pricesAt, m, most, plenty)
	if res.More || res.Calls > most || len(asked) < 2*most {
		t.Errorf("%d calls of the network, %d counted, more left %v, with a cut-off of %d", len(asked), res.Calls, res.More, most)
	}
	for key, want := range whole.Map.Series {
		if got := res.Map.Series[key]; len(got.Values) != len(want.Values) || got.Whole != want.Whole {
			t.Errorf("%s keeps %d values, whole %v, want %d and %v", key, len(got.Values), got.Whole, len(want.Values), want.Whole)
		}
	}
}

// few is a map of twelve assets of Coinbase with nothing read of them.
func few() *store.Map {
	m := store.Map{Mapped: 3, Version: coinbase.version}
	for _, name := range []string{"AAVE", "ARB", "COMP", "CRV", "ENA", "ETH", "LDO", "OP", "PENDLE", "SKY", "UNI", "ZK"} {
		m.Places = append(m.Places, store.Place{Kind: "price", Subject: name + "-USD", Name: name, Page: geckoPage(strings.ToLower(name))})
	}
	return &m
}

// After 40 days with no Collect every asset of an exchange lacks days
// and hours, four calls and more each. A Collect asks as many as its
// cut-off, and the assets left keep what they had and are read by the
// next ones, until every one is up to date with what a whole read has.
func TestAnExchangeCatchesUpOverTheCollects(t *testing.T) {
	t.Parallel()
	a := serve(t)
	whole, _ := readHeld(t, a, coinbase, pricesAt, few(), 0, plenty)
	m := behind(whole.Map, 40*24)
	assets := len(m.Places)
	const most = 16
	left := assets
	for n := 1; left > 0; n++ {
		if n > 5 {
			t.Fatalf("%d of %d assets are still behind after %d Collects", left, assets, n-1)
		}
		before := m
		res, asked := readHeld(t, a, coinbase, pricesAt, m, most, 0)
		m = res.Map
		// The assets begun when the cut-off was spent are read to their
		// end, at most pricesAtOnce of them, of 4 calls each.
		if len(asked) != res.Calls || len(asked) > most+4*pricesAtOnce {
			t.Fatalf("Collect %d asked %d calls and counts %d, with a cut-off of %d", n, len(asked), res.Calls, most)
		}
		read := visitedBy(res)
		left = 0
		for _, p := range m.Places {
			for _, key := range []string{p.Key(), hoursKey(p)} {
				got, want := m.Series[key], before.Series[key]
				same := reflect.DeepEqual(got, want)
				if slices.Contains(read, p.Key()) {
					// Up to date: every day and hour a whole read has.
					want = whole.Map.Series[key]
					same = len(want.Values) > 0 && len(got.Values) == len(want.Values) && got.First.Equal(want.First)
				}
				if !same {
					t.Fatalf("Collect %d, %s: %d values to %s, want %d", n, key, len(got.Values), got.Day(len(got.Values)-1), len(want.Values))
				}
			}
			if p.Failed != "" {
				t.Errorf("Collect %d: %s says %s", n, p.Name, p.Failed)
			}
			if !slices.Contains(read, p.Key()) {
				left++
			}
		}
		if res.More != (left > 0) {
			t.Fatalf("Collect %d left %d assets and says more is left: %v", n, left, res.More)
		}
		if n == 1 && (left == 0 || left == assets) {
			t.Fatalf("the first Collect read %d of %d assets, want some of them", assets-left, assets)
		}
		if n == 1 && !slices.Contains(read, "price/ETH-USD") {
			t.Errorf("the first Collect left ether and read %v", read)
		}
	}
}

// Ether's turn is the first, and it is read however late its work gets
// to run: held here until the assets behind it have spent the cut-off,
// it still has every day and hour a whole read has.
func TestEtherIsReadHoweverLateItsWorkRuns(t *testing.T) {
	t.Parallel()
	a := serve(t)
	whole, _ := readHeld(t, a, coinbase, pricesAt, few(), 0, plenty)
	m := behind(whole.Map, 40*24)
	const most = 16
	ether := store.Place{Kind: "price", Subject: "ETH-USD"}
	spent := make(chan struct{})
	n := 0
	a.instead = func(string) (int, string, bool) {
		if n++; n == most {
			close(spent)
		}
		return 0, "", false
	}
	late, venue := coinbase, *coinbase.venue
	venue.hours = func(product string, from, to time.Time) string {
		if product == "ETH-USD" {
			<-spent
		}
		return coinbase.venue.hours(product, from, to)
	}
	late.venue = &venue
	r := a.reader(1)
	r.Now = func() time.Time { return pricesAt }
	res, err := r.readPrices(context.Background(), sources.Request{Since: pricesSince, Briefs: 3, Calls: most}, late, *m)
	if err != nil {
		t.Fatal(err)
	}
	if !res.More {
		t.Fatal("the read had room for every asset, want a cut-off that leaves some")
	}
	if read := visitedBy(res); !slices.Contains(read, ether.Key()) {
		t.Fatalf("the Collect left ether and read %v", read)
	}
	for _, key := range []string{ether.Key(), hoursKey(ether)} {
		if got, want := len(res.Map.Series[key].Values), len(whole.Map.Series[key].Values); got == 0 || got != want {
			t.Errorf("%s keeps %d values, want %d", key, got, want)
		}
	}
}

// The gaps between exchanges do the same: an asset is compared once the
// hours of every exchange it is on fit in the cut-off, and one left
// keeps the hours it had.
func TestTheGapsCatchUpOverTheCollects(t *testing.T) {
	t.Parallel()
	a := serve(t)
	whole, _ := readHeld(t, a, venues, gapsAt, nil, 0, 0)
	m := behind(whole.Map, 25*24)
	// The day's upkeep, never cut, is a call for each asset on each of
	// its exchanges, 17, for USDT, and for each of the 3 tickers. The 25
	// days take one more for each of 6 assets on Coinbase.
	first, _ := readHeld(t, a, venues, gapsAt, m, 1, 0)
	if n := len(first.Walk); !first.More || n == 0 || n >= 6 {
		t.Fatalf("the first Collect compared %d of 6 assets, more left %v", n, first.More)
	}
	read := visitedBy(first)
	if !slices.Contains(read, "gap/ETH-USD") {
		t.Errorf("the first Collect left ether and compared %v", read)
	}
	for key, got := range first.Map.Series {
		product, _, _ := strings.Cut(strings.TrimPrefix(key, "hours:"), " ")
		want := m.Series[key]
		if product == usdtProduct || slices.Contains(read, store.Place{Kind: "gap", Subject: product}.Key()) {
			want = whole.Map.Series[key]
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s keeps %d hours, want %d", key, len(got.Values), len(want.Values))
		}
	}
	second, _ := readHeld(t, a, venues, gapsAt, first.Map, 1, 0)
	if second.More || len(second.Walk) != 6 || !reflect.DeepEqual(second.Map.Series, whole.Map.Series) {
		t.Errorf("the second Collect compared %d of 6 assets, more left %v, and keeps %d series, want the whole read's %d", len(second.Walk), second.More, len(second.Map.Series), len(whole.Map.Series))
	}
}
