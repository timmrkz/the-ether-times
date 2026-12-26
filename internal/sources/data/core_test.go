package data

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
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
	}{{"2026-12-08", 0}, {"2026-12-07", 1}} {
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
			t.Errorf("kept to %s, with days from 9 December on, the history of %v was read, want %d", tc.ends, histories, tc.read)
		}
		if !slices.Equal(res.Map.Series["daa/base"].Values, first.Map.Series["daa/base"].Values) {
			t.Errorf("kept to %s, Base's history is not what it was", tc.ends)
		}
	}
}

// What the core tells stands out strongly, the strongest first, and is
// said of its place in the section of its site, which scoring and the
// next brief go by. What stands out less in it is left untold.
func TestTheCoreTellsOnlyWhatStandsOut(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	from := day(coreAt).AddDate(0, 0, -1-lag)
	weaker := 0
	for _, p := range first.Map.Places {
		if s := first.Map.Series[p.Key()]; len(s.Values) > 0 {
			got, _, err := growthepie.chart(p, pointsOf(s), from, coreAt)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) > 0 && got[0].item.Stands < 1.2 {
				weaker++
			}
		}
	}
	if weaker == 0 {
		t.Fatal("the recorded numbers hold no finding too weak to tell")
	}
	recent := func(string) ([]byte, error) { return fixture(t, growthepieDays), nil }
	told, _, _ := growthepie.readCore(recent, nil, first.Map, nil, 0, from, coreAt)
	if len(told) < 2 {
		t.Fatalf("the core tells %d findings, too few to be in an order", len(told))
	}
	for i, f := range told {
		if f.item.Stands < 1.2 {
			t.Errorf("%q stands out by %.2f and is told", f.item.Title, f.item.Stands)
		}
		if i > 0 && f.item.Stands > told[i-1].item.Stands {
			t.Errorf("%q comes after %q, which stands out less", f.item.Title, told[i-1].item.Title)
		}
	}
	i := slices.IndexFunc(told, func(f found) bool { return f.item.Title == baseJump })
	if i < 0 {
		t.Fatalf("nothing is told of Base's jump")
	}
	if it := told[i].item; it.Place != "daa/base" || it.Section != "layer2" {
		t.Errorf("Base's jump is of the place %q in %q", it.Place, it.Section)
	}
}

// The walk draws only from what the core did not read: on a map of the
// core and two places more, it visits those two and asks no chart the
// core holds.
func TestTheWalkDrawsBesideTheCore(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	m := *first.Map
	m.Places = slices.DeleteFunc(slices.Clone(m.Places), func(p store.Place) bool {
		return len(m.Series[p.Key()].Values) == 0 && p.Key() != "daa/scroll" && p.Key() != "txcount/fraxtal"
	})
	a.mu.Lock()
	a.asked = nil
	a.mu.Unlock()
	collectCore(t, a, 1, coreAt, &m, 0, 20)
	a.mu.Lock()
	defer a.mu.Unlock()
	var charts []string
	for _, address := range a.asked {
		if chart, ok := strings.CutPrefix(address, "https://api.growthepie.com/v1/metrics/chains/"); ok {
			charts = append(charts, chart)
		}
	}
	slices.Sort(charts)
	if want := []string{"fraxtal/txcount.json", "scroll/daa.json"}; !slices.Equal(charts, want) {
		t.Errorf("the walk read %v, want %v", charts, want)
	}
}

// A walk that found nothing brings the largest move it saw. While the
// core has something new it brings no small one, which would take the
// place of a finding, and still a strong one, like Fraxtal's
// transactions up threefold.
func TestTheWalkBringsNoSmallMoveBesideTheCore(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	m := *first.Map
	m.Places = slices.DeleteFunc(slices.Clone(m.Places), func(p store.Place) bool {
		return len(m.Series[p.Key()].Values) == 0 && p.Key() != "da_blob_count/da_ethereum_blobs"
	})
	known := map[string]bool{}
	for _, it := range first.Items {
		known[it.ID] = strings.HasSuffix(it.Place, "/base") || strings.HasSuffix(it.Place, "/ethereum")
	}
	// Blobs moved 22 % in the week to 11 December.
	const move = "Weekly blobs posted to Ethereum down 22 % in a week"
	for _, tc := range []struct {
		name  string
		known bool
	}{{"new", false}, {"known", true}} {
		r := a.reader(1)
		r.Now = func() time.Time { return coreAt }
		brought := m
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: growthepie.Address},
			Since: coreAt.Add(-24 * time.Hour), Map: &brought, Seen: func(id string) bool {
				return tc.known && known[id]
			}})
		if err != nil {
			t.Fatal(err)
		}
		if titled(res, move) != tc.known {
			t.Errorf("with the core's findings %s, the walk's small move is brought: %v", tc.name, !tc.known)
		}
	}
	// Two years of 100 and 105 transactions a day by turns, then a week
	// that rises threefold to its last day but one.
	rows := [][]float64{}
	for i := range 800 {
		v := 1e5 + 5e3*float64(i%2)
		if i >= 792 {
			v = 3e5
		}
		rows = append(rows, []float64{float64(day(coreAt).AddDate(0, 0, i-799).UnixMilli()), v})
	}
	chart, err := json.Marshal(map[string]any{"details": map[string]any{"timeseries": map[string]any{"daily": map[string]any{"types": []string{"unix", "value"}, "data": rows}}}})
	if err != nil {
		t.Fatal(err)
	}
	a.refused = map[string]string{"https://api.growthepie.com/v1/metrics/chains/fraxtal/txcount.json": string(chart)}
	inner := a.instead
	a.instead = func(address string) (int, string, bool) {
		if body, ok := a.refused[address]; ok {
			return 0, body, true
		}
		return inner(address)
	}
	strong := m
	strong.Places = append(slices.Clone(m.Places), store.Place{Kind: "txcount", Subject: "fraxtal", Name: "Fraxtal"})
	res, _ := collectCore(t, a, 1, coreAt, &strong, 0, 20)
	if !titled(res, "Weekly transactions on Fraxtal up") || titled(res, move) {
		t.Errorf("the walk's strong move is not brought beside the core, or a small one is: %+v", res.Items)
	}
}

// A map from before the core has it at the next collection. So has one
// an older build wrote in between, which drops the marks of the core and
// keeps the rest, and its history is not read again for it.
func TestAMapOfAnotherBuildGetsItsCoreBack(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	marked := func(m *store.Map) int {
		n := 0
		for _, p := range m.Places {
			if p.Core {
				n++
			}
		}
		return n
	}
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	want := marked(first.Map)
	if want < 80 {
		t.Fatalf("the core holds %d places", want)
	}
	unmarked := func(version int, series map[string]store.Series) *store.Map {
		m := *first.Map
		m.Version, m.Series, m.Places = version, series, slices.Clone(m.Places)
		for i := range m.Places {
			m.Places[i].Core = false
		}
		return &m
	}
	before, _ := collectCore(t, a, 1, coreAt, unmarked(4, nil), 0, 20)
	if got := marked(before.Map); got != want {
		t.Errorf("a map from before the core has %d places in it, want %d", got, want)
	}
	back, histories := collectCore(t, a, 1, coreAt, unmarked(growthepie.version, first.Map.Series), 0, 20)
	if got := marked(back.Map); got != want || len(histories) != 0 {
		t.Errorf("after an older build, %d places are in the core, want %d, and the history of %v was read", got, want, histories)
	}
}

// With the answer the largest layer 2s are worked out from down, a new
// map is walked without a core and has it at the next collection, and
// one that has a core keeps it.
func TestTheTopListDownLeavesTheRest(t *testing.T) {
	t.Parallel()
	a := serveCore(t)
	inner := a.instead
	down := func(address string) (int, string, bool) {
		if address == growthepieQuarter {
			return http.StatusBadGateway, "", true
		}
		return inner(address)
	}
	a.instead = down
	first, _ := collectCore(t, a, 1, coreAt, nil, 0, 20)
	if slices.ContainsFunc(first.Map.Places, inCore) || len(first.Walk) < walkSize {
		t.Errorf("with no top list, the core or no walk: %d places visited", len(first.Walk))
	}
	a.instead = inner
	next, _ := collectCore(t, a, 1, coreAt, first.Map, 0, 20)
	if !slices.ContainsFunc(next.Map.Places, inCore) || !titled(next, baseJump) {
		t.Errorf("the next collection has no core, bringing %+v", next.Items)
	}
	a.instead = down
	next.Map.Kept = nil
	later, _ := collectCore(t, a, 1, coreAt, next.Map, remap, 20)
	if !slices.ContainsFunc(later.Map.Places, inCore) || !titled(later, baseJump) {
		t.Errorf("a map read again with no top list lost its core, bringing %+v", later.Items)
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

// FuzzCore feeds the reader of the core, the cut of its top list and the
// cut of the rollups bytes no API would send. What it keeps is a series
// of numbers up to today, and what a cut keeps reads as the whole does.
func FuzzCore(f *testing.F) {
	b := fixture(f, growthepieDays)
	f.Add(b[:min(len(b), 4096)])
	f.Add([]byte(`[{"metric_key":"tvl","origin_key":"base","date":"2026-12-12","value":1e308},{"metric_key":"tvl","origin_key":"base","date":"0001-01-01","value":1e308}]`))
	f.Add([]byte(`[{"metric_key":"daa","origin_key":"base","date":"9999-12-31","value":null}]`))
	f.Add([]byte(`{"data":{"da_layers":{"da_ethereum_blobs":{"90d":{"da_consumers":{"base":{"daily":{"types":["name","data_posted","unix"],"values":[["Base",9e9,1797897600000]]}}}}}}}}`))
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
		if cut, err := growthepieConsumersCut(doc); err == nil {
			whole, wholeErr := growthepieBoards(doc)
			kept, keptErr := growthepieBoards(cut)
			if (wholeErr == nil) != (keptErr == nil) || len(whole) != len(kept) {
				t.Fatalf("the cut %q reads as %v, %v, the whole as %v, %v", cut, kept, keptErr, whole, wholeErr)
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

// llamaChart is a chart of DefiLlama's of two years to the day the others
// were recorded: around $1 million a day, moving a little from week to
// week, the same each time, and last million a day in its last eight days.
func llamaChart(t testing.TB, last float64) string {
	t.Helper()
	rnd := rand.New(rand.NewPCG(0, 1))
	rows, level := [][2]float64{}, 0.0
	for i := range 800 {
		if i%7 == 0 {
			level = 0.3 * (rnd.Float64()*2 - 1)
		}
		v := 1e6 * math.Exp(level)
		if i >= 792 {
			v = 1e6 * last
		}
		rows = append(rows, [2]float64{float64(day(recordedAt).AddDate(0, 0, i-799).Unix()), v})
	}
	b, err := json.Marshal(map[string]any{"totalDataChart": rows})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// serveLlama is serve with a chart that ends where it began, llamaChart,
// for every protocol of DefiLlama, but for the fees of Curve, which end
// at $3 million a day, and of Maple, at $1.3 million.
func serveLlama(t testing.TB) *apis {
	t.Helper()
	held, up, little := llamaChart(t, 1), llamaChart(t, 3), llamaChart(t, 1.3)
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		switch address {
		case protocolAddress("fees", "curve-dex"):
			return 0, up, true
		case protocolAddress("fees", "maple"):
			return 0, little, true
		}
		// Where a number comes from is asked without the query.
		return 0, held, strings.HasPrefix(address, "https://api.llama.fi/summary/") && strings.Contains(address, "?")
	}
	return a
}

const curveUp = "Weekly fees paid to Curve DEX"

// The core of DefiLlama is the 20 protocols with the most fees on
// Ethereum over 30 days and the 20 with the most volume, as the user
// chose on 22 December 2026, without Ethereum, which is no protocol.
func TestTheCoreOfDefiLlamaIsTheLargestProtocols(t *testing.T) {
	fees, err := llama.index[0].read(fixture(t, llamaFeesOverview))
	if err != nil {
		t.Fatal(err)
	}
	volume, err := llama.index[1].pair(fixture(t, llamaDexsOverview), fixture(t, llamaTagged))
	if err != nil {
		t.Fatal(err)
	}
	core := map[string]bool{}
	count := map[string]int{}
	for _, p := range append(fees.places, volume.places...) {
		if p.Core {
			core[p.Key()] = true
			count[p.Kind]++
		}
	}
	if count["protocol-fees"] != 20 || count["protocol-volume"] != 20 || len(count) != 2 {
		t.Errorf("the core holds %v", count)
	}
	// The 1st and the 20th of each, and the 21st, which is out.
	for key, want := range map[string]bool{
		"protocol-fees/aave-v3": true, "protocol-fees/saturn": true, "protocol-fees/sentora-curator": false, "protocol-fees/ethereum": false,
		"protocol-volume/uniswap-v4": true, "protocol-volume/sushiswap-v3": true, "protocol-volume/tokenlon-amm": false,
	} {
		if core[key] != want {
			t.Errorf("%s in the core: %v, want %v", key, core[key], want)
		}
	}
}

// A strong move of a large protocol is told whatever the walk draws, and
// each chart of the core is asked once. What moved little in it is not
// told, neither as a finding nor as the walk's move.
func TestAMoveOfALargeProtocolIsToldWhateverTheWalkDraws(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	from := day(since).AddDate(0, 0, -lag)
	_, body, _ := a.instead(protocolAddress("fees", "maple"))
	weak, _, err := llama.visit(func(string) ([]byte, error) { return []byte(body), nil }, store.Place{Kind: "protocol-fees", Subject: "maple", Name: "Maple"}, from, recordedAt)
	if err != nil || len(weak) != 1 || weak[0].item.Stands >= coreLeast {
		t.Fatalf("Maple's week is no finding too weak to tell: %+v, %v", weak, err)
	}
	for seed := range uint64(3) {
		a.mu.Lock()
		a.asked = nil
		a.mu.Unlock()
		res, err := read(t, a.reader(seed), llama.Address, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !titled(res, curveUp) {
			t.Errorf("walk %d tells nothing of Curve: %+v", seed, res.Items)
		}
		if titled(res, "Weekly fees paid to Maple") {
			t.Errorf("walk %d tells the small move of Maple", seed)
		}
		a.mu.Lock()
		asked := map[string]int{}
		for _, address := range a.asked {
			asked[address]++
		}
		a.mu.Unlock()
		for _, p := range res.Map.Places {
			if !p.Core {
				continue
			}
			if n := asked[llama.kinds[p.Kind].address(p.Subject)]; n != 1 || !p.Visited || p.Failed != "" {
				t.Errorf("walk %d asked the chart of %s %d times: %+v", seed, p.Key(), n, p)
			}
		}
	}
}

// One chart of the core down fails only its place. With all of them down
// the walk still reads the lists the user follows, and tells them.
func TestAChartOfTheCoreDownFailsOnlyItself(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	inner := a.instead
	a.instead = func(address string) (int, string, bool) {
		if address == protocolAddress("fees", "maple") {
			return http.StatusBadGateway, "", true
		}
		return inner(address)
	}
	res, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Map.Places {
		if down := p.Key() == "protocol-fees/maple"; down != (p.Failed != "") {
			t.Errorf("%s failed: %q", p.Key(), p.Failed)
		}
	}
	if !titled(res, curveUp) {
		t.Errorf("with one chart down, nothing is told of Curve: %+v", res.Items)
	}
	a.instead = func(address string) (int, string, bool) {
		return http.StatusBadGateway, "", strings.HasPrefix(address, "https://api.llama.fi/summary/")
	}
	if res, err = read(t, a.reader(1), llama.Address, nil, 0); err != nil {
		t.Fatalf("with every chart of a protocol down, the site failed: %v", err)
	}
	for _, p := range res.Map.Places {
		if slices.Contains(llama.followed, p.Key()) && (!p.Visited || p.Failed != "") {
			t.Errorf("with the core down, %+v", p)
		}
	}
}

// The walk goes on beside DefiLlama's core as if it had told nothing:
// where its own places are quiet it visits more of them, and what the
// core told before brings no move of the same chart in its place.
func TestTheWalkGoesOnBesideDefiLlamasCore(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	first, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := *first.Map
	m.Places = slices.DeleteFunc(slices.Clone(m.Places), func(p store.Place) bool { return !strings.HasPrefix(p.Kind, "protocol-") })
	res, err := read(t, a.reader(1), llama.Address, &m, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := 2*llamaCoreSize + (1+further)*walkSize; len(res.Walk) != want {
		t.Errorf("%d places visited, want %d", len(res.Walk), want)
	}
	if len(res.Items) != 1 || !titled(res, curveUp) {
		t.Fatalf("told %+v, want Curve alone", res.Items)
	}
	again, err := read(t, a.reader(1), llama.Address, &m, 1, func(id string) bool { return id == res.Items[0].ID })
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(again.Items, func(it store.Item) bool { return it.ID != res.Items[0].ID }) {
		t.Errorf("with Curve told before, brought %+v", again.Items)
	}
}

// Each chart of DefiLlama's core is asked about once a day, however often
// the user collects, and still told from what the map keeps of it. A day
// later all are asked again, and one that is down serves as it was kept
// for as long as something in it can be fresh.
// The chart of a protocol that left the core is kept no more.
func TestTheChartsOfTheCoreAreReadAboutOnceADay(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	inner := a.instead
	left := protocolAddress("fees", "a-protocol-that-left")
	collect := func(at time.Time, m *store.Map) (sources.Result, int) {
		r := a.reader(1)
		r.Now = func() time.Time { return at }
		a.mu.Lock()
		a.asked = nil
		a.mu.Unlock()
		res, err := read(t, r, llama.Address, m, 1)
		if err != nil {
			t.Fatal(err)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		n := 0
		for _, i := range llama.coreCharts(*res.Map) {
			p := res.Map.Places[i]
			if slices.Contains(a.asked, llama.kinds[p.Kind].address(p.Subject)) {
				n++
			}
		}
		return res, n
	}
	res, n := collect(recordedAt, nil)
	if n != 2*llamaCoreSize {
		t.Errorf("the first collection asked %d charts of the core", n)
	}
	res.Map.Kept[left] = store.Kept{At: recordedAt, Body: []byte(`{}`)}
	if res, n = collect(recordedAt.Add(2*time.Hour), res.Map); n != 0 || !titled(res, curveUp) {
		t.Errorf("two hours later %d charts were asked, telling %+v", n, res.Items)
	}
	if _, ok := res.Map.Kept[left]; ok {
		t.Error("the chart of a protocol that left the core is still kept")
	}
	// A chart that holds nothing is not kept over the one before.
	status, body := 0, `{"totalDataChart":[]}`
	a.instead = func(address string) (int, string, bool) {
		if address == protocolAddress("fees", "curve-dex") {
			return status, body, true
		}
		return inner(address)
	}
	if res, n = collect(recordedAt.Add(keptFor), res.Map); n != 2*llamaCoreSize || !titled(res, curveUp) {
		t.Errorf("a day later %d charts were asked, telling %+v", n, res.Items)
	}
	failed := func(res sources.Result) (out []string) {
		for _, p := range res.Map.Places {
			if p.Failed != "" {
				out = append(out, p.Key())
			}
		}
		return out
	}
	status = http.StatusBadGateway
	if res, _ = collect(recordedAt.AddDate(0, 0, lag), res.Map); !titled(res, curveUp) || len(failed(res)) != 0 {
		t.Errorf("down for %d days, Curve's chart is not read as kept: %v failed", lag, failed(res))
	}
	// Then nothing in it is fresh, and Places says it cannot be read.
	if res, _ = collect(recordedAt.AddDate(0, 0, lag+1), res.Map); !slices.Equal(failed(res), []string{"protocol-fees/curve-dex"}) {
		t.Errorf("down for longer, %v say they failed, want Curve's fees", failed(res))
	}
}

// What stands out most in DefiLlama's core is taken first, whatever its
// place on the map, since a collection takes only a few: Aave's fees at
// a record before Curve's, which pass a milestone and are listed first.
func TestTheStrongestOfDefiLlamasCoreComesFirst(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	inner, record := a.instead, llamaChart(t, 1.5)
	a.instead = func(address string) (int, string, bool) {
		if address == protocolAddress("fees", "aave-v3") {
			return 0, record, true
		}
		return inner(address)
	}
	res, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	place := func(key string) int {
		return slices.IndexFunc(res.Map.Places, func(p store.Place) bool { return p.Key() == key })
	}
	told := func(key string) int {
		return slices.IndexFunc(res.Items, func(it store.Item) bool { return it.Place == key })
	}
	const curve, aave = "protocol-fees/curve-dex", "protocol-fees/aave-v3"
	if place(curve) > place(aave) {
		t.Fatal("Curve is no longer listed before Aave, so the order proves nothing")
	}
	if c, v := told(curve), told(aave); v < 0 || c < v || res.Items[v].Stands <= res.Items[c].Stands {
		t.Errorf("Aave is told at %d and Curve at %d: %+v", v, c, res.Items)
	}
}

// A map from before the core has it at the next collection, and so has
// one an older build wrote in between: neither marks a place of it.
func TestDefiLlamasMapOfAnotherBuildGetsItsCoreBack(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	first, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := *first.Map
	m.Places = slices.Clone(m.Places)
	for i := range m.Places {
		m.Places[i].Core = false
	}
	res, err := read(t, a.reader(1), llama.Address, &m, 1)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(llama.coreCharts(*res.Map)); !titled(res, curveUp) || n != 2*llamaCoreSize {
		t.Errorf("a map with no marks has a core of %d", n)
	}
}

// together runs as many as it is told at the same time, never more, and
// does each once.
func TestTogetherRunsSoManyAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const n, atOnce = 12, 4
		began, end := make(chan int, n), make(chan struct{})
		go together(n, atOnce, func(i int) {
			began <- i
			<-end
		})
		did := map[int]bool{}
		// Once nothing more moves by itself, so many have begun, and one
		// more each time one ends.
		for left := n; left > 0; left-- {
			synctest.Wait()
			for len(began) > 0 {
				did[<-began] = true
			}
			if want := min(n, n-left+atOnce); len(did) != want {
				t.Errorf("with %d done, %d have begun, want %d", n-left, len(did), want)
			}
			end <- struct{}{}
		}
	})
}

// A site whose core is read from charts and that keeps no other answer
// keeps those charts.
func TestASiteThatKeepsNothingElseKeepsItsCore(t *testing.T) {
	st := llama
	st.kept = nil
	st = st.keeping(&store.Map{Places: []store.Place{{Kind: "protocol-fees", Subject: "aave-v3", Name: "Aave V3", Core: true}}})
	if _, ok := st.kept[protocolAddress("fees", "aave-v3")]; !ok || len(st.kept) != 1 {
		t.Errorf("it keeps %d answers", len(st.kept))
	}
}

// What is no longer news takes no place of a newer finding: a round
// number is dated the day it was passed, the day before the one read, so
// Curve's of five days before the brief was read and never offered. The
// day before that it is still told.
func TestAFindingTooOldForTheBriefIsNotTold(t *testing.T) {
	t.Parallel()
	a := serveLlama(t)
	first, err := read(t, a.reader(1), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(first.Items, func(it store.Item) bool { return strings.HasPrefix(it.Title, curveUp) })
	if i < 0 {
		t.Fatalf("nothing is told of Curve: %+v", first.Items)
	}
	passed := first.Items[i].At
	for _, tc := range []struct {
		name  string
		fresh time.Time
		told  bool
	}{{"its last day as news", passed, true}, {"the day after", passed.AddDate(0, 0, 1), false}} {
		res, err := a.reader(1).Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: llama.Address},
			Since: since, Fresh: tc.fresh})
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(res.Items, func(it store.Item) bool { return it.ID == first.Items[i].ID }) != tc.told {
			t.Errorf("on %s Curve's round number is told: %v", tc.name, !tc.told)
		}
		if slices.ContainsFunc(res.Items, func(it store.Item) bool { return it.At.Before(tc.fresh) }) {
			t.Errorf("on %s something older than %s is told: %+v", tc.name, tc.fresh, res.Items)
		}
	}
	// A walk that found nothing but old news goes on as one that found
	// nothing, so a newer finding gets the place.
	walked := func(fresh time.Time) int {
		res, err := a.reader(1).Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: llama.Address},
			Since: since, Fresh: fresh})
		if err != nil {
			t.Fatal(err)
		}
		return len(res.Walk)
	}
	if all, none := walked(since.AddDate(0, 0, -5)), walked(recordedAt); none <= all {
		t.Errorf("%d places are visited with nothing new found, and %d with news", none, all)
	}
}
