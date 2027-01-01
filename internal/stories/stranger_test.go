package stories

import (
	"testing"
	"time"

	"ethertimes/internal/store"
)

// The two whales of 25 December 2026, issue 653: the email told the sale of
// the one and the swaps of the other as one investor's.
const (
	swapped = "UPDATE: This mysterious whale has swapped a total of 4,408 $BTC (208M now) for 142,358 $ETH ($218M now) since Nov 24."
	rebuys  = "$30M USDT Buys 18,367 ETH as ICO-Era Whale Reverses Six-Week-Old Sale"
)

// Two that tell of somebody unnamed are one story only when they share an
// amount or an address, however near their meaning is, the same news or a
// theme.
func TestTwoStrangersAreOneStoryOnlyByWhatTheyMoved(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, a, b string
		one        bool
	}{
		{"two whales", swapped, rebuys, false},
		{"one move, told as coins and as money", "Dormant whale moves 100,000 ETH after six years", "Whale moves $152 million. The wallet sent 100,000 ETH to 20 others.", true},
		{"an amount said shorter", "Whale buys 142,358 ETH", "Trader buys 142,000 ETH", true},
		{"amounts that are only close", "Whale wakes up with $157.68M", "Whale swaps $161M", false},
		{"one address", "Wallet 0x61AB12 withdrew $8.03M", "Wallet 0x61ab…77 sold 9,999 ETH", true},
		{"two traders", "Trader long on 6,000 ZEC ($4.55M)", "Smart trader made $2.56M on ZEC", false},
		{"two wallets", "A dormant Bitcoin wallet moved 3,901 BTC", "Another wallet withdrew $80 million", false},
		{"two whales under a line that names nobody", "JUST IN:\n" + swapped, "WHALE ALERT\n🐋\n" + rebuys, false},
		{"small numbers they share by chance", "Whale buys 5,000 ETH in 48 hours", "Whale sells 9,000 BTC after 48 hours", false},
		{"a link's number", "Whale buys 5,000 ETH https://t.co/7000", "Whale sells 7,000 BTC", false},
		{"a trade in the lines under it", "WHALE UNSTAKES $8.84M\nIt sent 60,000 HYPE to Binance.", "WHALE SELLS ANOTHER 60,000 HYPE", true},
		// The price of it: a whale still at it is told of with new amounts.
		{"one whale three days later", swapped, "This mysterious whale keeps swapping $BTC for $ETH! Over the past month, the whale has swapped a total of 3,914 $BTC ($177M now) for 127,232 $ETH ($186M now).", false},
		// Who has a name is told apart by it, and grouped as ever.
		{"one has a name", rebuys, "Ondo sells 5,000 ETH", true},
		{"a company's wallet", "Trump Media Wallet Sends 500 BTC to Bybit", "Trump Media moves $23.5M of Bitcoin to a new wallet", true},
		{"a wallet that is a product", "Hardware wallet maker sells 50,000 units", rebuys, true},
		{"who watches whales", "Whale Alert tracks 11,898 ETH of a theft", rebuys, true},
		{"a named post that speaks of whales later", "BITPANDA RESTAKES $16.09M\nA whale did too.", rebuys, true},
		{"no amount", "Whale wakes up", rebuys, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, b := post("a", c.a, day), post("b", c.b, day.Add(time.Minute))
			for how, near := range map[string]float32{"the same news": sameNews, "a theme": meaningTie} {
				br := &store.Brief{Items: []store.Item{a, b}}
				Apply(br, Plan(br, nil, func(int, int) float32 { return near }).Joinings)
				if one := len(br.Stories) == 1; one != c.one {
					t.Errorf("%s in meaning, one story: %v, want %v", how, one, c.one)
				}
			}
			if got := sameNewsAs([]store.Item{b}, []store.Item{a}, map[string][]float32{"a": {1, 0}, "b": {1, 0}}); got != c.one {
				t.Errorf("one tells the news of the other: %v, want %v", got, c.one)
			}
		})
	}
}

// Nothing between two whales brings them together: a post like both joins the
// first, and the second stays a story of its own, at the next Collect and
// where the first story is one from before too.
func TestNoThirdItemJoinsTwoStrangers(t *testing.T) {
	t.Parallel()
	a, both, b := post("a", swapped, day), post("both", "Whales are back in ETH", day.Add(time.Minute)), post("b", rebuys, day.Add(2*time.Minute))
	for how, near := range map[string]float32{"the same news": sameNews, "a theme": meaningTie} {
		for name, br := range map[string]*store.Brief{
			"new":         {Items: []store.Item{a, both, b}},
			"from before": {Items: []store.Item{a, both, b}, Stories: []store.Story{{ID: "s", Items: []string{"a", "both"}}}},
		} {
			for run := range 2 {
				g := Plan(br, nil, func(int, int) float32 { return near })
				if run == 1 && len(g.Joinings)+len(g.Joins) > 0 {
					t.Errorf("%s, %s: grouped again %+v", how, name, g)
				}
				Apply(br, g.Joinings)
			}
			if len(br.Stories) != 2 || len(br.Stories[0].Items) != 2 || len(br.Stories[1].Items) != 1 || br.Stories[1].Items[0] != "b" {
				t.Errorf("%s, %s: stories %+v, want a with both, and b alone", how, name, br.Stories)
			}
		}
	}
}

// A whale's next post is still marked as told before: a mark joins nothing, so
// it goes by the words, and one still at it has new amounts each time.
func TestAWhalesNextPostIsToldAgain(t *testing.T) {
	t.Parallel()
	a, b := post("a", "This mysterious whale keeps swapping $BTC for $ETH, a total of 3,914 $BTC", day), post("b", swapped, day.Add(72*time.Hour))
	before := []earlier{{by: store.Again{Brief: "b", Story: "s"}, items: []store.Item{a}}}
	if got := retold(&store.Brief{Items: []store.Item{b}}, before, map[string][]float32{"a": {1, 0}, "b": {1, 0}}, nil).by["b"]; len(got) != 1 {
		t.Errorf("told again by %v, want the story before", got)
	}
}

// A reply that is like the one whale's post and answers the other's, a line
// with an address, does not chain them.
func TestAReplyJoinsNoTwoStrangers(t *testing.T) {
	t.Parallel()
	a, reply, b := post("a", swapped, day), post("reply", "Address below", day.Add(2*time.Minute)), post("b", rebuys, day.Add(time.Minute))
	b.URL, reply.Links = "https://x.example/whale/status/2", []string{"https://x.example/whale/status/2"}
	br := &store.Brief{Items: []store.Item{a, reply, b}}
	Apply(br, Plan(br, nil, func(i, j int) float32 { return sameNews }).Joinings)
	if len(br.Stories) != 2 {
		t.Errorf("stories %+v, want two", br.Stories)
	}
}

// A link to the other proves they are one, whatever their amounts are.
func TestALinkTiesTwoStrangers(t *testing.T) {
	t.Parallel()
	a, b := post("a", swapped, day), post("b", rebuys, day.Add(time.Minute))
	a.URL, b.Links = "https://x.example/whale/status/1", []string{"https://x.example/whale/status/1"}
	br := &store.Brief{Items: []store.Item{a, b}}
	if planned(br, nil); len(br.Stories) != 1 {
		t.Errorf("stories %+v, want one", br.Stories)
	}
}
