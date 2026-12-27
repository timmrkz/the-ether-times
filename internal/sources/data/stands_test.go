package data

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/sources"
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
// history, whether it leaves the range of the month before, how big the
// number is, and how large the move, so Tim's queue gets the few
// numbers that are news, as he chose on 16 December 2026. A 2 % week on
// a series that moves that much every other week is no news.
func TestAFindingStandsByHowRareItsMoveIs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		f     Finding
		floor float64
		want  float64
	}{
		// Never moved before: the rarest, 1 in 730, 2.86, out of its
		// range, at 1.3 million, three powers of ten over the floor of
		// 1,000, 0.889, and the 30 % itself.
		{"a first move", weekUp(flat(400, 1.3e6)), 1_000, 2.846},
		// The same at its floor weighs half, and the move adds as much.
		{"a first move at its floor", weekUp(flat(400, 1.3e6)), 1.3e6, 1.732},
		// A step as large a year before: once in 386 days of weeks,
		// 7 in 386, 1.74.
		{"a move seen once a year", weekUp(stepped(flat(400, 1.3e6), 30, 59)), 1_000, 1.849},
		// Too young to say how rare: the move alone.
		{"a young series", weekUp(flat(60, 1.3e6)), 1_000, 0.3},
		// A record is the rarest by its rule, a round number or a
		// year's high 1 in 365, 2.56, at 700,000 weighing 0.856.
		// Neither adds a move.
		{"a record", Finding{Rule: RuleRecord, At: 399, Up: true, Series: flat(400, 1.3e6)}, 1_000, 2.546},
		{"a round number", Finding{Rule: RuleMilestone, At: 399, Up: true, Series: flat(400, 1.3e6)}, 1_000, 2.279},
		{"a year's low", Finding{Rule: RuleYear, At: 399, Series: flat(400, 0.7e6)}, 1_000, 2.192},
	} {
		if got := tc.f.stands(tc.floor); math.Abs(got-tc.want) > 0.001 {
			t.Errorf("%s stands %.3f, want %.3f", tc.name, got, tc.want)
		}
	}

	// The same rise, a month after the number stood at 1.5 million for
	// a week: back inside its range, so its rarity counts half.
	high := flat(400, 1.3e6)
	high.Values = slicesWith(high.Values, 365, 370, 1.5e6)
	back := weekUp(high)
	if got, first := back.stands(1_000), weekUp(flat(400, 1.3e6)).stands(1_000); got >= first/2 || got <= 0.3 {
		t.Errorf("a rise back inside last month's range stands %.3f, want over the move alone, 0.3, and under half of %.3f", got, first)
	}

	// A series that swings 30 % every other week: the same move is a
	// filler at most.
	swings := flat(400, 1.3e6)
	for i := range 399 {
		if i/7%2 == 1 {
			swings.Values[i] = 1.3e6
		}
	}
	if got := weekUp(swings).stands(1_000); got >= 0.5 {
		t.Errorf("a move the series makes every other week stands %.3f, want under 0.5, a filler at most", got)
	}

	// A step stands the same on whichever day of its week it is read.
	step := stepped(flat(400, 1e6), 394, 399)
	third, sixth := step, step
	third.Values = step.Values[:397]
	if a, b := weekUp(third).stands(1_000), weekUp(sixth).stands(1_000); math.Abs(a-b) > 1e-9 {
		t.Errorf("a step stands %.3f on its third day and %.3f on its sixth, want the same", a, b)
	}
}

// stepped is s at 1.3 million from the day from to the day to.
func stepped(s store.Series, from, to int) store.Series {
	s.Values = slicesWith(s.Values, from, to, 1.3e6)
	return s
}

// slicesWith is a copy of v at x from the index from to to.
func slicesWith(v []float64, from, to int, x float64) []float64 {
	out := append([]float64(nil), v...)
	for i := from; i <= to; i++ {
		out[i] = x
	}
	return out
}

// A new leader of a list stands out as much as a move seen once in a
// hundred weeks, a newcomer or a climb into the top ten is worth a
// line, a share of the top that moved by a few points is an ordinary
// week, and a list's largest weekly move of 2 % is nothing.
func TestAListsFindingStandsByItsRule(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(b *board)
		want   float64
	}{
		{"a new leader", func(b *board) { b.Rows[1].Month = 120e6 }, 2},
		{"a newcomer from far down", func(b *board) { b.Rows[24].Month = 95.5e6 }, 1.6},
		{"a climb of five", func(b *board) { b.Rows[8].Month = 97.5e6 }, 1.45},
	} {
		b := steady(30)
		tc.change(&b)
		got := b.Leaders("https://defillama.com", firstDay)
		if len(got) != 1 || math.Abs(got[0].item.Stands-tc.want) > 1e-9 {
			t.Errorf("%s: %d findings, want one standing %.2f: %+v", tc.name, len(got), tc.want, got)
		}
	}
	share, _ := steady(30).rule(standing{row: row{Name: "P"}, now: 3, then: 3, share: 0.20, shareThen: 0.14}, nil, top, 0, 0)
	if math.Abs(share.stands-0.8) > 1e-9 {
		t.Errorf("a share of the top moved 6 points stands %.2f, want 0.80", share.stands)
	}
	mv := steady(30).Mover("https://defillama.com", firstDay)
	if mv == nil {
		t.Fatal("a steady board has no largest week")
	}
	if got := mv.bring().item.Stands; got >= 0.5 {
		t.Errorf("a list's largest week of 2 %% stands %.3f, want under 0.5, a filler at most", got)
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

// A share of a top is told only from the bar Tim's own briefs give, and
// a week apart from the rest is still told of a row whose share is under
// it. With no bar yet a share is told from five points on. The finding
// says what it moved in and how far, so the next bar can be worked out,
// and one written before it did says the same from its words.
func TestAShareIsHeldToTheBarOfTheRequest(t *testing.T) {
	t.Parallel()
	s := standing{row: row{Name: "P"}, now: 3, then: 3, share: 0.20, shareThen: 0.14}
	apart := s
	apart.weekKnown, apart.weekChange = true, 0.9
	for _, c := range []struct {
		name string
		s    standing
		bar  float64
		rule string
	}{
		{"six points with no bar", s, 0, RuleShare},
		{"six points over the bar", s, 0.05, RuleShare},
		{"six points under the bar", s, 0.07, ""},
		{"a week far from the rest, its share under the bar", apart, 0.07, RuleApart},
	} {
		b := steady(30)
		b.Bars = store.Bars{store.MeasureShare: c.bar}
		if got, _ := b.rule(c.s, nil, top, 0, 0.1); got.rule != c.rule {
			t.Errorf("%s: told by %q, want %q", c.name, got.rule, c.rule)
		}
	}
	b := steady(30)
	o, _ := b.rule(s, nil, top, 0, 0)
	told := b.item("https://defillama.com", firstDay, o, s, b.Rows, b.Rows)
	if told.Measure != store.MeasureShare || math.Abs(told.Moved-0.06) > 1e-9 {
		t.Errorf("the finding moved %v in %q, want 0.06 in share", told.Moved, told.Measure)
	}
	old := told
	old.Measure, old.Moved = "", 0
	for _, it := range []store.Item{told, old} {
		if !(store.Bars{store.MeasureShare: 0.061}).Under(it) || (store.Bars{store.MeasureShare: 0.059}).Under(it) {
			t.Errorf("a finding of six points, measure %q, is not held to its bar", it.Measure)
		}
	}
}

// The largest week of a list or a chart is brought only when it moved as
// far as the bar asks, so a walk goes on past a small one.
func TestAWeekIsHeldToTheBarOfTheRequest(t *testing.T) {
	t.Parallel()
	b := steady(30)
	b.Rows[6].Week = b.Rows[6].WeekBefore * 0.9
	b.Bars = store.Bars{store.MeasureWeek: 0.14}
	if mv := b.Mover("https://defillama.com", firstDay); mv != nil {
		t.Errorf("a list brings a week of %v under a bar of 14 %%", mv.move)
	}
	b.Rows[6].Week = b.Rows[6].WeekBefore * 0.8
	mv := b.Mover("https://defillama.com", firstDay)
	if mv == nil {
		t.Fatal("a list does not bring a week of 20 % over a bar of 14 %")
	}
	if it := mv.bring().item; it.Measure != store.MeasureWeek || math.Abs(it.Moved-0.2) > 1e-9 {
		t.Errorf("the finding moved %v in %q, want 0.2 in week", it.Moved, it.Measure)
	}

	st, ok := find("https://www.growthepie.com")
	if !ok {
		t.Fatal("no growthepie")
	}
	up := stepped(flat(400, 1e6), 394, 399)
	points := make([]point, len(up.Values))
	for i, v := range up.Values {
		points[i] = point{At: up.Day(i), Value: 1000 * v}
	}
	now := up.Day(len(points) - 1)
	place := store.Place{Kind: "stables_mcap", Subject: "base", Name: "Base"}
	for bar, want := range map[float64]bool{0: true, 0.31: false, 0.29: true} {
		st.bars = store.Bars{store.MeasureWeek: bar}
		_, mv, err := st.chart(place, points, now, now)
		if err != nil || (mv != nil) != want {
			t.Errorf("a chart up 30 %% in a week with a bar of %v brings a move: %v, want %v, %v", bar, mv != nil, want, err)
		}
	}
}

// The bars of a request reach what a walk brings, a share of a list and
// the week of a chart alike: a bar under the move lets it through, and
// one over it keeps it out.
func TestTheBarsOfARequestReachTheWalk(t *testing.T) {
	a := serve(t)
	a.instead = feesOfDataADayEarlier(t)
	for _, c := range []struct {
		site  site
		place store.Place
		bars  store.Bars
		want  []string
	}{
		{llama, store.Place{Kind: "dexs-kinds"}, store.Bars{store.MeasureShare: 0.06}, []string{
			"AMM's share of DEX volume on Ethereum shrinks to 9 %",
			"Prop AMM's share of DEX volume on Ethereum grows to 16 %"}},
		{llama, store.Place{Kind: "dexs-kinds"}, store.Bars{store.MeasureShare: 0.065}, []string{
			"AMM's share of DEX volume on Ethereum shrinks to 9 %"}},
		{llama, store.Place{Kind: "dexs-kinds"}, store.Bars{store.MeasureShare: 0.07}, nil},
		{growthepie, store.Place{Kind: "da_fees_paid", Subject: "da_eigenda", Name: "EigenDA"}, store.Bars{store.MeasureWeek: 1.6}, []string{
			"Weekly fees paid for data on EigenDA up 167 % in a week"}},
		{growthepie, store.Place{Kind: "da_fees_paid", Subject: "da_eigenda", Name: "EigenDA"}, store.Bars{store.MeasureWeek: 1.7}, nil},
	} {
		// A map with no place of the core is read again from the site's
		// index, see coreLost, so it holds one, whose findings are left
		// out below.
		core := map[string]store.Place{
			llama.Address:      {Kind: "protocol-fees", Subject: "aave-v3", Name: "Aave V3", Core: true},
			growthepie.Address: {Kind: "txcount", Subject: "base", Name: "Base", Core: true},
		}[c.site.Address]
		res, err := a.reader(1).Read(context.Background(), sources.Request{
			Source: store.Source{Kind: store.KindData, Address: c.site.Address}, Since: since, Briefs: 30, Bars: c.bars,
			Map: &store.Map{Mapped: 30, Version: c.site.version, Places: []store.Place{c.place, core}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range res.Items {
			if strings.HasPrefix(it.Place, c.place.Key()) {
				got = append(got, it.Title)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("with the bars %v the walk of %s brings %q, want %q", c.bars, c.place.Kind, got, c.want)
		}
	}
}

// A finding of less going on is quiet, wherever it is found, but for a
// number of which less is no worse news than more.
func TestAFindingOfLessGoingOnIsQuiet(t *testing.T) {
	t.Parallel()
	if !validatorqueue.kinds["exit-queue"].either || !ultrasound.kinds["supply"].either || validatorqueue.kinds["entry-queue"].either {
		t.Error("fewer who wait to leave staking and less ETH are no worse news, and fewer who wait to stake are")
	}
	low := func(up, either bool) store.Item {
		s := made([]float64{3, 2, 1})
		return Finding{Rule: RuleRecord, Day: s.Day(2), At: 2, Up: up, Series: s}.Item(series{Name: "The number", Either: either})
	}
	hour := func(change float64) store.Item {
		return hourMove{at: firstDay, hours: 24, change: change, before: 1, after: 1 + change}.item(series{Name: "ETH", Unit: Price}, "Coinbase", store.Series{})
	}
	row := func(way string) store.Item {
		named := standing{}
		named.row.Name = "Base"
		b := board{Key: "fees", Name: "fees", Unit: USD}
		return b.item("https://defillama.com", firstDay, standout{rule: RuleApart, way: way}, named, nil, nil)
	}
	for name, tc := range map[string]struct {
		it   store.Item
		want bool
	}{
		"a high":                      {low(true, false), false},
		"a low":                       {low(false, false), true},
		"a low that is no worse news": {low(false, true), false},
		"a price up":                  {hour(0.1), false},
		"a price down":                {hour(-0.1), true},
		"a row up":                    {row(wayUp), false},
		"a row down":                  {row(wayDown), true},
		"a share that shrinks":        {row(wayShrinks), true},
		"a new leader":                {row(""), false},
	} {
		if tc.it.Quiet != tc.want {
			t.Errorf("%s is quiet: %v, want %v", name, tc.it.Quiet, tc.want)
		}
	}
}
