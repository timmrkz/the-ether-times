package data

import (
	"math"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// flat is a count of 1 million a day for n days, then last.
func flat(n int, last float64) store.Series {
	v := make([]float64, n)
	for i := range v {
		v[i] = 1e6
	}
	v[n-1] = last
	return store.Series{Unit: Count, First: firstDay, Values: v}
}

// weekUp is the week's move to the last day of s, as the walk brings it.
func weekUp(s store.Series) Finding {
	i := len(s.Values) - 1
	return Finding{Rule: RuleWeek, At: i, Up: true, Change: s.Values[i]/s.Values[i-7] - 1, Days: 7, Series: s}
}

// How strongly a number stands out is how rare its move is in its own
// history, whether it leaves the range of the month before, and how big
// the number is, so Tim's queue gets the few numbers that are news, as
// he chose on 16 December 2026. A move as large as Aztec's +125 %, on a
// series that moves that much every few days, is no news.
func TestAFindingStandsByHowRareItsMoveIs(t *testing.T) {
	// A count of a million that never moved rises 30 % in a week: the
	// rarest move there is, 1 in 730 days, 2.86, out of its range, at
	// 1.3 million, three powers of ten over the floor of 1,000, 0.89.
	never := weekUp(flat(400, 1.3e6))
	if got := never.stands(1_000); math.Abs(got-2.546) > 0.001 {
		t.Errorf("a first move of a series that never moved stands %.3f, want 2.546", got)
	}

	// The same rise, a month after the number stood at 1.5 million for
	// a week: two weeks of moves as large, 12 of 392 days, and back
	// inside its range, so less than half.
	back := flat(400, 1.3e6)
	for i := 365; i <= 370; i++ {
		back.Values[i] = 1.5e6
	}
	if got := weekUp(back).stands(1_000); got >= never.stands(1_000)/2 || got <= 0 {
		t.Errorf("a rise back inside last month's range stands %.3f, want above 0 and under half of %.3f", got, never.stands(1_000))
	}

	// A series that swings 30 % every other week: the same move is
	// ordinary.
	swings := flat(400, 1.3e6)
	for i := 0; i < 399; i++ {
		if i/7%2 == 1 {
			swings.Values[i] = 1.3e6
		}
	}
	if got := weekUp(swings).stands(1_000); got >= 0.5 {
		t.Errorf("a move the series makes every other week stands %.3f, want under 0.5, a filler at most", got)
	}

	// At its floor a number weighs half: 2.86 halved.
	if got := never.stands(1.3e6); math.Abs(got-1.432) > 0.001 {
		t.Errorf("a number at its floor stands %.3f, want 1.432", got)
	}

	// A series too young to know its own moves says nothing.
	if got := weekUp(flat(60, 1.3e6)).stands(1_000); got != 0 {
		t.Errorf("a series of 60 days stands %.3f, want 0", got)
	}
}

// A new leader of a list stands out as much as a move seen once in a
// hundred days, a newcomer to the top ten less.
func TestALeaderStandsByItsRule(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(b *board)
		want   float64
	}{
		{"a new leader", func(b *board) { b.Rows[1].Month = 120e6 }, 2},
		{"a climb of five", func(b *board) { b.Rows[8].Month = 97.5e6 }, 1.5},
	} {
		b := steady(30)
		tc.change(&b)
		got := b.Leaders("https://defillama.com", firstDay)
		if len(got) != 1 || math.Abs(got[0].item.Stands-tc.want) > 1e-9 {
			t.Errorf("%s: %d findings, want one standing %.1f: %+v", tc.name, len(got), tc.want, got)
		}
	}
}

// Every site names a section of the brief its findings go in, one the
// brief has, since no model chooses one for them.
func TestEverySiteNamesASectionOfTheBrief(t *testing.T) {
	for _, st := range sites {
		if stories.SectionName(st.Section) == "" {
			t.Errorf("%s names section %q, which the brief has not", st.Name, st.Section)
		}
	}
}

// How long a finding takes to stand, on the longest history a move is
// held against.
func BenchmarkStands(b *testing.B) {
	f := weekUp(flat(moveBack+30, 1.3e6))
	for b.Loop() {
		f.stands(1_000)
	}
}
