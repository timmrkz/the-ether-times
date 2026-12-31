package data

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// Recorded on 24 December 2026, at 20:11 UTC: growthepie's daily active
// addresses of ZKsync Era from 1 November to 22 December, the same of six
// chains from 20 November to 18 December out of its fundamentals, and
// DefiLlama's summary of Titan Builder with its fees of those days, each
// cut to the fields the reader reads.

// The last day of the made up courses below, a finding's day.
var courseDay = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

// daysOf is a series of the unit whose last day is courseDay: usual on 60
// days, and then the last values.
func daysOf(unit string, usual float64, last ...float64) store.Series {
	values := append(slices.Repeat([]float64{usual}, 60), last...)
	return store.Series{Unit: unit, First: courseDay.AddDate(0, 0, 1-len(values)), Values: values}
}

// A finding of ZKsync Era's active addresses is read with its days: one
// of them, 18 December 2026, made the 78 % the drafts told as growth, and
// it stood out on three other chains the same day. A finding of Titan
// Builder's fees the same, whose days stand in the answer that says what
// it is, asked once. The list it stood in on the 20th counts the week to
// the 19th, 236 %, and its own page the one to the 20th, 311 %, and each is
// read by its own.
func TestAFindingIsReadWithTheDayThatMadeIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, place, url, title string
		at, day                 time.Time
		instead                 map[string]string
		want                    string
	}{
		{"one day of a chain", "daa/zksync_era", "https://www.growthepie.com/fundamentals/daily-active-addresses",
			"Daily active addresses on ZKsync Era, weekly average, up 78 % in a week",
			time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
			map[string]string{"https://api.growthepie.com/v1/metrics/chains/zksync_era/daa.json": "growthepie-daa-zksync.json", growthepieQuarter: "growthepie-daa-days.json"},
			"One day made most of this rise: 18 December 2026, with 10,212, against 2,282 on a usual day of the four weeks before. With a usual day in its place it would be a rise of 20 %. " +
				"On 18 December 2026 other chains stood far over their usual day too, by growthepie's numbers: Robinhood Chain, 2.52 million against 437k, Base, 1.25 million against 334k, Ink, 19,001 against 8,056, Scroll, 8,612 against 1,725, Linea, 8,423 against 2,907."},
		{"one day of a protocol", "protocol-fees/titan-builder", "https://defillama.com/protocol/titan-builder",
			"Weekly fees of Titan Builder up 311 % in a week",
			time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
			map[string]string{protocolAddress("fees", "titan-builder"): "llama-summary-titan-builder.json"},
			"One day made most of this rise: 18 December 2026, with $3.63 million, against $230k on a usual day of the four weeks before. With a usual day in its place it would be a rise of 89 %."},
		{"one day of a row of a list", "fees-list//Titan Builder", "https://defillama.com/fees/chain/ethereum",
			"Titan Builder up 236 % in a week in fees on Ethereum, far from the rest of the top 20",
			time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
			map[string]string{splitAddress("fees", "titan-builder"): "llama-summary-titan-builder.json"},
			"One day made most of this rise: 18 December 2026, with $3.63 million, against $240k on a usual day of the four weeks before. With a usual day in its place it would be a rise of 51 %."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := serve(t)
			a.instead = func(address string) (int, string, bool) {
				name, ok := tc.instead[address]
				if !ok {
					return 0, "", false
				}
				b, err := testdata.ReadFile("testdata/" + name)
				if err != nil {
					t.Error(err)
				}
				if address == splitAddress("fees", "titan-builder") {
					b = splitOf(t, b)
				}
				return 0, string(b), true
			}
			got := breakdownOf(context.Background(), breakdownClient(a), store.Item{Kind: "finding", Place: tc.place, URL: tc.url, Title: tc.title, At: tc.at}, askedOn)
			if got.Course.Shape != CourseDay || !got.Course.Day.Equal(tc.day) || got.Course.Text != tc.want {
				t.Errorf("its course is %s on %s:\n%s\nwant one day, %s:\n%s", got.Course.Shape, got.Course.Day, got.Course.Text, tc.day, tc.want)
			}
			// The blocks of a chain are held against the day's own change.
			if got.Course.change < 1 || got.Course.end.Before(tc.day) {
				t.Errorf("its day changed by %v and its move ended on %s", got.Course.change, got.Course.end)
			}
			for i, address := range a.asked {
				if slices.Contains(a.asked[i+1:], address) {
					t.Errorf("%s was asked twice", address)
				}
			}
		})
	}
}

// splitOf is a recorded summary as DefiLlama gives it by the chain: its days
// as Ethereum's, and ten times as much on Base.
func splitOf(t *testing.T, b []byte) []byte {
	t.Helper()
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	var days []any
	for _, d := range s["totalDataChart"].([]any) {
		at, x := d.([]any)[0], d.([]any)[1].(float64)
		days = append(days, []any{at, map[string]any{"Ethereum": map[string]any{"One": x}, "Base": map[string]any{"One": 10 * x}}})
	}
	s["totalDataChartBreakdown"] = days
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A row of a list of DefiLlama is read as its protocol, by the slug
// DefiLlama makes of its name, and has a course only where the title says
// how much it moved, by its days on Ethereum. A row of kinds is
// read otherwise, see TestAKindOfDEXIsReadWithTheDEXThatMovedIt.
func TestARowOfAListIsReadAsItsProtocol(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, place, title, address, split, answer string
		pages                                      int
	}{
		{"no days by the chain", "fees-list//Aave V3", "Aave V3 up 40 % in a week in fees on Ethereum", protocolAddress("fees", "aave-v3"), splitAddress("fees", "aave-v3"), `{"displayName":"Aave V3","chains":["Ethereum","Base"],"totalDataChart":[[1798070400,5]]}`, 1},
		{"a place taken", "dexs-kind/Prop AMM/Goliath AMM", "Goliath AMM climbs to 3rd in Prop AMM volume on Ethereum, from 7th", protocolAddress("dexs", "goliath-amm"), "", `{"displayName":"Goliath AMM","chains":["Ethereum"],"totalDataChart":[[1798070400,5]]}`, 1},
		{"no slug", "fees-list//../../x", "x up 40 % in a week in fees on Ethereum", "", "", "", 0},
	} {
		a := serve(t)
		a.instead = func(address string) (int, string, bool) {
			return 0, tc.answer, address == tc.address || address == tc.split
		}
		got := breakdownOf(context.Background(), breakdownClient(a), store.Item{Kind: "finding", Place: tc.place, URL: "https://defillama.com/fees/chain/ethereum", Title: tc.title, At: courseDay}, askedOn)
		if len(got.Pages) != tc.pages || got.Course.Shape != "" {
			t.Errorf("%s: %d pages and the course %q, want %d and none", tc.name, len(got.Pages), got.Course.Shape, tc.pages)
		}
		for _, address := range a.asked {
			if address != tc.address && address != tc.split {
				t.Errorf("%s: asked %s, want nothing but %q and %q", tc.name, address, tc.address, tc.split)
			}
		}
	}
}

// A move ends on the finding's day or the one before, whichever gives the
// change its title tells, and one neither gives has no course: a number
// put beside it as sure as its own would be of another week.
func TestTheDaysAreThoseOfTheChangeTheTitleTells(t *testing.T) {
	t.Parallel()
	flow := daysOf(Count, 100, 100, 100, 100, 100, 100, 100, 450)
	level := daysOf(USD, 100, 100, 100, 100, 100, 100, 100, 150)
	for _, tc := range []struct {
		title string
		flow  bool
		back  int
		ok    bool
	}{
		{"Fees on A up 50 % in a week", true, 0, true},
		{"Fees on A up 0 % in a week", true, 1, true},
		{"Fees on A down 50 % in a week", true, 0, false},
		{"Fees on A up 1,050 % in a week", true, 0, false},
		{"Fees on A at a record", true, 0, true},
		{"Value on A up 50 % in a week", false, 0, true},
		{"Value on A up 80 % in a week", false, 0, false},
	} {
		s := level
		if tc.flow {
			s = flow
		}
		at, ok := endOf(s, askedOf(store.Item{Title: tc.title, At: courseDay}), tc.flow)
		if ok != tc.ok || ok && !at.Equal(courseDay.AddDate(0, 0, -tc.back)) {
			t.Errorf("%s: ends on %s, %v, want %d days back, %v", tc.title, at, ok, tc.back, tc.ok)
		}
	}
}

// The course names the shape a person sees in the days, and the day only
// where one day made it.
func TestACourseSaysWhichDayMadeTheChange(t *testing.T) {
	t.Parallel()
	on := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	usual := slices.Repeat([]float64{100}, week)
	for _, tc := range []struct {
		name string
		got  Course
		want Course
	}{
		{"one day of a flow", flowCourse(daysOf(Count, 100, 100, 100, 100, 100, 800, 100, 100), courseDay, week, counter{}),
			Course{Shape: CourseDay, Text: "One day made most of this rise: 18 December 2026, with 800, against 100 on a usual day of the four weeks before. With a usual day in its place there would be no change.", Day: on(18), up: true}},
		{"one day that stood still", flowCourse(daysOf(Count, 100, 100, 100, 100, 100, 100, 100, 0), courseDay, week, counter{}),
			Course{Shape: CourseDay, Text: "One day made most of this fall: 20 December 2026, with 0, against 100 on a usual day of the four weeks before. With a usual day in its place there would be no change.", Day: on(20), up: false}},
		{"one day in a week that rose without it too", flowCourse(daysOf(Count, 100, 110, 110, 110, 110, 800, 110, 110), courseDay, week, counter{}),
			Course{Shape: CourseDay, Text: "One day made most of this rise: 18 December 2026, with 800, against 100 on a usual day of the four weeks before. With a usual day in its place it would be a rise of 9 %.", Day: on(18), up: true}},
		{"one day the week before counts", flowCourse(daysOf(Count, 100, append([]float64{100, 100, 100, 100, 800, 100, 100}, usual...)...), courseDay, week, counter{}),
			Course{Shape: CourseBefore, Text: "This fall comes from one earlier day: 11 December 2026, with 800, against 100 on a usual day, which the week it is compared with counts. With a usual day in its place there would be no change.", Day: on(11), up: true}},
		{"one day of a move of 30 days", flowCourse(daysOf(Count, 100, 100, 100, 100, 100, 800, 100, 100), courseDay, monthDays, counter{}),
			Course{Shape: CourseDay, Text: "One day made most of this rise: 18 December 2026, with 800, against 100 on a usual day of the four weeks before. With a usual day in its place there would be no change.", Day: on(18), up: true}},
		{"a step that stayed", flowCourse(daysOf(Count, 100, 100, 100, 300, 300, 310, 290, 300), courseDay, week, counter{}),
			Course{Shape: CourseStep, Text: "This rise came at once and stayed: every day since 16 December 2026 was higher than any of the 14 days before it, 300 a day on average against 100.", Day: on(16), up: true}},
		{"a return to usual", flowCourse(daysOf(Count, 100, append([]float64{300, 300, 300, 300, 300, 300, 300}, usual...)...), courseDay, week, counter{}),
			Course{Shape: CourseBack, Text: "This fall is a return to usual: the week it is compared with stood far over it, 300 a day on average against 100 on a usual day, and the last week had 100 a day.", Day: time.Time{}, up: false}},
		{"no one day", flowCourse(daysOf(Count, 100, 100, 120, 90, 140, 130, 150, 95), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made this rise: it is spread over the days."}},
		{"two days", flowCourse(daysOf(Count, 100, 100, 100, 600, 100, 700, 100, 100), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made all of this rise. The highest day was 18 December 2026, with 700, against 100 on a usual day of the four weeks before."}},
		{"a day of a rise made on others too", flowCourse(daysOf(Count, 100, 150, 180, 170, 340, 190, 180, 95), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made all of this rise. The highest day was 17 December 2026, with 340, against 100 on a usual day of the four weeks before."}},
		{"no day much of a rise", flowCourse(daysOf(Count, 100, 200, 180, 210, 110, 190, 180, 95), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made this rise: it is spread over the days."}},
		{"two days of a fall", flowCourse(daysOf(Count, 100, 100, 100, 20, 100, 10, 100, 100), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made all of this fall. The lowest day was 18 December 2026, with 10, against 100 on a usual day of the four weeks before."}},
		{"days it does not hold", flowCourse(store.Series{Unit: Count, First: on(1), Values: usual}, courseDay, week, counter{}), Course{}},
		{"days that end before the finding's", flowCourse(daysOf(Count, 100, 100, 800), courseDay.AddDate(0, 0, 1), week, counter{}), Course{}},
		{"nothing the week before", flowCourse(daysOf(Count, 0, 5, 5, 5, 5, 5, 5, 5), courseDay, week, counter{}), Course{}},

		{"one day of a level", levelCourse(daysOf(USD, 100e6, 100e6, 101e6, 100e6, 180e6, 182e6, 181e6, 180e6), courseDay, week, counter{}),
			Course{Shape: CourseDay, Text: "One day made most of this rise: 17 December 2026, from $100 million the day before to $180 million.", Day: on(17), up: true}},
		{"a level back from a jump", levelCourse(daysOf(USD, 100e6, 200e6, 150e6, 105e6, 100e6, 100e6, 100e6, 100e6, 100e6), courseDay, week, counter{}),
			Course{Shape: CourseBack, Text: "This fall is a return to usual: on 13 December 2026, the day it is compared with, it stood at $200 million, far over the $100 million of a usual day of the four weeks before. It got there in one day, 13 December 2026, from $100 million.", Day: on(13), up: true}},
		{"a level that drifted", levelCourse(daysOf(USD, 100e6, 102e6, 104e6, 106e6, 108e6, 110e6, 112e6, 114e6), courseDay, week, counter{}),
			Course{Shape: CourseSpread, Text: "No one day made this rise: it is spread over the days."}},
		{"a fall of a day", levelCourse(daysOf(USD, 100e6, 90e6), courseDay, 1, counter{}), Course{Shape: CourseDay, Day: courseDay}},
		{"a rise of a day", levelCourse(daysOf(USD, 100e6, 110e6), courseDay, 1, counter{}), Course{Shape: CourseDay, Day: courseDay, up: true}},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %+v\nwant %+v", tc.name, tc.got, tc.want)
		}
	}
}

// A chain is said to have broken beside the finding's own only when it
// did so by half as much, on that day, the same way.
func TestOnlyChainsThatBrokeTheSameDayAreNamed(t *testing.T) {
	t.Parallel()
	days := func(usual, that float64) map[string]float64 {
		out := map[string]float64{courseDay.Format(time.DateOnly): that}
		for i := 1; i <= usualDays; i++ {
			out[courseDay.AddDate(0, 0, -i).Format(time.DateOnly)] = usual
		}
		return out
	}
	chains := chainsRead{unit: Count, names: map[string]string{"scroll": "Scroll"}, byDay: map[string]map[string]float64{
		"own": days(100, 900), "scroll": days(200, 800), "far_more": days(50, 5000), "a_little": days(100, 200), "fell": days(100, 10),
		"all_l2s": days(100, 900), "new": {courseDay.Format(time.DateOnly): 900},
	}}
	up := Course{Shape: CourseDay, Day: courseDay, up: true}
	if got, want := sameDay(chains, "own", up), "On 20 December 2026 other chains stood far over their usual day too, by growthepie's numbers: Far More, 5,000 against 50, Scroll, 800 against 200."; got != want {
		t.Errorf("it says %q\nwant %q", got, want)
	}
	for name, got := range map[string]string{
		"a chain that did not break": sameDay(chains, "a_little", Course{Day: courseDay, up: false}),
		"a course with no day":       sameDay(chains, "own", Course{Shape: CourseSpread}),
		"a chain growthepie lacks":   sameDay(chains, "elsewhere", up),
		"no days read":               sameDay(chainsRead{}, "own", up),
	} {
		if got != "" {
			t.Errorf("%s: it says %q, want nothing", name, got)
		}
	}
}

// Fraxtal is Frax's, by the apps DefiLlama lists on it, and a chain whose
// apps bear other names is nobody's.
func TestAChainsProjectIsTheOneItsNameBeginsWith(t *testing.T) {
	t.Parallel()
	a := serve(t)
	got := breakdownOf(context.Background(), breakdownClient(a), store.Item{Kind: "finding", Place: "market_cap/fraxtal", URL: "https://www.growthepie.com/fundamentals/market-cap"}, askedOn)
	if got.Project != "Frax Finance" {
		t.Errorf("Fraxtal is of %q, want Frax Finance", got.Project)
	}
	if got := projectOf("Ink", []llamaApp{{Parent: "parent#ink-dex"}, {Parent: "parent#uniswap"}, {}}); got != "" {
		t.Errorf("Ink is of %q, want of none: three letters begin too many names", got)
	}
}
