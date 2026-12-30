package data

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// breakdownClient asks the recorded APIs.
func breakdownClient(a *apis) *http.Client {
	c := sources.Client()
	c.Transport = to{a.Server}
	return c
}

// askedOn is when the tests ask what is behind a finding.
var askedOn = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

// lastPage is the last page of a breakdown, DefiLlama's, and whether it
// has one.
func lastPage(pages []store.Linked) (store.Linked, bool) {
	if len(pages) == 0 {
		return store.Linked{}, false
	}
	return pages[len(pages)-1], true
}

// A finding of a chain is read with the apps of the chain that took the
// most fees and trades of the week, each with the week before, as
// DefiLlama said of Fraxtal on 20 December 2026: research for the story
// of Fraxtal's transactions read pages of other chains for why, report
// of 19 December 2026.
func TestAChainsFindingIsReadWithTheAppsBehindIt(t *testing.T) {
	t.Parallel()
	a := serve(t)
	it := store.Item{Kind: "finding", Place: "txcount/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count"}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of Fraxtal")
	}
	if page.URL != "https://defillama.com/chain/Fraxtal" || !strings.Contains(page.Title, "Fraxtal") {
		t.Errorf("the breakdown links %s titled %q, want Fraxtal's page on DefiLlama", page.URL, page.Title)
	}
	keptApart(t, page.Text, page.Numbers)
	for _, want := range []string{
		"Fees on Fraxtal in the 7 days to 19 December 2026: $6,550, $2,393 the week before, +174 %.",
		"1. Frax Swap (Dexs, part of Frax Finance), $4,145, $1,723 the week before, +141 %.",
		"2. Curve DEX (Dexs, part of Curve Finance), $1,690, $260 the week before, +550 %.",
		"Trading volume of the DEXs on Fraxtal in the 7 days to 19 December 2026: $18.1 million, $1.86 million the week before, +877 %.",
	} {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
	if n := strings.Count(page.Text, ". 6. "); n != 0 {
		t.Errorf("the breakdown names more than %d apps:\n%s", breakdownApps, page.Text)
	}
}

// DefiLlama is asked for a chain by its own name for it, whatever the
// dashboard the finding is from calls it: research of World Chain's rise
// of 27 % asked for "worldchain", which DefiLlama answers 500 for, and
// read nothing of its apps, report of 22 December 2026.
func TestDefiLlamaIsAskedForAChainByItsOwnName(t *testing.T) {
	t.Parallel()
	const growthepie, ethbeat = "https://www.growthepie.com/fundamentals/transaction-count", "https://ethbeat.org/scaling/projects/x"
	for _, c := range []struct{ place, url, want string }{
		{"txcount/worldchain", growthepie, "world%20chain"},
		{"project-tvs/worldchain", ethbeat, "world%20chain"},
		{"txcount/polygon_pos", growthepie, "polygon"},
		{"project-activity/polygon-pos", ethbeat, "polygon"},
		{"txcount/zksync_era", growthepie, "zksync%20era"},
		{"project-activity/zksync2", ethbeat, "zksync%20era"},
		{"project-tvs/nova", ethbeat, "arbitrum%20nova"},
		{"project-tvs/roninnetwork", ethbeat, "ronin"},
		{"project-tvs/xlayer", ethbeat, "x%20layer"},
		{"project-activity/lighter", ethbeat, "zklighter"},
		{"project-tvs/bobanetwork", ethbeat, "boba"},
		{"project-tvs/cronoszkevm", ethbeat, "cronos%20zkevm"},
		{"project-tvs/derivev3", ethbeat, "derive%20v3"},
		{"project-tvs/immutablezkevm", ethbeat, "immutable%20zkevm"},
		{"project-tvs/orderly", ethbeat, "orderly%20network"},
		{"project-tvs/ink", ethbeat, "ink"},
	} {
		t.Run(c.place, func(t *testing.T) {
			t.Parallel()
			a := serve(t)
			breakdownOf(context.Background(), breakdownClient(a), store.Item{Kind: "finding", Place: c.place, URL: c.url}, askedOn)
			for _, want := range []string{fmt.Sprintf(llamaChainFees, c.want), fmt.Sprintf(llamaChainDexs, c.want)} {
				if !slices.Contains(a.asked, want) {
					t.Errorf("DefiLlama was not asked for %s, but %q", want, a.asked)
				}
			}
		})
	}
}

// A finding of a protocol is read with what the protocol is, as
// DefiLlama says: its description, its category, whose it is and where
// it runs, so a draft explains it from a source, not from what the
// model knows.
func TestAProtocolsFindingIsReadWithWhatItIs(t *testing.T) {
	t.Parallel()
	a := serve(t)
	it := store.Item{Kind: "finding", Place: "protocol-fees/compound-v3", URL: "https://defillama.com/protocol/compound-v3"}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of Compound V3")
	}
	want := "Compound V3: Compound is an algorithmic, autonomous interest rate protocol built for developers, to unlock a universe of open financial applications. " +
		"DefiLlama counts it as Lending. It is part of Compound Finance. It runs on Polygon, Scroll, Mantle, OP Mainnet, Base and 5 chains more."
	if page.Text != want || page.URL != "https://defillama.com/protocol/compound-v3" {
		t.Errorf("the breakdown is %s: %q, want %q", page.URL, page.Text, want)
	}
	// Its account on X comes with it, for Tags to suggest.
	if !slices.Equal(page.Profiles, []string{"https://x.com/Compound_xyz"}) {
		t.Errorf("the breakdown's profiles are %q, want Compound's account on X", page.Profiles)
	}
}

// A finding DefiLlama knows nothing of, a chain it answers 500 for, a
// kind it has no breakdown of, or no finding at all has no breakdown,
// and asks nothing it cannot use.
func TestAFindingDefiLlamaDoesNotKnowHasNoBreakdown(t *testing.T) {
	t.Parallel()
	a := serve(t)
	a.broken = map[string]int{
		fmt.Sprintf(llamaChainFees, "aztecnetworkv6"): http.StatusInternalServerError,
		fmt.Sprintf(llamaChainDexs, "aztecnetworkv6"): http.StatusInternalServerError,
	}
	for _, it := range []store.Item{
		{Kind: "finding", Place: "project-activity/aztecnetworkv6", URL: "https://ethbeat.org/scaling/projects/aztecnetworkv6"},
		{Kind: "finding", Place: "provers-week/zkcloud", URL: "https://ethproofs.org/provers"},
		{Kind: "finding", Place: "protocol-fees/../../etc", URL: "https://defillama.com/protocol/x"},
		{Kind: "finding", Place: "txcount/a%2Fb?c", URL: "https://www.growthepie.com/fundamentals/transaction-count"},
		{Kind: "post", Place: "txcount/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count"},
	} {
		if pages := breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages; len(pages) > 0 {
			t.Errorf("%s has a breakdown: %+v", it.Place, pages)
		}
	}
	for _, asked := range a.asked {
		// growthepie's answers hold every chain, so they are asked for one
		// it may not follow.
		if !strings.Contains(asked, "aztecnetworkv6") && !strings.HasPrefix(asked, "https://api.growthepie.com/v1/") {
			t.Errorf("asked %s for no chain or protocol it may ask about", asked)
		}
	}
}

// What DefiLlama answers is untrusted: an answer of any shape reads as
// a breakdown or as none, and never panics.
func FuzzBreakdownAnswers(f *testing.F) {
	for _, name := range []string{"llama-chain-fees-fraxtal.json", "llama-summary-compound-v3.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`{"protocols":[{"displayName":"x","total7d":1,"total14dto7d":0,"parentProtocol":"parent#--"}]}`))
	f.Add([]byte(`{"displayName":"x","chains":[" ","y"],"parentProtocol":"parent#a-"}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		_, _, _ = chainBreakdown(func(string) ([]byte, error) { return body, nil }, "x", "x", time.Time{})
		_, _, _ = protocolBreakdown(body, "x")
	})
}
