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
		{it: store.Item{Title: "Pool drained in 14 minutes", Text: "The attacker emptied a pool on Robinhood Chain and its liquidity."}, hack: true, on: []string{"Robinhood Chain"}},
		{it: store.Item{Title: "Attacker drains a bridge", Text: "The attacker minted on ethereum. The bridge reopened."}, hack: true, on: []string{"ethereum"}},
		// A chain only mentioned is not where it happened.
		{it: store.Item{Title: "Attacker drains a bridge", Text: "The bridge has a contract. BNB Chain lost $570M in October 2022."}, hack: true},
		{it: store.Item{Title: "The TAC Bridge may have been exploited", Text: "Estimated losses are open."}, hack: true},
		// The headline tells of a hack and of what was hit, the text of neither.
		{it: store.Item{Title: "$1.6M Lost as Audited DeFi Protocols Panoptic and EVAA Hit Exploits", Text: "Attackers took $404,500 from Panoptic on Ethereum. EVAA is back."}, hack: true, on: []string{"Ethereum"}},
		// None of these is a place: a foundation, a price, a base case.
		{it: store.Item{Title: "NiftyConnect exploit drains NFTs", Text: "The Ethereum Foundation warned holders. The contract is old. In the base case the price of Ethereum holds."}, hack: true},
		{it: store.Item{Title: "Hackers break into Etherscan's servers", Text: "The attackers exploited a flaw in Windows and stole keys."}},
		{it: store.Item{Title: "Aave raises a cap", Text: "The vote on the pool passed. The vault, the bridge and the contract stay, unlike after the exploit of March."}},
		{it: store.Item{Title: "Ethereum Whale Liquidated Again on Aave", Text: "Liquidators took 27,900 ETH through a contract. The pool has a bridge, a vault and a flash loan, and lost nothing to the exploit of April."}},
		{it: store.Item{Title: "Ledger patches OS flaw that could expose private keys", Text: "The flaw sits in the generator. Ledger Vault is safe. Attackers of two protocols signed on Bitcoin."}},
		{it: store.Item{Title: "$6.3 Billion Binance Commitment Covers Assets From Oct. 29 Incident", Text: "Withdrawals resumed. In 2022 an attacker drained a bridge of BNB Chain."}},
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
	const named, every = "The sources say this hack happened on: Ethereum.", "Every draft says on which chain it happened"
	if got := ask(s, items); !strings.Contains(got, named) || !strings.Contains(got, every) {
		t.Errorf("the drafting names no chain:\n%s", got)
	}
	if got := BackedAsk(s, []store.Draft{{Headline: "h", Blurb: "b"}}, items, nil, "", nil).User; !strings.Contains(got, named) {
		t.Errorf("the fact check cannot back the chain:\n%s", got)
	}
	s, items = oneItem(store.Item{Title: "Black Check exploit", Text: blackCheck})
	if got := ask(s, items); strings.Contains(got, every) || !strings.Contains(got, "where none says it, name none") {
		t.Errorf("the drafting of a hack on no known chain:\n%s", got)
	}
	s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The contract on Ethereum has no administrator.", Page: "https://a.example"}}}
	if got := ask(s, items); strings.Contains(got, every) {
		t.Errorf("a chain a fact only mentions is asked for:\n%s", got)
	}
	for _, q := range []store.Question{{ID: 1, Text: HackQuestion, State: store.QuestionOpen, Answer: []int{1}}, {ID: 1, Text: "Who runs it?", State: store.QuestionAnswered, Answer: []int{1}}} {
		s.Research.Questions = []store.Question{q}
		if got := FoundOn(s.Research); len(got) != 0 {
			t.Errorf("%+v found the hack on %q, want on none", q, got)
		}
	}
	s.Research.Questions = []store.Question{{ID: 1, Text: HackQuestion, State: store.QuestionAnswered, Answer: []int{1}}}
	if got := ask(s, items); !strings.Contains(got, every) || !strings.Contains(got, named) {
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
			if len(asks) != c.asks || r.Nowhere != c.nowhere || !strings.Contains(asks[1], "The sources say Base.") {
				t.Errorf("%d asks, %d drafts on no chain, the second ask %q", len(asks), r.Nowhere, asks[1:])
			}
		})
	}
}

// An item that recalls another hack, joined to a story that is none,
// makes it no hack. Of a hack it does not say the chain.
func TestAHackIsReadFromTheItemThatHeadsTheStory(t *testing.T) {
	t.Parallel()
	recalls := store.Item{ID: "b", Title: "Exploit drains a vault on Base", Text: "The attacker drained the contract, the pool and the bridge."}
	for _, c := range []struct {
		head store.Item
		hack bool
	}{
		{store.Item{ID: "a", Title: "Ethereum Whale Liquidated Again on Aave", Text: "Liquidators took 27,900 ETH."}, false},
		{store.Item{ID: "a", Title: "Exploit drains Black Check", Text: "The contract and its pool."}, true},
	} {
		s := store.Story{Items: []string{"a", "b"}, Headline: c.head.Title}
		items := map[string]store.Item{"a": c.head, "b": recalls}
		if Hack(s, items) != c.hack || len(HackedOn(s, items)) != 0 {
			t.Errorf("%q: a hack %v on %q, want %v on none", c.head.Title, Hack(s, items), HackedOn(s, items), c.hack)
		}
	}
	// DefiLlama's list says the chain of its own hack, not of another.
	listed := store.Item{ID: "b", Kind: "event", Title: "Panoptic V2 hacked: $404,500 lost on Ethereum"}
	for title, want := range map[string]int{"Exploit drains the pools of Panoptic": 1, "Exploit drains the pools of EVAA": 0} {
		s := store.Story{Items: []string{"a", "b"}}
		items := map[string]store.Item{"a": {ID: "a", Title: title, Text: "The contract too."}, "b": listed}
		if got := HackedOn(s, items); len(got) != want {
			t.Errorf("%q happened on %q, want %d chains", title, got, want)
		}
	}
}

// A draft may call the chain by another of its names.
func TestAHacksChainIsKnownByAnyOfItsNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		blurb, on string
		want      bool
	}{
		{"It happened on BNB Chain.", "BSC", true},
		{"It happened on Arbitrum.", "Arbitrum One", true},
		{"It happened on Optimism.", "OP Mainnet", true},
		{"It happened on Ethereum.", "ethereum", true},
		{"It happened in a database.", "Base", false},
		{"The base of the pool moved.", "Base", false},
		{"It happened on Solana.", "Ethereum", false},
	} {
		if got := saysWhere(store.Draft{Blurb: c.blurb}, []string{c.on}); got != c.want {
			t.Errorf("%q says %s: %v, want %v", c.blurb, c.on, got, c.want)
		}
	}
}

// The app may take in a hack once anything names a chain, an item that
// does not head it or what research found.
func TestAHackIsChainlessWhenNothingNamesAChain(t *testing.T) {
	t.Parallel()
	head := store.Item{ID: "a", Title: "Exploit drains Black Check", Text: "The contract and its pool."}
	s := store.Story{Items: []string{"a", "b"}}
	items := map[string]store.Item{"a": head, "b": {ID: "b", Text: "Black Check paused."}}
	if !chainlessHack(s, items) {
		t.Error("a hack nothing names a chain of has one")
	}
	items["b"] = store.Item{ID: "b", Text: "Black Check lives on Base."}
	if chainlessHack(s, items) {
		t.Error("its second item names a chain")
	}
	items["b"] = store.Item{ID: "b"}
	s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "Black Check lives on Base.", Page: "https://a.example"}}}
	if chainlessHack(s, items) {
		t.Error("research found a chain")
	}
}

// Items are anyone's words: none stops the reading of a hack, and what
// it happened on stands in them.
func FuzzHack(f *testing.F) {
	f.Add("Suspected Black Check exploit", blackCheck, "")
	f.Add("Skate hacked on Skate", "", "event")
	f.Add(" hacked on ", " on  and ", "event")
	f.Fuzz(func(t *testing.T, title, text, kind string) {
		s, items := oneItem(store.Item{Title: title, Text: text, Kind: kind})
		Hack(s, items)
		chainlessHack(s, items)
		for _, c := range HackedOn(s, items) {
			if !strings.Contains(title+"\n"+text, c) {
				t.Errorf("happened on %q, which %q and %q do not say", c, title, text)
			}
			saysWhere(store.Draft{Headline: title, Blurb: text}, []string{c})
		}
	})
}
