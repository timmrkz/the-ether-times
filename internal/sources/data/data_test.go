package data

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The answers of the three APIs, recorded from a cloud session on 12
// December 2026 and cut to their last 1100 days and the fields the reader
// reads, so the repository does not carry megabytes of them. Read from the
// test binary, not the disk.
//
//go:embed testdata
var testdata embed.FS

// recorded is the file of each address's recorded answer.
var recorded = map[string]string{
	// What CoinGecko says of USDC, recorded on 24 December 2026 and cut
	// to its first fields.
	geckoCoin("usd-coin"): "gecko-usd-coin.json",
	llamaTVL:              "llama-tvl.json",
	llamaStableTotal:      "llama-stablecoins.json",
	llamaStableList:       "llama-stablecoin-list.json",
	llamaDexsOverview:     "llama-dexs.json",
	llamaFeesOverview:     "llama-fees.json",
	GrowthepieMaster:      "growthepie-master.json",
	// Recorded on 22 December 2026, at 00:24 UTC: growthepie's
	// fundamentals, cut to the core's eight numbers of Ethereum, Base,
	// Ink and Polygon PoS from 9 to 16 December, the eight days one
	// answer holds, and to the 30 days to 12
	// December of every chain, added up as growthepieTopCut keeps them.
	growthepieDays:    "growthepie-days.json",
	growthepieQuarter: "growthepie-quarter.json",
	// Recorded on 22 December 2026, at 13:06 UTC: what growthepie says of
	// the apps in the last 7 days, cut to the 12 of Base and of Arbitrum
	// One whose transactions changed the most and the columns the reader
	// reads, and its list of projects, cut to those apps the same way.
	growthepieApps:     "growthepie-apps.json",
	growthepieProjects: "growthepie-projects.json",
	// Recorded on 23 December 2026, at 18:25 UTC: the data each chain
	// posted a day, cut to Ethereum's blobs over 7 and 90 days, 24
	// September to 22 December, and to Celestia over 7.
	growthepieConsumers: "growthepie-consumers.json",
	// The 12 newest rounds of Chainlink's price of stETH, asked of the node
	// on 23 December 2026 at block 26,695,419.
	"https://eth.drpc.org":                          "node-rounds.json",
	"https://api.ethbeat.org/v1/tvs?range=max":      "ethbeat-tvs.json",
	"https://api.ethbeat.org/v1/activity?range=max": "ethbeat-activity.json",
	// Its gasTokens and associatedTokens are of 26 December 2026.
	ethbeatProjects: "ethbeat-projects.json",
	ethbeatAPI:      "ethbeat-openapi.json",
	// Recorded on 15 December 2026, at 21:37 UTC.
	ethproofsWeek:      "ethproofs-week.json",
	ethproofsFortnight: "ethproofs-fortnight.json",
	// Recorded on 15 December 2026, at 21:40 UTC.
	validatorqueueData: "validatorqueue.html",
	// Every day of every blob together, recorded on 21 December 2026 and
	// cut to the days from 13 March 2024 to 17 December, the newest of
	// the other answers.
	blobscanDays: "blobscan-days.json",
	// The blobs of each rollup a day, from 22 September to 20 December
	// 2026, recorded on 21 December 2026.
	blobscanRollups: "blobscan-rollups.json",
	// The base fee's average of every day from 18 December 2023,
	// recorded on 21 December 2026 at 12:56 UTC and cut to the days the
	// rules read and the fields the reader reads.
	ultrasoundFees: "ultrasound-base-fee.json",
	// ETH's supply of every day since the burn began, recorded on 21
	// December 2026 at 12:56 UTC and cut to the fields the reader reads.
	ultrasoundSupply: "ultrasound-supply.json",
	// The burners of the last 7 and 30 days and the blocks that burned
	// the most in each, recorded on 21 December 2026 at 13:58 UTC and
	// cut to the fields the reader reads.
	ultrasoundGrouped: "ultrasound-grouped.json",
	// The ETH held on exchanges on every day since Ethereum began,
	// recorded on 28 December 2026 at 19:24 UTC, cut to the days to 17
	// December, the newest of the other answers, to two decimals, and to
	// the fields the reader reads, with the status of the last three days.
	coinmetricsHeld: "coinmetrics-held.json",
	// Recorded on 17 December 2026, at 16:34 UTC.
	deriveNotional: "derive-notional.json",
	deriveOIV2:     "derive-oi-v2.json",
	deriveOIV3:     "derive-oi-v3.json",
	// Recorded on 17 December 2026, at 16:09 UTC, and cut to the
	// protocols with a tag and their name and tags, from about 7 MB, with
	// what each protocol held on Ethereum on 21 December 2026 at 10:35
	// UTC added, as llamaTaggedCut keeps it.
	llamaTagged: "llama-tagged.json",
	// Recorded on 22 December 2026, at 16:30 UTC: the stablecoins on
	// every chain, cut to the fields the reader reads. What each chain
	// holds is of that hour too, in llama-chain-tokens.json.
	llamaStableHeld: "llama-stable-held.json",
	// Recorded on 17 December 2026: the overview of options at 17:49 UTC,
	// cut to its venues and the fields the reader reads, and the index of
	// chains at 16:09 UTC, as llamaChainsCut keeps it.
	llamaOptionsOverview: "llama-options.json",
	llamaChains:          "llama-chains.json",
	// Recorded on 18 December 2026, at 13:32 UTC: DefiLlama's protocols,
	// cut to those with $10M or more locked, the fields the reader reads
	// and their chains, its chains with their tokens, cut to their name,
	// token and CoinGecko ID, and Coinbase's last day of every product,
	// cut to those against the dollar and their last price and volume.
	// The index of chains above holds the parents of those protocols
	// from the same hour.
	llamaAll:             "llama-protocols.json",
	llamaChainTokens:     "llama-chain-tokens.json",
	coinbase.venue.stats: "coinbase-stats.json",
	// Recorded on 18 December 2026, at 16:17 UTC: Kraken's ticker of
	// every pair and its list of pairs, both cut to the pairs against the
	// dollar and the fields the reader reads.
	krakenTicker: "kraken-ticker.json",
	krakenPairs:  "kraken-pairs.json",
	// Recorded on 20 December 2026, at 11:45 UTC: DefiLlama's overviews
	// of Fraxtal's fees and trades, cut to the 8 apps with the most of
	// the week and the fields Breakdown reads, and its summary of
	// Compound V3, cut to those fields, with the chart of its fees to 12
	// December, recorded on 21 December, so a walk that draws it reads it.
	fmt.Sprintf(llamaChainFees, "fraxtal"): "llama-chain-fees-fraxtal.json",
	fmt.Sprintf(llamaChainDexs, "fraxtal"): "llama-chain-dexs-fraxtal.json",
	protocolAddress("fees", "compound-v3"): "llama-summary-compound-v3.json",
	// Recorded on 20 December 2026, at 11:46 UTC: Binance's last 24
	// hours of every product, cut to those against USDT that traded in
	// them, five that no longer trade, ETHBTC and ETHUSDC, and the
	// fields the reader reads.
	binanceTicker: "binance-ticker.json",
	// Recorded on 28 December 2026, at 23:09 and 23:14 UTC: the 40 largest
	// tokens on CoinGecko and the 60 largest on CoinMarketCap, both cut to
	// the fields a person checks the order by.
	geckoLargest: "gecko-largest.json",
	capLargest:   "coinmarketcap-largest.json",
}

// answer is the file the recorded APIs answer address with: its recorded
// answer, or for DefiLlama's current prices the ones of every asset the
// reader could ask for, for Coinbase's candles ETH's daily ones of the
// two years to 17 December 2026, whatever product and span it asks for,
// for Kraken's ETH's newest 720 to 18 December, and for Kraken's ticker
// of the pairs asked the opens of every pair against the dollar, ETH
// at $1,435.43,
// for a protocol's chart the one recorded for Aave V3's fees
// or Uniswap V4's volume, whatever protocol it asks for, for a chain's
// fundamental on growthepie Ethereum's transactions or active addresses,
// for a metric of its data availability Ethereum's blobs or their fees,
// and for a project of ETHBEAT what all of them secure or do.
func answer(address string) (string, bool) {
	if name, ok := recorded[address]; ok {
		return name, true
	}
	switch {
	case address == splitAddress("dexs", "ave.ai"):
		// The volume of Ave.ai by chain, and below the fees of Aave V3 and
		// the volume of Uniswap V2, given for every other protocol, each
		// recorded on 26 December 2026 and cut to its last 31 days.
		return "llama-split-ave.ai.json", true
	case strings.HasPrefix(address, "https://api.llama.fi/summary/fees/") && !strings.Contains(address, "?"):
		return "llama-split-aave-v3.json", true
	case strings.HasPrefix(address, "https://api.llama.fi/summary/dexs/") && !strings.Contains(address, "?"):
		return "llama-split-uniswap-v2.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/chains/") && strings.HasSuffix(address, "/daa.json"):
		return "growthepie-daa.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/chains/") && strings.HasSuffix(address, "/txcosts.json"):
		// Ethereum's median cost of a transaction a day in dollars,
		// recorded on 20 December 2026 and cut to the 800 days up to 12
		// December, given for every chain.
		return "growthepie-txcosts.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/chains/") && strings.HasSuffix(address, "/throughput.json"):
		// Ethereum's millions of gas a second a day, recorded and cut the
		// same way, given for every chain.
		return "growthepie-throughput.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/chains/"):
		return "growthepie-txcount.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/data_availability/") && strings.HasSuffix(address, "/fees_paid.json"):
		// The fees Ethereum's blobs paid a day in dollars, recorded on 20
		// December 2026 at 14:20 UTC and cut the same way, given for the
		// fees of every layer.
		return "growthepie-da-fees-paid.json", true
	case strings.HasPrefix(address, "https://api.growthepie.com/v1/metrics/data_availability/"):
		// Ethereum's blobs a day, recorded on 20 December 2026 at 14:00
		// UTC and cut to the days up to 12 December, given for every
		// other metric of every layer.
		return "growthepie-da-blob-count.json", true
	case strings.HasPrefix(address, "https://api.ethbeat.org/v1/tvs/"):
		return "ethbeat-tvs.json", true
	case strings.HasPrefix(address, "https://api.ethbeat.org/v1/activity/"):
		return "ethbeat-activity.json", true
	case strings.HasPrefix(address, "https://api.llama.fi/summary/fees/"):
		return "llama-protocol-fees.json", true
	case strings.HasPrefix(address, "https://api.llama.fi/summary/dexs/"):
		return "llama-protocol-dexs.json", true
	case strings.HasPrefix(address, llamaPrices):
		return "llama-prices.json", true
	case strings.HasPrefix(address, closesOf):
		// The market caps at the closes of 9 to 11 December 2026 of the
		// tokens in gecko-largest.json, recorded on 28 December, given
		// whatever tokens and days it asks for.
		return "coinmetrics-closes.json", true
	case pegAsked(address) && strings.Contains(address, "/candles?granularity=3600"):
		// USDT's hours in dollars on Coinbase, given for every coin held
		// at a dollar, see coinbaseUSDTFile.
		return coinbaseUSDTFile, true
	case pegAsked(address) && strings.Contains(address, "/candles?"):
		// USDT's days in dollars on Coinbase of the two years to 17
		// December 2026, recorded on 20 December, given for every coin
		// held at a dollar.
		return "coinbase-usdt-days.json", true
	case pegAsked(address) && strings.Contains(address, "&interval=60"):
		// USDC's newest hours on Kraken, recorded on 20 December 2026 and
		// cut to those up to 19 December 12:00 UTC, and its newest days,
		// to 18 December, given for every coin held at a dollar.
		return "kraken-usdc-hours.json", true
	case pegAsked(address):
		return "kraken-usdc-candles.json", true
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/ETH-BTC/candles?granularity=3600"):
		// ETH's hours in bitcoin of the same year, recorded on 20 December
		// 2026 the same way.
		return coinbaseETHBTCFile, true
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/ETH-BTC/candles?"):
		// ETH's days in bitcoin of the same two years, recorded on 20
		// December 2026 in 3 calls, joined.
		return "coinbase-eth-btc-candles.json", true
	case strings.HasPrefix(address, "https://api.kraken.com/0/public/OHLC?pair=ETH%2FBTC&interval=60"):
		// Kraken's newest hours of ETH in bitcoin, recorded on 20
		// December 2026 and cut to those up to 19 December 12:00 UTC,
		// 694 of them.
		return "kraken-eth-btc-hours.json", true
	case strings.HasPrefix(address, "https://api.kraken.com/0/public/OHLC?pair=ETH%2FBTC&"):
		// Its newest days the same way, to 18 December.
		return "kraken-eth-btc-candles.json", true
	case strings.HasPrefix(address, binanceAPI+"klines?symbol=ETHBTC&interval=1h&"):
		// Binance's 1000 hours of ETH in bitcoin to 20 December 2026
		// 11:00 UTC, and its 1000 days to 20 December, recorded that day.
		return "binance-eth-btc-hours.json", true
	case strings.HasPrefix(address, binanceAPI+"klines?symbol=ETHBTC&"):
		return "binance-eth-btc-days.json", true
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/"+usdtProduct+"/candles?granularity=3600"):
		// USDT's hours in dollars of the year to 20 December 2026 12:00
		// UTC: its last month as Coinbase gave them that day in 3 calls,
		// and the year before as it gave them later that day in 30,
		// joined, cut the same way.
		return coinbaseUSDTFile, true
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/") && strings.Contains(address, "/candles?granularity=3600"):
		// ETH's hours of the year to 19 December 2026 12:00 UTC, given
		// for every product and cut to the hours asked, see hoursAsked.
		return coinbaseHoursFile, true
	case strings.HasPrefix(address, "https://api.kraken.com/0/public/OHLC?") && strings.Contains(address, "&interval=60"):
		return "kraken-hours.json", true
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/") && strings.Contains(address, "/candles?"):
		return "coinbase-candles.json", true
	case strings.HasPrefix(address, krakenTicker+"?pair="):
		// Each coin held at a dollar in it opens as USDC did on 18
		// December 2026, from USDC's recorded days.
		return "kraken-opens.json", true
	case strings.HasPrefix(address, binanceAPI+"klines?") && strings.Contains(address, "&interval=1h&"):
		// ETH's newest 1000 hours to 20 December 2026 11:00 UTC, given for
		// every product, cut to the time and four prices and to the span
		// asked, see binanceAsked.
		return "binance-hours.json", true
	case strings.HasPrefix(address, binanceAPI+"klines?"):
		// ETH's newest 1000 days to 20 December 2026, the last still open,
		// given for every product and cut the same way.
		return "binance-days.json", true
	case strings.HasPrefix(address, binanceAPI+"ticker/tradingDay?"):
		return "binance-opens.json", true
	case strings.HasPrefix(address, "https://api.kraken.com/0/public/OHLC?"):
		return "kraken-candles.json", true
	}
	return "", false
}

// pegAsked says address asks Coinbase or Kraken for the candles of a
// coin held at a dollar that DefiLlama's recorded list of stablecoins
// takes in.
func pegAsked(address string) bool {
	var product string
	switch {
	case strings.HasPrefix(address, "https://api.exchange.coinbase.com/products/"):
		product, _, _ = strings.Cut(strings.TrimPrefix(address, "https://api.exchange.coinbase.com/products/"), "/")
	case strings.HasPrefix(address, "https://api.kraken.com/0/public/OHLC?pair="):
		pair, _, _ := strings.Cut(strings.TrimPrefix(address, "https://api.kraken.com/0/public/OHLC?pair="), "&")
		product = strings.Replace(pair, "%2F", "-", 1)
	default:
		return false
	}
	base, q, _ := strings.Cut(product, "-")
	return q == "USD" && slices.Contains([]string{"USDT", "USDC", "USDS", "DAI", "USDE", "RLUSD", "PYUSD", "USDF", "U", "USD1", "USD0"}, base)
}

// notWhole is asked without where the number of a finding comes from, the
// summaries of protocols asked for without a query, see splitAddress.
func notWhole(asked []string) []string {
	return slices.DeleteFunc(slices.Clone(asked), func(address string) bool {
		return strings.HasPrefix(address, "https://api.llama.fi/summary/") && !strings.Contains(address, "?")
	})
}

func fixture(t testing.TB, address string) []byte {
	t.Helper()
	name, ok := answer(address)
	if !ok {
		t.Fatalf("no answer is recorded for %s", address)
	}
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// apis answers every API the reader knows from the recorded answers, by
// the address it was asked, and 404 to any other. asked is every address
// it was asked.
type apis struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	// named is what CoinGecko was asked, which is no call of the site
	// read: what it calls the page of a coin a finding is about. proved is
	// what DefiLlama was asked of the prices of all markets, which past
	// answers by the coin's ID and the moment, pastPrice when nil.
	named, proved []string
	past          func(coin string, at time.Time) float64
	// broken answers each of its addresses with its status, in place of
	// the recorded answer.
	broken map[string]int
	// refused answers each of its addresses with its body, in place of
	// the recorded answer, the way an API refuses what was asked.
	refused map[string]string
	// instead, when it says so, answers an address with its status and
	// body in place of the recorded answer, for addresses not known in
	// full before they are asked.
	instead func(address string) (status int, body string, ok bool)
}

func serve(t testing.TB) *apis {
	t.Helper()
	a := &apis{}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		address := "https://" + r.Header.Get("X-Asked-Host") + r.URL.RequestURI()
		if r.Method == http.MethodPost {
			// What a POST asks is in its body, so the body is part of
			// the address it is known by: the address, a space and the
			// body.
			body, _ := io.ReadAll(r.Body)
			address += " " + string(body)
		}
		a.mu.Lock()
		past := a.past
		switch {
		case strings.HasPrefix(address, "https://api.coingecko.com/"):
			a.named = append(a.named, address)
		case strings.HasPrefix(address, llamaPast):
			a.proved = append(a.proved, address)
		default:
			a.asked = append(a.asked, address)
		}
		status := a.broken[address]
		body, refused := a.refused[address]
		if a.instead != nil {
			if st, b, ok := a.instead(address); ok {
				status, body, refused = st, b, st == 0
			}
		}
		a.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if refused {
			_, _ = w.Write([]byte(body))
			return
		}
		if strings.HasPrefix(address, llamaPast) {
			if past == nil {
				past = pastPrice
			}
			_, _ = w.Write(pastAnswer(t, address, past))
			return
		}
		name, ok := answer(address)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(name, "binance-") && (strings.HasSuffix(name, "-days.json") || strings.HasSuffix(name, "-hours.json")) {
			b, err := binanceAsked(name, address)
			if err != nil {
				t.Errorf("asked %s: %v", address, err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
			return
		}
		if _, ok := recordedHours[name]; ok {
			b, err := hoursAsked(t, name, address)
			if err != nil {
				t.Errorf("asked %s: %v", address, err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
			return
		}
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(a.Close)
	return a
}

// to sends every request to the test's server, saying which host it was
// for, since the reader only asks the hosts it knows.
type to struct {
	server *httptest.Server
}

func (t to) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(t.server.URL)
	r = r.Clone(r.Context())
	r.Header.Set("X-Asked-Host", r.URL.Host)
	r.URL.Host, r.Host = u.Host, u.Host
	return t.server.Client().Transport.RoundTrip(r)
}

// reader reads through the recorded APIs at the time they were recorded,
// walking by seed.
func (a *apis) reader(seed uint64) Reader {
	c := sources.Client()
	c.Transport = to{a.Server}
	return Reader{Client: c, Now: func() time.Time { return recordedAt }, Rand: rand.New(rand.NewPCG(seed, seed)), Wait: noWait}
}

// recordedAt is when the answers in testdata were recorded, and
// lastRecorded when the newest of them was, Derive's on DefiLlama, which
// hold values up to the day they were recorded.
var (
	recordedAt   = time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	lastRecorded = time.Date(2026, 12, 17, 16, 34, 0, 0, time.UTC)
)

// The brief the recorded answers are read for: its window began at noon on
// 8 December 2026, so a finding about a day from 5 December on is its own.
var since = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func read(t testing.TB, r Reader, address string, m *store.Map, briefs int, seen ...func(string) bool) (sources.Result, error) {
	t.Helper()
	src := store.Source{Kind: store.KindData, Address: address}
	req := sources.Request{Source: src, Since: since, Map: m, Briefs: briefs}
	if len(seen) > 0 {
		req.Seen = seen[0]
	}
	return r.Read(context.Background(), req)
}

// A site read for the first time is mapped from its index: its fixed
// places, the fees and volume of every protocol its lists name, and the
// list of each category of protocol. Then a few of its places are
// visited, and the map says which.
func TestASiteIsMappedFromItsIndexAndWalked(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), llama.Address, nil, 30)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Map
	if m == nil || m.Mapped != 30 {
		t.Fatalf("map %+v", m)
	}
	kinds := map[string]int{}
	visited := 0
	for _, p := range m.Places {
		kinds[p.Kind]++
		if p.Visited {
			visited++
			if p.Seen != 30 || p.Failed != "" {
				t.Errorf("visited place %+v", p)
			}
		}
	}
	if kinds["protocol-fees"] < 300 || kinds["protocol-volume"] < 50 || kinds["fees-category"] < 10 || kinds["tvl"] != 1 {
		t.Errorf("the map holds %v", kinds)
	}
	// The core, the places followed, and the walk's own.
	every := 2*llamaCoreSize + len(llama.followed)
	if visited != every+walkSize {
		t.Errorf("%d places visited, want %d", visited, every+walkSize)
	}
	// The index, then one call for each place visited, at most, or two
	// for a list read from two answers, beside what a finding asks once more.
	if len(notWhole(a.asked)) > 2*len(llama.index)+2*(every+walkSize) {
		t.Errorf("asked %d addresses: %v", len(a.asked), a.asked)
	}
	for _, it := range res.Items {
		u, err := url.Parse(it.URL)
		if it.Kind != "finding" || it.Place == "" || it.Section != "defi" || err != nil || u.Scheme != "https" || u.Host != "defillama.com" || it.Title == "" || strings.ContainsAny(it.Title+it.Text, "\n\t") {
			t.Errorf("item %+v is no finding of DefiLlama", it)
		}
	}
}

// growthepie is mapped from its master.json, a place for every
// fundamental the reader reads on every chain that shows it, and ETHBEAT
// from its projects, the value secured and the activity of each layer 2
// and 3. Each map names what the reader cannot read, and a walk of each
// visits its places.
func TestTheOtherSitesAreMappedAndSayWhatTheyCannotRead(t *testing.T) {
	a := serve(t)
	for _, tc := range []struct {
		site   site
		least  map[string]int
		unread []string
	}{
		{growthepie, map[string]int{"txcount": 20, "tvl": 15, "stables_mcap": 20, "fdv": 5, "da_blob_count": 3, "da_data_posted": 4},
			[]string{"Onchain Profit", "Apps: "}},
		{ethbeat, map[string]int{"project-tvs": 60, "project-activity": 60, "projects": 2, "tvs": 1}, []string{"List DeFi protocols", "List interop data per chain"}},
	} {
		res, err := read(t, a.reader(4), tc.site.Address, nil, 5)
		if err != nil {
			t.Fatalf("%s: %v", tc.site.Name, err)
		}
		kinds := map[string]int{}
		visited := 0
		for _, p := range res.Map.Places {
			kinds[p.Kind]++
			if p.Visited {
				visited++
				if p.Failed != "" {
					t.Errorf("%s: %+v", tc.site.Name, p)
				}
			}
			if p.Subject == "all_l2s" || p.Subject == "multiple" {
				t.Errorf("%s: a sum of chains is a place, %+v", tc.site.Name, p)
			}
		}
		for k, n := range tc.least {
			if kinds[k] < n {
				t.Errorf("%s: %d places of %s, want %d at least: %v", tc.site.Name, kinds[k], k, n, kinds)
			}
		}
		// A walk whose places told nothing goes on into the site.
		if len(res.Items) == 0 && visited != (further+1)*walkSize || visited < walkSize || visited > (further+1)*walkSize {
			t.Errorf("%s: %d visited, bringing %d", tc.site.Name, visited, len(res.Items))
		}
		unread := strings.Join(res.Map.Unread, "\n")
		for _, want := range tc.unread {
			if !strings.Contains(unread, want) {
				t.Errorf("%s: unread %q, want %q in it", tc.site.Name, res.Map.Unread, want)
			}
		}
	}
	// Ethereum shows no rent it paid to itself. Every metric of data
	// availability is read, on Ethereum's blobs by Ethereum's name, the
	// blobs and their fees too, which Blobscan tells as well, so two
	// sources say the same number.
	got, err := growthepieMap(fixture(t, GrowthepieMaster))
	if err != nil || slices.ContainsFunc(got.places, func(p store.Place) bool { return p.Key() == "rent_paid/ethereum" }) {
		t.Errorf("growthepie's map %v, %v", got.places, err)
	}
	if !slices.ContainsFunc(got.places, func(p store.Place) bool {
		return p.Key() == "da_data_posted/da_ethereum_blobs" && p.Name == "Ethereum"
	}) {
		t.Errorf("growthepie's map has no place for Ethereum's blobs: %v", got.places)
	}
	for _, key := range []string{"da_blob_count/da_ethereum_blobs", "da_fees_paid/da_ethereum_blobs"} {
		if !slices.ContainsFunc(got.places, func(p store.Place) bool { return p.Key() == key }) {
			t.Errorf("growthepie's map has no %s, which Blobscan confirms", key)
		}
	}
	if !slices.ContainsFunc(got.places, func(p store.Place) bool { return p.Key() == "da_blob_count/da_celestia" }) {
		t.Errorf("growthepie's map has no blobs of Celestia: %v", got.places)
	}
	for _, u := range got.unread {
		if strings.HasPrefix(u, "Data availability: ") {
			t.Errorf("growthepie's map names %q as unread", u)
		}
	}
}

// A layer the layer 2s post their data to is read like a chain, from
// growthepie's own address for the metric and the layer, and a finding
// of it says the layer, links the metric's page, and holds to the
// floor of its kind: Ethereum's blobs cost $664 to $17,177 a week in the
// six weeks to 20 December 2026, under the $100k of a chain's fees, and
// their rise in the week to 10 December is told, read a day earlier than
// the others. Data is said in bytes. A fall that ends over where the number
// stood in November says it comes after a rise.
func TestALayerOfDataAvailabilityIsReadLikeAChain(t *testing.T) {
	a := serve(t)
	a.instead = feesOfDataADayEarlier(t)
	for _, tc := range []struct {
		kind, title, link, says string
	}{
		{"da_blob_count", "Weekly blobs posted to Ethereum down 22 % in a week, after a rise", "/data-availability/blob-count", "was 284k in the 7 days to 11 December 2026"},
		{"da_data_posted", "Weekly data posted to Ethereum down 22 % in a week, after a rise", "/data-availability/data-posted", "was 284 TB in the 7 days to 11 December 2026"},
		// $5,274 is under a chain's floor of $100k a week, and over the
		// floor of the fees paid for data.
		{"da_fees_paid", "Weekly fees paid for data on Ethereum up 167 % in a week", "/data-availability/fees-paid", "was $13,570 in the 7 days to 10 December 2026"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			places := []store.Place{{Kind: tc.kind, Subject: "da_ethereum_blobs", Name: "Ethereum", Core: true}}
			res, err := read(t, a.reader(5), growthepie.Address, &store.Map{Mapped: 0, Places: places, Version: growthepie.version}, 1)
			if err != nil {
				t.Fatal(err)
			}
			want := "https://api.growthepie.com/v1/metrics/data_availability/da_ethereum_blobs/" + strings.TrimPrefix(tc.kind, "da_") + ".json"
			if !slices.Contains(a.asked, want) {
				t.Errorf("asked %q, want %s", a.asked, want)
			}
			if len(res.Items) != 1 {
				t.Fatalf("%d items, want the week's move", len(res.Items))
			}
			it := res.Items[0]
			if it.Title != tc.title || it.URL != growthepiePages+tc.link || !strings.Contains(it.Text, tc.says) {
				t.Errorf("%q, %s, %q", it.Title, it.URL, it.Text)
			}
			keptApart(t, it.Text, it.Numbers)
		})
	}
}

// feesOfDataADayEarlier answers for the fees of every layer of data
// availability with the recorded ones without their last day.
func feesOfDataADayEarlier(t *testing.T) func(address string) (int, string, bool) {
	t.Helper()
	var doc struct {
		Details struct {
			Timeseries struct {
				Daily struct {
					Types []string    `json:"types"`
					Data  [][]float64 `json:"data"`
				} `json:"daily"`
			} `json:"timeseries"`
		} `json:"details"`
	}
	const metric = "https://api.growthepie.com/v1/metrics/data_availability/"
	if err := json.Unmarshal(fixture(t, metric+"da_ethereum_blobs/fees_paid.json"), &doc); err != nil {
		t.Fatal(err)
	}
	rows := &doc.Details.Timeseries.Daily.Data
	*rows = (*rows)[:len(*rows)-1]
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return func(address string) (int, string, bool) {
		return 0, string(b), strings.HasPrefix(address, metric) && strings.HasSuffix(address, "/fees_paid.json")
	}
}

// A chain's transaction costs and throughput are read like its other
// fundamentals, each said in its own unit and held to its own floor:
// Ethereum's median transaction cost a day was $0.008 to $0.15 in the
// two weeks to 12 December 2026, far under the floor of a number
// counted, and its rise to $0.066 a transaction in the week to 6
// December is told, in fractions of a cent. Its throughput held at 2.5
// million gas a second, which tells nothing.
func TestAChainsCostsAndThroughputAreRead(t *testing.T) {
	a := serve(t)
	for _, tc := range []struct {
		kind, title, link, says string
	}{
		{"txcosts", "Median transaction cost on Ethereum, weekly average up 198 % in a week", "/fundamentals/transaction-costs", "was $0.06556 on 6 December 2026. A week before: $0.02200"},
		{"throughput", "", "/fundamentals/throughput", ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			places := []store.Place{{Kind: tc.kind, Subject: "ethereum", Name: "Ethereum", Core: true}}
			res, err := read(t, a.reader(5), growthepie.Address, &store.Map{Mapped: 0, Places: places, Version: growthepie.version}, 1)
			if err != nil {
				t.Fatal(err)
			}
			want := "https://api.growthepie.com/v1/metrics/chains/ethereum/" + tc.kind + ".json"
			if !slices.Contains(a.asked, want) {
				t.Errorf("asked %q, want %s", a.asked, want)
			}
			if p := res.Map.Places[0]; !p.Visited || p.Failed != "" {
				t.Errorf("place %+v", p)
			}
			if tc.title == "" {
				if len(res.Items) != 0 {
					t.Errorf("%d items of a number that held, %q", len(res.Items), res.Items[0].Title)
				}
				return
			}
			if len(res.Items) != 1 {
				t.Fatalf("%d items, want the week's rise", len(res.Items))
			}
			it := res.Items[0]
			if it.Title != tc.title || it.URL != growthepiePages+tc.link || !strings.Contains(it.Text, tc.says) {
				t.Errorf("%q, %s, %q", it.Title, it.URL, it.Text)
			}
			keptApart(t, it.Text, it.Numbers)
		})
	}
	if got := amount(2.5209, MGas); got != "2.52 Mgas/s" {
		t.Errorf("throughput said %q", got)
	}
}

// Walks of a site one brief after another cover its map: but for the
// draw by chance, a walk visits places never visited while there are
// any, never one visited within rest briefs while others rest longer,
// and never two places about the same subject. A map smaller than rest
// walks still gives walkSize places a walk, those visited longest ago.
func TestTheWalksCoverTheWholeMap(t *testing.T) {
	for _, size := range []int{60, 12} {
		var places []store.Place
		for i := range size {
			subject := fmt.Sprintf("s%02d", i/2)
			places = append(places, store.Place{Kind: []string{"fees", "volume"}[i%2], Subject: subject, Name: subject})
		}
		rnd := rand.New(rand.NewPCG(7, uint64(size)))
		for briefs := range 3 * rest {
			unvisited := 0
			for _, p := range places {
				if !p.Visited {
					unvisited++
				}
			}
			picks := walk(places, briefs, nil, rnd)
			if len(picks) != walkSize {
				t.Fatalf("%d places, brief %d: %d visited", size, briefs, len(picks))
			}
			subjects := map[string]bool{}
			for k, i := range picks {
				p := &places[i]
				if subjects[p.Subject] {
					t.Errorf("%d places, brief %d visits %s twice", size, briefs, p.Subject)
				}
				subjects[p.Subject] = true
				if k > 0 && p.Visited && unvisited >= 2*walkSize {
					t.Errorf("%d places, brief %d visits %s again while %d were never visited", size, briefs, p.Key(), unvisited)
				}
				p.Seen, p.Visited = briefs, true
			}
		}
		for _, p := range places {
			if !p.Visited {
				t.Errorf("%d places: %s never visited in %d walks", size, p.Key(), 3*rest)
			}
		}
	}
}

// The walk draws more often from a kind of place whose findings ran in a
// brief than from one whose findings never ran, and both alike while it
// knows nothing of either. The one drawn by chance is drawn by chance.
func TestTheWalkLearnsWhatTimKeeps(t *testing.T) {
	var places []store.Place
	for i := range 200 {
		places = append(places, store.Place{Kind: []string{"kept", "passed"}[i%2], Subject: fmt.Sprint(i), Name: fmt.Sprint(i)})
	}
	share := func(ran map[string]store.PlaceCount) float64 {
		rnd := rand.New(rand.NewPCG(3, 3))
		kept, all := 0, 0
		for range 500 {
			for _, i := range walk(places, 0, ran, rnd)[1:] {
				all++
				if places[i].Kind == "kept" {
					kept++
				}
			}
		}
		return float64(kept) / float64(all)
	}
	if got := share(nil); got < 0.45 || got > 0.55 {
		t.Errorf("knowing nothing, %.2f of the draws went to one kind", got)
	}
	ran := map[string]store.PlaceCount{"kept": {Offered: 20, Ran: 8}, "passed": {Offered: 20, Ran: 0}}
	if got := share(ran); got < 0.8 {
		t.Errorf("%.2f of the draws went to the kind that ran", got)
	}
}

// A map is read again from the site's index only every remap briefs, and
// a place keeps when it was visited.
func TestAMapIsReadAgainEveryRemapBriefs(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(2), llama.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := res.Map
	a.asked = nil
	res, err = read(t, a.reader(3), llama.Address, m, remap-1)
	if err != nil {
		t.Fatal(err)
	}
	// The places followed read the overview of DEX volume and the
	// tagged list, the core and the walk one answer for each place. A
	// finding asks once more where its number comes from, without a query.
	if len(notWhole(a.asked)) > 2*llamaCoreSize+2+walkSize || res.Map.Mapped != 0 {
		t.Errorf("the index was read again after %d briefs: %v", remap-1, a.asked)
	}
	before := map[string]store.Place{}
	for _, p := range res.Map.Places {
		before[p.Key()] = p
	}
	res, err = read(t, a.reader(4), llama.Address, res.Map, remap)
	if err != nil {
		t.Fatal(err)
	}
	if res.Map.Mapped != remap {
		t.Errorf("the map was not read again after %d briefs", remap)
	}
	for _, p := range res.Map.Places {
		if b := before[p.Key()]; b.Visited && (!p.Visited || p.Seen < b.Seen) {
			t.Errorf("%s forgot its visit: %+v, was %+v", p.Key(), p, b)
		}
	}
}

// A map of no more places than a walk is walked whole each time. On 8
// December 2026 nothing in its charts stands out, and none of their
// weeks moved more than they often do, so the walk brings nothing, as
// Tim chose on 16 December 2026, rather than a move that is no news.
func TestASmallMapIsWalkedWhole(t *testing.T) {
	a := serve(t)
	for _, tc := range []struct {
		site   site
		places []store.Place
	}{
		{growthepie, []store.Place{{Kind: "txcount", Subject: "ethereum", Name: "Ethereum", Core: true}, {Kind: "daa", Subject: "ethereum", Name: "Ethereum"}}},
		{ethbeat, []store.Place{{Kind: "tvs", Name: "Value secured by layer 2s"}, {Kind: "activity", Name: "Operations on layer 2s"}}},
	} {
		res, err := read(t, a.reader(5), tc.site.Address, &store.Map{Mapped: 0, Places: tc.places, Version: tc.site.version}, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range res.Map.Places {
			if !p.Visited || p.Failed != "" {
				t.Errorf("%s: %+v", tc.site.Name, p)
			}
		}
		if len(res.Items) != 0 {
			t.Errorf("%s brought %q, want no move that is no news", tc.site.Name, res.Items[0].Title)
		}
	}
}

// Of the weeks a walk saw, it brings the one that stands out most and
// was not brought before, and none that stands out less than a filler.
func TestAWalkBringsTheMoveThatStandsOutMost(t *testing.T) {
	move := func(id string, stands float64) placed {
		return placed{mover: mover{stands: stands, bring: func() found { return found{item: store.Item{ID: id}} }}, on: store.Place{Subject: id}}
	}
	moves := []placed{move("common", 0.3), move("line", 0.9), move("story", 2.1), move("filler", 0.6)}
	all := func(placed, *found) bool { return true }
	if f, _, ok := bringing(moves, all); !ok || f.item.ID != "story" {
		t.Errorf("brought %q, want the move that stands out most", f.item.ID)
	}
	if f, _, ok := bringing(moves, func(_ placed, f *found) bool { return f.item.ID != "story" }); !ok || f.item.ID != "line" {
		t.Errorf("with the best brought before, brought %q, want the next", f.item.ID)
	}
	if f, _, ok := bringing(moves[:1], all); ok {
		t.Errorf("brought %q, which stands out less than a filler", f.item.ID)
	}
}

// A place that cannot be read says why on the map, and the source fails
// only when no place of its walk could be read.
func TestAPlaceThatCannotBeReadSaysWhy(t *testing.T) {
	broken := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"down for maintenance"}`))
	}))
	t.Cleanup(broken.Close)
	c := sources.Client()
	c.Transport = to{broken}
	r := Reader{Client: c, Now: func() time.Time { return recordedAt }, Rand: rand.New(rand.NewPCG(1, 1)), Wait: noWait}
	m := &store.Map{Mapped: 0, Places: []store.Place{{Kind: "txcount", Subject: "ethereum", Name: "Ethereum"}}}
	src := store.Source{Kind: store.KindData, Address: growthepie.Address}
	res, err := r.Read(context.Background(), sources.Request{Source: src, Since: since, Map: m})
	if err == nil || !strings.Contains(err.Error(), "Weekly transactions on Ethereum") || res.Map == nil || res.Map.Places[0].Failed != err.Error() {
		t.Errorf("a walk that read nothing gave %+v, %v", res, err)
	}

	// One value dated after today is a broken answer.
	a := serve(t)
	early := a.reader(1)
	early.Now = func() time.Time { return recordedAt.AddDate(0, 0, -3) }
	res, err = read(t, early, ethbeat.Address, nil, 0)
	if err == nil || !strings.Contains(err.Error(), "after today") {
		t.Errorf("a site read three days before its last values gave %+v, %v", res, err)
	}
}

// A source whose address is no site the reader knows is refused before
// anything is asked, and an index that names a protocol by anything but a
// slug never makes a place, so neither can point the reader at a host or
// a path of somebody else's choosing.
func TestTheReaderAsksOnlyWhatItKnows(t *testing.T) {
	a := serve(t)
	for _, address := range []string{"https://example.org", "http://defillama.com", "https://api.llama.fi/v2/historicalChainTvl/Ethereum", ""} {
		if _, err := read(t, a.reader(1), address, nil, 0); err == nil {
			t.Errorf("%q was read", address)
		}
	}
	if len(a.asked) != 0 {
		t.Errorf("asked %v", a.asked)
	}
	doc := `{"protocols":[{"name":"Evil","slug":"../../evil","total30d":5},{"name":"Host","slug":"x@evil.com","total30d":5},{"name":"Fine","slug":"fine-v2","total30d":5}]}`
	got, err := llamaPlaces([]byte(doc), "protocol-fees", false)
	if err != nil || len(got.places) != 1 || got.places[0].Subject != "fine-v2" {
		t.Errorf("places %+v, %v", got.places, err)
	}
	doc = `[{"id":"../evil","name":"Evil","layer":"layer2","tvs":{"breakdown":{"total":5}}},{"id":"fine","name":"Fine","layer":"layer2","tvs":{"breakdown":{"total":5}}}]`
	got, err = ethbeatMap([]byte(doc))
	if err != nil || len(got.places) != 2 || got.places[0].Subject != "fine" {
		t.Errorf("places %+v, %v", got.places, err)
	}
}

// Every site the reader knows is a starting source once, named and with
// a page on the web over https, and every fixed place of it has a
// recorded answer.
func TestEverySiteStartsOnceWithANameAndAPage(t *testing.T) {
	seen := map[string]bool{}
	for _, src := range Starting() {
		if seen[src.Address] || src.Kind != store.KindData || !Known(src.Address) {
			t.Errorf("%+v twice, of another kind or unknown", src)
		}
		seen[src.Address] = true
		u, err := url.Parse(Page(src.Address))
		if err != nil || u.Scheme != "https" || u.Host == "" {
			t.Errorf("%s has no page: %q", src.Address, Page(src.Address))
		}
		if Title(src.Address) == src.Address {
			t.Errorf("%s has no name", src.Address)
		}
	}
	for _, s := range sites {
		for _, p := range s.fixed {
			k, ok := s.kinds[p.Kind]
			if !ok {
				t.Fatalf("%s: no kind %q", s.Name, p.Kind)
			}
			if _, ok := answer(k.address(p.Subject)); !ok {
				t.Errorf("%s: %s has no recorded answer", s.Name, p.Key())
			}
		}
	}
	if Known("https://example.org") || Title("https://example.org") != "https://example.org" || Page("https://example.org") != "" {
		t.Error("an address the reader does not know is named or paged")
	}
}

// parsers is every parser of a chart, a list and an index, by a name, an
// address whose recorded answer it reads, and for a parser of two
// answers the address of the second, whose recorded answer goes with it.
func parsers() map[string]parser {
	out := map[string]parser{}
	for _, s := range sites {
		if s.core != nil && s.core.recent != "" {
			out[s.Name+" core"] = parser{address: s.core.recent, parse: func(doc, _ []byte) (int, error) {
				all, err := s.core.read(doc, []store.Place{{Kind: s.core.kinds[0].key, Subject: "base"}})
				return len(all), err
			}}
		}
		for name, k := range s.kinds {
			address := k.address("aave-v3")
			switch {
			case k.chart():
				out[s.Name+" "+name] = parser{address: address, parse: func(doc, _ []byte) (int, error) { p, err := k.parse(doc); return len(p), err }}
			case s.ranks:
				out[s.Name+" "+name] = parser{address: address, parse: func(doc, _ []byte) (int, error) { l, err := parseGeckoTokens(doc); return len(l), err }}
			case k.pair != nil:
				out[s.Name+" "+name] = parser{address: address, with: k.with("aave-v3"), parse: func(doc, with []byte) (int, error) { b, err := k.pair(doc, with); return len(b), err }}
			default:
				out[s.Name+" "+name] = parser{address: address, parse: func(doc, _ []byte) (int, error) { b, err := k.boards(doc); return len(b), err }}
			}
		}
		for i, ix := range s.index {
			name := s.Name + " index " + string(rune('0'+i))
			if ix.pair != nil {
				out[name] = parser{address: ix.address, with: ix.with, parse: func(doc, with []byte) (int, error) {
					l, err := ix.pair(doc, with)
					return len(l.places) + len(l.unread), err
				}}
				continue
			}
			out[name] = parser{address: ix.address, parse: func(doc, _ []byte) (int, error) { l, err := ix.read(doc); return len(l.places) + len(l.unread), err }}
		}
	}
	return out
}

type parser struct {
	address, with string
	parse         func(doc, with []byte) (int, error)
}

// Every parser reads what its API answers, and refuses what is none of
// it with a reason, never a panic.
func TestEveryParserReadsItsAnswerAndRefusesOthers(t *testing.T) {
	for name, p := range parsers() {
		var with []byte
		if p.with != "" {
			with = fixture(t, p.with)
		}
		if n, err := p.parse(fixture(t, p.address), with); err != nil || n == 0 {
			t.Errorf("%s: %d read, %v", name, n, err)
		}
		// What is none of an answer is given as both of a pair.
		for _, doc := range []string{`[]`, `{}`, `null`, `[1,2]`, `{"a":1} {"b":2}`} {
			if n, err := p.parse([]byte(doc), []byte(doc)); err == nil && n > 0 {
				t.Errorf("%s read %d of %s", name, n, doc)
			}
		}
	}
	if _, err := parseLlamaTVL([]byte(`[]`)); !errors.Is(err, errNoSeries) {
		t.Errorf("empty answer: %v", err)
	}
}

// BenchmarkWalkASite times what a collection adds for every site,
// each walked once from its map, from the recorded answers through a
// local server: the parsing and the rules, not the network.
func BenchmarkWalkASite(b *testing.B) {
	a := serve(b)
	a.instead = newNode(b, recordedAt).instead()
	r := a.reader(1)
	// After the newest of the recorded answers, which a day past the
	// clock would make broken ones.
	r.Now = func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	maps := map[string]*store.Map{}
	for _, st := range sites {
		res, err := read(b, r, st.Address, nil, 0)
		if err != nil {
			b.Fatal(err)
		}
		maps[st.Address] = res.Map
	}
	briefs := 0
	for b.Loop() {
		briefs++
		for _, st := range sites {
			res, err := read(b, r, st.Address, maps[st.Address], briefs%remap)
			if err != nil {
				b.Fatal(err)
			}
			maps[st.Address] = res.Map
		}
	}
}

// BenchmarkMapASite times what a collection adds once every remap briefs
// for each site: its index read and its map made again.
func BenchmarkMapASite(b *testing.B) {
	a := serve(b)
	r := a.reader(1)
	for b.Loop() {
		for _, st := range sites {
			m := &store.Map{Mapped: 0}
			var mu sync.Mutex
			fetch := func(address string) ([]byte, error) {
				return st.get(context.Background(), r.Client, &calls{}, m, &mu, recordedAt, address)
			}
			if err := st.remap(fetch, m, remap); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// A protocol's fees at a record is news only when it is an amount worth
// telling: a record of $50 a day is none, the same record of $50 million
// a day is. A day's fees below zero, a correction, counts as none and
// does not fail the place.
func TestASmallNumberIsNoNews(t *testing.T) {
	chart := func(scale float64) []byte {
		var b strings.Builder
		b.WriteString(`{"totalDataChart":[`)
		day := recordedAt.Truncate(24*time.Hour).AddDate(0, 0, -800)
		for i := range 800 {
			v := 10.0
			if i > 795 {
				v = 50
			}
			if i == 400 {
				v = -3
			}
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, "[%d,%g]", day.AddDate(0, 0, i).Unix(), v*scale)
		}
		b.WriteString("]}")
		return []byte(b.String())
	}
	for _, tc := range []struct {
		scale float64
		news  bool
	}{{1, false}, {1e6, true}} {
		doc := chart(tc.scale)
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(doc) }))
		c := sources.Client()
		c.Transport = to{srv}
		fetch := func(address string) ([]byte, error) {
			ans, err := sources.Fetch(context.Background(), c, sources.Call{Address: address})
			return ans.Body, err
		}
		got, _, err := llama.visit(fetch, store.Place{Kind: "protocol-fees", Subject: "small", Name: "Small"}, since, recordedAt)
		srv.Close()
		if err != nil || (len(got) > 0) != tc.news {
			t.Errorf("$%g a day at a record gave %v, %v", 50*tc.scale, got, err)
		}
	}
}

// A move is told only when it starts from no less than the chart's floor,
// as it ends on no less: Phala's 8 operations a week growing to 1,049
// came as a rise of 13012 % on 23 December 2026. The same rise a
// thousand times larger is told, and so is a fall that ends over it.
func TestAMoveFromUnderTheFloorIsNoNews(t *testing.T) {
	const phala = "https://api.ethbeat.org/v1/activity/phala?range=max"
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name         string
		before, week float64
		want         string
	}{
		{"from 8 a week", 8, 1_050, ""},
		{"from 7,000 a week", 7_000, 1_050_000, "Weekly operations on Phala up 573 % in a week"},
		{"a fall to 1,050", 70_000, 1_050, "Weekly operations on Phala falls back under 2,000"},
	} {
		points := make([]point, 0, 800)
		for i := range 800 {
			// Higher once, long before, so the end is no record.
			v := tc.before / 7
			switch {
			case i == 100:
				v = 10_000_000
			case i == 110:
				v = tc.before / 14
			case i >= 791:
				v = tc.week / 7
			}
			points = append(points, point{At: at.Truncate(24*time.Hour).AddDate(0, 0, i-799), Value: v})
		}
		p := store.Place{Kind: "project-activity", Subject: "phala", Name: "Phala"}
		got, mv, err := ethbeat.chart(p, points, at.AddDate(0, 0, -2), at)
		if err != nil || ethbeat.series(p).Address != phala {
			t.Fatal(tc.name, ethbeat.series(p).Address, err)
		}
		var told string
		if len(got) == 1 {
			told = got[0].item.Title
		} else if mv != nil {
			told = mv.bring().item.Title
		}
		if told != tc.want {
			t.Errorf("%s: told %q, want %q", tc.name, told, tc.want)
		}
	}
}

// A queue stands empty at times, and its filling is news: the exit queue
// of staking was under 1,000 ETH on 73 of the 366 days to 23 December
// 2026, and grew from 869 ETH to 97,710 in a week.
func TestAnEmptyQueueThatFillsIsNews(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	points := make([]point, 0, 400)
	for i := range 400 {
		v := 869.0
		switch {
		case i == 20:
			v = 900_000
		case i == 30:
			v = 32
		case i >= 396:
			v = 97_710
		}
		points = append(points, point{At: at.AddDate(0, 0, i-399), Value: v})
	}
	for _, kind := range []string{"exit-queue", "entry-queue"} {
		p := store.Place{Kind: kind, Name: validatorqueue.kinds[kind].name("")}
		got, mv, err := validatorqueue.chart(p, points, at.AddDate(0, 0, -2), at)
		if err != nil || len(got) == 0 && mv == nil {
			t.Errorf("%s growing from 869 ETH to 97,710 is not told, %v", kind, err)
		}
	}
}

// A project's page is named by its slug, which is not always its ID:
// World Chain's link led to a page that is not there, and Tim put the
// right one in its place on 23 December 2026.
func TestAProjectLinksThePageOfItsSlug(t *testing.T) {
	doc, err := testdata.ReadFile("testdata/ethbeat-projects.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ethbeatMap(doc)
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{}
	for _, p := range got.places {
		pages[p.Key()] = ethbeat.series(p).Page
	}
	boards, err := ethbeatBoards(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range boards {
		for _, r := range b.Rows {
			pages[r.Name] = b.RowPage(r.Slug)
		}
	}
	for place, want := range map[string]string{
		"project-tvs/worldchain":      "https://ethbeat.org/scaling/projects/world",
		"project-activity/worldchain": "https://ethbeat.org/scaling/projects/world",
		"World Chain":                 "https://ethbeat.org/scaling/projects/world",
		"project-tvs/optimism":        "https://ethbeat.org/scaling/projects/op-mainnet",
		"project-activity/zksync2":    "https://ethbeat.org/scaling/projects/zksync-era",
		"project-tvs/base":            "https://ethbeat.org/scaling/projects/base",
	} {
		if pages[place] != want {
			t.Errorf("%s links %q, want %q", place, pages[place], want)
		}
	}
	// A slug that is no name in an address is not asked for.
	if p := (ethbeatProjectEntry{ID: "x", Slug: "../y"}).page(); p != "x" {
		t.Errorf("a slug of ../y is named %q", p)
	}
}

// Every chain growthepie and ETHBEAT both have a chart of its use for is
// known as one, by its ID or by the name a finding keeps in About, in their
// lists of December 2026. ZKsync Era is zksync_era on one and zksync2 on the
// other, and Tim merged its two stories by hand on 27 December 2026.
func TestTwoSitesKnowAChainByItsIDOrItsName(t *testing.T) {
	list := func(file string, read func([]byte) (listed, error), st site, kind string) (ids map[string]string) {
		doc, err := testdata.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := read(doc)
		if err != nil {
			t.Fatal(err)
		}
		ids = map[string]string{}
		for _, p := range got.places {
			if p.Kind == kind {
				ids[p.Subject] = store.Named(Finding{Series: store.Series{Values: []float64{1}}}.Item(st.series(p)).About)
			}
		}
		return ids
	}
	here := list("growthepie-master.json", growthepieMap, growthepie, "txcount")
	there := list("ethbeat-projects.json", ethbeatMap, ethbeat, "project-activity")
	names := map[string]bool{}
	for _, name := range there {
		names[name] = true
	}
	byName := 0
	for id, name := range here {
		if _, ok := there[id]; ok {
			continue
		}
		if names[name] {
			byName++
		}
	}
	if here["zksync_era"] == "" || here["zksync_era"] != there["zksync2"] {
		t.Errorf("ZKsync Era is %q on growthepie and %q on ETHBEAT", here["zksync_era"], there["zksync2"])
	}
	if byName != 6 {
		t.Errorf("%d chains are known by their name alone, want 6: %v and %v", byName, here, there)
	}
}

// A walk where one place cannot be read gives what the others found and
// says why on that place, and a place read well again says nothing of
// its failure before. A place the site says is not there leaves the map
// with no failure. A place of a kind this build does not know, from a map
// another build wrote, is left out, never visited.
func TestOnePlaceThatFailsFailsOnlyItself(t *testing.T) {
	a := serve(t)
	gone := ethbeatProject("activity")("doma")
	down := ethbeatProject("tvs")("zora")
	a.broken = map[string]int{gone: http.StatusNotFound, down: http.StatusBadGateway}
	m := &store.Map{Mapped: 0, Places: []store.Place{
		{Kind: "project-activity", Subject: "doma", Name: "Doma", Page: ethbeatProjectPage("doma")},
		{Kind: "project-tvs", Subject: "zora", Name: "Zora", Page: ethbeatProjectPage("zora")},
		{Kind: "tvs", Name: "Value secured by layer 2s", Visited: true, Failed: "it failed before"},
		{Kind: "a-kind-of-another-build", Subject: "x", Name: "X"},
	}}
	res, err := read(t, a.reader(1), ethbeat.Address, m, 1)
	if err != nil {
		t.Fatalf("a walk with one good place failed: %v", err)
	}
	keys := map[string]store.Place{}
	for _, p := range res.Map.Places {
		keys[p.Key()] = p
	}
	if _, ok := keys["project-activity/doma"]; ok || len(keys) != 2 {
		t.Errorf("the map after the walk is %+v", res.Map.Places)
	}
	if p := keys["project-tvs/zora"]; !p.Visited || !strings.Contains(p.Failed, "502") {
		t.Errorf("the place that failed is %+v", p)
	}
	if p := keys["tvs/"]; !p.Visited || p.Failed != "" {
		t.Errorf("the place read well is %+v", p)
	}
	for _, asked := range a.asked {
		if strings.Contains(asked, "a-kind-of-another-build") {
			t.Errorf("asked %s", asked)
		}
	}
	// The walk says where it looked and what each place gave, for the
	// log: the place gone, the one that failed and why, the one read.
	walked := map[string]sources.Visit{}
	findings := 0
	for _, v := range res.Walk {
		walked[v.Place] = v
		findings += v.Findings
	}
	if len(walked) != 3 || !walked["project-activity/doma"].Gone || !strings.Contains(walked["project-tvs/zora"].Failed, "502") ||
		walked["tvs/"].Name != "Value secured by layer 2s" || walked["tvs/"].Failed != "" || findings != len(res.Items) {
		t.Errorf("the walk says %+v, with %d items", res.Walk, len(res.Items))
	}
}

// A map's index that cannot be read leaves the map as it was, says why
// on it, and the walk goes on over it. Only with no map to walk does the
// source fail. An index that only names what no reader reads never fails
// a map.
func TestAnIndexThatCannotBeReadLeavesTheMapAsItWas(t *testing.T) {
	a := serve(t)
	first, err := read(t, a.reader(1), ethbeat.Address, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	a.broken = map[string]int{ethbeatProjects: http.StatusBadGateway}
	res, err := read(t, a.reader(2), ethbeat.Address, first.Map, remap)
	if err != nil {
		t.Fatalf("a walk over the map before failed: %v", err)
	}
	if res.Map.Mapped != 0 || !strings.Contains(res.Map.Unmapped, "502") || len(res.Map.Places) < len(first.Map.Places)-walkSize {
		t.Errorf("the map after a failed remap is mapped %d, %q, %d places", res.Map.Mapped, res.Map.Unmapped, len(res.Map.Places))
	}
	if _, err := read(t, a.reader(3), ethbeat.Address, nil, 0); err == nil {
		t.Error("a site with no map and no index was walked")
	}
	a.broken = map[string]int{ethbeatAPI: http.StatusBadGateway}
	res, err = read(t, a.reader(4), ethbeat.Address, first.Map, remap)
	if err != nil || res.Map.Mapped != remap || res.Map.Unmapped != "" || !slices.Equal(res.Map.Unread, first.Map.Unread) {
		t.Errorf("with its API's list down, the map is %d, %q, %v, %v", res.Map.Mapped, res.Map.Unmapped, res.Map.Unread, err)
	}
}

// A walk whose findings were all brought before brings the move of the
// week that stands out most instead, since the collection drops what it
// has, and only one that stands out, as Tim chose on 16 December 2026.
func TestAWalkOfKnownFindingsBringsOnlyAMoveThatStands(t *testing.T) {
	a := serve(t)
	places := []store.Place{{Kind: "fees-list", Name: "Fees on Ethereum by protocol", Core: true}}
	first, err := read(t, a.reader(5), llama.Address, &store.Map{Mapped: 0, Version: llama.version, Places: places}, 1)
	if err != nil {
		t.Fatal(err)
	}
	brought := map[string]bool{}
	for _, it := range first.Items {
		brought[it.ID] = true
		if strings.Contains(it.Title, "in a week in") && !strings.Contains(it.Title, "far from the rest") {
			t.Fatalf("the first walk had news and still brought a move: %q", it.Title)
		}
	}
	if len(brought) == 0 {
		t.Fatal("the fixture's list has nothing standing out to start from")
	}
	again, err := read(t, a.reader(5), llama.Address, &store.Map{Mapped: 0, Version: llama.version, Places: places}, 1, func(id string) bool { return brought[id] })
	if err != nil {
		t.Fatal(err)
	}
	var fresh []store.Item
	for _, it := range again.Items {
		if !brought[it.ID] {
			fresh = append(fresh, it)
		}
	}
	// The list's weeks moved a few percent, so nothing is brought.
	if len(fresh) != 0 {
		t.Errorf("the second walk brought %+v, a move that is no news", fresh)
	}
}

// coinbaseHoursFile is ETH's hourly candles on Coinbase of the year to 19
// December 2026 12:00 UTC, newest first, as Coinbase gave them at 14:10
// UTC in 30 calls of 300 hours, joined.
const coinbaseHoursFile = "coinbase-hours.json"

// coinbaseUSDTFile is USDT's hourly candles in dollars on Coinbase, newest
// first, see answer.
const coinbaseUSDTFile = "coinbase-usdt-hours.json"

// coinbaseETHBTCFile is ETH's hourly candles in bitcoin on Coinbase,
// newest first, see answer.
const coinbaseETHBTCFile = "coinbase-eth-btc-hours.json"

// recordedHours is the recorded hours of each file, each read once for
// every test.
var recordedHours = map[string]func() ([][]float64, error){
	coinbaseHoursFile:  sync.OnceValues(func() ([][]float64, error) { return hoursFile(coinbaseHoursFile) }),
	coinbaseUSDTFile:   sync.OnceValues(func() ([][]float64, error) { return hoursFile(coinbaseUSDTFile) }),
	coinbaseETHBTCFile: sync.OnceValues(func() ([][]float64, error) { return hoursFile(coinbaseETHBTCFile) }),
}

func hoursFile(name string) ([][]float64, error) {
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		return nil, err
	}
	var rows [][]float64
	return rows, json.Unmarshal(b, &rows)
}

// hoursAsked is the hours of the file name an address asks for, from
// its start to its end, both counted, as Coinbase answers them, or its
// newest 300 when it names none. It runs on the server's goroutine, so
// it gives its error back rather than end the test.
func hoursAsked(t testing.TB, name, address string) ([]byte, error) {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	// Every product of a file asks the same hours, so each answer is
	// made once.
	key := name + " " + q.Get("start") + " " + q.Get("end")
	if b, ok := hoursAnswers.Load(key); ok {
		return b.([]byte), nil
	}
	all, err := recordedHours[name]()
	if err != nil {
		return nil, err
	}
	rows := all[:300]
	if q.Get("start") != "" {
		from, err1 := time.Parse(time.RFC3339, q.Get("start"))
		to, err2 := time.Parse(time.RFC3339, q.Get("end"))
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		rows = nil
		for _, r := range all {
			if at := time.Unix(int64(r[0]), 0); !at.Before(from) && !at.After(to) {
				rows = append(rows, r)
			}
		}
	}
	b, err := json.Marshal(rows)
	if err == nil {
		hoursAnswers.Store(key, b)
	}
	return b, err
}

// hoursAnswers is hoursAsked's answers by the hours asked.
var hoursAnswers sync.Map

// binanceAsked is the recorded candles of the file name cut to what
// address asks, as Binance answers: those whose open time lies from its
// startTime to its endTime, both counted, in milliseconds, the first
// limit of them, or the newest limit when it names no span.
func binanceAsked(name, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil {
		return nil, err
	}
	doc, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		return nil, err
	}
	var rows [][]any
	if err := json.Unmarshal(doc, &rows); err != nil {
		return nil, err
	}
	if q.Get("startTime") == "" {
		return json.Marshal(rows[max(len(rows)-limit, 0):])
	}
	from, err1 := strconv.ParseInt(q.Get("startTime"), 10, 64)
	to, err2 := strconv.ParseInt(q.Get("endTime"), 10, 64)
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	out := [][]any{}
	for _, r := range rows {
		if at := int64(r[0].(float64)); at >= from && at <= to && len(out) < limit {
			out = append(out, r)
		}
	}
	return json.Marshal(out)
}
