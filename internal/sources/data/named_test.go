package data

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ledger is Ethereum in the tests of what a story names: the transfers of its
// coins, a transaction each unless they share its hash, and the transactions
// that moved none.
type ledger struct {
	moves []ledgerMove
	// value is the ETH a transaction moved by itself, and failed those that
	// did not go through.
	value  map[string]float64
	failed map[string]bool
	// supply is how much of coin 1 there is at the end, and held how much of
	// it an account has.
	supply float64
	held   map[string]float64
	// silent says how a node gives nothing for the logs, "" for never.
	silent string
	// investors is DefiLlama's list of protocols and what each holds.
	investors map[string]string
}

// ledgerMove is much of the coin, by its number, sent in transaction tx by
// the account by.
type ledgerMove struct {
	at       time.Time
	tx, by   string
	coin     int
	from, to string
	much     float64
}

// The coins of the ledger: a dollar, a coin worth $2,000 and one that takes
// the dollar's name and that DefiLlama has no price for.
const ledgerPrices = `"%[1]s1":{"symbol":"USDC","price":1,"decimals":6,"confidence":0.99},"%[1]s2":{"symbol":"WETH","price":2000,"decimals":6,"confidence":0.99}`

func ledgerCoin(i int) string { return account("c", int64(i)) }
func ledgerTx(i int64) string { return fmt.Sprintf("0x%064x", i) }
func blockOf(at time.Time) int64 {
	return blockNumber + int64(at.Sub(blockAt)/(12*time.Second))
}
func padded(address string) string { return "0x" + strings.Repeat("0", 24) + address[2:] }

func (l ledger) log(m ledgerMove) map[string]any {
	n, _ := big.NewFloat(m.much * 1e6).Int(nil)
	return map[string]any{"address": ledgerCoin(m.coin), "topics": []string{transferEvent, padded(m.from), padded(m.to)}, "data": fmt.Sprintf("0x%064x", n), "blockNumber": fmt.Sprintf("0x%x", blockOf(m.at)), "transactionHash": m.tx}
}

// one answers one call.
func (l ledger) one(method string, params []json.RawMessage) any {
	var first string
	_ = json.Unmarshal(params[0], &first)
	of := slices.DeleteFunc(slices.Clone(l.moves), func(m ledgerMove) bool { return m.tx != first })
	switch method {
	case "eth_getBlockByNumber":
		n := blockOf(ledgerNow)
		if first != "latest" {
			n, _ = strconv.ParseInt(first[2:], 16, 64)
		}
		return map[string]any{"number": fmt.Sprintf("0x%x", n), "timestamp": fmt.Sprintf("0x%x", blockAt.Add(time.Duration(n-blockNumber)*12*time.Second).Unix())}
	case "eth_getTransactionReceipt":
		if len(of) == 0 {
			return nil
		}
		logs, status := []any{}, "0x1"
		if l.failed[first] {
			status = "0x0"
		} else if l.value[first] == 0 {
			for _, m := range of {
				logs = append(logs, l.log(m))
			}
		}
		return map[string]any{"blockNumber": fmt.Sprintf("0x%x", blockOf(of[0].at)), "from": of[0].by, "to": of[0].to, "status": status, "logs": logs}
	case "eth_getTransactionByHash":
		if len(of) == 0 {
			return nil
		}
		wei, _ := new(big.Float).Mul(big.NewFloat(l.value[first]), big.NewFloat(1e18)).Int(nil)
		return map[string]any{"hash": first, "from": of[0].by, "to": of[0].to, "input": "0x", "value": fmt.Sprintf("0x%x", wei)}
	case "eth_getCode":
		if strings.HasPrefix(first, "0xb") {
			return "0x60"
		}
		return "0x"
	case "eth_call":
		var call struct{ Data string }
		_ = json.Unmarshal(params[0], &call)
		x := l.supply
		if strings.HasPrefix(call.Data, balanceCall) {
			x = l.held["0x"+call.Data[len(call.Data)-40:]]
		}
		n, _ := big.NewFloat(x * 1e6).Int(nil)
		return fmt.Sprintf("0x%064x", n)
	case "eth_getLogs":
		var ask struct {
			Topics    []*string
			Address   string
			FromBlock string
			ToBlock   string
		}
		_ = json.Unmarshal(params[0], &ask)
		from, _ := strconv.ParseInt(ask.FromBlock[2:], 16, 64)
		to, _ := strconv.ParseInt(ask.ToBlock[2:], 16, 64)
		out := []any{}
		for _, m := range l.moves {
			n := blockOf(m.at)
			is := func(i int, address string) bool {
				return len(ask.Topics) <= i || ask.Topics[i] == nil || *ask.Topics[i] == padded(address)
			}
			if n >= from && n <= to && (ask.Address == "" || ask.Address == ledgerCoin(m.coin)) && is(1, m.from) && is(2, m.to) {
				out = append(out, l.log(m))
			}
		}
		return out
	}
	return nil
}

// serve is serve with the ledger behind the nodes, and DefiLlama's prices and
// lists.
func (l ledger) serve(t testing.TB) *http.Client {
	t.Helper()
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		for _, node := range append(slices.Clone(receiptNodes), logNode, chainNodes["arbitrum"].node) {
			body, ok := strings.CutPrefix(address, node+"/ ")
			if !ok {
				if body, ok = strings.CutPrefix(address, node+" "); !ok {
					continue
				}
			}
			var asks []struct {
				ID     int               `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal([]byte(body), &asks); err != nil {
				t.Errorf("the node was asked %q: %v", body, err)
			}
			out := []map[string]any{}
			for _, k := range asks {
				if k.Method == "eth_getLogs" && l.silent != "" {
					out = append(out, map[string]any{"id": k.ID, "error": map[string]any{"code": -32000, "message": l.silent}})
					continue
				}
				out = append(out, map[string]any{"id": k.ID, "result": l.one(k.Method, k.Params)})
			}
			b, err := json.Marshal(out)
			if err != nil {
				t.Error(err)
			}
			return 0, string(b), true
		}
		coins := "ethereum:" + account("c", 0)[:41]
		switch {
		case strings.HasPrefix(address, "https://coins.llama.fi/") && strings.Contains(address, "arbitrum:"):
			return 0, `{"coins":{` + fmt.Sprintf(ledgerPrices, "arbitrum:"+account("c", 0)[:41]) + `}}`, true
		case strings.HasPrefix(address, "https://coins.llama.fi/") && strings.HasSuffix(address, "coingecko:ethereum"):
			return 0, `{"coins":{"coingecko:ethereum":{"symbol":"ETH","price":1500,"confidence":0.99}}}`, true
		case strings.HasPrefix(address, "https://coins.llama.fi/"):
			return 0, `{"coins":{` + fmt.Sprintf(ledgerPrices, coins) + `}}`, true
		case address == growthepieLabels:
			return 0, `{"data":{"types":["address","chain_id","name","owner_project_clear","usage_category"],"data":[["` + account("a", 9) + `","eip155:1","Hot Wallet","Big Exchange","cex"]]}}`, true
		case l.investors[address] != "":
			return 0, l.investors[address], true
		}
		return 0, "", false
	}
	c := sources.Client()
	c.Transport = to{a.Server}
	return c
}

var ledgerNow = time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)

// inDecember is a time of that day of December 2026.
func inDecember(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }

// What a story names is read on the chain, and told only as the chain has it.
// A post had $16 million go to an address that got $2.6 million, and an
// article on one bridge linked two transactions of a coin it never names,
// reports of 21 and 28 December 2026.
func TestWhatAStoryNamesIsReadOnTheChain(t *testing.T) {
	t.Parallel()
	thief, next, victim, bot := account("a", 1), account("a", 2), account("a", 3), account("a", 4)
	exchange, pool, none := account("a", 9), account("b", 1), noAccount
	cut := cutAddresses
	for _, tc := range []struct {
		name string
		l    ledger
		item store.Item
		note string
		said []string
		how  string
	}{
		{name: "an address in a post, what came and where it went",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 2_600_000},
				{at: inDecember(9, 12), tx: ledgerTx(2), by: thief, coin: 1, from: thief, to: next, much: 2_500_000},
				{at: inDecember(11, 12), tx: ledgerTx(3), by: thief, coin: 1, from: thief, to: exchange, much: 100_000},
				// Dust, a coin that only takes the dollar's name, and one
				// coin for another are none of it.
				{at: inDecember(12, 1), tx: ledgerTx(4), by: bot, coin: 1, from: bot, to: thief, much: 0.01},
				{at: inDecember(12, 2), tx: ledgerTx(5), by: bot, coin: 3, from: bot, to: thief, much: 9_000_000},
				{at: inDecember(13, 3), tx: ledgerTx(6), by: thief, coin: 1, from: thief, to: pool, much: 40_000},
				{at: inDecember(13, 3), tx: ledgerTx(6), by: thief, coin: 2, from: pool, to: thief, much: 20},
			}},
			item: store.Item{Text: "$16M was sent to Ethereum via a bridge, to the following destination address: " + "0xA" + thief[3:] + " https://t.co/x"},
			said: []string{"On Ethereum the address " + cut(thief) + ", which the story names, received 2.6 million USDC from " + cut(victim) + " on 9 December 2026. It sent 2.6 million USDC, most of it to " + cut(next) + " between 9 and 11 December 2026."},
			how:  sendersRead},
		{name: "coins it fetched itself did not come from others",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: thief, coin: 1, from: pool, to: thief, much: 50_000},
				{at: inDecember(9, 11), tx: ledgerTx(2), by: thief, coin: 1, from: thief, to: exchange, much: 50_000},
			}},
			item: store.Item{Text: "The wallet is " + thief + "."},
			said: []string{"On Ethereum the address " + cut(thief) + ", which the story names, sent 50,000 USDC to Hot Wallet of Big Exchange (" + cut(exchange) + ") on 9 December 2026."},
			how:  sendersRead},
		{name: "a transaction linked, of a coin the story names",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 2, from: none, to: thief, much: 5_000},
				{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 1, from: victim, to: pool, much: 30_000},
			}},
			item: store.Item{Title: "5,000 WETH made out of nothing", Links: []string{"https://etherscan.io/tx/" + ledgerTx(7) + "#eventlog"}},
			said: []string{"On Ethereum the transaction " + cutHash(ledgerTx(7)) + ", which the story names, was made on 18 December 2026 at 19:00 UTC by " + cut(bot) + ". In it " + cut(thief) + " received 5,000 WETH (newly made), and the contract " + cut(pool) + " received 30,000 USDC."},
			how:  sendersRead},
		{name: "a transaction linked, of a coin the story does not name",
			l:    ledger{moves: []ledgerMove{{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 2, from: victim, to: thief, much: 5_000}}},
			item: store.Item{Title: "The TAC bridge was drained", Links: []string{"https://etherscan.io/tx/" + ledgerTx(7)}},
			how:  sendersRead},
		{name: "a plain transfer of ETH, on the chain of its explorer",
			l:    ledger{moves: []ledgerMove{{at: inDecember(21, 11), tx: ledgerTx(8), by: victim, to: thief}}, value: map[string]float64{ledgerTx(8): 8_426}},
			item: store.Item{Text: "8,426 ETH came back.", Links: []string{"https://arbiscan.io/tx/" + ledgerTx(8)}},
			said: []string{"On Arbitrum the transaction " + cutHash(ledgerTx(8)) + ", which the story names, was made on 21 December 2026 at 11:00 UTC by " + cut(victim) + ". In it " + cut(thief) + " received 8,426 ETH (worth $12.6 million then)."},
			how:  sendersRead},
		{name: "a transaction that failed, in the note",
			l:    ledger{moves: []ledgerMove{{at: inDecember(21, 11), tx: ledgerTx(9), by: victim, coin: 1, from: victim, to: thief, much: 9_000}}, failed: map[string]bool{ledgerTx(9): true}},
			note: "Is it " + ledgerTx(9) + "?",
			said: []string{"On Ethereum the transaction " + cutHash(ledgerTx(9)) + ", which the story names, was made on 21 December 2026 at 11:00 UTC by " + cut(victim) + ". It failed, so it moved nothing."},
			how:  sendersRead},
		{name: "a node that does not say is not told as nothing",
			l: ledger{silent: "query timeout", moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 2_600_000},
			}},
			item: store.Item{Text: "It went to " + thief + " and in " + ledgerTx(1)},
			said: []string{"On Ethereum the transaction " + cutHash(ledgerTx(1)) + ", which the story names, was made on 9 December 2026 at 10:00 UTC by " + cut(victim) + ". In it " + cut(thief) + " received 2.6 million USDC."},
			how:  sendersInPart},
		{name: "nothing named", item: store.Item{Title: "Fees fell", URL: "https://farcaster.xyz/~/conversations/" + thief}},
		{name: "a transaction no node knows", item: store.Item{Text: "See " + ledgerTx(5)}, how: sendersNoAnswer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			said, how := OnChain(context.Background(), tc.l.serve(t), []store.Item{tc.item}, tc.note)
			if want := strings.Join(tc.said, "\n"); said != want || how != tc.how {
				t.Errorf("said, %s:\n%s\nwant, %s:\n%s", how, said, tc.how, want)
			}
		})
	}
}

// Which chain what a story names is on is read from its link or from the
// words before it, and one on a chain the app does not read is left out: an
// address of a theft on Base was said beside one on Ethereum, in the
// Coinbase theft of 26 December 2026.
func TestWhereWhatAStoryNamesIs(t *testing.T) {
	t.Parallel()
	a, b, c := account("a", 1), account("a", 2), account("a", 3)
	for _, tc := range []struct {
		name string
		item store.Item
		want []handle
	}{
		{"two chains in a post", store.Item{Text: "Ethereum｜401,992.28 USDC " + a + " Base｜150,985 USDC " + b}, []handle{{"ethereum", a, false}}},
		{"a coin by its chain, and a cast", store.Item{Text: "3.50B ethereum:" + a + " minted", URL: "https://farcaster.xyz/~/conversations/" + b}, nil},
		{"an explorer the app does not know", store.Item{Text: "In " + ledgerTx(1), Links: []string{"https://explorer.tac.build/tx/" + ledgerTx(1)}}, nil},
		{"a link alone", store.Item{Links: []string{"https://eth.blockscout.com/address/" + a, "https://etherscan.io/token/" + b + "?a=" + c, "https://arkm.com/explorer/address/" + c}}, []handle{{"ethereum", a, true}, {"ethereum", c, true}}},
		{"in the words and in a link", store.Item{Text: "Look at " + a + ".", Links: []string{"https://etherscan.io/address/" + a}}, []handle{{"ethereum", a, false}}},
		{"an address of another chain", store.Item{Links: []string{"https://arbiscan.io/address/" + a, "https://arbiscan.io/tx/" + ledgerTx(1)}}, []handle{{"arbitrum", ledgerTx(1), true}}},
		{"longer than an address", store.Item{Text: a + "ff and 0x" + a[2:] + a[2:]}, nil},
		{"the most of each", store.Item{Text: strings.Join([]string{account("a", 1), account("a", 2), account("a", 3), account("a", 4)}, " , ")}, []handle{{"ethereum", a, false}, {"ethereum", b, false}, {"ethereum", c, false}}},
	} {
		if got := handlesOf(wordsOf([]store.Item{tc.item}, "")); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Who made a fund larger is told, with whose account it is where one investor
// of DefiLlama's list got as much: Grove had bought half a billion dollars of
// BUIDL in the month before 28 December 2026, and the story told its place
// among the fees. What was made for one who passed it on is the other's.
func TestWhoMadeAFundLarger(t *testing.T) {
	t.Parallel()
	grove, other, desk, small := account("a", 1), account("a", 2), account("a", 3), account("a", 4)
	summary := `{"displayName":"Big Fund","category":"RWA","chains":["Ethereum","Base"]}`
	pools := `{"data":[{"chain":"Base","project":"big-fund","tvlUsd":9e9,"underlyingTokens":["` + ledgerCoin(9) + `"]},{"chain":"Ethereum","project":"big-fund","tvlUsd":1e9,"underlyingTokens":["` + strings.ToUpper(ledgerCoin(1)[2:3]) + `"]},{"chain":"Ethereum","project":"big-fund","tvlUsd":1e8,"underlyingTokens":["` + ledgerCoin(1) + `"]}]}`
	days := func(name string, was, is float64) string {
		return fmt.Sprintf(`{"name":%q,"chainTvls":{"Ethereum":{"tokensInUsd":[{"date":%d,"tokens":{"USDC":%f}},{"date":%d,"tokens":{"USDC":%f}}]}}}`, name, inDecember(1, 0).AddDate(0, 0, -10).Unix(), was, inDecember(27, 0).Unix(), is)
	}
	bought := []ledgerMove{
		{at: inDecember(4, 10), tx: ledgerTx(1), by: grove, coin: 1, from: noAccount, to: grove, much: 300e6},
		{at: inDecember(26, 10), tx: ledgerTx(2), by: grove, coin: 1, from: noAccount, to: grove, much: 200e6},
		{at: inDecember(10, 10), tx: ledgerTx(3), by: desk, coin: 1, from: noAccount, to: desk, much: 560e6},
		{at: inDecember(12, 10), tx: ledgerTx(4), by: desk, coin: 1, from: desk, to: other, much: 560e6},
		{at: inDecember(13, 10), tx: ledgerTx(5), by: small, coin: 1, from: noAccount, to: small, much: 5e6},
	}
	lines := cutAddresses(other) + " made about 53 % of the rise in the size of the fund: on 12 December 2026 what it held of USDC went from $42 million to $602 million.\n" +
		"Grove Finance (" + cutAddresses(grove) + ") made about 47 % of the rise in the size of the fund: between 4 and 26 December 2026 what it held of USDC went from none to $500 million."
	size := "The fees DefiLlama counts for a fund go with its size. On Ethereum its coin USDC went from $240 million to $1.3 billion in the 30 days to 28 December 2026."
	for _, tc := range []struct {
		name, title, summary string
		moves                []ledgerMove
		supply               float64
		silent               string
		size, who, how       string
	}{
		{"a place among the fees", "Big Fund enters the top 10 of fees paid on Ethereum in RWA, from 11th", summary, bought, 1305e6, "", size, lines, sendersRead},
		{"it hardly grew", "Big Fund enters the top 10 of fees paid on Ethereum in RWA, from 11th", summary, bought[4:], 1305e6, "", "", "", sendersOtherwise},
		{"it grew and the fees fell", "Big Fund down 40 % in 30 days in fees paid on Ethereum in RWA", summary, bought, 1305e6, "", "", "", sendersOtherwise},
		{"the node does not say", "Big Fund enters the top 10 of fees paid on Ethereum in RWA, from 11th", summary, bought, 1305e6, "busy", "", "", sendersNoAnswer},
		{"no fund", "Big Fund enters the top 10 of fees paid on Ethereum in Lending, from 11th", strings.Replace(summary, "RWA", "Lending", 1), bought, 1305e6, "", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := ledger{moves: tc.moves, supply: tc.supply, silent: tc.silent, held: map[string]float64{grove: 500e6, other: 602e6}, investors: map[string]string{
				summaryOf("protocol-fees", "big-fund"): tc.summary,
				llamaPools:                             pools,
				llamaAll:                               `[{"slug":"grove-finance","category":"Onchain Capital Allocator","chainTvls":{"Ethereum":7e8}},{"slug":"calm-fund","category":"RWA","chainTvls":{"Ethereum":8e8}},{"slug":"too-small","category":"RWA","chainTvls":{"Ethereum":1e6}},{"slug":"a-dex","category":"Dexs","chainTvls":{"Ethereum":9e9}}]`,
				"https://api.llama.fi/protocol/grove-finance": days("Grove Finance", 0, 500e6),
				"https://api.llama.fi/protocol/calm-fund":     days("Calm Fund", 100e6, 101e6),
			}}
			got := Breakdown(context.Background(), l.serve(t), store.Item{Kind: "finding", Place: "fees-category/RWA/Big Fund", URL: "https://defillama.com/fees/chain/ethereum", Title: tc.title, At: inDecember(28, 0)})
			if got.Course.Text != tc.size || got.Who != tc.who || got.Senders != tc.how {
				t.Errorf("%s\n%s\n%s\nwant\n%s\n%s\n%s", got.Senders, got.Course.Text, got.Who, tc.how, tc.size, tc.who)
			}
		})
	}
}

// Whatever the nodes and DefiLlama answer, nothing falls over, and an address
// is never told whole.
func FuzzNamedAnswers(f *testing.F) {
	f.Add(`[{"id":0,"result":{"number":"0x1965db7","timestamp":"0x6950d0c0"}}]`, `{"coins":{}}`)
	f.Add(`[{"id":0,"result":{"blockNumber":"0x1","from":"`+account("a", 1)+`","to":null,"status":"0x1","value":"0x1","logs":[{"address":"`+ledgerCoin(1)+`","topics":["`+transferEvent+`","`+padded(account("a", 2))+`","`+padded(account("a", 3))+`"],"data":"0xff"}]}}]`, `{"coins":{"ethereum:`+ledgerCoin(1)+`":{"symbol":"A","price":1e300,"decimals":0,"confidence":1}}}`)
	f.Add(`[{"id":0,"result":[{"address":"x","topics":["y"],"data":"z"}]}]`, `[]`)
	f.Add(`[{"id":0,"error":{"message":"limit"}}]`, ``)
	f.Fuzz(func(t *testing.T, node, llama string) {
		wait := func(time.Duration) error { return context.Canceled }
		post := func(string, []byte) ([]byte, error) { return []byte(node), nil }
		r := namedReader{get: func(string) ([]byte, error) { return []byte(llama), nil }, asks: map[string]nodeAsk{"ethereum": asksOf("ethereum", post, wait)}, logs: nodeAsker(post, logNode, 0, wait)}
		for _, h := range []handle{{"ethereum", ledgerTx(1), false}, {"ethereum", account("a", 1), false}} {
			line, _ := r.transaction(h)
			if !h.tx() {
				line, _ = r.address(h)
			}
			if wholeAddress.MatchString(line) || strings.Contains(line, "\n") {
				t.Errorf("told %q", line)
			}
		}
		says, _ := r.fund(func(string, int64) ([]byte, error) { return []byte(llama), nil }, ledgerCoin(1), store.Item{At: inDecember(28, 0)})
		if wholeAddress.MatchString(says.who + says.size) {
			t.Errorf("told %q", says.who)
		}
		fundCoin([]byte(llama), "big-fund")
		investorGrew([]byte(llama), "USDC", inDecember(1, 0), inDecember(28, 0))
	})
}
