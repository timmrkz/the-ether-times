package data

import (
	"strings"
	"testing"
)

const (
	someChains = `{"chains":{
		"ethereum":{"name":"Ethereum Mainnet","name_short":"Ethereum L1","deployment":"PROD","twitter":"https://twitter.com/ethereum","website":"https://ethereum.org/"},
		"all_l2s":{"name":"All L2s","name_short":"-","deployment":"PROD"},
		"arbitrum":{"name":"Arbitrum One","name_short":"Arbitrum","deployment":"PROD","twitter":"https://twitter.com/arbitrum","website":"https://arbitrum.io/"},
		"arbitrum_nova":{"name":"Arbitrum Nova","name_short":"Arbitrum Nova","deployment":"PROD","twitter":"https://x.com/arbitrum","website":"https://arbitrum.io/anytrust"},
		"base":{"name":"Base","name_short":"Base","deployment":"PROD","twitter":"https://twitter.com/base","website":"https://base.org/"},
		"optimism":{"name":"OP Mainnet","name_short":"OP Mainnet","deployment":"PROD","twitter":"https://twitter.com/Optimism","website":"https://optimism.io/"},
		"robinhood":{"name":"Robinhood Chain","name_short":"Robinhood","deployment":"PROD","twitter":"https://x.com/RobinhoodApp","website":"https://robinhood.com/eu/en/chain/"},
		"next":{"name":"Next","name_short":"Next","deployment":"DEV"}}}`
	someApps = `{"chains":["Ethereum","Solana"],"parentProtocols":[
		{"id":"parent#aave","name":"Aave","url":"https://aave.com","twitter":"aave"},
		{"id":"parent#solana","name":"Solana","url":"https://solana.com","twitter":"solana"},
		{"id":"parent#gone","name":"Gone","url":"https://gone.com","twitter":"gone"}],
	"protocols":[
		{"name":"Aave V3","category":"Lending","parentProtocol":"parent#aave","url":"https://aave.com","tvl":14000000000,"tvlPrevWeek":13500000000,"tvlPrevMonth":16000000000},
		{"name":"Aave V4","category":"Lending","parentProtocol":"parent#aave","url":"https://aave.com","tvl":100000000},
		{"name":"Solana Bridge","category":"Bridge","parentProtocol":"parent#solana","tvl":5000000},
		{"name":"Metric","category":"Dexs","url":"https://www.metric.xyz/","tvl":36000000},
		{"name":"Foundation","category":"NFT Marketplace","url":"https://foundation.app","tvl":null},
		{"name":"cap","category":"CDP","url":"https://cap.app","tvl":300000000},
		{"name":"Arbitrum","category":"Bridge","url":"https://github.com/arbitrum","tvl":2000000000},
		{"name":"Two","category":"Dexs","tvl":3000000},{"name":"Two","category":"Yield","tvl":3000000,"url":"https://two.xyz"},
		{"name":"Tiny","category":"Dexs","tvl":3000}]}`
)

func someNames(t testing.TB) Names {
	n, err := ReadNames([]byte(someChains), []byte(someApps))
	if err != nil {
		t.Fatal(err)
	}
	// How 5,895 items of December 2026 write them, about.
	written := map[string][2]int{"foundation": {77, 243}, "base": {435, 330}, "metric": {30, 40}, "cap": {60, 80}, "arbitrum": {1, 221}}
	return n.Written(func(w string) (small, capital int) {
		u := written[strings.ToLower(w)]
		return u[0], u[1]
	})
}

// A story's own words give the chains and the apps it is about, and an everyday
// word is one only where the story says so by other means: of the 128 stories of
// the news in the briefs up to 28 December 2026, eight had Foundation and seven
// cap in them, and none meant the app.
func TestAStoryNamesItsChainsAndApps(t *testing.T) {
	t.Parallel()
	n := someNames(t)
	for _, tc := range []struct{ text, want string }{
		{"Arbitrum One passes a record", "arbitrum"},
		{"Ethereum's upgrade. Users of Ethereum on Aave V3", "ethereum aave-v3"},
		{"Arbitrum's Nova and Arbitrum’s Nova, not Arbitrum’s novel", "arbitrum_nova arbitrum"},
		{"Metric now does 80% of the volume on @Arbitrum", "arbitrum"},
		{"Metric does 80%, says https://metric.xyz/blog.", "metric"},
		{"The Metric protocol", "metric"},
		{"Swaps on Base rose", "base"},
		{"Base assets of the fund, Based on that", ""},
		{"Staking on Arbitrum, Optimism and Base is offline", "arbitrum optimism base"},
		{"Arbitrum is offline. Base wages rose", "arbitrum"},
		{"#Base was exploited", "base"},
		{"The Ethereum Foundation has a cap", "ethereum"},
		{"Robinhood hired, see https://robinhood.com and @RobinhoodApp", ""},
		{"A pool on Robinhood Chain", "robinhood"},
		{"https://x.com/aave/status/1 says so", "aave"},
		{"$ARB and $Aave rose, ArbitrumX and pre-Aave", ""},
		{"Solana, Two, Tiny, Gone and Next", ""},
		{"https://github.com/some/thing", ""},
		{"aave and arbitrum in small letters", ""},
	} {
		var got []string
		for _, x := range n.In(tc.text) {
			got = append(got, x.Key)
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%q names %q, want %q", tc.text, got, tc.want)
		}
	}
}

// Any answer of the two lists, and any text, is read without falling over, and
// what comes out can be asked for by its key.
func FuzzNames(f *testing.F) {
	f.Add([]byte(someChains), []byte(someApps), "Aave on Base, @arbitrum https://metric.xyz é#")
	f.Fuzz(func(t *testing.T, master, apps []byte, text string) {
		n, err := ReadNames(master, apps)
		if err != nil {
			return
		}
		n = n.Written(func(w string) (int, int) { return strings.Count(text, strings.ToLower(w)), strings.Count(text, w) })
		for _, x := range n.In(text) {
			_, onChain := handleOf(x)
			if !slug.MatchString(x.Key) && !onChain || x.Name == "" {
				t.Errorf("%q names %+v", text, x)
			}
		}
	})
}
