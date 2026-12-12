package data

import (
	"fmt"
	"strings"
	"testing"
)

// steady is a board of n protocols with fees over 30 days of 100, 99, ...
// million, the same a month and a week before, so nothing stands out.
func steady(n int) board {
	b := board{Key: "fees", Name: "fees paid on Ethereum", Of: "protocols", Unit: USD, Flow: true}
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
		{"a new leader", func(b *board) { b.Rows[1].Month = 120e6 }, "P02 passes P01 to lead fees paid on Ethereum"},
		{"a newcomer from far down", func(b *board) { b.Rows[24].Month = 95.5e6 }, "P25 enters the top 10 of fees paid on Ethereum, from 25th"},
		{"a climb", func(b *board) { b.Rows[8].Month = 97.5e6 }, "P09 climbs to 4th in fees paid on Ethereum, from 9th"},
		{"a week apart", func(b *board) { b.Rows[14].Week = b.Rows[14].WeekBefore * 2 }, "P15 up 100 % in a week in fees paid on Ethereum"},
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
}
