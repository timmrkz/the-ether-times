package data

import (
	"math"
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
	// An hour later only the hour since is asked, and nothing more.
	asked = nil
	if h, err = coinbase.venue.growHours(fetch, k, "ETH-USD", h, now.Add(time.Hour)); err != nil || len(asked) != 1 || !strings.Contains(asked[0], "start=2026-12-19T13:00:00Z&end=2026-12-19T13:59:59Z") || len(h.Values) != 4 || h.Values[3] != 12 {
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
