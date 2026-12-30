package data

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// spikeClient asks the recorded APIs, the base fee's hours of the 30
// days to 21 December 2026 among them, and the receipts of the three
// blocks that burned the most in the spike of 4 December, with what
// names their contracts, events and tokens, recorded on 22 December
// 2026. The receipts are cut to what the trace reads: the logs of the
// transactions to the four contracts it tells, without their data, and
// of the rest none. Each node answers alike.
func spikeClient(t *testing.T) *apis {
	t.Helper()
	a := serve(t)
	read := func(name string) string {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	hours := read("ultrasound-base-fee-hours.json")
	receipts := map[string]string{}
	for _, bl := range spikeTopBlocks {
		receipts[fmt.Sprintf("0x%x", bl.Number)] = read(fmt.Sprintf("node-receipts-%d.json", bl.Number))
	}
	coins, events := read("llama-coins-spike.json"), read("sourcify-events.json")
	var code map[string]json.RawMessage
	if err := json.Unmarshal([]byte(read("sourcify-spike.json")), &code); err != nil {
		t.Fatal(err)
	}
	a.instead = func(address string) (int, string, bool) {
		switch {
		case address == ultrasoundFees:
			return 0, hours, true
		case slices.ContainsFunc(receiptNodes, func(node string) bool { return strings.HasPrefix(address, node+"/ ") }):
			for tag, body := range receipts {
				if strings.Contains(address, `"params":["`+tag+`"]`) {
					return 0, body, true
				}
			}
			return 0, `{"jsonrpc":"2.0","id":1,"result":[]}`, true
		case strings.HasPrefix(address, llamaPrices+"ethereum:0xd1c6aca7ea7ed44e1873dafa054c28ceb690c7eb,"):
			return 0, coins, true
		case strings.HasPrefix(address, sourcifyEvents):
			return 0, events, true
		case strings.HasPrefix(address, "https://sourcify.dev/server/v2/contract/1/"):
			contract, _, _ := strings.Cut(strings.TrimPrefix(address, "https://sourcify.dev/server/v2/contract/1/"), "?")
			if answer, ok := code[contract]; ok && string(answer) != "null" {
				return 0, string(answer), true
			}
			return 404, "", true
		}
		return 0, "", false
	}
	return a
}

// The base fee's spike of 4 December 2026 is read with its hours side by
// side: the hours over ten times the usual hour, ETH on Coinbase in each,
// the day's trading on the DEXs, and what burned the most, as the user
// asked on 21 December 2026 that the app link them itself. The page
// says what happened when, never why.
func TestASpikeIsReadWithItsHours(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	if page.URL != ultrasoundPage || page.Title != "The hours of the base fee's spike on 4 December 2026" {
		t.Errorf("the breakdown links %s titled %q", page.URL, page.Title)
	}
	hours, _, _ := strings.Cut(page.Text, "\nTransaction by transaction")
	keptApart(t, hours, page.Numbers)
	for _, want := range []string{
		"it was over 10 times its usual hour, the median of the last 30 days, 0.12 gwei, in 10 hours: 18:00 1.89 gwei,",
		"23:00 192 gwei, 00:00 on 5 December 23.5 gwei, 01:00 on 5 December 27.2 gwei, 02:00 on 5 December 10.3 gwei, 03:00 on 5 December 3.44 gwei. Its highest, 192 gwei in the hour from 23:00, was 1,631 times its usual hour.",
		"ETH on Coinbase in those hours, from the close of the hour before: 18:00 -0.7 % to $1,539.05,",
		"22:00 -6.3 % to $1,405.73, 23:00 +0.6 % to $1,413.68, 00:00 on 5 December -1.5 % to $1,392.50,",
		"Its largest move in an hour from 00:00 on 4 December to 04:00 on 5 December was -6.3 % in the hour from 22:00, one of the hours of the spike.",
		"Trading volume of the DEXs on Ethereum on 4 December 2026, on DefiLlama: $3.8 billion, 2.47 times the median day of the 30 days before, $1.54 billion.",
		"Of the blocks that burned the most ETH in the last 30 days, on ultrasound.money, 10 were mined on 4 December 2026: block 26559992 at 23:10, 17.6 ETH,",
		"What burned the most over the whole of the last 30 days, not only the hours of the spike: 1. Tether: USDT Stablecoin (0xdac17f958d2ee523a2206206994597c13d831ec7),",
		"The contract 0x3727c31d4d4c5270290ffb20c4c358c84c0792c9, which it does not name",
	} {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
	for _, want := range spikeTrace("eth.drpc.org") {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
	for _, never := range []string{"because", "caused", "due to"} {
		if strings.Contains(strings.ToLower(page.Text), never) {
			t.Errorf("the breakdown says %q, a cause no page shows:\n%s", never, page.Text)
		}
	}
}

// spikeTrace is what the page says of the three blocks of 4 December
// 2026 that burned the most, read from node: what their gas was used
// on, by what free sources name it, and what it did. The contract that
// used the most gas in all three is named nowhere, and is told by what
// its transactions made others log: Aave's Pool V3 logged
// LiquidationCall 16 times, which is what tells the story of the hour
// after ETH fell, as the user said on 22 December 2026. A contract told
// before is named again by its name alone.
func spikeTrace(node string) []string {
	return []string{
		"Transaction by transaction, the 3 blocks of 4 December 2026 that burned the most ETH, read from " + node + ": block 26559992 at 23:10, 252 transactions using 57.3 million gas, block 26560013 at 23:14, 222 transactions using 59.9 million gas, block 26559991 at 23:10, 219 transactions using 59.9 million gas. The contracts their transactions used the most gas on, the most first:",
		" 1. The contract 0xd1c6aca7ea7ed44e1873dafa054c28ceb690c7eb, whose code Sourcify does not have, in all 3 blocks: 8 transactions from 5 accounts used 23.6 million gas. In them Aave: Pool V3 (0x87870bca3f3fd6335c3f4ce8392d69350b4fa4e2), as ultrasound.money names it, logged ReserveDataUpdated 32 times, PoolManager (0x000000000004444c5dc75cb358380d2e3de08a90), the name of its verified code on Sourcify, logged Swap 25 times, Aave: Pool V3 logged LiquidationCall 16 times, the token WETH (0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2) logged Withdrawal 11 times and FluidLiquidityProxy (0x52aa899454998be5b000ad077a46bbe360f4e497), the name of its verified code on Sourcify, a proxy for the code of FluidLiquidityDummyImpl, logged LogOperate 10 times. They moved the tokens USDC, WETH, USDT, WBTC, cbBTC and aEthcbBTC, as DefiLlama names them.",
		" 2. Diamond (0xb300000b72deaeb607a12d5f54773d1c19c7028d), the name of its verified code on Sourcify, in 2 of the 3 blocks: 5 transactions from 3 accounts used 12.8 million gas, and 2 of them failed. In them PoolManager logged Swap 7 times,",
		"the contract 0x3d90f66b534dd8482b181e24655a9e8265316be9 logged an event Sourcify's list does not name, 0xe5b9f85c, 3 times,",
		" 3. The contract 0xbe0f8bf5a5f1e9d63c48e32597a2b74e23aa58bd, whose code Sourcify does not have, in all 3 blocks: 6 transactions from 4 accounts used 8.78 million gas. In them the token WETH logged Withdrawal 7 times,",
		" 4. Bot (0x51c72848c68a965f66fa7a88855f9f7784502a7f), the name of its verified code on Sourcify, in all 3 blocks: 34 transactions from 30 accounts used 8.03 million gas.",
	}
}

// When the first node does not answer, the receipts come from the
// next, so no one service decides whether the page says what the
// spike's gas was used on, as the user asked on 21 December 2026.
func TestASpikeReadsItsReceiptsOnTheNextNodeWhenOneFails(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	recorded := a.instead
	a.instead = func(address string) (int, string, bool) {
		if strings.HasPrefix(address, receiptNodes[0]) {
			return 429, "", true
		}
		return recorded(address)
	}
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	for _, want := range spikeTrace("rpc.mevblocker.io") {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
}

// When no block can be read and no name is given, the page says the
// hours of the spike as before, and of its blocks only what
// ultrasound.money lists.
func TestASpikeWithNoBlockReadSaysTheRest(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	recorded := a.instead
	a.instead = func(address string) (int, string, bool) {
		if slices.ContainsFunc(receiptNodes, func(node string) bool { return strings.HasPrefix(address, node) }) {
			return 429, "", true
		}
		return recorded(address)
	}
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	if strings.Contains(page.Text, "Transaction by transaction") {
		t.Errorf("the breakdown tells blocks it could not read:\n%s", page.Text)
	}
	if !strings.Contains(page.Text, "block 26559992 at 23:10, 17.6 ETH") {
		t.Errorf("the breakdown lost the blocks ultrasound.money lists:\n%s", page.Text)
	}
}

// When Coinbase does not answer, ETH's hours come from Kraken, so no one
// exchange decides whether the page says how ETH moved, as the user
// asked on 21 December 2026 that no source be the only one.
func TestASpikeReadsETHOnKrakenWhenCoinbaseFails(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	hours := a.instead
	a.instead = func(address string) (int, string, bool) {
		if strings.HasPrefix(address, "https://api.exchange.coinbase.com/") {
			return 503, "", true
		}
		return hours(address)
	}
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of the spike")
	}
	if !strings.Contains(page.Text, "ETH on Kraken in those hours, from the close of the hour before: 18:00 ") {
		t.Errorf("the breakdown does not read ETH on Kraken:\n%s", page.Text)
	}
}

// One hour over the line, within its day, is said as one hour, and ETH's
// largest move as that day's, as on 13 December 2026.
func TestASpikeOfOneHour(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}
	page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages)
	if !ok {
		t.Fatal("no breakdown of 13 December")
	}
	for _, want := range []string{" in 1 hour: ", " Its largest move in an hour that day was "} {
		if !strings.Contains(page.Text, want) {
			t.Errorf("the breakdown does not say %q:\n%s", want, page.Text)
		}
	}
}

// A spike older than the base fee's 30 days of hours has no hours to
// lay out, so research goes on without a breakdown, as it did before.
func TestASpikeOutOfTheHoursHasNoBreakdown(t *testing.T) {
	t.Parallel()
	a := spikeClient(t)
	it := store.Item{Kind: "finding", Place: "base_fee/ethereum", URL: "https://ultrasound.money", At: time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)}
	if page, ok := lastPage(breakdownOf(context.Background(), breakdownClient(a), it, askedOn).Pages); ok {
		t.Errorf("a breakdown of a day out of the hours: %+v", page)
	}
}

// What ultrasound.money, Coinbase, DefiLlama, the nodes and Sourcify
// answer is untrusted: an answer of any shape reads as a part
// of the page or as none, and never panics.
func FuzzSpikeAnswers(f *testing.F) {
	for _, name := range []string{"ultrasound-base-fee-hours.json", "ultrasound-grouped.json", "llama-coins-spike.json", "sourcify-events.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`{"d30":[{"timestamp":"2026-12-04T23:00:00Z","wei":1e300}]}`))
	f.Add([]byte(`{"totalDataChart":[[1796342400,-1],[1e300,5]]}`))
	f.Add([]byte(`[[1796342400,1,2,3,4,5],[1796346000,1,2,3,0,5]]`))
	f.Add([]byte(`{"result":[{"blockNumber":"0x19545f8","from":"0x0000000000000000000000000000000000000001","to":"0xD1C6ACA7EA7ED44E1873DAFA054C28CEB690C7EB","gasUsed":"0xffffffffffffffff","status":"0x0","logs":[{"address":"0x87870bca3f3fd6335c3f4ce8392d69350b4fa4e2","topics":["0xe413a321e8681d831f4dbccbca790d2952b56f977908e45be37335533e005286"]},{"address":"0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48","topics":["0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef","0x","0x"]},{"topics":[]}]},{"to":null}],"coins":{"ethereum:0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48":{"symbol":"US;DC"}},"compilation":{"name":"x\u0000"},"proxyResolution":{"isProxy":true,"implementations":[{"name":"PoolInstance"}]}}`))
	f.Add([]byte(`{"leaderboards":{"leaderboard7d":[{"name":"\u0000x","address":"0xZZ","fees":1e30}]},"burnRecords":{"d7":[{"minedAt":"2026-12-04T23:10:23Z","baseFeeSum":1e18,"blockNumber":1}]}}`))
	day := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, body []byte) {
		hours, usual := spikeHours(body, day)
		if len(hours) > 0 {
			_ = feeHoursText(&parts{}, hours, usual, day)
		}
		hours = []point{{At: day.Add(23 * time.Hour), Value: 192}}
		closes, _ := ethHours(body, func(string) ([]byte, error) { return body, nil }, day)
		_ = ethHoursText(&parts{}, closes, "Kraken", hours, day)
		_ = dexDayText(&parts{}, body, day)
		blocks, board, span := spikeBlocks(body, day)
		_ = burnersText(&parts{}, blocks, board, span, day)
		answer := func(string) ([]byte, error) { return body, nil }
		_ = traceText(answer, func(string, []byte) ([]byte, error) { return body, nil }, spikeTopBlocks, burnerNames(board), day)
	})
}

// spikeTopBlocks is the three blocks that burned the most on 4 December
// 2026, as ultrasound.money listed them on 21 December.
var spikeTopBlocks = []ultrasoundBlock{
	{MinedAt: time.Date(2026, 12, 4, 23, 10, 23, 0, time.UTC), Number: 26559992, Burned: 17.552952892379604e18},
	{MinedAt: time.Date(2026, 12, 4, 23, 14, 35, 0, time.UTC), Number: 26560013, Burned: 16.365876442816454e18},
	{MinedAt: time.Date(2026, 12, 4, 23, 10, 11, 0, time.UTC), Number: 26559991, Burned: 16.282903794472173e18},
}
