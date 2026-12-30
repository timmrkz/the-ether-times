package data

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// first is the first day of every made-up series.
var first = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// calm is days of a number that drifts around level by a share of wiggle,
// up and down on a cycle of eleven days, the way a TVL moves on a quiet
// month: never a record after its first cycle, never a rare move.
func calm(days int, level, wiggle float64) []float64 {
	v := make([]float64, days)
	for i := range v {
		v[i] = level * (1 + wiggle*math.Sin(2*math.Pi*float64(i)/11))
	}
	return v
}

func made(v []float64) store.Series { return store.Series{Unit: USD, First: first, Values: v} }

// then is v with the values of more after it.
func then(v []float64, more ...float64) []float64 {
	return append(append([]float64(nil), v...), more...)
}

// The rules on series made for each: what stands out is found on the day
// it happened, by the rule that says the most, and nothing in a number
// that only drifts.
func TestTheRulesFindWhatStandsOutAndNothingElse(t *testing.T) {
	base := calm(800, 80, 0.01)
	over := then(calm(800, 80, 0.01), calm(40, 104, 0.01)...)
	for _, tc := range []struct {
		name   string
		values []float64
		rule   string
		up     bool
		day    int // the index of the day it is about, from the end
		round  float64
	}{
		{name: "a number that drifts is no news", values: then(base, 80, 80)},
		{name: "a record is news on its day", values: then(base, 90, 90), rule: RuleRecord, up: true, day: 2},
		{name: "a second record within a month is not, the first is", values: then(base, 90, 88, 88, 88, 91, 91), rule: RuleRecord, up: true, day: 6},
		{name: "a round number passed for the first time, and held", values: then(base, 101, 101, 101), rule: RuleMilestone, up: true, day: 3, round: 100},
		{name: "a round number passed for a day is a record, not a milestone", values: then(base, 101, 80, 80), rule: RuleRecord, up: true, day: 3},
		{name: "falling back under a round number held for a month", values: then(over, 98, 97, 97), rule: RuleMilestone, day: 3, round: 100},
		{name: "a rare fall is news on the day it became rare", values: then(base, 79, 76, 72, 70, 70), rule: RuleMove, day: 4},
		{name: "the newest day is never news, a dashboard still revises it", values: then(base, 80, 95)},
		{name: "a series younger than a year is never news", values: then(calm(200, 80, 0.01), 95, 95)},
		{name: "a year's high after a fall, the first in a month", values: then(then(calm(400, 100, 0.01), calm(400, 70, 0.01)...), 72, 72), rule: RuleYear, up: true, day: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := made(tc.values)
			f, ok := Notable(s, first)
			if tc.rule == "" {
				if ok {
					t.Fatalf("found %s on %d: %s", f.Rule, f.At, f.title("X"))
				}
				return
			}
			if !ok {
				t.Fatalf("found nothing, want %s", tc.rule)
			}
			if f.Rule != tc.rule || f.Up != tc.up || f.At != len(tc.values)-tc.day || f.Round != tc.round {
				t.Errorf("found %s up %v on %d of %d, round %v: %s", f.Rule, f.Up, f.At, len(tc.values), f.Round, f.title("X"))
			}
			if !f.Day.Equal(s.Day(f.At)) {
				t.Errorf("day %s for index %d", f.Day, f.At)
			}
		})
	}
}

// Only a finding about a day from from on is given: an older one was a
// brief's before.
func TestOnlyAFindingFromTheDayAskedForOnIsGiven(t *testing.T) {
	s := made(then(calm(800, 80, 0.01), 90, 90, 90, 90, 90, 90))
	record := s.Day(800)
	if f, ok := Notable(s, record); !ok || !f.Day.Equal(record) {
		t.Errorf("from its day: %+v, %v", f, ok)
	}
	if f, ok := Notable(s, record.AddDate(0, 0, 1)); ok {
		t.Errorf("from the day after: found %s on %s", f.Rule, f.Day)
	}
}

// A flow becomes the sum, or the average, of its weeks, from its seventh
// day, and a day left out holds the value of the day before.
func TestAFlowIsReadByTheWeek(t *testing.T) {
	day := func(d int, hour int) time.Time { return first.AddDate(0, 0, d).Add(time.Duration(hour) * time.Hour) }
	daily := Daily([]point{
		{At: day(0, 0), Value: 1}, {At: day(1, 6), Value: 9}, {At: day(1, 18), Value: 2},
		{At: day(3, 0), Value: 4}, {At: day(4, 0), Value: 1}, {At: day(5, 0), Value: 1},
		{At: day(6, 0), Value: 1}, {At: day(7, 0), Value: 8},
	}, Count)
	if want := []float64{1, 2, 2, 4, 1, 1, 1, 8}; !equal(daily.Values, want) || !daily.First.Equal(first) {
		t.Fatalf("daily %v from %s, want %v", daily.Values, daily.First, want)
	}
	sum := Week(daily, Sum)
	if want := []float64{12, 19}; !equal(sum.Values, want) || !sum.First.Equal(first.AddDate(0, 0, 6)) {
		t.Errorf("sums %v from %s, want %v", sum.Values, sum.First, want)
	}
	if mean := Week(daily, Mean); !equal(mean.Values, []float64{12.0 / 7, 19.0 / 7}) {
		t.Errorf("means %v", mean.Values)
	}
	if short := Week(store.Series{Values: []float64{1, 2}}, Sum); len(short.Values) != 0 {
		t.Errorf("a series shorter than a week gave %v", short.Values)
	}
}

func equal(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-9 {
			return false
		}
	}
	return true
}

// A finding says its numbers the way a reader takes them in, and what the
// history says of them, the item keeps a year of the series up to its
// day, and the same finding read twice is one item.
func TestAFindingIsAnItemThatSaysItsNumbers(t *testing.T) {
	values := then(calm(800, 80e9, 0.01), 101e9, 101e9, 101e9)
	f, ok := Notable(made(values), first)
	if !ok {
		t.Fatal("no finding")
	}
	s := series{Address: llamaTVL, Name: "The value locked on Ethereum", Page: "https://defillama.com/chain/ethereum", Unit: USD}
	it := f.Item(s)
	if it.Title != s.Name+" passes $100 billion for the first time" {
		t.Errorf("title %q", it.Title)
	}
	// A milestone tells its day, what it stood at 30 days and a year before,
	// its record and the round number passed.
	if want := s.Name + " was $101 billion on 11 March 2026. 30 days before: $80 billion, +26 %. A year before: $79.8 billion, +27 %. Its record: $101 billion on 11 March 2026. It was never over $100 billion before."; it.Text != want {
		t.Errorf("text %q, want %q", it.Text, want)
	}
	if len(it.Series.Values) != Kept || it.Series.Values[Kept-1] != 101e9 || !it.Series.Day(Kept-1).Equal(it.At) {
		t.Errorf("series of %d ending %v on %s", len(it.Series.Values), it.Series.Values[len(it.Series.Values)-1], it.Series.Day(len(it.Series.Values)-1))
	}
	if again := f.Item(s); again.ID != it.ID || !strings.HasPrefix(it.ID, "data:") || f.Item(series{Address: llamaStableTotal}).ID == it.ID {
		t.Errorf("IDs %q, %q", it.ID, again.ID)
	}
}

func TestAmountsAreSaidInWords(t *testing.T) {
	for _, tc := range []struct {
		x    float64
		unit string
		want string
	}{
		{129.61e9, USD, "$130 billion"},
		{12.96e9, USD, "$13 billion"},
		{1.296e9, USD, "$1.3 billion"},
		{900e6, USD, "$900 million"},
		{2.1e12, USD, "$2.1 trillion"},
		{1_420_000, Count, "1.42 million"},
		{542_982.4, Count, "543k"},
		{234_923, Count, "235k"},
		{999_499, Count, "999k"},
		{999_600, Count, "1 million"},
		{999_999.6, Count, "1 million"},
		{99_999.6, Count, "100k"},
		{99_999.4, Count, "99,999"},
		{100_000, USD, "$100k"},
		{-334_536, Count, "-335k"},
		{999.6e9, USD, "$1 trillion"},
		{999, Count, "999"},
		{0, USD, "$0"},
		// Data, in gigabytes, and terabytes from where three figures
		// round up to one.
		{28.43, GB, "28.4 GB"},
		{0.918, GB, "0.92 GB"},
		{999.6, GB, "1 TB"},
		{1520, GB, "1.52 TB"},
		// A base fee, to two figures under a tenth of a gwei, so a quiet
		// day never reads 0.
		{9.6399, Gwei, "9.64 gwei"},
		{0.1404, Gwei, "0.14 gwei"},
		{0.05934, Gwei, "0.059 gwei"},
		{192.34, Gwei, "192 gwei"},
		// ETH's supply, to the whole ETH, and a whole million in words.
		{122322390.0018578, ETHWhole, "122,322,390 ETH"},
		{-1677.2, ETHWhole, "-1,677 ETH"},
		{122e6, ETHWhole, "122 million ETH"},
	} {
		if got := amount(tc.x, tc.unit); got != tc.want {
			t.Errorf("amount(%v, %s) = %q, want %q", tc.x, tc.unit, got, tc.want)
		}
	}
	if signed(-0.154) != "-15 %" || signed(0.8) != "+80 %" {
		t.Errorf("signed: %q, %q", signed(-0.154), signed(0.8))
	}
}

// FuzzParse feeds every parser of a chart bytes no API would send. What
// it reads is a series the rules can read without a panic, every value a
// number.
func FuzzParse(f *testing.F) {
	var charts []kind
	for _, st := range sites {
		for _, name := range slices.Sorted(maps.Keys(st.kinds)) {
			if k := st.kinds[name]; k.chart() {
				charts = append(charts, k)
			}
		}
	}
	for i, k := range charts {
		b := fixture(f, k.address("aave-v3"))
		f.Add(i, b[:min(len(b), 4096)])
		// A page's history starts far into it, so each chart is also
		// given one that holds it at once.
		f.Add(i, []byte(`<script>const historical_data = [{"date": "2026-01-01", "entry_queue": 5, "exit_queue": null, "staked_amount": 3e7}];</script>`))
	}
	f.Add(0, []byte(`[{"date":1506470400,"tvl":1e308},{"date":"1506556800","tvl":5}]`))
	// Blobscan's answer is cut far before its end, so each chart is also
	// given a whole one.
	for i := range charts {
		f.Add(i, []byte(`{"data":{"granularity":"day","timestamps":["2026-12-20T00:00:00Z","2026-12-19T00:00:00Z"],"series":[{"dimension":{"type":"global"},"startTimestampIdx":0,"metrics":{"totalBlobs":[3,null],"totalBlobBaseFee":["18792769068466176","1"],"blobSpaceTargetUtilization":[0.36,0.5]}}]}}`))
	}
	// So is ultrasound.money's.
	for i := range charts {
		f.Add(i, []byte(`{"since_burn":[{"timestamp":"2026-12-03T00:00:00Z","wei":3538087481.46},{"timestamp":"2026-12-04T00:00:00Z","wei":null}]}`))
		f.Add(i, []byte(`{"since_burn":[{"timestamp":"2026-12-20T00:00:00Z","supply":122320415.16},{"timestamp":"2026-12-21T12:55:59Z","supply":null}]}`))
	}
	// And Coin Metrics', whose values are strings.
	for i := range charts {
		f.Add(i, []byte(`{"data":[{"asset":"eth","time":"2026-12-26T00:00:00Z","SplyExNtv":"15817869.1"},{"asset":"eth","time":"2026-12-27T00:00:00Z","SplyExNtv":null}]}`))
	}
	f.Fuzz(func(t *testing.T, which int, doc []byte) {
		k := charts[uint(which)%uint(len(charts))]
		points, err := k.parse(doc)
		if err != nil {
			return
		}
		if len(points) == 0 || len(points) > maxPoints {
			t.Fatalf("%d points", len(points))
		}
		s := series{Address: k.address("aave-v3"), Name: "A chart", Unit: k.unit, Flow: k.flow, parse: k.parse}
		ser := s.series(points)
		for _, v := range ser.Values {
			if math.IsNaN(v) || v < 0 {
				t.Fatalf("value %v", v)
			}
		}
		if f, ok := notable(ser, firstDay, k.chartRules()); ok {
			it := f.Item(s)
			if it.Title == "" || it.Series == nil || len(it.Series.Values) > Kept {
				t.Fatalf("item %+v", it)
			}
		}
	})
}

// FuzzLists feeds every parser of a list and of a site's index bytes no
// API would send. What it reads holds names a title can carry, and a
// board's leaders come without a panic.
func FuzzLists(f *testing.F) {
	type list struct {
		address string
		boards  func([]byte) ([]board, error)
		read    func([]byte) (listed, error)
	}
	var lists []list
	for _, st := range sites {
		for _, name := range slices.Sorted(maps.Keys(st.kinds)) {
			// The order of the largest tokens has FuzzTokens.
			if k := st.kinds[name]; !k.chart() && !st.ranks {
				if k.pair == nil {
					lists = append(lists, list{address: k.address("dexs"), boards: k.boards})
					continue
				}
				// A pair is given the bytes as each of its answers in
				// turn, beside the other's recorded answer.
				first, with := fixture(f, k.address("dexs")), fixture(f, k.with("dexs"))
				lists = append(lists,
					list{address: k.address("dexs"), boards: func(doc []byte) ([]board, error) { return k.pair(doc, with) }},
					list{address: k.with("dexs"), boards: func(doc []byte) ([]board, error) { return k.pair(first, doc) }})
			}
		}
		for _, ix := range st.index {
			if ix.pair == nil {
				lists = append(lists, list{address: ix.address, read: ix.read})
				continue
			}
			first, with := fixture(f, ix.address), fixture(f, ix.with)
			lists = append(lists,
				list{address: ix.address, read: func(doc []byte) (listed, error) { return ix.pair(doc, with) }},
				list{address: ix.with, read: func(doc []byte) (listed, error) { return ix.pair(first, doc) }})
		}
	}
	for i, l := range lists {
		b := fixture(f, l.address)
		f.Add(i, b[:min(len(b), 4096)])
		// A page's history starts far into it, so each list is also given
		// one that holds it at once.
		f.Add(i, []byte(`const historical_conversion_data = [{"date": "2026-12-07", "value": {"0x00": 1e5, "0x01": 2e7, "0x02": 1e7}}, {"date": "2026-12-14", "value": {"0x00": 1e5, "0x01": 1e7, "0x02": 2e7}}];`))
		// Blobscan's rollups are cut far before their end, so each list
		// is also given a whole answer of them.
		f.Add(i, []byte(`{"data":{"granularity":"day","timestamps":["2026-12-20T00:00:00Z","2026-12-19T00:00:00Z"],"series":[{"dimension":{"type":"rollup","name":"base"},"startTimestampIdx":0,"metrics":{"totalBlobs":[30000,"10"]}},{"dimension":{"type":"rollup","name":"ink"},"startTimestampIdx":0,"metrics":{"totalBlobs":[null,40000]}}]}}`))
		// And so are growthepie's.
		f.Add(i, []byte(`{"data":{"da_layers":{"da_ethereum_blobs":{"90d":{"da_consumers":{"base":{"daily":{"types":["name","data_posted","unix"],"values":[["Base",9e9,1797811200000],["Base",8e9,1797897600000]]}},"ink":{"daily":{"types":["name","data_posted","unix"],"values":[["Ink",4e9,1797897600000]]}}}}}}}}`))
	}
	f.Fuzz(func(t *testing.T, which int, doc []byte) {
		l := lists[uint(which)%uint(len(lists))]
		if l.read != nil {
			got, err := l.read(doc)
			if err != nil {
				return
			}
			for _, p := range got.places {
				if p.Name == "" || strings.ContainsAny(p.Name, "\n\r") {
					t.Fatalf("place %+v", p)
				}
			}
			return
		}
		boards, err := l.boards(doc)
		if err != nil {
			return
		}
		for _, b := range boards {
			for _, fd := range b.Leaders("https://defillama.com", firstDay) {
				if fd.item.Title == "" || strings.ContainsAny(fd.item.Title, "\n\r") {
					t.Fatalf("item %+v", fd.item)
				}
			}
		}
	})
}

// A finding in a chart tells the one span its move was measured over,
// so every draft of it tells the same way. A week, 30 days and a year
// told side by side could point opposite ways, as a list's week and 30
// days did in the report of 18 December 2026: here the week fell 20 %
// while the 30 days and the year before rose 20 %. So a move says a year
// that went the other way with the word still, and a record, a round
// number and a year's high or low only the spans that went their way.
func TestAChartFindingTellsOneSpan(t *testing.T) {
	values := then(calm(380, 100, 0), 150, 150, 150, 150, 150, 150, 150, 150, 150, 150, 150, 150, 150, 140, 140, 130, 130, 125, 125, 120)
	s := made(values)
	at := len(values) - 1
	for _, tc := range []struct {
		name string
		f    Finding
		want string
	}{
		{"a week's fall", Finding{Rule: RuleMove, At: at, Day: s.Day(at), Change: 120.0/150 - 1, Days: 7, Series: s},
			"The value locked was $120 on 3 February 2025. A week before: $150, -20 %. Before that it had risen from $100 on 28 December 2024. It is still 20 % higher than a year before, when it was $100. It is 20 % under its record"},
		{"a day's fall", Finding{Rule: RuleMove, At: at, Day: s.Day(at), Change: 120.0/125 - 1, Days: 1, Series: s},
			"The value locked was $120 on 3 February 2025. A day before: $125, -4 %."},
		{"the move a walk brings", Finding{Rule: RuleWeek, At: at, Day: s.Day(at), Change: 120.0/150 - 1, Days: 7, Series: s},
			"The value locked was $120 on 3 February 2025. A week before: $150, -20 %."},
		{"a record", Finding{Rule: RuleRecord, At: at - 7, Day: s.Day(at - 7), Up: true, Series: s},
			"The value locked was $150 on 27 January 2025. 30 days before: $100, +50 %. A year before: $100, +50 %. Its record"},
		{"a record low over 30 days higher", Finding{Rule: RuleYear, At: at, Day: s.Day(at), Up: false, Series: s},
			"The value locked was $120 on 3 February 2025. It is 20 % under its record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := textOf(tc.f, "The value locked")
			if !strings.HasPrefix(got, tc.want) {
				t.Errorf("text %q, want it to start %q", got, tc.want)
			}
			for _, other := range []string{"30 days before", "A year before", "A week before", "A day before"} {
				if !strings.Contains(tc.want, other) && strings.Contains(got, other+":") {
					t.Errorf("text %q tells %s too", got, other)
				}
			}
		})
	}
}

// With top, a move counts only to a value among the highest share top
// of the year before it: of the values 1 to 10, 10 is in the top tenth
// and 9 is not. Without top, any value is.
func TestAMoveReachesTheTopOfItsYear(t *testing.T) {
	v := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0}
	r := rules{top: 0.1}
	for _, tc := range []struct {
		x    float64
		want bool
	}{{10, true}, {11, true}, {9, false}, {0.5, false}} {
		v[len(v)-1] = tc.x
		if got := r.reached(v, len(v)-1); got != tc.want {
			t.Errorf("%v reached the top tenth: %v, want %v", tc.x, got, tc.want)
		}
	}
	if !(rules{}).reached(v, len(v)-1) || !r.reached(v, 0) {
		t.Error("without top, or with no year before, a value did not count")
	}
}

// With a step, the round numbers a milestone passes are its multiples:
// 122.0 million passed the first time is one, and so is falling back
// under it after a month over it, where 1, 2 or 5 times a power of ten
// would wait for 200 million.
func TestAMilestoneIsAMultipleOfItsStep(t *testing.T) {
	up := []float64{121.2e6, 121.6e6, 121.9e6, 122.1e6, 122.2e6}
	f, ok := milestone(up, 4, 1e6)
	if !ok || !f.Up || f.Round != 122e6 || f.At != 3 {
		t.Errorf("up: %+v, %v, want 122 million passed on day 3", f, ok)
	}
	if _, ok := milestone(up, 4, 0); ok {
		t.Error("without a step, 122 million was a round number")
	}
	down := make([]float64, 0, overFor+3)
	for range overFor + 1 {
		down = append(down, 122.1e6)
	}
	down = append(down, 121.9e6, 121.8e6)
	f, ok = milestone(down, len(down)-1, 1e6)
	if !ok || f.Up || f.Round != 122e6 {
		t.Errorf("down: %+v, %v, want back under 122 million", f, ok)
	}
}

// A turn is told on the day a number that grew over every span of 30
// days for a month shrinks over one, and the day it grows again after a
// month of shrinking. A number that wavers, shrinking over one span and
// growing over the next, tells nothing, and nor does any day without a
// span to turn over.
func TestATurnComesAfterAMonthOneWay(t *testing.T) {
	const days = 30
	var v []float64
	for i := range days + quiet + 1 {
		v = append(v, 100+float64(i))
	}
	v = append(v, v[len(v)-days]-1)
	f, ok := turnOn(v, len(v)-1, days)
	if !ok || f.Up || f.Rule != RuleTurn || f.Days != days {
		t.Errorf("shrank after a month of growing: %+v, %v", f, ok)
	}
	if _, ok := turnOn(v, len(v)-2, days); ok {
		t.Error("a day still growing was a turn")
	}
	if _, ok := turnOn(v, len(v)-1, 0); ok {
		t.Error("a turn with no span")
	}
	wavers := slices.Clone(v)
	wavers[len(wavers)-5] = wavers[len(wavers)-5-days] - 1
	if _, ok := turnOn(wavers, len(wavers)-1, days); ok {
		t.Error("a number that shrank days before turned again")
	}
	var back []float64
	for i := range days + quiet + 1 {
		back = append(back, 1000-float64(i))
	}
	back = append(back, back[len(back)-days]+1)
	if f, ok := turnOn(back, len(back)-1, days); !ok || !f.Up {
		t.Errorf("grew after a month of shrinking: %+v, %v", f, ok)
	}
}

// A move as large as ones that came every month is said to be nothing rare,
// and one that came every five months is not.
func TestAMoveThatComesOftenIsNothingRare(t *testing.T) {
	t.Parallel()
	for every, want := range map[int]bool{30: true, 140: false} {
		v := calm(900, 1e6, 0)
		for i := every; i < len(v); i += every {
			v[i] = 2e6
		}
		v = append(v, 2e6)
		s := made(v)
		i := len(v) - 1
		f := Finding{Rule: RuleMove, At: i, Day: s.Day(i), Up: true, Change: 1, Days: 7, Series: s}
		if got := strings.Contains(textOf(f, "Fees"), " So it is nothing rare for this number."); got != want {
			t.Errorf("a doubling every %d days: %v, want %v in %q", every, got, want, textOf(f, "Fees"))
		}
	}
}

// The record is told with how far under it the number is.
func TestTheRecordSaysHowFarItIs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		now, record float64
		want        string
	}{
		{35, 802, "It is 96 % under its record"},
		{7.06, 22.8, "It is 69 % under its record"},
		{3501, 465_000, "It is less than 1 % of its record"},
		{95, 100, "Its record"},
		{100, 100, "Its record"},
		{0, 0, "Its record"},
	} {
		if got := ofRecord(tc.now, tc.record); got != tc.want {
			t.Errorf("%v of a record %v is %q, want %q", tc.now, tc.record, got, tc.want)
		}
	}
}

// A finding keeps the last year of its series and the highest and the lowest
// of all of it up to its day, so a record of years ago is known to whoever
// reads the drafts, issue 645.
func TestAFindingKeepsItsRecord(t *testing.T) {
	t.Parallel()
	v := slices.Repeat([]float64{100}, 800)
	v[10], v[20], v[799] = 900, 5, 2000
	f := Finding{Series: made(v), At: 798}
	got := f.Item(series{Address: llamaStableTotal}).Series
	if got.Highest != 900 || got.Lowest != 5 || len(got.Values) > 400 || slices.Max(got.Values) != 100 {
		t.Errorf("kept %d values, highest %v, lowest %v, want a year of them, 900 and 5", len(got.Values), got.Highest, got.Lowest)
	}
}

// textOf is the words of f for a level called name.
func textOf(f Finding, name string) string {
	text, _ := f.text(series{Name: name})
	return text
}

// A week's sum is told as of its 7 days and never of its last day, in the words
// and in the parts beside them, and a level and a week's mean of the day itself.
func TestAChartsNumbersKeepTheDaysTheyAreOf(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f := Finding{Rule: RuleMove, At: 7, Day: first.AddDate(0, 0, 7), Up: true, Change: 1, Days: 7,
		Series: store.Series{Unit: Count, First: first, Values: []float64{100, 100, 100, 100, 100, 100, 100, 200}}}
	for _, tc := range []struct {
		flow, says string
		days       int
	}{
		{Sum, "Transactions was 200 in the 7 days to 8 December 2026. A week before: 100, +100 %.", 7},
		{Mean, "Transactions was 200 on 8 December 2026. A week before: 100, +100 %.", 0},
		{"", "Transactions was 200 on 8 December 2026. A week before: 100, +100 %.", 0},
	} {
		text, numbers := f.text(series{Name: "Transactions", About: "Ink", Flow: tc.flow})
		if !strings.HasPrefix(text, tc.says) {
			t.Errorf("flow %q is told as %q, want %q", tc.flow, text, tc.says)
		}
		want := []store.Number{
			{Of: "Ink", What: "Transactions", Much: "200", To: f.Day, Days: tc.days},
			{Of: "Ink", What: "Transactions", Much: "100", To: first, Days: tc.days},
		}
		if len(numbers) < 2 || !slices.Equal(numbers[:2], want) {
			t.Errorf("flow %q keeps %+v, want %+v first", tc.flow, numbers, want)
		}
	}
}
