package data

import (
	"context"
	"fmt"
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
// and no room for a history.
func readHeld(t *testing.T, a *apis, st site, now time.Time, m *store.Map, most int) (sources.Result, []string) {
	t.Helper()
	c := sources.Client()
	c.Transport = to{a.Server}
	r := Reader{Client: c, Now: func() time.Time { return now }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	a.mu.Lock()
	before := len(a.asked)
	a.mu.Unlock()
	res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: st.Address},
		Since: pricesSince, Map: m, Briefs: 3, Calls: most})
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

// A walk that found nothing goes on into the rest of the site, and stops
// at its cut-off: what it read counts, the rest waits for the next
// Collect, and the result says so. An ordinary walk of a site is never
// cut, however low the cut-off.
func TestAWalkStopsAtItsCutOff(t *testing.T) {
	a := serve(t)
	m := store.Map{Mapped: 0, Version: growthepie.version}
	for i := range 20 {
		// Ethereum's transactions, given for every chain, in which
		// nothing stands out, see TestASmallMapIsWalkedWhole.
		m.Places = append(m.Places, store.Place{Kind: "txcount", Subject: fmt.Sprintf("chain-%d", i), Name: fmt.Sprintf("Chain %d", i)})
	}
	for _, tc := range []struct {
		name       string
		most, want int
		more       bool
	}{
		{"no cut-off, the walk and two rounds more", 0, 12, false},
		{"a cut-off it never reaches", 13, 12, false},
		{"a cut-off in the last round", 10, 10, true},
		{"under an ordinary walk, 4 places of 2 calls", 1, 8, true},
	} {
		r := a.reader(5)
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: growthepie.Address},
			Since: since, Map: &m, Briefs: 1, Calls: tc.most})
		if err != nil {
			t.Fatal(err)
		}
		visited := 0
		for _, p := range res.Map.Places {
			if p.Visited {
				visited++
			}
		}
		if len(res.Walk) != tc.want || res.Calls != tc.want || visited != tc.want || res.More != tc.more {
			t.Errorf("%s: %d places walked, %d calls, %d marked visited, more left %v, want %d and %v", tc.name, len(res.Walk), res.Calls, visited, res.More, tc.want, tc.more)
		}
	}
}

// A map read again from the site's index is not counted, so the brief a
// site is mapped anew never looks like a burst, which would leave it
// unmapped for good.
func TestAMapReadAgainIsNotCounted(t *testing.T) {
	a := serve(t)
	r := a.reader(5)
	r.Now = func() time.Time { return recordedAt }
	res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: growthepie.Address}, Since: since, Calls: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Map.Places) < 20 {
		t.Fatalf("the site has %d places mapped", len(res.Map.Places))
	}
	a.mu.Lock()
	index := len(a.asked) - res.Calls
	a.mu.Unlock()
	if res.Calls == 0 || res.Calls > 2*walkSize || index < 1 {
		t.Errorf("%d calls counted and %d of the index: want the walk's alone", res.Calls, index)
	}
}

// After 40 days with no Collect every asset of an exchange lacks days
// and hours, four calls and more each. A Collect asks as many as its
// cut-off, and the assets left keep what they had and are read by the
// next ones, until every one is up to date with what a whole read has.
func TestAnExchangeCatchesUpOverTheCollects(t *testing.T) {
	t.Parallel()
	a := serve(t)
	few := store.Map{Mapped: 3, Version: coinbase.version}
	for _, name := range []string{"AAVE", "ARB", "COMP", "CRV", "ENA", "ETH", "LDO", "OP", "PENDLE", "SKY", "UNI", "ZK"} {
		few.Places = append(few.Places, store.Place{Kind: "price", Subject: name + "-USD", Name: name})
	}
	whole, _, _ := readSeen(t, a, coinbase, pricesAt, &few, nil)
	m := behind(whole.Map, 40*24)
	assets := len(m.Places)
	const most = 16
	left := assets
	for n := 1; left > 0; n++ {
		if n > 5 {
			t.Fatalf("%d of %d assets are still behind after %d Collects", left, assets, n-1)
		}
		before := m
		res, asked := readHeld(t, a, coinbase, pricesAt, m, most)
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
	}
}

// The gaps between exchanges do the same: an asset is compared once the
// hours of every exchange it is on fit in the cut-off, and one left
// keeps the hours it had.
func TestTheGapsCatchUpOverTheCollects(t *testing.T) {
	t.Parallel()
	a := serve(t)
	whole, _ := readHeld(t, a, venues, gapsAt, nil, 0)
	m := behind(whole.Map, 25*24)
	// The day's upkeep, never cut, is a call for each asset on each of
	// its exchanges, 17, for USDT, and for each of the 3 tickers. The 25
	// days take one more for each of 6 assets on Coinbase.
	first, _ := readHeld(t, a, venues, gapsAt, m, 1)
	if n := len(first.Walk); !first.More || n == 0 || n >= 6 {
		t.Fatalf("the first Collect compared %d of 6 assets, more left %v", n, first.More)
	}
	read := visitedBy(first)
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
	second, _ := readHeld(t, a, venues, gapsAt, first.Map, 1)
	if second.More || len(second.Walk) != 6 || !reflect.DeepEqual(second.Map.Series, whole.Map.Series) {
		t.Errorf("the second Collect compared %d of 6 assets, more left %v, and keeps %d series, want the whole read's %d", len(second.Walk), second.More, len(second.Map.Series), len(whole.Map.Series))
	}
}
