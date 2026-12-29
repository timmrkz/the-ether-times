package data

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// steady is a board of n protocols with fees over 30 days of 100, 99, ...
// million, the same a month and a week before, so nothing stands out.
func steady(n int) board {
	b := board{Key: "fees", Name: "fees on Ethereum", Of: "protocols", Unit: USD, Flow: true}
	for i := range n {
		v := float64(100-i) * 1e6
		b.Rows = append(b.Rows, row{Name: fmt.Sprintf("P%02d", i+1), Month: v, MonthBefore: v, Week: v / 4, WeekBefore: v / 4 * (1 + float64(i%5-2)/100)})
	}
	return b
}

// Each rule of a list's leaders says what it is made for and nothing on
// a steady board: a new leader, a newcomer to the top ten from outside
// it, a climb of three places, a share of the top that moved, and a week
// far apart from the rest. A row or a week too small to be news is read
// by none of them, and a step from 11th to 10th is no newcomer.
func TestTheLeadersRulesFindWhatMovedAndNothingElse(t *testing.T) {
	titles := func(b board) string {
		var out []string
		for _, f := range b.Leaders("https://defillama.com", firstDay) {
			out = append(out, f.item.Title)
			if f.about == "" || f.item.Kind != "finding" {
				t.Errorf("finding %+v about %q", f.item, f.about)
			}
		}
		return strings.Join(out, " | ")
	}
	if got := titles(steady(30)); got != "" {
		t.Errorf("a steady board gave %s", got)
	}
	for _, tc := range []struct {
		name   string
		change func(b *board)
		want   string
	}{
		{"a new leader", func(b *board) { b.Rows[1].Month = 120e6 }, "P02 passes P01 to lead fees on Ethereum"},
		{"a newcomer from far down", func(b *board) { b.Rows[24].Month = 95.5e6 }, "P25 enters the top 10 of fees on Ethereum, from 25th"},
		{"a climb", func(b *board) { b.Rows[8].Month = 97.5e6 }, "P09 climbs to 4th in fees on Ethereum, from 9th"},
		{"a week apart", func(b *board) { b.Rows[14].Week = b.Rows[14].WeekBefore * 2 }, "P15 up 100 % in a week in fees on Ethereum"},
	} {
		b := steady(30)
		tc.change(&b)
		if got := titles(b); !strings.Contains(got, tc.want) {
			t.Errorf("%s gave %q, want %q", tc.name, got, tc.want)
		}
	}
	// 11th to 10th is no newcomer, a climb of two no climb.
	b := steady(30)
	b.Rows[10].Month = 90.5e6
	if got := titles(b); got != "" {
		t.Errorf("11th to 10th gave %s", got)
	}
	// Too small to be news: a board of protocols that earned thousands,
	// and a week from $1,000 to $40,000.
	small := steady(30)
	for i := range small.Rows {
		small.Rows[i].Month /= 1000
		small.Rows[i].MonthBefore /= 1000
	}
	small.Rows[1].Month = 120e3
	if got := titles(small); got != "" {
		t.Errorf("a board of small numbers gave %s", got)
	}
	tiny := steady(30)
	tiny.Rows[14].WeekBefore, tiny.Rows[14].Week = 1000, 40_000
	if got := titles(tiny); got != "" {
		t.Errorf("a week of small numbers gave %s", got)
	}
	// A week of $300,000 that was $100,000 is a big rise of next to nothing
	// on a board of $641 million, and one of $700,000 is worth a line.
	for week, want := range map[float64]string{300e3: "", 700e3: "P15 up 200 % in a week"} {
		b := steady(30)
		b.Rows[14].WeekBefore, b.Rows[14].Week = week/3, week
		if got := titles(b); (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("a week of %.0f gave %q, want %q", week, got, want)
		}
		if mv := b.Mover("https://defillama.com", firstDay); mv.move > 1 != (want != "") {
			t.Errorf("a week of %.0f is brought as a move of %.2f", week, mv.move)
		}
	}
}

// A finding about one row of a list links to that row's own page on the
// site, the layer 2 a story is about rather than ETHBEAT's front page,
// and a row the site has no page for links to the list.
func TestAFindingLinksToThePageOfWhatItIsAbout(t *testing.T) {
	b := steady(30)
	b.Page = "https://defillama.com/fees/chain/ethereum"
	b.RowPage = llamaProtocolPage
	b.Rows[12].Slug = "fermi swap"
	b.Rows[12].Month, b.Rows[12].MonthBefore = 300e6, 40e6
	got := map[string]string{}
	for _, f := range b.Leaders("https://defillama.com", firstDay) {
		got[f.about] = f.item.URL
	}
	if got["P13"] != "https://defillama.com/protocol/fermi%20swap" {
		t.Errorf("the finding about P13 links to %q, of %v", got["P13"], got)
	}
	b.Rows[12].Slug = ""
	for _, f := range b.Leaders("https://defillama.com", firstDay) {
		if f.about == "P13" && f.item.URL != b.Page {
			t.Errorf("a row with no page links to %q, not the list", f.item.URL)
		}
	}
	if p := ethbeatProjectPage("arbitrum"); p != "https://ethbeat.org/scaling/projects/arbitrum" {
		t.Errorf("ETHBEAT's page of Arbitrum is %q", p)
	}
}

// A list's mover is the leader whose last week moved most, up or down,
// though nothing on the list stands out. A week under 1 % is no move, and
// a list that compares with a week before moves over its whole span.
func TestAListsMoverIsTheLeaderThatMovedMostInAWeek(t *testing.T) {
	b := steady(30)
	b.Rows[6].Week = b.Rows[6].WeekBefore * 0.9
	mv := b.Mover("https://defillama.com", firstDay)
	if mv == nil {
		t.Fatal("no mover")
	}
	if f := mv.bring(); f.about != "P07" || f.item.Title != "P07 down 10 % in a week in fees on Ethereum" || math.Abs(mv.move-0.1) > 1e-9 {
		t.Errorf("the mover is %q about %q, a move of %v", f.item.Title, f.about, mv.move)
	}
	if len(b.Leaders("https://defillama.com", firstDay)) != 0 {
		t.Errorf("a 10 %% week among moves of 2 %% stands out")
	}
	still := steady(30)
	for i := range still.Rows {
		still.Rows[i].WeekBefore = still.Rows[i].Week * 1.005
	}
	if mv := still.Mover("https://defillama.com", firstDay); mv != nil {
		t.Errorf("a list moving half a percent gave %q", mv.bring().item.Title)
	}
	week := board{Key: "l2", Name: "layer 2s by value secured", Of: "layer 2s", Unit: USD, Week: true}
	for i := range 12 {
		v := float64(100-i) * 1e8
		week.Rows = append(week.Rows, row{Name: fmt.Sprintf("L%02d", i+1), Month: v, MonthBefore: v})
	}
	week.Rows[3].Month *= 1.06
	if mv := week.Mover("https://ethbeat.org", firstDay); mv == nil || mv.bring().item.Title != "L04 up 6 % in a week in layer 2s by value secured" {
		t.Errorf("the mover of a week's list is %+v", mv)
	}
}

// A finding tells one span, so every draft of it tells the same way. On
// 18 December 2026 a list ranked by 30 days told Lending's fees up 58 %
// over them and down 64 % over the last week, and one draft said they
// fell and another that they grew. A rule of the 30 days tells the 30
// days and nothing of the week, a rule of the week tells the week and
// nothing of the 30 days, on a list of levels too, and a jump its week
// and the 30 days that hold it. None states a number the app worked
// out, the usual week or the others' median week, since no page shows
// them, but the share, which says so.
func TestAFindingTellsOneSpanSoEveryDraftTellsTheSameWay(t *testing.T) {
	day := firstDay
	fees := func(aave float64) board {
		return board{Key: "fees", Name: "fees on Ethereum", Of: "protocols", Unit: USD, Flow: true, Rows: []row{
			{Name: "Aave V3", Month: aave, MonthBefore: 70.2e6, Week: 18.6e6, WeekBefore: 51.7e6},
			{Name: "Lido", Month: 90e6, MonthBefore: 80e6, Week: 20e6, WeekBefore: 21e6},
			{Name: "Uniswap", Month: 40e6, MonthBefore: 38e6, Week: 9e6, WeekBefore: 9.2e6},
			{Name: "Sky", Month: 30e6, MonthBefore: 31e6, Week: 7e6, WeekBefore: 7.1e6},
			{Name: "Ondo", Month: 20e6, MonthBefore: 21e6, Week: 5e6, WeekBefore: 5.05e6},
		}}
	}
	stables := board{Key: "stables", Name: "stablecoins on Ethereum", Of: "stablecoins", Unit: USD, Rows: []row{
		{Name: "USDT", Month: 100e9, MonthBefore: 90e9, Week: 100e9, WeekBefore: 104e9},
		{Name: "USDC", Month: 50e9, MonthBefore: 50e9, Week: 50e9, WeekBefore: 50e9},
	}}
	options := board{Key: "options", Name: "options", Of: "venues", Unit: USD, Flow: true, Jump: 10e6, Rows: []row{
		{Name: "Derive", Month: 3e9, MonthBefore: 3e9, Week: 7e8, WeekBefore: 7e8},
		{Name: "Up", Month: 12e6 + 23e6/7*2, MonthBefore: 8e6, Week: 12e6, WeekBefore: 2e6},
	}}
	only := func(t *testing.T, fs []found) store.Item {
		t.Helper()
		if len(fs) != 1 {
			t.Fatalf("%d findings, want 1: %+v", len(fs), fs)
		}
		return fs[0].item
	}
	for _, tc := range []struct {
		name, title, text string
		got               func(t *testing.T) store.Item
	}{
		{"a new leader of 30 days whose week fell", "Aave V3 passes Lido to lead fees on Ethereum",
			"Aave V3: $111 million in the 30 days to 30 July 2015, 1st of 5 protocols on the board. Aave V3 in the 30 days before: $70.2 million, 2nd. The top 5 in the 30 days to 30 July 2015: Aave V3 $111 million, Lido $90 million, Uniswap $40 million, Sky $30 million, Ondo $20 million. The top 5 in the 30 days before: Lido $80 million, Aave V3 $70.2 million, Uniswap $38 million, Sky $31 million, Ondo $21 million.",
			func(t *testing.T) store.Item { return only(t, fees(111e6).Leaders("https://defillama.com", day)) }},
		{"a week apart from the rest whose 30 days grew", "Aave V3 down 64 % in a week in fees on Ethereum, far from the rest of the top 5",
			"Aave V3: $18.6 million in the 7 days to 30 July 2015, $51.7 million in the 7 days before, -64 %. The top 5 in the 7 days to 30 July 2015: Lido $20 million, Aave V3 $18.6 million, Uniswap $9 million, Sky $7 million, Ondo $5 million.",
			func(t *testing.T) store.Item { return only(t, fees(80e6).Leaders("https://defillama.com", day)) }},
		{"the week a walk brings, of a level that grew in a month", "USDT down 4 % in a week in stablecoins on Ethereum",
			"USDT: $100 billion on 30 July 2015, $104 billion a week before, -4 %. The top 5 on 30 July 2015: USDT $100 billion, USDC $50 billion.",
			func(t *testing.T) store.Item {
				if fs := stables.Leaders("https://defillama.com", day); len(fs) != 0 {
					t.Errorf("the stablecoins told %+v", fs)
				}
				mv := stables.Mover("https://defillama.com", day)
				if mv == nil {
					t.Fatal("no mover")
				}
				return mv.bring().item
			}},
		{"a share that grew, the one that tells a share", "USDT's share of stablecoins on Ethereum grows to 60 %",
			"USDT: $60 billion on 30 July 2015, 1st of 6 stablecoins on the board. USDT a month before: $50 billion, 1st. The top 5 on 30 July 2015: USDT $60 billion, USDC $24 billion, DAI $7 billion, USDe $5 billion, FRAX $3 billion. The top 5 a month before: USDT $50 billion, USDC $34 billion, DAI $7 billion, USDe $5 billion, FRAX $3 billion. Its $60 billion is 60 % of what all 6 have together, worked out by the app.",
			func(t *testing.T) store.Item {
				b := stables
				b.Rows = []row{{Name: "USDT", Month: 60e9, MonthBefore: 50e9}, {Name: "USDC", Month: 24e9, MonthBefore: 34e9}}
				for i, name := range []string{"DAI", "USDe", "FRAX", "GHO"} {
					v := float64(7-2*i) * 1e9
					b.Rows = append(b.Rows, row{Name: name, Month: v, MonthBefore: v})
				}
				for _, f := range b.Leaders("https://defillama.com", day) {
					if f.about == "USDT" {
						return f.item
					}
				}
				t.Fatal("nothing is told of USDT")
				return store.Item{}
			}},
		{"a jump", "Up jumps to $12 million in a week in options",
			"Up: $12 million in the 7 days to 30 July 2015, $18.6 million in the 30 days to 30 July 2015. The top 5 in the 7 days to 30 July 2015: Derive $700 million, Up $12 million.",
			func(t *testing.T) store.Item { return only(t, options.Leaders("https://defillama.com", day)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it := tc.got(t)
			if it.Title != tc.title {
				t.Errorf("title %q, want %q", it.Title, tc.title)
			}
			if it.Text != tc.text {
				t.Errorf("text\n%q\nwant\n%q", it.Text, tc.text)
			}
			keptApart(t, it)
		})
	}
}

// keptApart fails when a number of the finding it is not one its text writes, or
// stands with no owner, no day or no word for what is counted.
func keptApart(t *testing.T, it store.Item) {
	t.Helper()
	if len(it.Numbers) == 0 {
		t.Fatalf("%q keeps no number apart", it.Text)
	}
	for _, n := range it.Numbers {
		if n.Of == "" || n.What == "" || n.To.IsZero() || len(store.NumbersIn(it.Text, []store.Number{n})) != 1 {
			t.Errorf("%+v is kept of %q", n, it.Text)
		}
	}
}

// A list's finding keeps whose each of its numbers is and of which days: the
// month before of BlackRock BUIDL was told as Invesco USTB's, and 30 days' fees
// as one day's, report of 29 December 2026.
func TestAListsNumbersKeepWhoseTheyAreAndOfWhichDays(t *testing.T) {
	t.Parallel()
	// DefiLlama's sums end the day before they are read.
	last := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	fees := board{Key: "fees", Name: "fees on Ethereum", Of: "protocols", Unit: USD, Flow: true, Lag: llamaLag, Rows: []row{
		{Name: "Fund", Month: 40e6, MonthBefore: 20e6}, {Name: "Bank", Month: 30e6, MonthBefore: 35e6}}}
	got := fees.Leaders("https://defillama.com", last.AddDate(0, 0, 1))
	if len(got) != 1 {
		t.Fatalf("%d findings, want the new leader", len(got))
	}
	want := []store.Number{
		{Of: "Fund", What: "fees on Ethereum", Much: "$40 million", To: last, Days: 30},
		{Of: "Fund", What: "fees on Ethereum", Much: "$20 million", To: last.AddDate(0, 0, -30), Days: 30},
		{Of: "Bank", What: "fees on Ethereum", Much: "$30 million", To: last, Days: 30},
		{Of: "Bank", What: "fees on Ethereum", Much: "$35 million", To: last.AddDate(0, 0, -30), Days: 30},
	}
	it := got[0].item
	for _, n := range want {
		if !slices.Contains(it.Numbers, n) {
			t.Errorf("%+v is not kept, only %+v", n, it.Numbers)
		}
	}
	if !strings.HasPrefix(it.Text, "Fund: $40 million in the 30 days to 28 December 2026,") {
		t.Errorf("the finding says %q, want the last day of its sum", it.Text)
	}
	if it.Numbers[0] != want[0] {
		t.Errorf("the first is %+v, want the one the finding is about", it.Numbers[0])
	}
}

// A list of a few rows has no top to enter, so what is new on it is no news.
func TestAShortListHasNoTopToEnter(t *testing.T) {
	t.Parallel()
	rows := []row{{Name: "CoWSwap", Month: 3.1e6, MonthBefore: 3.08e6}, {Name: "OKX Swap", Month: 1.47e6}}
	told := func() int {
		return len(board{Key: "fees", Name: "fees", Of: "protocols", Unit: USD, Flow: true, Rows: rows}.Leaders("https://defillama.com", firstDay))
	}
	if n := told(); n != 0 {
		t.Errorf("a list of two told %d findings, want none", n)
	}
	for _, name := range []string{"A", "B", "C", "D"} {
		rows = append(rows, row{Name: name, Month: 4e6, MonthBefore: 4e6})
	}
	if n := told(); n != 1 {
		t.Errorf("a list of six told %d findings, want the new one", n)
	}
}
