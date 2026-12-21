package research

import (
	"slices"
	"testing"
)

// What a story is about is read from its headline, whatever way that is
// written, and a story whose headline names nothing has no subject.
func TestAStoryIsAboutTheNamesOfItsHeadline(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		headline, text string
		finding        bool
		want           []string
	}{
		{headline: "57.76%: Kleros to put half its work into AI from 2027",
			text: "The vote of the Kleros cooperative passed.", want: []string{"Kleros"}},
		// Names side by side are one name, and general ones none alone.
		{headline: "Ethereum Foundation Warning Spurs $118M Tornado Cash Outflow",
			text: "A warning sent users of Tornado Cash running. The Ethereum Foundation spoke of a flaw.",
			want: []string{"Tornado Cash", "Tornado", "Cash"}},
		// The first word is a name unless the items write it small.
		{headline: "Panoptic V2 hacked: $404,500 lost on Ethereum",
			text: "Lost to a flaw in its accounting.", finding: true, want: []string{"Panoptic V2", "Panoptic"}},
		{headline: "Suspected flaw found in the vaults of Morpho",
			text: "A suspected flaw in Morpho was found.", want: []string{"Morpho"}},
		{headline: "X Layer enters the top 10 of value secured by layer 2s",
			text: "The value secured by X Layer passed that of Ink.", finding: true, want: []string{"X Layer"}},
		// A small letter first, and capitals inside.
		{headline: "bopAMM up 289 % in a week", text: "Volume of bopAMM rose.", finding: true, want: []string{"bopAMM"}},
		{headline: "Sky\u2019s vault lost $2.66B", text: "The vault of Sky lost deposits.", want: []string{"Sky"}},
		// News of a thing with no name is about what it opens with.
		{headline: "Tokenized money market funds cross $3 billion in SEC-tracked data",
			text: "The tokenized money market funds grew. Such money market funds file with the SEC.",
			want: []string{"SEC", "money market", "market funds"}},
		// What a dashboard counts is counted of every chain.
		{headline: "Weekly transactions on Ink up 30 % in a week",
			text: "The weekly transactions on Ink rose. No other weekly transactions did.", finding: true, want: []string{"Ink"}},
		{headline: "UK stablecoin rules cap issuance", text: "The stablecoin rules of the UK are out.", want: nil},
		{headline: "", text: "", want: nil},
	} {
		if got := subjectOf(c.headline, c.text, c.finding); !slices.Equal(got.names, c.want) || got.none() != (c.want == nil) {
			t.Errorf("%q is about %q, want %q", c.headline, got.names, c.want)
		}
	}
}

// Two of the names the items write often make a text the story's, the
// coin of a story whose headline names only who spoke of it. One does
// not.
func TestTwoNamesTheItemsWriteOftenAreTheStorysToo(t *testing.T) {
	t.Parallel()
	s := subjectOf("Depeg was no reserve failure, OCC chief tells senators",
		"The OCC spoke. The peg of USD1 broke. Reserves of USD1 are held by BitGo. Holders of USD1 asked BitGo. It said BitGo is whole.", false)
	for text, want := range map[string]bool{
		"USD1 fell to $0.94 while BitGo held its reserves.": true,
		"BitGo opens in Dubai.":                             false,
		"The OCC grants a charter.":                         true,
	} {
		if got := s.in(text); got != want {
			t.Errorf("%q names the story: %v, want %v", text, got, want)
		}
	}
}
