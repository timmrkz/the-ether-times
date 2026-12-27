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
// amount or an address, however near their meaning is: the same news, a
// theme, or the news of a brief before.
func TestTwoStrangersAreOneStoryOnlyByWhatTheyMoved(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, a, b string
		one        bool
	}{
		{"two whales", swapped, rebuys, false},
		{"the whale a week before, still swapping", swapped, "This mysterious whale keeps going! Over the past month, the whale swapped 3,914 $BTC, $218M of it by now.", true},
		{"one move, told as coins and as money", "Dormant whale moves 100,000 ETH after six years", "Whale moves $152 million. The wallet sent 100,000 ETH to 20 others.", true},
		{"an amount a little rounded", "Whale buys 142,358 ETH", "Trader buys 142,000 ETH", true},
		{"one address", "Wallet 0x61AB12 withdrew $8.03M", "Wallet 0x61ab…77 sold 9,999 ETH", true},
		{"two traders", "Trader long on 6,000 ZEC ($4.55M)", "Smart trader made $2.56M on ZEC", false},
		// Who has a name is told apart by it, and grouped as ever.
		{"one has a name", rebuys, "Ondo sells 5,000 ETH", true},
		{"a wallet that is a product", "Hardware wallet maker sells 50,000 units", rebuys, true},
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
			points := map[string][]float32{"a": {1, 0}, "b": {1, 0}}
			if got := sameNewsAs([]store.Item{b}, []store.Item{a}, points); got != c.one {
				t.Errorf("the news of the brief before again: %v, want %v", got, c.one)
			}
			before := []earlier{{by: store.Again{Brief: "b", Story: "s"}, items: []store.Item{a}}}
			if got := len(retold(&store.Brief{Items: []store.Item{b}}, before, points).by["b"]) == 1; got != c.one {
				t.Errorf("marked as told before: %v, want %v", got, c.one)
			}
		})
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
