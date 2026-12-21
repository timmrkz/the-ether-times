package stories

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// blackCheck is a hack whose words name no chain, as its item told it on
// 20 December 2026.
const blackCheck = "A single deposit into the Black Check contract can return four times the BLKCHK tokens its NFTs justify, says Quit, who flagged the suspected exploit. " +
	"Do not hold BLKCHK or provide liquidity, Quit said. Those who deposit NFTs into the contract mint too much. The attacker sold it into a pool on Uniswap for 2.41 ETH. " +
	"In a conventional exploit a team would pause the contract. This one has no administrator."

func oneItem(it store.Item) (store.Story, map[string]store.Item) {
	it.ID = "a"
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, map[string]store.Item{"a": it}
}

// A hack is told from its title or from what its text keeps saying, and
// so are the chains it names. A break-in at a company is none, nor is
// news that only mentions one.
func TestAHackIsToldFromItsItemsAndSoIsItsChain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		it   store.Item
		hack bool
		on   []string
	}{
		{it: store.Item{Title: "Suspected Black Check Flaw Mints Up to 4x BLKCHK Per Deposit", Text: blackCheck}, hack: true},
		{it: store.Item{Kind: "event", Title: "TokenWorks hacked: $12,000 lost on Ethereum and Base"}, hack: true, on: []string{"Ethereum", "Base"}},
		// A chain so small the app knows no name of it.
		{it: store.Item{Kind: "event", Title: "Skate AMM hacked on Skate"}, hack: true, on: []string{"Skate"}},
		{it: store.Item{Title: "Pool drained in 14 minutes", Text: "A pool on Robinhood Chain lost its liquidity."}, hack: true, on: []string{"Robinhood Chain"}},
		{it: store.Item{Title: "Attacker drains a bridge", Text: "The bridge mints on ethereum. The Solana bridge was not hit, nor the contract."}, hack: true, on: []string{"ethereum", "Solana"}},
		// None of these is a place: a foundation, a price, a base case.
		{it: store.Item{Title: "NiftyConnect exploit drains NFTs", Text: "The Ethereum Foundation warned holders. The contract is old. In the base case the price of Ethereum holds."}, hack: true},
		{it: store.Item{Title: "Hackers break into Etherscan's servers", Text: "The attackers exploited a flaw in Windows and stole keys."}},
		{it: store.Item{Title: "Aave raises a cap", Text: "The vote on the pool passed. The vault, the bridge and the contract stay, unlike after the exploit of March."}},
		{it: store.Item{Title: "Hacked pools down 26 % on Ink", Text: "The pools and vaults of hacked chains.", Kind: "finding"}},
	} {
		s, items := oneItem(c.it)
		if got := Hack(s, items); got != c.hack {
			t.Errorf("%q is a hack: %v, want %v", c.it.Title, got, c.hack)
		}
		if got := HackedOn(s, items); c.hack && !slices.Equal(got, c.on) {
			t.Errorf("%q happened on %q, want %q", c.it.Title, got, c.on)
		}
	}
}

// What a hack's drafts are written from names its chains, also when
// research kept no fact that does, and its drafting asks every draft to
// say where it happened. With no chain named it asks for no guess.
func TestADraftingOfAHackAsksForItsChain(t *testing.T) {
	t.Parallel()
	ask := func(s store.Story, items map[string]store.Item) string {
		return DraftAsk(s, "", "", "", Angles[:1], 40, time.Time{}, items, nil, "", nil).User
	}
	s, items := oneItem(store.Item{Kind: "event", Title: "TokenWorks hacked on Ethereum"})
	s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The attacker took 12 NFTs.", Page: "https://a.example"}}}
	const named, every = "The chains the items of this hack name: Ethereum.", "Every draft says on which chain it happened"
	if got := ask(s, items); !strings.Contains(got, named) || !strings.Contains(got, every) {
		t.Errorf("the drafting names no chain:\n%s", got)
	}
	if got := BackedAsk(s, []store.Draft{{Headline: "h", Blurb: "b"}}, items, nil, "", nil).User; !strings.Contains(got, named) {
		t.Errorf("the fact check cannot back the chain:\n%s", got)
	}
	s, items = oneItem(store.Item{Title: "Black Check exploit", Text: blackCheck})
	if got := ask(s, items); strings.Contains(got, every) || !strings.Contains(got, "no source says on which chain it happened") {
		t.Errorf("the drafting of a hack on no known chain:\n%s", got)
	}
	s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The contract on Ethereum has no administrator.", Page: "https://a.example"}}}
	if got := ask(s, items); !strings.Contains(got, every) {
		t.Errorf("research found the chain and the drafting does not ask for it:\n%s", got)
	}
	s, items = oneItem(store.Item{Title: "Aave raises a cap", Text: "The vote on Ethereum passed."})
	if got := ask(s, items); strings.Contains(got, "chain it happened") {
		t.Errorf("news that is no hack is asked for a chain:\n%s", got)
	}
}

// A draft of a hack that does not say where it happened is asked for
// again, with the chains to say, and stands in only for a place nothing
// else fills.
func TestADraftOfAHackSaysItsChain(t *testing.T) {
	t.Parallel()
	bare := `{"angle":"change","headline":"TokenWorks loses its NFTs","blurb":"` + told(aBlurb, "bare") + ` in a database"}`
	for _, c := range []struct {
		name, again   string
		want          string
		asks, nowhere int
	}{
		{"named on the second ask", `{"angle":"change","headline":"TokenWorks hacked on Base","blurb":"` + told(aBlurb, "own") + `"}`, "TokenWorks hacked on Base", 2, 1},
		{"never named", bare, "TokenWorks loses its NFTs", draftAsks, draftAsks},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asks []string
			e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
				asks = append(asks, a.User)
				if len(asks) == 1 {
					return `{"drafts":[` + bare + `]}`, nil
				}
				return `{"drafts":[` + c.again + `]}`, nil
			}}
			r := &Result{}
			drafts, err := e.round(context.Background(), settings{words: 40}, 1, r, nil, func([]Angle) Ask { return Ask{chains: []string{"Base"}} })
			if err != nil || len(drafts) != 1 || drafts[0].Headline != c.want {
				t.Fatalf("drafts %+v, %v, want %q", drafts, err, c.want)
			}
			if len(asks) != c.asks || r.Nowhere != c.nowhere || !strings.Contains(asks[1], "The sources name Base.") {
				t.Errorf("%d asks, %d drafts on no chain, the second ask %q", len(asks), r.Nowhere, asks[1:])
			}
		})
	}
}
