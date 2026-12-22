package data

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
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
	it := m.item(series{Address: "https://www.coinbase.com/price/new", Name: "NEW", Page: "https://www.coinbase.com/price/new", Unit: Price}, "Coinbase", store.Series{})
	if it.Title != "NEW down 31 % in an hour" || strings.Contains(it.Text, "days before") || it.Series != nil {
		t.Errorf("the young fall's item %+v", it)
	}
}

// coinbaseHoursOf is Coinbase's answer of hourly candles of a product
// listed at listed, every hour from the address's start to its end, both
// ends counted, newest first, the close 100 at an even hour and 101 at
// an odd one.
func coinbaseHoursOf(t *testing.T, address string, listed time.Time) []byte {
	t.Helper()
	at := func(key string) time.Time {
		_, v, ok := strings.Cut(address, key+"=")
		if !ok {
			t.Fatalf("no %s in %s", key, address)
		}
		v, _, _ = strings.Cut(v, "&")
		x, err := time.Parse(time.RFC3339, v)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	var rows []string
	for h := at("end").Truncate(time.Hour); !h.Before(at("start")) && !h.Before(listed); h = h.Add(-time.Hour) {
		rows = append(rows, fmt.Sprintf("[%d,1,1,1,%d,1]", h.Unix(), 100+h.Hour()%2))
	}
	return []byte("[" + strings.Join(rows, ",") + "]")
}

// Coinbase's year of hours is read a little at each collection, the
// newest first, as the user asked on 19 December 2026: with no call planned
// nothing is asked, the first call brings the newest 300 hours, each
// call after the 300 before the first kept, and once the year is read,
// or the product was listed later, the hours are whole. The hours since
// the last kept are asked whatever the plan, so the day's close is
// never short.
func TestCoinbasesHoursAreReadBackALittleAtATime(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	listed := open.Add(-1000 * time.Hour)
	var asked []string
	fetch := func(address string) ([]byte, error) {
		asked = append(asked, address)
		return coinbaseHoursOf(t, address, listed), nil
	}
	k := coinbase.kinds["price"]
	v := *coinbase.venue
	h, err := v.growHours(fetch, k, "ETH-USD", store.Series{}, now, 0)
	if err != nil || len(asked) != 0 || len(h.Values) != 0 {
		t.Fatalf("with no call planned, asked %v for %+v, %v", asked, h, err)
	}
	if h, err = v.growHours(fetch, k, "ETH-USD", store.Series{}, now, 1); err != nil || len(asked) != 1 || !strings.Contains(asked[0], "start=2026-12-07T01:00:00Z&end=2026-12-19T12:59:59Z") {
		t.Fatalf("the first call asked %v, %v", asked, err)
	}
	if h.Whole || !h.First.Equal(open.Add(-300*time.Hour)) || len(h.Values) != 300 || h.Values[299] != float64(100+open.Add(-time.Hour).Hour()%2) {
		t.Errorf("after one call, hours from %s, %d of them, whole %v", h.First, len(h.Values), h.Whole)
	}
	asked = nil
	if h, err = v.growHours(fetch, k, "ETH-USD", h, now, 2); err != nil || len(asked) != 2 || !strings.Contains(asked[0], "start=2026-11-24T13:00:00Z&end=2026-12-07T00:59:59Z") || h.Whole || len(h.Values) != 900 {
		t.Errorf("two calls back asked %v, gave %d hours from %s, %v", asked, len(h.Values), h.First, err)
	}
	asked = nil
	if h, err = v.growHours(fetch, k, "ETH-USD", h, now, v.hoursCalls()); err != nil || len(asked) != 2 || !h.Whole || !h.First.Equal(listed) || len(h.Values) != 1000 {
		t.Errorf("back to the listing asked %d times, gave %d hours from %s, whole %v, %v", len(asked), len(h.Values), h.First, h.Whole, err)
	}
	// An hour later only the hour since is asked, and nothing more.
	asked = nil
	if h, err = v.growHours(fetch, k, "ETH-USD", h, now.Add(time.Hour), 0); err != nil || len(asked) != 1 || !strings.Contains(asked[0], "start=2026-12-19T13:00:00Z&end=2026-12-19T13:59:59Z") || len(h.Values) != 1001 {
		t.Errorf("an hour later asked %v for %d hours, %v", asked, len(h.Values), err)
	}
	// A product listed long ago is whole once a year and a day is read.
	asked = nil
	old := func(address string) ([]byte, error) {
		asked = append(asked, address)
		return coinbaseHoursOf(t, address, open.AddDate(-3, 0, 0)), nil
	}
	if h, _ = v.growHours(old, k, "ETH-USD", store.Series{}, now, 100); !h.Whole || len(h.Values) != hoursKept || len(asked) != v.hoursCalls() {
		t.Errorf("a year read in %d calls gave %d hours, whole %v", len(asked), len(h.Values), h.Whole)
	}
	// A year on, the old hours are left out, and days kept by mistake or
	// hours dated after now are read again as none.
	if h, _ = v.growHours(fetch, k, "ETH-USD", h, now.AddDate(1, 0, 2), 0); len(h.Values) != 0 {
		t.Errorf("a year on, %d hours kept from %s", len(h.Values), h.First)
	}
	for _, kept := range []store.Series{
		{Unit: Price, First: open.AddDate(0, 0, -5), Values: []float64{1, 2, 3}},
		{Unit: Price, First: open.Add(time.Hour), Step: time.Hour, Values: []float64{1, 2, 3}},
	} {
		asked = nil
		if h, err := v.growHours(fetch, k, "ETH-USD", kept, now, 1); err != nil || len(asked) != 1 || !h.First.Equal(open.Add(-300*time.Hour)) {
			t.Errorf("kept %+v: asked %d times, hours from %s, %v", kept, len(asked), h.First, err)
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
		if got := hoursFrom(c.h, since, since.AddDate(0, 0, -5)); !got.Equal(c.want) {
			t.Errorf("%s: from %s, want %s", c.name, got, c.want)
		}
	}
	// Never from before what is still news, whenever the hours ended.
	fresh := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	if got := hoursFrom(h, since, fresh); !got.Equal(fresh) {
		t.Errorf("with news fresh from %s, the hours are looked at from %s", fresh, got)
	}
}

// After days without a Collect an exchange tells no hour move too old
// for the brief, which would take the place of a newer one: ETH fell on
// 5 December 2026, the hours kept end the evening before, and the next
// Collect is on the 10th, whose news begins on the 6th.
func TestAnHourMoveTooOldForTheBriefIsNotTold(t *testing.T) {
	t.Parallel()
	a := serve(t)
	fell := time.Date(2026, 12, 5, 0, 30, 0, 0, time.UTC)
	first, _, _ := readCoinbase(t, a, fell, nil)
	now := time.Date(2026, 12, 10, 13, 32, 0, 0, time.UTC)
	read := func(fresh time.Time) []store.Item {
		t.Helper()
		r := a.reader(1)
		r.Now = func() time.Time { return now }
		res, err := r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: coinbase.Address},
			Since: fell, Fresh: fresh, Map: first.Map, Briefs: 3, Room: sources.NewRoom(plenty, r.Now)})
		if err != nil {
			t.Fatal(err)
		}
		return res.Items
	}
	fresh := store.FreshFrom(now)
	tooOld := func(it store.Item) bool { return it.At.Before(fresh) }
	if items := read(time.Time{}); !slices.ContainsFunc(items, tooOld) {
		t.Fatalf("nothing of before %s is there to be told, so its going proves nothing: %+v", fresh, items)
	}
	if items := read(fresh); slices.ContainsFunc(items, tooOld) {
		t.Errorf("news is fresh from %s, and told is %+v", fresh, items)
	}
}

// A call for hours that fails gives the hours read before it, unbroken
// to the newest, still partial, and the next read goes on back from
// their first.
func TestHoursReadBeforeAFailureAreKept(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	calls := 0
	fetch := func(address string) ([]byte, error) {
		calls++
		if calls == 2 {
			return nil, errors.New("down")
		}
		return coinbaseHoursOf(t, address, time.Time{}), nil
	}
	k := coinbase.kinds["price"]
	h, err := coinbase.venue.growHours(fetch, k, "ETH-USD", store.Series{}, now, 3)
	if err == nil || calls != 2 || len(h.Values) != 300 || h.Whole || !h.First.Equal(open.Add(-300*time.Hour)) {
		t.Fatalf("after a failure, %d calls gave %d hours from %s, %v", calls, len(h.Values), h.First, err)
	}
	var asked []string
	_, _ = coinbase.venue.growHours(func(address string) ([]byte, error) {
		asked = append(asked, address)
		return coinbaseHoursOf(t, address, time.Time{}), nil
	}, k, "ETH-USD", h, now, 1)
	if len(asked) != 1 || !strings.Contains(asked[0], "start=2026-11-24T13:00:00Z") {
		t.Errorf("the next read asked %v", asked)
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
	h, err := kraken.venue.growHours(fetch, k, "ETH-USD", store.Series{}, now, 1)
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
	h, err = kraken.venue.growHours(fetch, k, "ETH-USD", kept, now, 1)
	if err != nil || len(asked) != 1 || !strings.HasSuffix(asked[0], "&since="+strconv.FormatInt(open.Add(-10*time.Hour).Unix()-1, 10)) {
		t.Fatalf("asked %v, %v", asked, err)
	}
	if !h.First.Equal(kept.First) || len(h.Values) != 50 || h.Values[39] != 50 || h.Values[40] != 101 {
		t.Errorf("hours from %s, %d of them: %v", h.First, len(h.Values), h.Values[38:])
	}
	// Hours kept that end before Kraken's newest are left.
	kept.First = open.Add(-800 * time.Hour)
	if h, _ = kraken.venue.growHours(fetch, k, "ETH-USD", kept, now, 1); !h.First.Equal(newest) || len(h.Values) != 720 || slices.Contains(h.Values, 50) {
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
		due := dueHours(v, places, kept, ranges, now, c.room)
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
	if due := dueHours(v, places[6:7], kept, ranges, now, 0); len(due) != 0 {
		t.Errorf("with no room, calm hours asked: %v", due)
	}
}

// Kraken gives an hour for 30 days, so with no room at all, 90 days of
// collections lose none of any asset's hours, one a day or three, a week
// away in the middle of them, and no collection asks for more than a
// few at once. Read a call a collection, 33 of 61 assets lost some at two
// collections a day. The third of the assets that always could hold news
// never leaves the calm ones to run out.
func TestNoHourIsLostWithNoRoom(t *testing.T) {
	t.Parallel()
	const assets = 61
	v := *kraken.venue
	for _, c := range []struct {
		aDay int
		news bool
		most int
	}{
		{1, false, 7}, {3, false, 7}, {1, true, 10}, {3, true, 10},
	} {
		now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
		var places []store.Place
		kept, ranges := map[string]store.Series{}, map[string]store.Range{}
		for i := range assets {
			p := store.Place{Kind: "price", Subject: fmt.Sprintf("A%d-USD", i), Name: fmt.Sprintf("A%d", i)}
			places = append(places, p)
			h := calmHours(40)
			if c.news && i%3 == 0 {
				h = calmHours(100)
			}
			h.First = now.Add(-time.Duration(len(h.Values)) * time.Hour)
			kept[hoursKey(p)] = h
		}
		most, calls := 0, 0
		for n := range 90 * c.aDay {
			now = now.Add(24 / time.Duration(c.aDay) * time.Hour)
			if d := n / c.aDay; d >= 40 && d < 46 {
				continue
			}
			today := day(now)
			for i, p := range places {
				kept[p.Key()] = store.Series{Unit: Price, First: today.AddDate(0, 0, -400), Values: slices.Repeat([]float64{100}, 400), Whole: true}
				h := kept[hoursKey(p)]
				end := h.Day(len(h.Values))
				if now.Sub(end) > time.Duration(v.most)*time.Hour {
					t.Fatalf("%+v, %s: %s lost its hours after %s", c, now, p.Name, end)
				}
				// A range that does not reach back to the hours' end could
				// hold anything.
				if !c.news || i%3 != 0 {
					ranges[p.Key()] = store.Range{From: end, To: now, Low: 100, High: 101}
				}
			}
			read := func(plan map[string]fill) int {
				for _, p := range places {
					if h := kept[hoursKey(p)]; plan[p.Key()].hours > 0 {
						h.First = now.Add(-time.Duration(len(h.Values)) * time.Hour)
						kept[hoursKey(p)] = h
					}
				}
				return len(plan)
			}
			asked := read(v.keep(places, kept, ranges, now))
			asked += read(v.plan(places, kept, ranges, now, v.room(places, kept, today, 0, asked), true, nil))
			most, calls = max(most, asked), calls+asked
		}
		t.Logf("%+v: %.1f calls each, %d at most", c, float64(calls)/float64(84*c.aDay), most)
		if most > c.most {
			t.Errorf("%+v: one collection asked %d assets at once", c, most)
		}
	}
}

// dueHours is the places whose hours the plan of v asks for, each
// place's daily closes kept whole to yesterday, so only the hours are
// planned.
func dueHours(v venue, places []store.Place, kept map[string]store.Series, ranges map[string]store.Range, now time.Time, room time.Duration) map[string]bool {
	kept = maps.Clone(kept)
	today := day(now)
	for _, p := range places {
		kept[p.Key()] = store.Series{Unit: Price, First: today.AddDate(0, 0, -400), Values: slices.Repeat([]float64{100}, 400), Whole: true}
	}
	due := map[string]bool{}
	for key, f := range v.plan(places, kept, ranges, now, v.room(places, kept, today, room, 0), true, nil) {
		if f.days > 0 {
			panic("days planned for " + key)
		}
		if f.hours > 0 {
			due[key] = true
		}
	}
	return due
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
	if due := dueHours(v, []store.Place{p}, kept, map[string]store.Range{p.Key(): r}, next, 0); !due[p.Key()] {
		t.Errorf("the fall is not asked for: %+v", r)
	}
	alone := ranged(store.Range{}, tick{low: 90, high: 90.9}, next)
	if due := dueHours(v, []store.Place{p}, kept, map[string]store.Range{p.Key(): alone}, next, 0); !due[p.Key()] || !math.IsInf(rangeMost(h, alone, end, day(next)), 1) {
		t.Errorf("with no ticker read since the hours end, the asset is not asked: %+v", alone)
	}
	// Once read, the range starts again at the hours' end.
	read := h
	read.Values = append(slices.Clone(h.Values), 90)
	if got := rangeFrom(read, tick{low: 90, high: 90.9}, next); got.From != read.Day(len(read.Values)) || got.Low != 90 || got.High != 90.9 {
		t.Errorf("after a read the range is %+v", got)
	}
}

// Kraken's hours that would lose an hour if not asked now come before
// an asset's first days, and those before hours none kept: with one call
// the hours at risk, with two the days too, and with three the new
// asset's hours.
func TestHoursAtRiskComeBeforeHistory(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 32, 0, 0, time.UTC)
	open := now.Truncate(time.Hour)
	edge, fresh := store.Place{Kind: "price", Subject: "EDGE-USD", Name: "EDGE"}, store.Place{Kind: "price", Subject: "NEW-USD", Name: "NEW"}
	h := calmHours(30)
	h.First = open.Add(-700*time.Hour - time.Duration(len(h.Values))*time.Hour)
	kept := map[string]store.Series{
		edge.Key():     {Unit: Price, First: day(now).AddDate(0, 0, -400), Values: slices.Repeat([]float64{100}, 400)},
		hoursKey(edge): h,
	}
	v := *kraken.venue
	for calls, want := range []map[string]fill{
		{edge.Key(): {hours: 1}},
		{edge.Key(): {hours: 1}},
		{edge.Key(): {hours: 1}, fresh.Key(): {days: 1}},
		{edge.Key(): {hours: 1}, fresh.Key(): {days: 1, hours: 1}},
	} {
		if got := v.plan([]store.Place{edge, fresh}, kept, nil, now, calls, true, nil); !maps.Equal(got, want) {
			t.Errorf("with %d calls, planned %v, want %v", calls, got, want)
		}
	}
	if got := v.plan([]store.Place{edge, fresh}, kept, nil, now, 0, false, nil); len(got) != 0 {
		t.Errorf("a later round with no calls left planned %v", got)
	}
}
