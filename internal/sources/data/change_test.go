package data

import (
	"slices"
	"testing"

	"ethertimes/internal/store"
)

// What a tool explains is the news only where the news is of the same number of the
// same thing, over as many days and the same way. The titles are of the report of
// 29 December 2026, or close to one.
func TestAToolExplainsOnlyTheVeryChange(t *testing.T) {
	t.Parallel()
	const board = "BlackRock BUIDL: $3.25 million in the last 30 days, 4th of 16 protocols on the board. In the 30 days before: $1.28 million, 11th."
	fund := Change{Of: []string{"BlackRock BUIDL", "blackrock-buidl"}, Counts: []string{CountsFees, CountsSize}, Way: 1, Days: 30}
	chain := Change{Of: []string{"RISE", "rise"}, Counts: []string{CountsTransactions}, Way: -1, Days: 7}
	row, chart := "fees-category/RWA/BlackRock BUIDL", "protocol-fees/blackrock-buidl"
	finding := func(place, title, text string, quiet bool) store.Item {
		return store.Item{Kind: "finding", Place: place, Title: title, Text: text, Quiet: quiet}
	}
	post := func(title string) store.Item { return store.Item{Title: title} }
	for _, c := range []struct {
		of    Change
		news  store.Item
		is    bool
		other string
	}{
		{fund, finding(row, "BlackRock BUIDL enters the top 10 of fees paid on Ethereum in RWA, from 11th", board, false), true, ""},
		{fund, finding(row, "BlackRock BUIDL enters the top 10 of fees paid on Ethereum in RWA, from 11th", "BlackRock BUIDL: $3.25 million in the 30 days to 28 December 2026, 4th of 16 protocols on the board.", false), true, ""},
		{fund, finding(chart, "Weekly fees paid to BlackRock BUIDL up 154 % in 30 days", "", false), true, ""},
		{fund, finding(row, "BlackRock BUIDL down 40 % in 30 days in fees paid on Ethereum in RWA", board, true), false, OtherWay},
		{fund, finding(chart, "Weekly fees paid to BlackRock BUIDL up 21 % in a week", "", false), false, OtherDays},
		{fund, finding(chart, "Weekly fees paid to BlackRock BUIDL passes $2 million for the first time", "", false), false, ""},
		{fund, finding("fees-category/RWA/Ondo", "Ondo passes BlackRock BUIDL to lead fees paid on Ethereum in RWA", board, false), false, ""},
		{fund, finding(row, "BlackRock BUIDL's share of the top 16 in fees paid on Ethereum in RWA grows to 22 %", board, false), false, ""},
		{fund, finding("dexs-list//BlackRock BUIDL", "BlackRock BUIDL enters the top 10 of DEX volume on Ethereum", board, false), false, ""},
		{fund, post("BlackRock BUIDL's holders up 40 % in a month"), false, OtherNumber},
		{fund, post("Holders of BlackRock BUIDL up 40 % in a month"), false, OtherNumber},
		{fund, post("BlackRock BUIDL's fees up 40 % in a month"), false, ""},
		{fund, post("BlackRock's BUIDL paid its holders a record sum in December"), false, ""},
		{chain, finding("project-activity/rise", "Weekly operations on RISE down 22 % in a week", "", true), true, ""},
		{chain, finding("txcount/rise", "Weekly transactions on RISE up 22 % in a week", "", false), false, OtherWay},
		{chain, finding("daa/rise", "Daily active addresses on RISE, weekly average down 22 % in a week", "", true), false, ""},
		{chain, finding("price/RISE-USD", "RISE down 44 % in a week", "", true), false, OtherNumber},
	} {
		if is, other := c.of.Is(ChangeOf(c.news)), c.of.Other(ChangeOf(c.news)); is != c.is || other != c.other {
			t.Errorf("%q, %+v, is the change it explains: %v %q, want %v %q", c.news.Title, ChangeOf(c.news), is, other, c.is, c.other)
		}
	}
}

// The days a list is counted over are read from the text the app wrote of its row,
// so the two are held together here.
func TestTheDaysOfAListAreReadBack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		week bool
		days int
	}{{false, 30}, {true, 7}} {
		b := board{Key: "x", Name: "fees on Ethereum", Of: "protocols", Unit: USD, Flow: true, Week: c.week}
		s := standing{row: row{Name: "Acme", Month: 3e6, MonthBefore: 1e6}, now: 1, then: 5}
		rows := []row{s.row}
		it := b.item("x", inDecember(28, 0), standout{title: "Acme climbs to 1st in fees on Ethereum, from 5th", rule: RuleClimb}, s, rows, rows)
		it.Place = "fees-list//Acme"
		if got := ChangeOf(it); got.Days != c.days || got.Way != 1 || !slices.Equal(got.Of, []string{"Acme"}) {
			t.Errorf("of %q it reads %+v, want %d days", it.Text, got, c.days)
		}
	}
}
