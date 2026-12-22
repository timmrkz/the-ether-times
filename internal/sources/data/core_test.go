package data

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// coreAt is the morning after Base's active addresses jumped, on 15
// December 2026.
var coreAt = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

// serveCore is serve with growthepie's history of every number of the
// core: the active addresses of Ethereum and Base from June 2024 to 8
// December 2026, recorded on 22 December 2026, given for each of them.
func serveCore(t testing.TB) *apis {
	t.Helper()
	a := serve(t)
	b, err := testdata.ReadFile("testdata/growthepie-history-daa.json")
	if err != nil {
		t.Fatal(err)
	}
	a.instead = func(address string) (int, string, bool) {
		kind, ok := strings.CutPrefix(strings.TrimSuffix(address, ".json"), "https://api.growthepie.com/v1/export/")
		return 0, strings.ReplaceAll(string(b), `"daa"`, `"`+growthepieMetrics[kind]+`"`), ok
	}
	return a
}

// collectCore reads growthepie at now, walking by seed, with room for as
// many pieces of work that can wait as pieces, and gives the histories
// it asked for.
func collectCore(t *testing.T, a *apis, seed uint64, now time.Time, m *store.Map, briefs, pieces int) (sources.Result, []string) {
	t.Helper()
	r := a.reader(seed)
	r.Now = func() time.Time { return now }
	// Every look at the room's clock is a second later: one to make it,
	// one as the filling begins, then one a piece from the second on,
	// since the first may always begin.
	ticks := 0
	room := sources.NewRoom(time.Duration(pieces)*time.Second+time.Millisecond, func() time.Time {
		ticks++
		return now.Add(time.Duration(ticks) * time.Second)
	})
	a.mu.Lock()
	from := len(a.asked)
	a.mu.Unlock()
	res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: growthepie.Address},
		Since: now.Add(-24 * time.Hour), Map: m, Briefs: briefs, Room: room})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var histories []string
	for _, address := range a.asked[from:] {
		if kind, ok := strings.CutPrefix(address, "https://api.growthepie.com/v1/export/"); ok {
			histories = append(histories, strings.TrimSuffix(kind, ".json"))
		}
	}
	return res, histories
}

// titled says res brings a finding whose title starts with title.
func titled(res sources.Result, title string) bool {
	return slices.ContainsFunc(res.Items, func(it store.Item) bool { return strings.HasPrefix(it.Title, title) })
}

const baseJump = "Daily active addresses on Base, weekly average up 51 % in a week"

// The core is the eight numbers of Ethereum and of the ten largest layer
// 2s, worked out from what they secured, their transactions and their
// fees of 30 days, and nothing of a smaller one like Fraxtal.
func TestTheCoreIsTheLargestLayer2s(t *testing.T) {
	got, err := growthepieCoreMap(fixture(t, growthepieMaster), fixture(t, growthepieQuarter))
	if err != nil {
		t.Fatal(err)
	}
	chains, kinds := map[string]bool{}, map[string]bool{}
	for _, p := range got.places {
		if p.Core {
			chains[p.Subject], kinds[p.Kind] = true, true
		}
		if p.Core && (p.Kind == "fdv" || p.Kind == "market_cap" || p.Kind == "rent_paid" || strings.HasPrefix(p.Kind, "da_")) {
			t.Errorf("%s is in the core", p.Key())
		}
	}
	want := []string{"ethereum", "base", "polygon_pos", "robinhood", "arbitrum", "optimism", "celo", "ink", "starknet", "megaeth", "unichain"}
	if len(chains) != len(want) || len(kinds) != 8 {
		t.Errorf("the core holds %v of %v", kinds, chains)
	}
	for _, c := range want {
		if !chains[c] {
			t.Errorf("%s is not in the core: %v", c, chains)
		}
	}
	// The whole answer is cut to the newest 30 days of the three numbers
	// the chains are ranked by.
	cut, err := growthepieTopCut([]byte(`[
		{"metric_key":"tvl","origin_key":"base","date":"2026-11-12","value":900},
		{"metric_key":"tvl","origin_key":"base","date":"2026-11-13","value":1},
		{"metric_key":"tvl","origin_key":"base","date":"2026-12-12","value":2},
		{"metric_key":"tvl","origin_key":"ink","date":"2026-12-12","value":null},
		{"metric_key":"daa","origin_key":"base","date":"2026-12-12","value":7}]`))
	if want := `[{"metric_key":"tvl","origin_key":"base","date":"2026-12-12","value":3}]`; err != nil || string(cut) != want {
		t.Errorf("the cut is %s, %v, want %s", cut, err, want)
	}
}

// The day Base's active addresses jumped is told whatever the walk
// draws, from the first collection on, and from the second on no history
// is asked again: the last days of all of it are one answer.
func TestAJumpOnALargeLayer2IsToldWhateverTheWalkDraws(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	for seed := range uint64(3) {
		first, histories := collectCore(t, a, seed, coreAt, nil, 0, 20)
		if len(histories) != 8 {
			t.Errorf("the first collection read the history of %v, want all eight", histories)
		}
		if !titled(first, baseJump) {
			t.Errorf("walk %d tells nothing of Base: %+v", seed, first.Items)
		}
		again, histories := collectCore(t, a, seed, coreAt.Add(3*time.Hour), first.Map, 0, 20)
		if len(histories) != 0 {
			t.Errorf("the second collection read the history of %v again", histories)
		}
		if !titled(again, baseJump) {
			t.Errorf("the second walk %d tells nothing of Base: %+v", seed, again.Items)
		}
		// The walk draws from the rest, each place visited once.
		visits := map[string]int{}
		walked := 0
		for _, v := range again.Walk {
			if visits[v.Place]++; visits[v.Place] > 1 {
				t.Errorf("%s was visited twice", v.Place)
			}
			// A place of the core with no number in the recorded history
			// is left to the walk.
			if len(again.Map.Series[v.Place].Values) == 0 {
				walked++
			}
		}
		if walked < walkSize {
			t.Errorf("the walk visited %d places beside the core, want %d at least", walked, walkSize)
		}
	}
}

// With no room but for one piece of work, a collection reads the history
// of one number, the users' first, and the next goes on, so the core is
// whole after eight. What has no history yet is left to the walk.
func TestTheHistoryOfTheCoreFillsALittleAtATime(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	var m *store.Map
	var got []string
	for n := range 8 {
		res, histories := collectCore(t, a, 1, coreAt, m, 0, 0)
		if len(histories) != 1 {
			t.Fatalf("collection %d read the history of %v, want one", n, histories)
		}
		got, m = append(got, histories...), res.Map
		if n == 0 && !titled(res, baseJump) {
			t.Errorf("the first collection tells nothing of Base: %+v", res.Items)
		}
	}
	if want := []string{"daa", "txcount", "fees", "app_revenue", "tvl", "stables_mcap", "txcosts", "throughput"}; !slices.Equal(got, want) {
		t.Errorf("the histories were read in the order %v, want %v", got, want)
	}
	if _, histories := collectCore(t, a, 1, coreAt, m, 0, 0); len(histories) != 0 {
		t.Errorf("a whole core read the history of %v", histories)
	}
	// Once the map is read again, so is each history, one at a time, and
	// until then the one kept is read.
	res, histories := collectCore(t, a, 1, coreAt, m, remap, 0)
	if !slices.Equal(histories, []string{"daa"}) {
		t.Errorf("after the map was read again, the history of %v was read, want the users'", histories)
	}
	for _, key := range []string{"daa/base", "throughput/base", "tvl/base"} {
		if n := len(m.Series[key].Values); n == 0 || len(res.Map.Series[key].Values) != n {
			t.Errorf("after the map was read again, %d days are kept of %s, want %d", len(res.Map.Series[key].Values), key, n)
		}
	}
	res, histories = collectCore(t, a, 1, coreAt, res.Map, remap, 20)
	if len(histories) != 7 || slices.Contains(histories, "daa") {
		t.Errorf("the collection after read the history of %v, want the other seven", histories)
	}
	if !titled(res, baseJump) {
		t.Errorf("it tells nothing of Base: %+v", res.Items)
	}
}

// After more days without a collection than the last days reach back,
// the history is read again rather than its hole filled with a number
// no day had.
func TestALongPauseReadsTheHistoryAgain(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	for _, tc := range []struct {
		ends string
		read int
	}{{"2026-12-05", 0}, {"2026-12-04", 1}} {
		m := *first.Map
		m.Series = map[string]store.Series{}
		for key, s := range first.Map.Series {
			if strings.HasPrefix(key, "daa/") && len(s.Values) > 14 {
				end, _ := time.Parse(time.DateOnly, tc.ends)
				s.Values = s.Values[:int(end.Sub(s.First)/(24*time.Hour))+1]
			}
			m.Series[key] = s
		}
		res, histories := collectCore(t, a, 1, coreAt, &m, 0, 20)
		if len(histories) != tc.read {
			t.Errorf("kept to %s, with days from 6 December on, the history of %v was read, want %d", tc.ends, histories, tc.read)
		}
		if !slices.Equal(res.Map.Series["daa/base"].Values, first.Map.Series["daa/base"].Values) {
			t.Errorf("kept to %s, Base's history is not what it was", tc.ends)
		}
	}
}

// With the answer of the last days down, the site is walked as it was
// before the core, the history kept stays, and the source says what
// failed. With a history down, only its own numbers wait.
func TestTheCoreDownFailsOnlyItself(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	inner := a.instead
	a.instead = func(address string) (int, string, bool) {
		if address == growthepieDays {
			return http.StatusBadGateway, "", true
		}
		return inner(address)
	}
	res, _ := collectCore(t, a, 2, coreAt, first.Map, 0, 20)
	if len(res.Map.Series) != len(first.Map.Series) || len(res.Walk) < 1+walkSize {
		t.Errorf("%d histories kept of %d, %d places visited", len(res.Map.Series), len(first.Map.Series), len(res.Walk))
	}
	if v := res.Walk[0]; v.Name != "The numbers read at every Collect" || !strings.Contains(v.Failed, "502") {
		t.Errorf("the source says %+v", v)
	}
	a.instead = func(address string) (int, string, bool) {
		if strings.HasSuffix(address, "/export/tvl.json") {
			return http.StatusBadGateway, "", true
		}
		return inner(address)
	}
	res, histories := collectCore(t, a, 1, coreAt, nil, 0, 20)
	if len(histories) != 8 || !titled(res, baseJump) {
		t.Errorf("with one history down, %v were asked, bringing %+v", histories, res.Items)
	}
	if v := res.Walk[0]; v.Name != "The history of value secured" || !strings.Contains(v.Failed, "502") {
		t.Errorf("the source says %+v", v)
	}
}

// A value no day can have, below zero, or of a day to come, is left out
// of the history rather than kept in it for good.
func TestABrokenValueIsNotKept(t *testing.T) {
	rows := []growthepieRow{}
	for _, r := range []struct {
		date  string
		value float64
	}{{"2026-12-14", 5}, {"2026-12-15", -1}, {"2026-12-16", 6}, {"2027-12-16", 7}, {"2026-12-13", 1e300}} {
		rows = append(rows, growthepieRow{Metric: "daa", Chain: "base", Date: r.date, Value: &r.value})
	}
	doc, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	base := store.Place{Kind: "daa", Subject: "base"}
	got, err := growthepieCore.values(doc, []store.Place{base}, coreAt)
	if err != nil {
		t.Fatal(err)
	}
	s := Daily(got[base.Key()], Count)
	if want := []float64{5, 5, 6}; !slices.Equal(s.Values, want) || !s.First.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("kept %v from %s, want %v from 14 December", s.Values, s.First, want)
	}
}

// The collection takes the first few findings it has not, so the core
// and the walk take turns: the core's strongest first, and one of the
// walk's among the first two.
func TestTheCoreAndTheWalkTakeTurns(t *testing.T) {
	finding := func(id string) found { return found{item: store.Item{ID: id}} }
	core := []found{finding("core 1"), finding("core known"), finding("core 2"), finding("core 3")}
	walk := []found{finding("walk known"), finding("walk 1")}
	known := func(f found) bool { return strings.HasSuffix(f.item.ID, "known") }
	var got []string
	for _, f := range taken(core, walk, known) {
		got = append(got, f.item.ID)
	}
	if want := []string{"core 1", "walk 1", "core 2", "core 3", "core known", "walk known"}; !slices.Equal(got, want) {
		t.Errorf("taken in the order %v, want %v", got, want)
	}
}

// FuzzCore feeds the reader of the core and the cut of its top list
// bytes no API would send. What it keeps is a series of numbers up to
// today, and what the cut keeps the ranking reads.
func FuzzCore(f *testing.F) {
	b := fixture(f, growthepieDays)
	f.Add(b[:min(len(b), 4096)])
	f.Add([]byte(`[{"metric_key":"tvl","origin_key":"base","date":"2026-12-12","value":1e308},{"metric_key":"tvl","origin_key":"base","date":"0001-01-01","value":1e308}]`))
	f.Add([]byte(`[{"metric_key":"daa","origin_key":"base","date":"9999-12-31","value":null}]`))
	places := []store.Place{{Kind: "daa", Subject: "base", Name: "Base"}, {Kind: "tvl", Subject: "base", Name: "Base"}}
	f.Fuzz(func(t *testing.T, doc []byte) {
		if all, err := growthepieCore.values(doc, places, coreAt); err == nil {
			for key, points := range all {
				s, _ := grown(store.Series{Unit: Count, First: day(coreAt).AddDate(0, 0, -1), Values: []float64{1}}, points)
				for _, v := range s.Values {
					if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
						t.Fatalf("%s keeps %v", key, v)
					}
				}
				if n := len(s.Values); n > 0 && s.Day(n-1).After(coreAt.Add(ahead)) {
					t.Fatalf("%s goes on to %s", key, s.Day(n-1))
				}
			}
		}
		if cut, err := growthepieTopCut(doc); err == nil {
			if _, err := growthepieTop(cut, []string{"base"}); err != nil && err != errNoSeries {
				t.Fatalf("the cut %q cannot be read: %v", cut, err)
			}
		}
	})
}

// BenchmarkReadTheCore times what a collection adds for the core once
// its history is kept, from the recorded answers through a local server:
// the parsing and the rules, not the network.
func BenchmarkReadTheCore(b *testing.B) {
	a := serveCore(b)
	r := a.reader(1)
	r.Now = func() time.Time { return coreAt }
	req := sources.Request{Source: store.Source{Kind: store.KindData, Address: growthepie.Address}, Since: coreAt.Add(-24 * time.Hour),
		Room: sources.NewRoom(time.Hour, func() time.Time { return coreAt })}
	res, err := r.Read(context.Background(), req)
	if err != nil {
		b.Fatal(err)
	}
	req.Map = res.Map
	for b.Loop() {
		if _, err := r.Read(context.Background(), req); err != nil {
			b.Fatal(err)
		}
	}
}
