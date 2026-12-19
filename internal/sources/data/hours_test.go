package data

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// calmHours is a price that moves 1 % up and down by turns every hour
// for days days, from the start of 2026: 100 at an even hour, 101 at an
// odd one.
func calmHours(days int) store.Series {
	v := make([]float64, days*24)
	for i := range v {
		v[i] = 100
		if i%2 == 1 {
			v[i] = 101
		}
	}
	return store.Series{Unit: Price, First: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Step: time.Hour, Values: v}
}

// A fall of 8 % in an hour on a price that never fell 2 % in an hour
// before is told as the first in a year, and the same fall seen on two
// days before it stands as one in three of them. A rise as large on the
// days before leaves the fall as rare, since rises and falls are counted
// apart.
func TestAnHourMoveIsRareByTheDaysItCameOn(t *testing.T) {
	s := calmHours(400)
	// The price falls by 8 % at an even hour, from 101 to 92, 9 % in an
	// hour and 8 % in 4, and stays down.
	i := len(s.Values) - 4
	scale(s.Values[i:], 0.92)
	fell := s.Values[i]/s.Values[i-1] - 1
	from := s.Day(len(s.Values) - 24)
	none := func(hourMove) bool { return false }
	m, ok := strongestHour(s, from, none)
	if !ok || m.hours != 1 || m.days != 0 || m.of != year || !m.at.Equal(s.Day(i+1)) || math.Abs(m.change-fell) > 1e-9 {
		t.Fatalf("the fall is %+v, %v", m, ok)
	}
	if want := math.Log10(year) - fell; math.Abs(m.stands()-want) > 1e-9 {
		t.Errorf("the fall stands %.3f, want %.3f", m.stands(), want)
	}
	// Rises as large before, on 30 days, change nothing.
	up := s
	up.Values = append([]float64(nil), s.Values...)
	for d := 1; d <= 30; d++ {
		j := i - d*24
		scale(up.Values[j:], 1.1)
	}
	if m, _ := strongestHour(up, from, none); m.days != 0 || m.hours != 1 {
		t.Errorf("with rises before, the fall is %+v", m)
	}
	// Falls as large on two days before: one in three of the days.
	down := s
	down.Values = append([]float64(nil), s.Values...)
	for _, d := range []int{40, 200} {
		j := i - d*24
		scale(down.Values[j:j+1], 0.9)
	}
	m, _ = strongestHour(down, from, none)
	if want := math.Log10(year/3.0) - fell; m.days != 2 || math.Abs(m.stands()-want) > 1e-9 {
		t.Errorf("after two falls as large the fall is %+v, standing %.3f, want %.3f", m, m.stands(), want)
	}
	// A fall told already is not told again.
	if m, ok := strongestHour(s, from, func(h hourMove) bool { return h.hours == 1 }); ok && m.hours == 1 {
		t.Errorf("a fall told is told again: %+v", m)
	}
	// Before from, nothing is told.
	if m, ok := strongestHour(s, s.Day(len(s.Values)), none); ok {
		t.Errorf("a move before the window is told: %+v", m)
	}
}

// A fall over 4 hours is held only against moves that end before its
// span: the hours of its own fall are none of its past, so a crash over
// midnight is as rare on its second day as on its first.
func TestAMoveIsNoPartOfItsOwnPast(t *testing.T) {
	s := calmHours(400)
	// The price drops 10 % in the hour to midnight and stays there.
	drop := len(s.Values) - 25
	for j := drop; j < len(s.Values); j++ {
		s.Values[j] = 90
	}
	if s.Day(drop+1).Hour() != 0 {
		t.Fatalf("the drop ends at %s, not midnight", s.Day(drop+1))
	}
	// The 4 hours to 01:00 hold the drop, and so do the 4 hours to
	// midnight, a day before: those are its own hours, not its past.
	i := drop + 1
	c := s.Values[i]/s.Values[i-4] - 1
	if days, of := hourTimes(s, i, 4, c); days != 0 || of != year {
		t.Errorf("the fall over 4 hours to 01:00 came on %d of %d days before", days, of)
	}
}

// A price with fewer than historyLeast days of hours before a move
// stands by the move alone, and its text says no history.
func TestAYoungPriceStandsByItsMoveAlone(t *testing.T) {
	s := calmHours(60)
	i := len(s.Values) - 2
	scale(s.Values[i:], 0.7)
	m, ok := strongestHour(s, s.Day(i), func(hourMove) bool { return false })
	if !ok || m.hours != 1 || m.of >= historyLeast || math.Abs(m.stands()+m.change) > 1e-9 || m.change > -0.3 {
		t.Fatalf("the young fall is %+v, standing %.3f", m, m.stands())
	}
	it := m.item(series{Address: "https://www.coinbase.com/price/new", Name: "NEW", Page: "https://www.coinbase.com/price/new"}, "Coinbase", store.Series{})
	if it.Title != "NEW down 31 % in an hour" || strings.Contains(it.Text, "days before") || it.Series != nil {
		t.Errorf("the young fall's item %+v", it)
	}
}

// The hours kept are a year and a day back from the hour still open, an
// hour with no trade takes the close before it, a series of days kept
// by mistake is asked again whole, and a series dated after now is not
// trusted.
func TestHoursAreGrownAndHeldToAYear(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	var asked []string
	fetch := func(address string) ([]byte, error) {
		asked = append(asked, address)
		// One candle at 10:00 and one at 12:00 of the 19th, none at 11:00.
		if strings.Contains(address, "start=2026-12-19T") || strings.Contains(address, "end=2026-12-19T12:59:59Z") {
			return []byte(`[[1797681600,1,1,1,12,1],[1797674400,1,1,1,10,1]]`), nil
		}
		return []byte(`[]`), nil
	}
	k := coinbase.kinds["price"]
	h, err := coinbase.venue.growHours(fetch, k, "ETH-USD", store.Series{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 30 || !strings.Contains(asked[0], "start=2025-12-18T13:00:00Z") {
		t.Errorf("asked %d times, first %s", len(asked), asked[0])
	}
	if !h.First.Equal(time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)) || len(h.Values) != 3 || h.Values[1] != 10 || h.Values[2] != 12 {
		t.Errorf("hours %+v", h)
	}
	// An hour later only the hour since is asked, and nothing more. The
	// series ends at the last hour given, 12:00, not the hour still open.
	asked = nil
	if h, err = coinbase.venue.growHours(fetch, k, "ETH-USD", h, now.Add(time.Hour)); err != nil || len(asked) != 1 || !strings.Contains(asked[0], "start=2026-12-19T13:00:00Z&end=2026-12-19T13:59:59Z") || len(h.Values) != 3 {
		t.Errorf("an hour later asked %v for %+v, %v", asked, h, err)
	}
	// A year on, the old hours are left out.
	if h, _ = coinbase.venue.growHours(fetch, k, "ETH-USD", h, now.AddDate(1, 0, 2)); len(h.Values) != 0 {
		t.Errorf("a year on, %d hours kept from %s", len(h.Values), h.First)
	}
	// Days are no hours, and hours dated after now are asked again.
	for _, kept := range []store.Series{
		{Unit: Price, First: open.AddDate(0, 0, -5), Values: []float64{1, 2, 3}},
		{Unit: Price, First: open.Add(time.Hour), Step: time.Hour, Values: []float64{1, 2, 3}},
	} {
		asked = nil
		if _, err := coinbase.venue.growHours(fetch, k, "ETH-USD", kept, now); err != nil || len(asked) != 30 {
			t.Errorf("kept %+v: asked %d times, %v", kept, len(asked), err)
		}
	}
}

// The close of a day is the close of its last hour.
func TestADayClosesWithItsLastHour(t *testing.T) {
	h := calmHours(3)
	h.Values[23], h.Values[47] = 7, 9
	got := dayCloses(h)
	d := h.First
	if len(got) != 3 || got[d] != 7 || got[d.AddDate(0, 0, 1)] != 9 || got[d.AddDate(0, 0, 2)] != 101 {
		t.Errorf("closes %v", got)
	}
}

// scale multiplies every price of v by f.
func scale(v []float64, f float64) {
	for i := range v {
		v[i] *= f
	}
}

// A fall over a day is news once, at its largest: every 4 hours that
// hold the drop fall as far, and only the first is told. A fall told,
// the next 4 hours of it are not told either.
func TestOneFallIsToldOnce(t *testing.T) {
	s := calmHours(400)
	drop := len(s.Values) - 30
	scale(s.Values[drop:], 0.9)
	none := func(hourMove) bool { return false }
	m, ok := strongestHour(s, s.Day(drop-10), none)
	if !ok || m.hours != 1 || !m.at.Equal(s.Day(drop+1)) {
		t.Fatalf("the drop told is %+v", m)
	}
	// The 4 hours to the drop's end fall 9 % too, from 100, an hour
	// later than the hour's own fall of 11 % from 101.
	var fours int
	for i := drop; i < drop+4; i++ {
		if c, _ := change(s.Values, i, 4); c < -0.05 && !outdone(s.Values, i, 4, c) {
			fours++
		}
	}
	if fours != 1 {
		t.Errorf("%d spans of 4 hours of one drop are news", fours)
	}
	told := func(h hourMove) bool { return h.at.Equal(m.at) }
	if again, ok := strongestHour(s, s.Day(drop-10), told); ok && again.hours == 1 {
		t.Errorf("the drop is told again: %+v", again)
	}
}

// The hour moves a collection tells end after Since's hour, or after the
// hours kept when they end earlier, by a day at most: hours read at a
// morning collection are told at the next day's, not lost.
func TestHourMovesAreLookedAtFromWhereTheHoursEnded(t *testing.T) {
	since := time.Date(2026, 12, 19, 18, 40, 0, 0, time.UTC)
	h := store.Series{Unit: Price, First: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), Step: time.Hour, Values: make([]float64, 36)}
	for _, c := range []struct {
		name string
		h    store.Series
		want time.Time
	}{
		{"no hours", store.Series{}, time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)},
		{"hours to 12:00", h, time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)},
		{"hours past Since", store.Series{Unit: Price, First: h.First, Step: time.Hour, Values: make([]float64, 48)}, time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)},
		{"hours of days ago", store.Series{Unit: Price, First: h.First.AddDate(0, 0, -5), Step: time.Hour, Values: make([]float64, 36)}, time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)},
	} {
		if got := hoursFrom(c.h, since); !got.Equal(c.want) {
			t.Errorf("%s: from %s, want %s", c.name, got, c.want)
		}
	}
}

// A call for hours that fails gives the hours read before it, oldest
// first and unbroken, and the next read goes on from their end.
func TestHoursReadBeforeAFailureAreKept(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	calls := 0
	fetch := func(address string) ([]byte, error) {
		calls++
		if calls == 2 {
			return nil, errors.New("down")
		}
		// The first window, from 18 December 2025 13:00, two candles.
		return []byte(`[[1766066400,1,1,1,2,1],[1766062800,1,1,1,1,1]]`), nil
	}
	k := coinbase.kinds["price"]
	h, err := coinbase.venue.growHours(fetch, k, "ETH-USD", store.Series{}, now)
	if err == nil || calls != 2 || len(h.Values) != 2 || !h.First.Equal(time.Date(2025, 12, 18, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("after a failure, %d calls gave %+v, %v", calls, h, err)
	}
	var asked string
	_, _ = coinbase.venue.growHours(func(address string) ([]byte, error) {
		if asked == "" {
			asked = address
		}
		return []byte(`[]`), nil
	}, k, "ETH-USD", h, now)
	if !strings.Contains(asked, "start=2025-12-18T15:00:00Z") {
		t.Errorf("the next read asked first %s", asked)
	}
}

// krakenAnswerOf is Kraken's answer of hourly candles of ETH with the
// close 100 at an even hour and 101 at an odd one, every hour from the
// hour after since up to and with open, the hour still open, but no
// more than its newest 720 closed and the open one.
func krakenAnswerOf(t *testing.T, address string, open time.Time) []byte {
	t.Helper()
	from := open.Add(-720 * time.Hour)
	if _, s, ok := strings.Cut(address, "&since="); ok {
		since, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if at := time.Unix(since, 0).UTC().Add(time.Second); at.After(from) {
			from = at
		}
	}
	var rows []string
	for at := from; !at.After(open); at = at.Add(time.Hour) {
		c := 100 + at.Hour()%2
		rows = append(rows, fmt.Sprintf(`[%d,"1","1","1","%d","1","1",1]`, at.Unix(), c))
	}
	return []byte(`{"error":[],"result":{"ETH/USD":[` + strings.Join(rows, ",") + `],"last":0}}`)
}

// Kraken gives only its newest 720 hours, so an asset's hours are asked
// in one call from where those kept end, and hours kept that end before
// those 720 are left: the hours between would be a gap, which the next
// close would read as a move.
func TestRecentHoursAreAskedOnceAndNeverBridged(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	var asked []string
	fetch := func(address string) ([]byte, error) {
		asked = append(asked, address)
		return krakenAnswerOf(t, address, open), nil
	}
	k := kraken.kinds["price"]
	h, err := kraken.venue.growHours(fetch, k, "ETH-USD", store.Series{}, now)
	newest := open.Add(-720 * time.Hour)
	if err != nil || len(asked) != 1 || !strings.HasSuffix(asked[0], "&since="+strconv.FormatInt(newest.Unix()-1, 10)) {
		t.Fatalf("asked %v, %v", asked, err)
	}
	if !h.First.Equal(newest) || len(h.Values) != 720 || h.Values[0] != 101 {
		t.Errorf("hours from %s, %d of them, first %v", h.First, len(h.Values), h.Values[0])
	}
	// Hours kept that end 10 hours ago are kept and go on from there.
	kept := store.Series{Unit: Price, First: open.Add(-50 * time.Hour), Step: time.Hour, Values: slices.Repeat([]float64{50}, 40)}
	asked = nil
	h, err = kraken.venue.growHours(fetch, k, "ETH-USD", kept, now)
	if err != nil || len(asked) != 1 || !strings.HasSuffix(asked[0], "&since="+strconv.FormatInt(open.Add(-10*time.Hour).Unix()-1, 10)) {
		t.Fatalf("asked %v, %v", asked, err)
	}
	if !h.First.Equal(kept.First) || len(h.Values) != 50 || h.Values[39] != 50 || h.Values[40] != 101 {
		t.Errorf("hours from %s, %d of them: %v", h.First, len(h.Values), h.Values[38:])
	}
	// Hours kept that end before Kraken's newest are left.
	kept.First = open.Add(-800 * time.Hour)
	if h, _ = kraken.venue.growHours(fetch, k, "ETH-USD", kept, now); !h.First.Equal(newest) || len(h.Values) != 720 || slices.Contains(h.Values, 50) {
		t.Errorf("after a gap, hours from %s, %d of them", h.First, len(h.Values))
	}
}

// A move of an hour or 4 hours today is no larger than the day's range,
// so how strongly it could stand out is the range's size, as rare as a
// move as large was in the hours kept: in a calm year a range of 6 %
// could hold the first such move, after 40 days with falls of 10 % a
// range of 10 % stands far below the bar, and a range under 5 %, or
// fewer than 90 days kept, could hold none worth telling.
func TestARangeSaysHowRareAMoveInItCouldBe(t *testing.T) {
	h := calmHours(366)
	today := day(h.Day(len(h.Values)))
	if most := mostHour(h, 100, 106, today); math.Abs(most-(math.Log10(year)+0.06)) > 1e-9 {
		t.Errorf("a range of 6 %% in a calm year could stand %.3f", most)
	}
	if most := mostHour(h, 100, 103, today); most != 0 {
		t.Errorf("a range of 3 %% could stand %.3f", most)
	}
	falls := calmHours(366)
	for d := 1; d <= 40; d++ {
		scale(falls.Values[len(falls.Values)-d*24:len(falls.Values)-d*24+1], 0.85)
	}
	if most := mostHour(falls, 100, 100/0.9, today); math.Abs(most-(math.Log10(year/41.0)+1/0.9-1)) > 1e-9 {
		t.Errorf("a range of 10 %% after 40 falls as large could stand %.3f", most)
	}
	young := calmHours(60)
	if most := mostHour(young, 100, 150, day(young.Day(len(young.Values)))); most != 0 {
		t.Errorf("a range of 50 %% in 60 days could stand %.3f", most)
	}
}

// A collection asks for Kraken's hours first of the assets whose hours
// would lose an hour if not asked now, then of those whose range since
// their hours end could hold a move that stands out, or reaches back to
// no end, the most first, then of those that would lose an hour within a
// week, then of those with none, as many as fit in the room, one at
// least. Only with room left over are calm hours that end before today
// asked, and an asset with too few days kept waits for those.
func TestKrakenHoursAreAskedWhereTheyCouldHoldNews(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	ending := func(days int, end time.Time) store.Series {
		h := calmHours(days)
		h.First = end.Add(-time.Duration(len(h.Values)) * time.Hour)
		return h
	}
	names := []string{"NONE", "EDGE", "WEEK", "WIDE", "WIDER", "UNKNOWN", "NARROW", "YOUNG"}
	var places []store.Place
	key := map[string]string{}
	for _, n := range names {
		p := store.Place{Kind: "price", Subject: n + "-USD", Name: n}
		places = append(places, p)
		key[n] = p.Key()
	}
	end := open.Add(-30 * time.Hour)
	kept := map[string]store.Series{
		hoursKey(places[1]): ending(30, open.Add(-700*time.Hour)),
		hoursKey(places[2]): ending(30, open.Add(-600*time.Hour)),
		hoursKey(places[3]): ending(366, end),
		hoursKey(places[4]): ending(366, end),
		hoursKey(places[5]): ending(366, end),
		hoursKey(places[6]): ending(366, end),
		hoursKey(places[7]): ending(60, end),
	}
	since := func(low, high float64) store.Range { return store.Range{From: end, To: now, Low: low, High: high} }
	ranges := map[string]store.Range{
		key["WIDE"]: since(100, 106), key["WIDER"]: since(100, 120), key["NARROW"]: since(100, 102),
		key["UNKNOWN"]: {From: end.Add(time.Hour), To: now, Low: 100, High: 101}, key["YOUNG"]: since(100, 150),
	}
	v := *kraken.venue
	for _, c := range []struct {
		room time.Duration
		want []string
	}{
		{0, []string{"EDGE"}},
		{3 * v.every, []string{"EDGE", "UNKNOWN"}},
		{4*v.every + v.every/2, []string{"EDGE", "UNKNOWN", "WIDER"}},
		{5 * v.every, []string{"EDGE", "UNKNOWN", "WIDER", "WIDE"}},
		{6 * v.every, []string{"EDGE", "UNKNOWN", "WIDER", "WIDE", "WEEK"}},
		{7 * v.every, []string{"EDGE", "UNKNOWN", "WIDER", "WIDE", "WEEK", "NONE"}},
		{20 * v.every, names},
	} {
		due := v.hoursDue(places, kept, ranges, now, c.room)
		var got []string
		for _, p := range places {
			if due[p.Key()] {
				got = append(got, p.Name)
			}
		}
		slices.Sort(got)
		want := slices.Sorted(slices.Values(c.want))
		if !slices.Equal(got, want) {
			t.Errorf("with room %s, asked %v, want %v", c.room, got, want)
		}
	}
	// With nothing at risk, no room asks for none.
	if due := v.hoursDue(places[6:7], kept, ranges, now, 0); len(due) != 0 {
		t.Errorf("with no room, calm hours asked: %v", due)
	}
}

// A fall in the hours after those kept is found by the range kept since
// they end, though the ticker's own 24 hours no longer hold it: a calm
// year kept to 11:00 on 18 December, a fall of 10 % in the hour to 13:00,
// a collection at 13:32 that had no room, and the next day's ticker
// calm. Had no collection read the ticker on 18 December, the range
// would not reach back to the hours' end, and the asset is asked too.
func TestAFallBeforeTheTickersDayIsStillAsked(t *testing.T) {
	end := time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)
	h := calmHours(366)
	h.First = end.Add(-time.Duration(len(h.Values)) * time.Hour)
	first, next := time.Date(2026, 12, 18, 13, 32, 0, 0, time.UTC), time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	p := store.Place{Kind: "price", Subject: "ETH-USD", Name: "ETH"}
	kept := map[string]store.Series{hoursKey(p): h}
	r := ranged(store.Range{From: end, To: end, Low: 100, High: 100}, tick{low: 90, high: 101}, first)
	r = ranged(r, tick{low: 90, high: 90.9}, next)
	if r.From != end || r.Low != 90 || r.High != 101 {
		t.Fatalf("the range is %+v", r)
	}
	v := *kraken.venue
	if due := v.hoursDue([]store.Place{p}, kept, map[string]store.Range{p.Key(): r}, next, 0); !due[p.Key()] {
		t.Errorf("the fall is not asked for: %+v", r)
	}
	alone := ranged(store.Range{}, tick{low: 90, high: 90.9}, next)
	if due := v.hoursDue([]store.Place{p}, kept, map[string]store.Range{p.Key(): alone}, next, 0); !due[p.Key()] || !math.IsInf(rangeMost(h, alone, end, day(next)), 1) {
		t.Errorf("with no ticker read since the hours end, the asset is not asked: %+v", alone)
	}
	// Once read, the range starts again at the hours' end.
	read := h
	read.Values = append(slices.Clone(h.Values), 90)
	if got := rangeFrom(read, tick{low: 90, high: 90.9}, next); got.From != read.Day(len(read.Values)) || got.Low != 90 || got.High != 90.9 {
		t.Errorf("after a read the range is %+v", got)
	}
}
