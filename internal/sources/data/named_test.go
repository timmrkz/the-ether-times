package data

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/engine/num"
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
	// down is the status a node answers with in place of an answer, and calls
	// counts what each node was asked, where it is not nil.
	down  map[string]int
	calls *nodeCalls
	// then is what DefiLlama says a WETH was worth in the past, 0 for $2,000,
	// and below 0 for no word of it.
	then float64
	// investors is DefiLlama's list of protocols and what each holds.
	investors map[string]string
}

// nodeCalls counts the calls to each node.
type nodeCalls struct {
	mu sync.Mutex
	to map[string]int
}

// ledgerMove is much of the coin, by its number, sent in transaction tx by
// the account by, or another event of from, by its topic.
type ledgerMove struct {
	at       time.Time
	tx, by   string
	coin     int
	from, to string
	much     float64
	event    string
}

// The coins of the ledger: a dollar, a coin worth $2,000, one that takes the
// dollar's name and that DefiLlama has no price for, and one it is not sure of.
const ledgerPrices = `"%[1]s1":{"symbol":"USDC","price":1,"decimals":6,"confidence":0.99},"%[1]s4":{"symbol":"USDC","price":1,"decimals":6,"confidence":0.3}`

// realWETH is the coin 2 of the ledger, the contract of WETH.
const realWETH = "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"

func ledgerCoin(i int) string {
	if i == 2 {
		return realWETH
	}
	return account("c", int64(i))
}

// prices is DefiLlama's answer for the coins on the chain of that name.
func (l ledger) prices(chain string, past bool) string {
	weth := 2000.0
	if past && l.then != 0 {
		weth = l.then
	}
	out := fmt.Sprintf(ledgerPrices, chain+":"+account("c", 0)[:41])
	if weth > 0 {
		out += fmt.Sprintf(`,"%s:%s":{"symbol":"WETH","price":%f,"decimals":6,"confidence":0.99}`, chain, realWETH, weth)
	}
	return `{"coins":{` + out + `}}`
}
func ledgerTx(i int64) string { return fmt.Sprintf("0x%064x", i) }
func blockOf(at time.Time) int64 {
	return blockNumber + int64(at.Sub(blockAt)/(12*time.Second))
}
func padded(address string) string { return "0x" + strings.Repeat("0", 24) + address[2:] }

func (l ledger) log(m ledgerMove) map[string]any {
	n, _ := big.NewFloat(m.much * 1e6).Int(nil)
	if m.event != "" {
		return map[string]any{"address": ledgerCoin(m.coin), "topics": []string{m.event, padded(m.from)}, "data": fmt.Sprintf("0x%064x", n), "blockNumber": fmt.Sprintf("0x%x", blockOf(m.at)), "transactionHash": m.tx}
	}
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
			if m.event == "" && n >= from && n <= to && (ask.Address == "" || ask.Address == ledgerCoin(m.coin)) && is(1, m.from) && is(2, m.to) {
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
		for _, node := range append(slices.Clone(namedNodes), chainNodes["arbitrum"].node, chainNodes["gnosis"].node) {
			body, ok := strings.CutPrefix(address, node+"/ ")
			if !ok {
				if body, ok = strings.CutPrefix(address, node+" "); !ok {
					continue
				}
			}
			if l.calls != nil {
				l.calls.mu.Lock()
				l.calls.to[node]++
				l.calls.mu.Unlock()
			}
			if status := l.down[node]; status > noneOf {
				return status, "", true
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
				if l.down[node] == noneOf {
					out = append(out, map[string]any{"id": k.ID, "result": "0x"})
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
		past := strings.Contains(address, "/historical/")
		switch {
		case strings.HasPrefix(address, "https://coins.llama.fi/") && strings.Contains(address, "arbitrum:"):
			return 0, l.prices("arbitrum", past), true
		case strings.HasPrefix(address, "https://coins.llama.fi/") && strings.HasSuffix(address, "coingecko:ethereum"):
			return 0, `{"coins":{"coingecko:ethereum":{"symbol":"ETH","price":1500,"confidence":0.99}}}`, true
		case strings.HasPrefix(address, "https://coins.llama.fi/"):
			return 0, l.prices("ethereum", past), true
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

// manyMoves is n transactions of 5,000 USDC from one account to another.
func manyMoves(n int, from, to string) []ledgerMove {
	out := make([]ledgerMove, n)
	for i := range out {
		out[i] = ledgerMove{at: inDecember(10, 0).Add(time.Duration(i) * time.Minute), tx: ledgerTx(int64(1000 + i)), by: from, coin: 1, from: from, to: to, much: 5_000}
	}
	return out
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
	cut := num.CutAddresses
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
			said: []string{"On Ethereum the address " + cut(thief) + " received 2.6 million USDC on 9 December 2026.", "On Ethereum the address " + cut(thief) + " sent 2.6 million USDC between 9 and 11 December 2026."},
			how:  sendersRead},
		{name: "coins it fetched itself, as a thief does",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: thief, coin: 1, from: pool, to: thief, much: 50_000},
				{at: inDecember(9, 11), tx: ledgerTx(2), by: thief, coin: 1, from: thief, to: exchange, much: 50_000},
			}},
			item: store.Item{Text: "The wallet is " + thief + ", and the pool was " + pool + "."},
			said: []string{"On Ethereum the address " + cut(thief) + " fetched 50,000 USDC from " + cut(pool) + " on 9 December 2026, by transactions of its own.", "On Ethereum the address " + cut(thief) + " sent 50,000 USDC to Big Exchange on 9 December 2026.", "On Ethereum the address " + cut(pool) + " sent 50,000 USDC to " + cut(thief) + " on 9 December 2026."},
			how:  sendersRead},
		{name: "a transaction linked, of a coin the story names",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 2, from: none, to: thief, much: 5_000},
				{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 1, from: victim, to: pool, much: 30_000},
			}},
			item: store.Item{Title: "5,000 WETH made out of nothing", Links: []string{"https://etherscan.io/tx/" + ledgerTx(7) + "#eventlog"}},
			said: []string{
				"On Ethereum the address " + cut(thief) + " received 5,000 WETH (newly made) on 18 December 2026, in the transaction " + cutHash(ledgerTx(7)) + ".",
				"On Ethereum the contract " + cut(pool) + " received 30,000 USDC on 18 December 2026, in the transaction " + cutHash(ledgerTx(7)) + ".",
				"The transaction " + cutHash(ledgerTx(7)) + " on Ethereum was made on 18 December 2026 at 19:00 UTC by " + cut(bot) + ".",
			},
			how: sendersRead},
		{name: "a transaction linked, of a coin the story does not name",
			l:    ledger{moves: []ledgerMove{{at: inDecember(18, 19), tx: ledgerTx(7), by: bot, coin: 2, from: victim, to: thief, much: 5_000}}},
			item: store.Item{Title: "The TAC bridge was drained", Links: []string{"https://etherscan.io/tx/" + ledgerTx(7)}},
			how:  sendersRead},
		{name: "a plain transfer of ETH, on the chain of its explorer",
			l:    ledger{moves: []ledgerMove{{at: inDecember(21, 11), tx: ledgerTx(8), by: victim, to: thief}}, value: map[string]float64{ledgerTx(8): 8_426}},
			item: store.Item{Text: "8,426 ETH came back.", Links: []string{"https://arbiscan.io/tx/" + ledgerTx(8)}},
			said: []string{"On Arbitrum the address " + cut(thief) + " received 8,426 ETH (worth $12.6 million then) on 21 December 2026, in the transaction " + cutHash(ledgerTx(8)) + ".", "The transaction " + cutHash(ledgerTx(8)) + " on Arbitrum was made on 21 December 2026 at 11:00 UTC by " + cut(victim) + "."},
			how:  sendersRead},
		{name: "a chain whose own coin is not ETH",
			l:    ledger{moves: []ledgerMove{{at: inDecember(21, 11), tx: ledgerTx(8), by: victim, to: thief}}, value: map[string]float64{ledgerTx(8): 100_000}},
			item: store.Item{Text: "100,000 ETH came in " + ledgerTx(8), Links: []string{"https://gnosisscan.io/tx/" + ledgerTx(8)}},
			said: []string{"The transaction " + cutHash(ledgerTx(8)) + " on Gnosis was made on 21 December 2026 at 11:00 UTC by " + cut(victim) + "."},
			how:  sendersRead},
		{name: "WETH turned into ETH for another was not received, and what was made and passed on was made",
			l: ledger{moves: []ledgerMove{
				{at: inDecember(21, 11), tx: ledgerTx(7), by: bot, coin: 2, from: victim, to: pool, much: 222},
				{at: inDecember(21, 11), tx: ledgerTx(7), by: bot, coin: 2, from: pool, much: 222, event: unwrapEvent},
				{at: inDecember(21, 11), tx: ledgerTx(7), by: bot, coin: 2, from: next, much: 90, event: wrapEvent},
				{at: inDecember(21, 11), tx: ledgerTx(7), by: bot, coin: 1, from: none, to: exchange, much: 700_000},
				{at: inDecember(21, 11), tx: ledgerTx(7), by: bot, coin: 1, from: exchange, to: thief, much: 700_000},
			}},
			item: store.Item{Text: "In " + ledgerTx(7)},
			said: []string{"On Ethereum the address " + cut(thief) + " received 700k USDC (newly made) on 21 December 2026, in the transaction " + cutHash(ledgerTx(7)) + ".", "The transaction " + cutHash(ledgerTx(7)) + " on Ethereum was made on 21 December 2026 at 11:00 UTC by " + cut(bot) + "."},
			how:  sendersRead},
		{name: "split in two halves, made for it and burnt, at the price of the day",
			l: ledger{then: 1_000, moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: bot, coin: 1, from: none, to: thief, much: 2_000_000},
				{at: inDecember(9, 12), tx: ledgerTx(2), by: thief, coin: 1, from: thief, to: next, much: 1_000_000},
				{at: inDecember(9, 12), tx: ledgerTx(3), by: thief, coin: 1, from: thief, to: victim, much: 1_000_000},
				{at: inDecember(9, 13), tx: ledgerTx(4), by: thief, coin: 2, from: thief, to: none, much: 10},
				{at: inDecember(9, 14), tx: ledgerTx(5), by: bot, coin: 4, from: bot, to: thief, much: 9_000_000},
			}},
			item: store.Item{Text: "The wallet is " + thief, At: inDecember(9, 0)},
			said: []string{"On Ethereum the address " + cut(thief) + " received 2 million USDC (newly made) on 9 December 2026.", "On Ethereum the address " + cut(thief) + " sent 2 million USDC on 9 December 2026.", "On Ethereum the address " + cut(thief) + " burnt 10 WETH (worth $10,000 then) on 9 December 2026."},
			how:  sendersRead},
		{name: "no worth where that day has no price",
			l:    ledger{then: -1, moves: []ledgerMove{{at: inDecember(9, 13), tx: ledgerTx(4), by: victim, coin: 2, from: victim, to: thief, much: 10}}},
			item: store.Item{Text: "The wallet is " + thief},
			said: []string{"On Ethereum the address " + cut(thief) + " received 10 WETH on 9 December 2026."},
			how:  sendersRead},
		{name: "an address coins came to too often to say from whom",
			l:    ledger{moves: append(manyMoves(comesMost+1, bot, thief), ledgerMove{at: inDecember(13, 3), tx: ledgerTx(6), by: thief, coin: 1, from: thief, to: next, much: 2_000})},
			item: store.Item{Text: "The wallet is " + thief}, how: sendersRead},
		{name: "a trading contract",
			l:    ledger{moves: manyMoves(namedMoves+1, thief, bot)},
			item: store.Item{Text: "The wallet is " + thief}, how: sendersRead},
		{name: "an address at the foot of a page, of a coin the story does not name",
			l:    ledger{moves: []ledgerMove{{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 9_000}}},
			item: store.Item{Title: "The bridge was drained", Linked: []store.Linked{{Text: "Donate: " + thief}}}, how: sendersRead},
		{name: "a transaction that failed, in the note",
			l:    ledger{moves: []ledgerMove{{at: inDecember(21, 11), tx: ledgerTx(9), by: victim, coin: 1, from: victim, to: thief, much: 9_000}}, failed: map[string]bool{ledgerTx(9): true}},
			note: "Is it " + ledgerTx(9) + "?",
			said: []string{"The transaction " + cutHash(ledgerTx(9)) + " on Ethereum was made on 21 December 2026 at 11:00 UTC by " + cut(victim) + ". It failed, so it moved nothing."},
			how:  sendersRead},
		{name: "a node that does not say is not told as nothing",
			l: ledger{silent: "query timeout", moves: []ledgerMove{
				{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 2_600_000},
			}},
			item: store.Item{Text: "It went to " + thief + " and in " + ledgerTx(1)},
			said: []string{"On Ethereum the address " + cut(thief) + " received 2.6 million USDC on 9 December 2026, in the transaction " + cutHash(ledgerTx(1)) + ".", "The transaction " + cutHash(ledgerTx(1)) + " on Ethereum was made on 9 December 2026 at 10:00 UTC by " + cut(victim) + "."},
			how:  sendersInPart + ", and nobody gave eth_getLogs"},
		{name: "nothing named", item: store.Item{Title: "Fees fell", URL: "https://farcaster.xyz/~/conversations/" + thief}},
		{name: "a transaction no node knows", item: store.Item{Text: "See " + ledgerTx(5)}, how: sendersNoAnswer + ", and nobody gave eth_getTransactionReceipt"},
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

// A node that refuses the app or has no answer for it costs a story neither the
// reading nor the time: the next is asked at once, and the log says of which node
// nothing came. Four of five stories came back with nothing on the user's Mac on
// 28 December 2026, and no log said why.
func TestTheNextNodeAnswersForOneThatDoesNot(t *testing.T) {
	t.Parallel()
	thief, victim := account("a", 1), account("a", 3)
	moves := []ledgerMove{{at: inDecember(9, 10), tx: ledgerTx(1), by: victim, coin: 1, from: victim, to: thief, much: 2_600_000}}
	told := "On Ethereum the address " + num.CutAddresses(thief) + " received 2.6 million USDC on 9 December 2026."
	first, second := namedNodes[0], namedNodes[1]
	for _, tc := range []struct {
		name string
		down map[string]int
		said string
		how  string
	}{
		{"none", nil, told, "read"},
		{"the first refuses for its limit", map[string]int{first: 429}, told, "read, eth.drpc.org"},
		{"the first meets an error", map[string]int{first: 500}, told, "read, eth.drpc.org"},
		{"the first two", map[string]int{first: 429, second: 403}, told, "read, eth.drpc.org, cloudflare-eth.com"},
		{"all", map[string]int{first: 429, second: 403, logNode: 500}, "", "no answer, eth.drpc.org, cloudflare-eth.com, rpc.mevblocker.io, and nobody gave eth_getBlockByNumber"},
		{"the first gives answers that are none", map[string]int{first: noneOf}, told, "read, eth.drpc.org, with N answers that were none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := ledger{moves: moves, down: tc.down, calls: &nodeCalls{to: map[string]int{}}}
			said, how := OnChain(context.Background(), l.serve(t), []store.Item{{Text: "It went to " + thief}}, "")
			if got := noneCounts.ReplaceAllString(heardCounts.ReplaceAllString(how, ""), "with N answers"); said != tc.said || got != tc.how {
				t.Errorf("said, %s:\n%s\nwant, %s:\n%s", how, said, tc.how, tc.said)
			}
			// Two calls may be on their way as the first comes back, never more.
			if got := l.calls.to[first]; tc.down[first] > noneOf && got > silentMost+1 {
				t.Errorf("the first node was asked %d times, though it gives nothing", got)
			}
		})
	}
}

// heardCounts is what the log says of a node after its name.
var heardCounts = regexp.MustCompile(` answered \d+, refused \d+ for its limit, met \d+ with an error and left \d+ unanswered`)

// noneCounts is how many answers of a node were none.
var noneCounts = regexp.MustCompile(`with \d+ answers`)

// noneOf has a node of a ledger answer everything with nothing in it.
const noneOf = 200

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
		{"the chain said after it", store.Item{Text: "On Ethereum the thief " + a + " on Base got $5M, and " + b + " on the Ethereum side"}, []handle{{"ethereum", b, false}}},
		{"on a page an item leads to", store.Item{Text: "News", Linked: []store.Linked{{Text: "Donate to " + a}}}, []handle{{"ethereum", a, true}}},
		{"an explorer the app does not know", store.Item{Text: "In " + ledgerTx(1), Links: []string{"https://explorer.tac.build/tx/" + ledgerTx(1)}}, nil},
		{"a link alone", store.Item{Links: []string{"https://eth.blockscout.com/address/" + a, "https://etherscan.io/token/" + b + "?a=" + c, "https://arkm.com/explorer/address/" + c}}, []handle{{"ethereum", a, true}, {"ethereum", c, true}}},
		{"in the words and in a link", store.Item{Text: "Look at " + a + ".", Links: []string{"https://etherscan.io/address/" + a}}, []handle{{"ethereum", a, false}}},
		{"an address of another chain", store.Item{Links: []string{"https://arbiscan.io/address/" + a, "https://arbiscan.io/tx/" + ledgerTx(1)}}, []handle{{"arbitrum", ledgerTx(1), true}}},
		{"an address where most links are on another chain", store.Item{Text: "It went to " + a, Links: []string{"https://arkm.com/explorer/address/" + a, "https://etherscan.io/tx/" + ledgerTx(3), "https://arbiscan.io/tx/" + ledgerTx(1), "https://arbiscan.io/tx/" + ledgerTx(2)}}, []handle{{"ethereum", ledgerTx(3), true}, {"arbitrum", ledgerTx(1), true}, {"arbitrum", ledgerTx(2), true}}},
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
	lines := num.CutAddresses(other) + " made about 53 % of the rise of the fund's coin USDC on Ethereum: on 12 December 2026 what it held of it went from $42 million to $602 million.\n" +
		"Grove Finance (" + num.CutAddresses(grove) + ") made about 47 % of the rise of the fund's coin USDC on Ethereum: between 4 and 26 December 2026 what it held of it went from none to $500 million."
	size := "The fees DefiLlama counts for a fund go with its size. On Ethereum its coin USDC went from $240 million to $1.3 billion in the 30 days to 28 December 2026, what was sold taken off. What the fund has on other chains is not counted."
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
		{"it grew far less than the fees", "Big Fund up 2000 % in 30 days in fees paid on Ethereum in RWA", summary, bought, 1305e6, "", "", "", sendersOtherwise},
		{"the node does not say", "Big Fund enters the top 10 of fees paid on Ethereum in RWA, from 11th", summary, bought, 1305e6, "busy", "", "", sendersNoAnswer + ", and nobody gave eth_getLogs"},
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
			// Asked with no finding, a month is looked at, as for a place in a list.
			if strings.Contains(tc.title, " %") {
				return
			}
			tools := Tools(l.serve(t), Names{}, func() time.Time { return inDecember(29, 12) })
			i := slices.IndexFunc(tools, func(x Tool) bool { return x.Name == "who bought into a fund" })
			says := tools[i].Ask(t.Context(), Question{About: Thing{App, "big-fund", "Big Fund"}})
			var told []string
			for _, s := range says.Says {
				told = append(told, s.Text)
			}
			want := map[bool]string{true: Said, false: Nothing}[tc.who != ""]
			if tc.silent != "" {
				want = NotRead
			}
			if says.Outcome != want || strings.Join(told, "\n") != strings.TrimSpace(tc.who+"\n"+tc.size) {
				t.Errorf("asked, it said %+v, want %s", says, want)
			}
		})
	}
}

// An account is an investor's where it alone got what that investor alone got.
func TestAnAccountIsOneInvestors(t *testing.T) {
	t.Parallel()
	a, b := account("a", 1), account("a", 2)
	from, to := inDecember(1, 0), inDecember(28, 0)
	grew := func(name string, by float64) string {
		return fmt.Sprintf(`{"name":%q,"chainTvls":{"Ethereum":{"tokensInUsd":[{"date":%d,"tokens":{"BIG":%f}}]}}}`, name, inDecember(27, 0).Unix(), by)
	}
	for name, c := range map[string]struct {
		first, second float64
		calm          float64
		want          map[string]string
	}{
		"one of each":            {500e6, 90e6, 1e6, map[string]string{a: "Grove Finance"}},
		"two accounts as large":  {500e6, 495e6, 1e6, map[string]string{}},
		"two investors as large": {500e6, 90e6, 501e6, map[string]string{}},
	} {
		most := func(address string, _ int64) ([]byte, error) {
			switch {
			case address == llamaAll:
				return []byte(`[{"slug":"grove-finance","category":"RWA","chainTvls":{"Ethereum":9e8}},{"slug":"calm-fund","category":"RWA","chainTvls":{"Ethereum":9e8}}]`), nil
			case strings.HasSuffix(address, "grove-finance"):
				return []byte(grew("Grove Finance", 500e6)), nil
			}
			return []byte(grew("Calm Fund", c.calm)), nil
		}
		got := namedReader{}.investorsOf(most, coin{Symbol: "BIG", Price: 1}, map[string]*buy{a: {much: c.first}, b: {much: c.second}}, []string{a, b}, from, to)
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// Whatever the nodes and DefiLlama answer to each call, nothing falls over, a
// line stays a sentence of its own, and an address is never told whole.
func FuzzNamedAnswers(f *testing.F) {
	a, b := account("a", 1), account("a", 2)
	block := `{"number":"0x1965db7","timestamp":"0x6950d0c0"}`
	move := func(from, to string) string {
		return `{"address":"` + ledgerCoin(1) + `","topics":["` + transferEvent + `","` + padded(from) + `","` + padded(to) + `"],"data":"0xffffffffffff","blockNumber":"0x1965db0","transactionHash":"` + ledgerTx(1) + `"}`
	}
	llama := `{"coins":{"ethereum:` + ledgerCoin(1) + `":{"symbol":"USDC","price":1,"decimals":6,"confidence":1}},"data":[{"chain":"Ethereum","project":"big-fund","tvlUsd":1,"underlyingTokens":["` + ledgerCoin(1) + `"]}]}`
	tx := `{"blockNumber":"0x1965db0","from":"` + b + `","to":"` + a + `","input":"0x","value":"0x0","status":"0x1","logs":[` + move(b, a) + `]}`
	supply := fmt.Sprintf(`"0x%064x"`, 0xfffffffffffff)
	f.Add(block, tx, `[`+move(b, a)+`]`, supply, llama)
	f.Add(block, tx, `[`+move(noAccount, a)+`,`+move(a, b)+`]`, supply, llama)
	f.Add(block, strings.Replace(tx, `"value":"0x0"`, `"value":"0xffffffffffffffffffff"`, 1), `[{"address":"x","topics":["y"],"data":"z"}]`, `"0x"`, strings.Replace(llama, `"price":1`, `"price":1e300`, 1))
	f.Add(block, `{}`, `[]`, `""`, `[]`)
	f.Add(`null`, ``, ``, ``, ``)
	f.Fuzz(func(t *testing.T, block, tx, logs, number, llama string) {
		wait := func(time.Duration) error { return context.Canceled }
		post := func(_ string, body []byte) ([]byte, error) {
			var asks []struct{ Method string }
			if err := json.Unmarshal(body, &asks); err != nil {
				t.Fatal(err)
			}
			var out []string
			for i, k := range asks {
				says := map[string]string{"eth_getBlockByNumber": block, "eth_getTransactionReceipt": tx, "eth_getTransactionByHash": tx, "eth_getLogs": logs}[k.Method]
				if says == "" {
					says = number
				}
				out = append(out, fmt.Sprintf(`{"id":%d,"result":%s}`, i, says))
			}
			return []byte("[" + strings.Join(out, ",") + "]"), nil
		}
		ask := nodeAsker(post, logNode, 0, wait)
		r := namedReader{get: func(string) ([]byte, error) { return []byte(llama), nil }, heard: newHeard(), logs: ask}
		r.asks = map[string]nodeAsk{"ethereum": r.heard.asksOf("ethereum", post, ask, wait)}
		for _, h := range []handle{{"ethereum", ledgerTx(1), false}, {"ethereum", a, false}} {
			line, _ := r.transaction(h)
			if !h.tx() {
				line, _ = r.address(h)
			}
			for l := range strings.Lines(line) {
				if num.CutAddresses(l) != l || !strings.HasPrefix(l, "On Ethereum ") && !strings.HasPrefix(l, "The transaction ") {
					t.Errorf("told %q", line)
				}
			}
		}
		says, _ := r.fund(func(string, int64) ([]byte, error) { return []byte(llama), nil }, ledgerCoin(1), askedOf(store.Item{At: inDecember(28, 0)}))
		if num.CutAddresses(says.who+says.size) != says.who+says.size {
			t.Errorf("told %q", says.who)
		}
		fundCoin([]byte(llama), "big-fund")
		investorGrew([]byte(llama), "USDC", inDecember(1, 0), inDecember(28, 0))
	})
}
