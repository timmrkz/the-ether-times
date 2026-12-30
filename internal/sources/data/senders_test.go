package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// madeUp is a chain of the tests, a block every 2 seconds up to newest,
// with the transactions that in gives of a block by its number and time.
type madeUp struct {
	in func(n int64, at time.Time) []madeTx
	// since is when a contract was made or an account sent its first
	// transaction, for those that were not always there. forgets is a node
	// that keeps nothing but the newest of either.
	since   map[string]time.Time
	forgets bool
}

// madeTx is a transaction of a madeUp chain: who called what, and the
// tokens it moved, each from an account to an account. odd is one that
// logs an event nobody has a name for.
type madeTx struct {
	from, to, input string
	failed, odd     bool
	moves           [][2]string
}

var (
	madeFirst  = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	madeNewest = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
)

// account is the i-th account of the tests of one kind, a letter of the
// hexadecimal digits.
func account(kind string, i int64) string { return fmt.Sprintf("0x%s%039x", kind, i) }

func (c madeUp) block(n int64) (time.Time, []madeTx) {
	at := madeFirst.Add(time.Duration(n) * 2 * time.Second)
	return at, c.in(n, at)
}

// answer is what the chain's node says to a batch, as a public node
// words it.
func (c madeUp) answer(t testing.TB, body string) string {
	t.Helper()
	var asks []struct {
		ID     int    `json:"id"`
		Method string `json:"method"`
		Params []any  `json:"params"`
	}
	if err := json.Unmarshal([]byte(body), &asks); err != nil {
		t.Errorf("the node was asked %q: %v", body, err)
		return "[]"
	}
	var out []map[string]any
	for _, a := range asks {
		tag, _ := a.Params[0].(string)
		var result any
		switch a.Method {
		case "eth_getBlockByNumber":
			n := int64(madeNewest.Sub(madeFirst) / (2 * time.Second))
			if tag != "latest" {
				n, _ = strconv.ParseInt(strings.TrimPrefix(tag, "0x"), 16, 64)
			}
			at, made := c.block(n)
			txs := []map[string]any{{"hash": fmt.Sprintf("0x%064x", n<<8|0xff), "from": "0xDeaDDEaDDeAdDeAdDEAdDEaddeAddEAdDEAd0001", "to": account("0", 1), "input": "0x", "value": "0x0"}}
			for i, x := range made {
				txs = append(txs, map[string]any{"hash": fmt.Sprintf("0x%064x", n<<8|int64(i)), "from": x.from, "to": x.to, "input": x.input, "value": "0x0"})
			}
			b := map[string]any{"number": fmt.Sprintf("0x%x", n), "timestamp": fmt.Sprintf("0x%x", at.Unix())}
			if whole, _ := a.Params[1].(bool); whole {
				b["transactions"] = txs
			}
			result = b
		case "eth_getCode", "eth_getTransactionCount":
			block, _ := a.Params[1].(string)
			at := madeNewest
			if block != "latest" {
				n, _ := strconv.ParseInt(strings.TrimPrefix(block, "0x"), 16, 64)
				at, _ = c.block(n)
			}
			switch {
			case c.forgets && block != "latest":
				out = append(out, map[string]any{"id": a.ID, "error": map[string]any{"code": -32000, "message": "missing trie node"}})
				continue
			case at.Before(c.since[tag]):
				result = "0x"
			// Contracts of the tests are b and c, and all others accounts.
			case a.Method == "eth_getCode" && !strings.HasPrefix(tag, "0xb") && !strings.HasPrefix(tag, "0xc"):
				result = "0x"
			default:
				result = "0x60"
			}
		case "eth_getTransactionReceipt":
			h, _ := strconv.ParseInt(strings.TrimPrefix(tag, "0x"), 16, 64)
			_, made := c.block(h >> 8)
			x := madeTx{}
			if i := int(h & 0xff); i < len(made) {
				x = made[i]
			}
			status := "0x1"
			if x.failed {
				status = "0x0"
			}
			logs := []map[string]any{}
			for _, m := range x.moves {
				logs = append(logs, map[string]any{"address": account("c", 7), "topics": []string{transferEvent, "0x" + strings.Repeat("0", 24) + m[0][2:], "0x" + strings.Repeat("0", 24) + m[1][2:]}})
			}
			if x.odd {
				logs = append(logs, map[string]any{"address": x.to, "topics": []string{"0x" + strings.Repeat("9", 64)}})
			}
			result = map[string]any{"status": status, "gasUsed": "0x5208", "from": x.from, "to": x.to, "logs": logs}
		}
		out = append(out, map[string]any{"jsonrpc": "2.0", "id": a.ID, "result": result})
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

// serveChain is serve with the chains' nodes, which have the blocks of c, the
// token of the tests as DefiLlama names it, and the functions called as
// Sourcify's list does.
func serveChain(t testing.TB, c madeUp) *apis {
	t.Helper()
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		for _, node := range chainNodes {
			// A node that keeps receipts for the last days alone has null for
			// these, as PublicNode does.
			for _, at := range []string{node.node, node.receipts} {
				body, ok := strings.CutPrefix(address, strings.TrimSuffix(at, "/")+"/ ")
				switch {
				case at == "" || !ok:
				case node.receipts != "" && at == node.node && strings.Contains(body, "eth_getTransactionReceipt"):
					return 0, `[{"id":0,"result":null}]`, true
				default:
					return 0, c.answer(t, body), true
				}
			}
		}
		switch {
		case strings.HasPrefix(address, llamaPrices+"fraxtal:"):
			return 0, `{"coins":{"fraxtal:` + account("c", 7) + `":{"symbol":"frxUSD"}}}`, true
		case strings.HasPrefix(address, sourcifyList+"function="):
			return 0, `{"ok":true,"result":{"function":{"0x7ccc3ebc":[{"name":"scan()","hasVerifiedContract":true}],"0x11112222":[{"name":"join_tg_invmru(address)","hasVerifiedContract":false}]},"event":{}}}`, true
		case strings.HasPrefix(address, sourcifyEvents):
			return 0, `{"ok":true,"result":{"event":{"` + transferEvent + `":[{"name":"Transfer(address,address,uint256)","hasVerifiedContract":true}]}}}`, true
		case strings.HasPrefix(address, "https://sourcify.dev/server/v2/contract/252/"+account("b", 1)):
			return 0, `{"compilation":{"name":"ScanVault"}}`, true
		case strings.HasPrefix(address, "https://sourcify.dev/server/v2/contract/252/"+account("b", 4)):
			return 0, `{"compilation":{"name":"ERC1967Proxy"}}`, true
		case strings.HasPrefix(address, "https://sourcify.dev/server/v2/contract/252/"+account("b", 7)):
			return 0, `{"compilation":{"name":"ERC1967Proxy"},"proxyResolution":{"isProxy":true,"implementations":[{"name":"ScanPool"}]}}`, true
		case address == growthepieLabels:
			return 0, `{"data":{"types":["address","chain_id","name","owner_project_clear","usage_category"],"data":[["` + account("b", 5) + `","eip155:252","Night Market","Lantern","nft_marketplace"],["` + account("b", 6) + `","eip155:252","Buy now at https://a.example","",""]]}}`, true
		}
		return 0, "", false
	}
	return a
}

// usual is one transaction a block, each from another account to another
// contract, the way a quiet day looks.
func usual(n int64) madeTx {
	return madeTx{from: account("1", n), to: account("2", n%97), input: "0x"}
}

// readChain is the first page of a finding of Fraxtal, what research
// reads first, and how reading the chain ended.
func readChain(t *testing.T, c madeUp, place, title string) (store.Linked, string) {
	t.Helper()
	it := store.Item{Kind: "finding", Place: place + "/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: title, At: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	b := breakdownOf(context.Background(), breakdownClient(serveChain(t, c)), it, askedOn)
	if len(b.Pages) == 0 {
		return store.Linked{}, b.Senders
	}
	return b.Pages[0], b.Senders
}

// burst is what one block in every so many is full of, all one account's.
// Those read of the tests hold one.
func burst(n, every int64) []madeTx {
	if n%every > 0 {
		return nil
	}
	return slices.Repeat([]madeTx{{from: account("a", 1), to: account("b", 1), input: "0x", failed: true}}, 200)
}

// moveBegan is when the number of the tests began to move, seven days
// before the finding's last ended.
var moveBegan = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

// Of a chain no dashboard names the apps of, the app says who made its
// transactions and what they did, from the chain's own blocks, as the user
// asked on 27 December 2026: one account that calls a contract to no end,
// and one that empties wallets into one.
func TestAChainsFindingSaysWhoMadeItsTransactions(t *testing.T) {
	t.Parallel()
	bots := func(n int64) []madeTx {
		txs := []madeTx{usual(n), {from: account("a", 1), to: account("b", 1), input: "0x7ccc3ebc"}}
		if n%2 == 0 {
			txs = append(txs, madeTx{from: account("a", 2), to: account("c", 7), input: "0x11112222", moves: [][2]string{{account("d", n), account("e", 5)}}})
		}
		return txs
	}
	for _, tc := range []struct {
		name, title string
		in          func(n int64, at time.Time) []madeTx
		want        []string
	}{
		{"a rise", "Weekly transactions on Fraxtal up 150 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return []madeTx{usual(n)}
			}
			return bots(n)
		}, []string{
			"Fraxtal had about 7", " transactions from 11 December to 17 December 2026, against about 300k from 4 December to 10 December 2026, ",
			"Called more than before, the largest change first: 1. ScanVault (" + account("b", 1) + "), the name of its verified code on Sourcify: about 300k transactions, against none in the earlier blocks read, ",
			" from 1 account in the blocks read, calling scan.",
			" 2. the token frxUSD (" + account("c", 7) + "): ",
			"about 310k more went through and left no event, so no standard token moved, against about 300k before",
			" more moved tokens and logged no trade by a name known, against none of the earlier ones read",
			"names them: frxUSD.",
			"2 accounts together sent about 450k transactions, nearly all of the rise. 1. ",
			"1. " + account("a", 1) + ": about 300k transactions, against none in the earlier blocks read. In the blocks read 100 % of its transactions went to ScanVault",
			", calling scan.",
		}},
		{"a fall", "Weekly transactions on Fraxtal down 60 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return bots(n)
			}
			return []madeTx{usual(n)}
		}, []string{
			" fewer. This and all below",
			"Called less than before, the largest change first: 1. ScanVault (" + account("b", 1) + "), the name of its verified code on Sourcify: no transactions in the blocks read, against about 300k before, ",
			" from 1 account in the blocks read, calling scan.",
			"2 accounts together sent about 450k transactions before and none in the blocks read, nearly all of the fall. 1. ",
			"In the blocks read 100 % of its transactions went to ScanVault",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{in: tc.in}, "txcount", tc.title)
			if how != "read" || page.URL != "https://fraxscan.com/address/"+account("b", 1) {
				t.Fatalf("it ended %q with the page %q", how, page.URL)
			}
			for _, want := range tc.want {
				if !strings.Contains(page.Text, want) {
					t.Errorf("the page does not say %q:\n%s", want, page.Text)
				}
			}
			if strings.Contains(page.Text, "join_tg") {
				t.Errorf("a name no verified contract has is told:\n%s", page.Text)
			}
		})
	}
}

// Who made the change goes to the drafts as the app writes it, addresses cut
// short: each account that made a tenth of it, with what it did, and a contract
// a source has a name for. A contract with no name that many small accounts
// called, and a common token, are nobody worth naming, and what there was to
// see is kept for the user. Each has a line of its own, for one draft to tell,
// that says how much of the change it was and nothing of the rest. A chain or
// a source of names that gave no answer says neither.
func TestWhoMovedANumberIsSaidForTheDrafts(t *testing.T) {
	t.Parallel()
	since := func(added func(n int64) []madeTx) madeUp {
		return madeUp{in: func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return []madeTx{usual(n)}
			}
			return append([]madeTx{usual(n)}, added(n)...)
		}}
	}
	for _, tc := range []struct {
		name  string
		chain madeUp
		// down is a source that does not answer.
		down string
		// want is said of who moved it, or seen where that is nobody, and not is
		// neither.
		want   []string
		nobody bool
		not    string
	}{
		{"two accounts", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", 1), to: account("b", 2), input: "0x33334444"}}
			if n%2 == 0 {
				txs = append(txs, madeTx{from: account("a", 2), to: account("c", 7), input: "0x11112222", moves: [][2]string{{account("d", n), account("e", 5)}}})
			}
			return txs
		}), "", []string{
			"2 accounts together sent about 450k transactions, nearly all of the rise. One of them, 0xa000…0002, sent about 150k transactions. It gathered tokens from many addresses into one, 0xe000…0005.\nAbout 300k transactions, about 68 % of the rise, went to the contract 0xb000…0002. Nearly all of them came from one account, 0xa000…0001. Nearly none of them moved a token.",
		}, false, "looked up"},
		{"a small part by nothing with a name", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", 1), to: account("4", n), input: "0x33334444"}}
			for i := range int64(8) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("6", 10*n+i), input: "0x33334444"})
			}
			return txs
		}), "", []string{"One account surely sent more than before, about 11 % of the rise. ", "0xa000…0001 made about 11 % of the rise, and no source says what it did."}, true, "a tenth"},
		{"a small part by a function with a name", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", 1), to: account("4", n), input: "0x7ccc3ebc"}}
			for i := range int64(8) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("6", 10*n+i), input: "0x33334444"})
			}
			return txs
		}), "", []string{"no source says what it did."}, true, "scan"},
		{"a small part by a contract with a name", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("a", 1), to: account("b", 1), input: "0x33334444"}}
			for i := range int64(8) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("6", 10*n+i), input: "0x33334444"})
			}
			return txs
		}), "", []string{"The account 0xa000…0001 sent about ", " transactions, about 11 % of the rise. Most of them went to ScanVault (0xb000…0001)."}, false, ""},
		{"a contract with a name", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 1), input: "0x7ccc3ebc"}}
		}), "", []string{"ScanVault (0xb000…0001) was called by about 300k transactions, nearly all of the rise. Nearly none of them moved a token."}, false, "against none"},
		{"a larger one without a name", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("3", n), to: account("b", 1), input: "0x7ccc3ebc"}}
			for i := range int64(3) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("b", 2), input: "0x33334444", odd: true})
			}
			return txs
		}), "", []string{"ScanVault (0xb000…0001)", " of the rise."}, false, "0xb000…0002"},
		{"a smaller one without a name", since(func(n int64) []madeTx {
			txs := []madeTx{{from: account("3", n), to: account("b", 2), input: "0x33334444"}}
			for i := range int64(3) {
				txs = append(txs, madeTx{from: account("5", 10*n+i), to: account("b", 1), input: "0x7ccc3ebc"})
			}
			return txs
		}), "", []string{"ScanVault (0xb000…0001) was called by "}, false, "no source has a name for"},
		{"a proxy", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 7), input: "0x33334444"}}
		}), "", []string{"ScanPool (0xb000…0007) was called by "}, false, "Proxy"},
		{"a contract with a label", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 5), input: "0x33334444", odd: true}}
		}), "", []string{"Night Market of Lantern (0xb000…0005) was called by "}, false, "nft"},
		{"a label that is no name", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 6), input: "0x33334444", odd: true}}
		}), "", nil, true, "a.example"},
		{"a name while Sourcify is down", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 1), input: "0x7ccc3ebc", odd: true}}
		}), "https://sourcify.dev/server/v2/contract/", nil, false, ""},
		{"no name while the labels are down", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 2), input: "0x33334444", odd: true}}
		}), growthepieLabels, nil, false, ""},
		{"no name while the tokens are down", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 2), input: "0x33334444", odd: true}}
		}), llamaPrices, nil, false, ""},
		{"a proxy for nobody knows what", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 4), input: "0x33334444", odd: true}}
		}), "", nil, true, "Proxy"},
		{"a contract with no name", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("b", 2), input: "0x33334444", odd: true}}
		}), "", []string{"In a sample of Fraxtal's blocks from ", "called a contract no source has a name for, 0xb000…0002, "}, true, ""},
		{"a common token", since(func(n int64) []madeTx {
			return []madeTx{{from: account("3", n), to: account("c", 7), input: "0x33334444"}}
		}), "", []string{"called the token frxUSD (0xc000…0007)"}, true, ""},
		{"moved otherwise", madeUp{in: func(n int64, _ time.Time) []madeTx { return []madeTx{usual(n)} }}, "", nil, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			it := store.Item{Kind: "finding", Place: "txcount/fraxtal", URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: "Weekly transactions on Fraxtal up 100 % in a week", At: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
			a := serveChain(t, tc.chain)
			says := a.instead
			a.instead = func(address string) (int, string, bool) {
				if tc.down != "" && strings.HasPrefix(address, tc.down) {
					return http.StatusServiceUnavailable, "", true
				}
				return says(address)
			}
			b := breakdownOf(context.Background(), breakdownClient(a), it, askedOn)
			if (b.Nobody != "") != tc.nobody || (b.Who != "") != (len(tc.want) > 0 && !tc.nobody) || num.CutAddresses(b.Who+b.Nobody) != b.Who+b.Nobody {
				t.Errorf("it ended %q, nobody %q, and says %q", b.Senders, b.Nobody, b.Who)
			}
			for _, want := range tc.want {
				if !strings.Contains(b.Who+b.Nobody, want) {
					t.Errorf("it does not say %q:\n%s", want, b.Who+b.Nobody)
				}
			}
			if tc.not != "" && strings.Contains(b.Who+b.Nobody, tc.not) {
				t.Errorf("it says %q:\n%s", tc.not, b.Who+b.Nobody)
			}
		})
	}
}

// How many a mover sent is said in the words of a brief: what there was before
// where the blocks read had some, and no more than that where they had none
// after.
func TestHowManyAMoverSentIsSaidShort(t *testing.T) {
	t.Parallel()
	m := said{thing: "transactions"}
	for _, tc := range []struct {
		before, now float64
		want        string
	}{
		{0, 12037, "about 12,000 transactions"},
		{3010, 12037, "about 12,000 transactions, up from about 3,000"},
		{12037, 3010, "about 3,000 transactions, down from about 12,000"},
		{12037, 0, "about 12,000 transactions before and none in the blocks read"},
	} {
		if got := m.briefly(part{before: tc.before, now: tc.now}); got != tc.want {
			t.Errorf("from %v to %v it says %q, want %q", tc.before, tc.now, got, tc.want)
		}
	}
}

// An account that empties many wallets into one, or pays many from one,
// is told so, and one that trades is not.
func TestWalletsEmptiedIntoOneAreTold(t *testing.T) {
	t.Parallel()
	one := account("e", 5)
	for _, tc := range []struct {
		name  string
		moves func(n int64) [][2]string
		want  string
	}{
		{"emptied", func(n int64) [][2]string { return [][2]string{{account("d", n), one}} }, "gathered tokens from many addresses into one, " + one + ". 20 transfers looked up came from 20 different addresses, nearly all into that one."},
		{"paid out", func(n int64) [][2]string { return [][2]string{{one, account("d", n)}} }, "handed out tokens to many addresses from one, " + one + ". 20 transfers looked up went to 20 different addresses, nearly all out of that one."},
		{"emptied, with ZKsync's fee", func(n int64) [][2]string {
			fee := "0x" + bootloader[26:]
			return [][2]string{{account("a", 2), fee}, {account("d", n), one}, {fee, account("a", 2)}}
		}, "gathered tokens from many addresses into one, " + one + ". 20 transfers looked up came from 20 different addresses, nearly all into that one."},
		{"each between two of its own", func(n int64) [][2]string { return [][2]string{{account("d", n), account("e", n)}} }, ""},
		{"a trade", func(n int64) [][2]string { return [][2]string{{account("d", n), one}, {one, account("d", n)}} }, ""},
		{"the same two", func(int64) [][2]string { return [][2]string{{account("d", 1), one}} }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
				if at.Before(moveBegan) {
					return []madeTx{usual(n)}
				}
				return []madeTx{usual(n), {from: account("a", 2), to: account("b", 2), input: "0x33334444", moves: tc.moves(n)}}
			}}, "txcount", "Weekly transactions on Fraxtal up 100 % in a week")
			if how != "read" {
				t.Fatalf("it ended %q", how)
			}
			if tc.want == "" && strings.Contains(page.Text, "looked up, tokens went") || !strings.Contains(page.Text, tc.want) {
				t.Errorf("want %q in\n%s", tc.want, page.Text)
			}
		})
	}
}

// Where the blocks read do not show the number's own move, nothing is said
// of who made it: a wrong reason is worse than none.
func TestAChainThatDidNotMoveSoNamesNobody(t *testing.T) {
	t.Parallel()
	same := func(n int64, _ time.Time) []madeTx { return []madeTx{usual(n)} }
	bot := func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return []madeTx{usual(n), {from: account("a", 1), to: account("b", 1), input: "0x"}}
	}
	for _, tc := range []struct {
		name, place, title string
		in                 func(int64, time.Time) []madeTx
		want               string
	}{
		{"as many as before", "txcount", "Weekly transactions on Fraxtal up 30 % in a week", same, "moved otherwise"},
		{"the other way", "txcount", "Weekly transactions on Fraxtal down 30 % in a week", bot, "moved otherwise"},
		{"far less than told", "txcount", "Weekly transactions on Fraxtal up 900 % in a week", bot, "moved otherwise"},
		// One account that sends much is one active address.
		{"no more accounts", "daa", "Daily active addresses on Fraxtal, weekly average up 100 % in a week", bot, "moved otherwise"},
		{"accounts the other way", "daa", "Daily active addresses on Fraxtal, weekly average down 30 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return []madeTx{usual(n)}
			}
			return []madeTx{usual(n), {from: account("3", n), to: account("b", 2), input: "0x"}}
		}, "moved otherwise"},
		{"hardly any", "txcount", "Weekly transactions on Fraxtal up 30 % in a week", func(n int64, _ time.Time) []madeTx {
			if n%50 > 0 {
				return nil
			}
			return []madeTx{usual(n)}
		}, "too few read"},
		// One block in 300 is full of one account's: the few read tell
		// more of which blocks they are than of the week.
		{"by chance", "txcount", "Weekly transactions on Fraxtal up 20 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return []madeTx{usual(n)}
			}
			return append(burst(n, 300), usual(n))
		}, "moved otherwise"},
		{"another number", "fees", "Weekly fees on Fraxtal up 30 % in a week", bot, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{in: tc.in}, tc.place, tc.title)
			if how != tc.want || strings.HasPrefix(page.Title, "Who made") {
				t.Errorf("it ended %q with the page %q, want %q and none", how, page.Title, tc.want)
			}
		})
	}
}

// Ethereum's node keeps no receipts of last week, so another is asked.
func TestReceiptsComeFromANodeThatKeepsThem(t *testing.T) {
	t.Parallel()
	c := madeUp{in: func(n int64, at time.Time) []madeTx {
		txs := slices.Repeat([]madeTx{usual(n)}, 10)
		if at.Before(moveBegan) {
			return txs
		}
		return append(txs, slices.Repeat([]madeTx{{from: account("a", 1), to: account("b", 1), input: "0x7ccc3ebc", failed: true}}, 10)...)
	}}
	it := store.Item{Kind: "finding", Place: "txcount/ethereum", URL: "https://www.growthepie.com/fundamentals/transaction-count", Title: "Weekly transactions on Ethereum Mainnet up 100 % in a week", At: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	b := breakdownOf(context.Background(), breakdownClient(serveChain(t, c)), it, askedOn)
	if len(b.Pages) == 0 || !strings.Contains(b.Pages[0].Text, " more failed, against none of the earlier ones read") {
		t.Errorf("it ended %q with %+v", b.Senders, b.Pages)
	}
}

// noHours is a growthepie that does not answer.
func noHours(string) ([]byte, error) { return nil, errors.New("down") }

// A page the time ran out on is kept, and the log says it is not whole. Whose
// the change was is then not known, and it is not said to be nobody's.
func TestAPageCutShortSaysSoInTheLog(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a := serveChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return []madeTx{usual(n), {from: account("3", n), to: account("b", 1), input: "0x"}}
	}})
	answers := a.instead
	a.instead = func(address string) (int, string, bool) {
		if strings.HasPrefix(address, llamaPrices) {
			stop()
		}
		// What is on its way when the time ends is cut off, and is no question.
		if ctx.Err() != nil {
			return http.StatusServiceUnavailable, "", true
		}
		return answers(address)
	}
	it := store.Item{Title: "Weekly transactions on Fraxtal up 100 % in a week", At: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	if page, how := senders(ctx, breakdownClient(a), noHours, "growthepie.com", "txcount", "fraxtal", askedOf(it), Course{}); how != "read in part" || !strings.Contains(page.page.Text, account("b", 1)) || page.nobody != "" {
		t.Errorf("it ended %q, nobody %q\n%s", how, page.nobody, page.page.Text)
	}
}

// Of a node that gives few answers a second half as much is read, or the
// time is over before anything is said of what the transactions did.
func TestLessIsReadOfASlowNode(t *testing.T) {
	c := madeUp{in: func(n int64, _ time.Time) []madeTx { return slices.Repeat([]madeTx{usual(n)}, 40) }}
	ask := nodeAsker(func(_ string, body []byte) ([]byte, error) { return []byte(c.answer(t, string(body))), nil }, "", 0, nil)
	for pace, want := range map[int]int{0: 1600, 30: 800} {
		if got := len(sampleOf(ask, chainNode{batch: 5, pace: pace}, 1, 1000).txs); got != want {
			t.Errorf("pace %d: it read %d transactions, want %d", pace, got, want)
		}
	}
}

// A contract is told when its change is more than chance makes: 12 calls
// in 12 of 100 blocks where there were none are, 6 are not.
func TestAChangeChanceMakesIsNotTold(t *testing.T) {
	calls := func(n int) map[string]tally {
		s := sampled{blocks: 100, each: 1}
		for i := range n {
			s.txs, s.block = append(s.txs, sent{From: account("1", 1)}), append(s.block, i)
		}
		return s.counted(sender)
	}
	for n, want := range map[int]int{6: 0, 12: 1} {
		rose, _ := changes(nil, calls(n))
		_, fell := changes(calls(n), nil)
		if len(rose) != want || len(fell) != want {
			t.Errorf("%d calls: %v rose and %v fell, want %d", n, rose, fell, want)
		}
	}
}

// A contract is called what growthepie labels it on its own chain, and it
// is said that growthepie does: the same address has another name on Base,
// and one with no name has none here. Recorded on 27 December 2026, cut to
// four of the 10,000.
func TestAContractIsCalledWhatGrowthepieLabelsIt(t *testing.T) {
	body, err := testdata.ReadFile("testdata/growthepie-labels.json")
	if err != nil {
		t.Fatal(err)
	}
	const oracle, executor, nameless = "0xe844701934d9c6085b292e428f41b911cc0b3872", "0x278d858f05b94576c1e6f73285886876ff6ef8d2", "0xe5af4835c8723a38e5f08833d2a72a5c28f92781"
	get := func(string) ([]byte, error) { return body, nil }
	labels, _ := labelsOf(get, 42161, []string{oracle, nameless})
	names := calledNames{labels: labels}
	for address, want := range map[string]string{
		oracle:   "Compressed Oracle of Metric (" + oracle + "), as growthepie labels it, under oracle",
		executor: executor, // not asked for
		nameless: nameless,
	} {
		if got := names.called(address); got != want {
			t.Errorf("it is called %q, want %q", got, want)
		}
	}
	labels, answered := labelsOf(get, 42161, []string{executor})
	if got, want := labels[executor], "StrategyExecutor ("+executor+"), as growthepie labels it, under trading"; got != want || !answered {
		t.Errorf("it is labelled %q, want %q", got, want)
	}
	if got, _ := labelsOf(get, 10, []string{oracle}); len(got) > 0 {
		t.Errorf("a label of another chain is told: %v", got)
	}
}

// A call an account makes once in a while is not what it does.
func TestOnlyTheUsualCallsOfAnAccountAreNamed(t *testing.T) {
	to := account("b", 1)
	s := sampled{blocks: 1, each: 1}
	for i := range 40 {
		input := "0x7ccc3ebc"
		if i < 3 {
			input = "0x11112222"
		}
		s.txs, s.block = append(s.txs, sent{From: account("a", 1), To: &to, Input: input}), append(s.block, 0)
	}
	n := calledNames{functions: map[string]string{"0x7ccc3ebc": "scan", "0x11112222": "setOwner"}}
	if got, want := n.did(s, account("a", 1)), "In the blocks read 100 % of its transactions went to "+to+", calling scan."; got != want {
		t.Errorf("it says %q, want %q", got, want)
	}
}

// An outcome that surely changed is still not told when it is a small part
// of what the chain did: here 1 in 15 of the added calls fails.
func TestASmallOutcomeIsNotTold(t *testing.T) {
	t.Parallel()
	c := madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		txs := []madeTx{usual(n)}
		for i := range 15 {
			txs = append(txs, madeTx{from: account("a", 1), to: account("b", 1), input: "0x7ccc3ebc", failed: i == 7})
		}
		return txs
	}}
	page, _ := readChain(t, c, "txcount", "Weekly transactions on Fraxtal up 900 % in a week")
	if !strings.Contains(page.Text, "What the transactions did") || strings.Contains(page.Text, "more failed") {
		t.Errorf("want what they did and nothing of the few that failed in\n%s", page.Text)
	}
}

// A few receipts of one of the two times say nothing of what its
// transactions did, so nothing is told of what changed.
func TestAFewReceiptsAreNotTold(t *testing.T) {
	c := madeUp{in: func(n int64, _ time.Time) []madeTx {
		return []madeTx{{from: account("a", n), to: account("b", 1), input: "0x7ccc3ebc", failed: n >= 1000}}
	}}
	from := func(first int64, each float64) sampled {
		s := sampled{blocks: 300, each: each}
		for i := range 300 {
			n := first + int64(i)
			s.txs, s.block = append(s.txs, sent{Hash: fmt.Sprintf("0x%064x", n<<8), From: account("a", n), Input: "0x7ccc3ebc"}), append(s.block, i)
		}
		return s
	}
	for most, want := range map[int]bool{30: false, 200: true} {
		var mu sync.Mutex
		left := most
		node := nodeAsker(func(_ string, body []byte) ([]byte, error) { return []byte(c.answer(t, string(body))), nil }, "", 0, nil)
		ask := func(method string, params []string) []json.RawMessage {
			mu.Lock()
			defer mu.Unlock()
			// Those of the time before, up to the 300th block.
			if strings.HasPrefix(params[0], `["0x`+strings.Repeat("0", 59)) {
				if left -= len(params); left < 0 {
					return make([]json.RawMessage, len(params))
				}
			}
			return node(method, params)
		}
		got := outcomesText(ask, func(string) ([]byte, error) { return nil, errors.New("down") }, chainNode{}, from(1, 1), from(5000, 3), said{thing: "transactions", moved: "rise", more: "more"})
		if (got != "") != want {
			t.Errorf("with %d receipts of the time before it says %q", most, got)
		}
	}
}

// What a transaction did is read from its receipt.
func TestATransactionIsSortedByWhatItDid(t *testing.T) {
	const swap = "0xc42079f94a6350d7e6235f29174924f928cc2ac818eb64fed8004e115fbcca67"
	event := func(topics ...string) receiptLog { return receiptLog{Address: account("c", 7), Topics: topics} }
	from, to := "0x"+strings.Repeat("0", 64), "0x"+strings.Repeat("0", 63)+"1"
	for _, tc := range []struct {
		name   string
		tx     sent
		status string
		logs   []receiptLog
		want   string
	}{
		{"failed", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x0", nil, "failed"},
		{"a trade", sent{Input: "0x7ccc3ebc", Value: "0x5"}, "0x1", []receiptLog{event(transferEvent, from, to), event(swap)}, "traded on an exchange"},
		{"tokens", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(transferEvent, from, to)}, "moved tokens and logged no trade by a name known"},
		{"ETH", sent{Input: "0x", Value: "0xde0b6b3a7640000"}, "0x1", nil, "only sent the chain's own coin"},
		// ZKsync logs a transfer of ETH like one of a token.
		{"ETH on ZKsync", sent{Input: "0x", Value: "0x5"}, "0x1", []receiptLog{event(transferEvent, from, to)}, "only sent the chain's own coin"},
		{"a fee of a trade", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(to), event(transferEvent, from, to)}, "moved tokens and logged no trade by a name known"},
		{"ETH to a contract", sent{Input: "0x7ccc3ebc", Value: "0x5"}, "0x1", nil, "did something else"},
		{"nothing", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", nil, "went through and left no event, so no standard token moved"},
		{"a fee alone", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(transferEvent, from, bootloader)}, "went through and left no event, so no standard token moved"},
		{"another event", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(from)}, "did something else"},
	} {
		outs, _ := outcomesOf([]sent{tc.tx}, []receipt{{Status: tc.status, Logs: tc.logs}}, map[string]string{swap: "Swap", to: "SwapFeeUpdated"})
		if len(outs) != 1 || outs[tc.want] != 1 {
			t.Errorf("%s: %v, want %q", tc.name, outs, tc.want)
		}
	}
	// With no names of events a trade cannot be told from a transfer.
	outs, _ := outcomesOf([]sent{{Input: "0x7ccc3ebc"}}, []receipt{{Status: "0x1", Logs: []receiptLog{event(transferEvent, from, to), event(swap)}}}, nil)
	if outs["did something else"] != 1 {
		t.Errorf("with no names: %v", outs)
	}
}

// One full block among those read is chance, and its account is not named
// for a rise that many made.
func TestOneFullBlockNamesNobody(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return append(burst(n, 30), usual(n), madeTx{from: account("3", n), to: account("b", 2), input: "0x"}, madeTx{from: account("4", n), to: account("b", 2), input: "0x"})
	}}, "txcount", "Weekly transactions on Fraxtal up 200 % in a week")
	if how != "read" || strings.Contains(page.Text, account("a", 1)) || !strings.Contains(page.Text, account("b", 2)) || strings.Contains(page.Text, "surely sent") || strings.Contains(page.Text, "together sent") {
		t.Errorf("it ended %q\n%s", how, page.Text)
	}
}

// What says nothing is left out: a contract with a small part of the
// change, and transactions of which only that they did something is known.
func TestWhatSaysNothingIsLeftOut(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
		txs := []madeTx{usual(n)}
		if at.Before(moveBegan) {
			return txs
		}
		for i := range int64(6) {
			txs = append(txs, madeTx{from: account("3", 10*n+i), to: account("b", 2), input: "0x33334444", odd: true})
		}
		if n%4 == 0 {
			txs = append(txs, madeTx{from: account("4", n), to: account("b", 3), input: "0x33334444", odd: true})
		}
		return txs
	}}, "txcount", "Weekly transactions on Fraxtal up 600 % in a week")
	if how != "read" || !strings.Contains(page.Text, "1. "+account("b", 2)) || strings.Contains(page.Text, account("b", 3)) || strings.Contains(page.Text, "something else") {
		t.Errorf("it ended %q\n%s", how, page.Text)
	}
}

// Active addresses are counted by account, and the page says which
// contract the new ones called. An account counts for every contract it
// called, so one that called ScanVault after another contract the week
// before is not missing there. The accounts of a few blocks are no measure
// of a day's, so the page is there though the title says far more.
func TestNewAccountsAreToldByWhatTheyCalled(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n), {from: account("1", n), to: account("b", 1), input: "0x"}}
		}
		return []madeTx{{from: account("1", n), to: account("b", 1), input: "0x"}, usual(n), {from: account("3", n), to: account("b", 2), input: "0x"}}
	}}, "daa", "Daily active addresses on Fraxtal, weekly average up 900 % in a week")
	want := "Called more than before, the largest change first: 1. " + account("b", 2) + ": "
	const none = " of the rise, most of them with no function called."
	if how != "read" || page.URL != "https://fraxscan.com/address/"+account("b", 2) || !strings.Contains(page.Text, " accounts sent a transaction in ") || !strings.Contains(page.Text, want) || !strings.Contains(page.Text, none) || strings.Contains(page.Text, account("b", 1)) || strings.Contains(page.Text, "surely sent") || strings.Contains(page.Text, "together sent") {
		t.Errorf("it ended %q, %s\n%s", how, page.URL, page.Text)
	}
}

// What went the other way is told too: a bot that took another's place
// is no whole rise, and no share is of more than all that rose.
func TestWhatFellIsToldBesideWhatRose(t *testing.T) {
	t.Parallel()
	bot := func(i int64) madeTx { return madeTx{from: account("a", i), to: account("b", i), input: "0x7ccc3ebc"} }
	page, how := readChain(t, madeUp{in: func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n), bot(1), bot(1), bot(1)}
		}
		return []madeTx{usual(n), bot(2), bot(2), bot(2), bot(2)}
	}}, "txcount", "Weekly transactions on Fraxtal up 25 % in a week")
	if how != "read" || !strings.Contains(page.Text, "Called more than before, the largest change first: 1. "+account("b", 2)) || !strings.Contains(page.Text, "Called less than before, the largest change first: 1. ScanVault") {
		t.Errorf("it ended %q\n%s", how, page.Text)
	}
	for _, m := range regexp.MustCompile(`([0-9,]+) %`).FindAllStringSubmatch(page.Text, -1) {
		if v, err := strconv.Atoi(m[1]); err != nil || v > 100 {
			t.Errorf("it says %s\n%s", m[0], page.Text)
		}
	}
}

// A move one day made is held against that day on the dashboard, and the
// page says it is about the day and not the week.
func TestAOneDayMoveIsHeldAgainstThatDay(t *testing.T) {
	sample := func(perBlock int) sampled {
		s := sampled{blocks: 300, each: 10}
		for n := range int64(300) {
			for i := range int64(perBlock) {
				s.txs, s.block = append(s.txs, sent{From: account("1", 10*n+i), To: new(string(account("b", i)))}), append(s.block, int(n))
			}
		}
		return s
	}
	none := func(string) ([]byte, error) { return nil, errors.New("down") }
	ask := func(_ string, params []string) []json.RawMessage { return make([]json.RawMessage, len(params)) }
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		change float64
		want   string
	}{{1, "read"}, {9, "moved otherwise"}} {
		w := windowsOf(asked{}, Course{Shape: CourseDay, Day: day, change: tc.change})
		page, how := chainReader{get: none, ask: ask, receipts: ask, c: chainNodes["mantle"]}.sendersPage("Mantle", w, sample(2), sample(4), false, true)
		if how != tc.want || how == "read" && !strings.HasPrefix(page.page.Text, "This is about one day, 5 December 2026, which made most of the rise, and not about the whole week. ") {
			t.Errorf("a day the dashboard has up %v: it ended %q\n%s", tc.change, how, page.page.Text)
		}
	}
}

// The day that made the change is read against the same day of the week
// before, and a change over 30 days against the week of 30 days before.
func TestTheDaysReadAreThoseTheNumberCompares(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		title  string
		course Course
		want   windows
	}{
		{"Weekly transactions on Ink up 30 % in a week", Course{}, windows{now: day(12, 9), before: day(12, 2), long: 7 * 24 * time.Hour, change: 0.3}},
		{"Weekly transactions on Ink up 30 % in 30 days", Course{}, windows{now: day(12, 9), before: day(11, 9), long: 7 * 24 * time.Hour, change: 0.3}},
		// A dashboard that counts the days that were over ends a day before.
		{"Weekly transactions on Ink down 30 % in a week", Course{Shape: CourseSpread, end: day(12, 14)}, windows{now: day(12, 8), before: day(12, 1), long: 7 * 24 * time.Hour, change: -0.3}},
		{"Weekly transactions on Ink up 30 % in a week", Course{Shape: CourseDay, Day: day(12, 12), end: day(12, 14), change: 3}, windows{now: day(12, 12), before: day(12, 5), long: 24 * time.Hour, change: 3}},
	} {
		if got := windowsOf(askedOf(store.Item{Title: tc.title, At: day(12, 15)}), tc.course); got != tc.want {
			t.Errorf("%s, %q: reads %v, want %v", tc.title, tc.course.Shape, got, tc.want)
		}
	}
}

// What a node refuses for its limit is asked again after a moment, that
// alone, and not for ever: Arbitrum's refuses a whole call and Mantle's
// a part of one, 27 December 2026.
func TestWhatANodeRefusesIsAskedAgain(t *testing.T) {
	const refused = `{"id":%d,"error":{"code":-32016,"message":"rate limit exceeded"}}`
	for _, tc := range []struct {
		name   string
		answer func(call int, body string) (string, error)
		waits  []time.Duration
		want   []string
	}{
		{"a part", func(call int, body string) (string, error) {
			if call == 0 {
				return `[{"id":0,"result":"a"},` + fmt.Sprintf(refused, 1) + `]`, nil
			}
			if strings.Contains(body, `"p0"`) || !strings.Contains(body, `"p1"`) {
				t.Errorf("asked again for %s", body)
			}
			return `[{"id":0,"result":"b"}]`, nil
		}, []time.Duration{time.Second}, []string{`"a"`, `"b"`}},
		{"a whole call, for ever", func(int, string) (string, error) { return "", sources.ErrLimited }, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}, []string{"", ""}},
		{"an error that stays", func(int, string) (string, error) {
			return `[{"id":0,"error":{"code":-32000,"message":"header not found"}},{"id":1,"result":"b","error":null}]`, nil
		}, nil, []string{"", `"b"`}},
		{"another failure", func(int, string) (string, error) { return "", errors.New("down") }, nil, []string{"", ""}},
		{"what it does not have", func(int, string) (string, error) {
			return `[{"id":1,"result":"b"},{"id":0,"result":null},{"id":7,"result":"x"}]`, nil
		}, nil, []string{"", `"b"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var waits []time.Duration
			calls := 0
			ask := nodeAsker(func(_ string, body []byte) ([]byte, error) {
				calls++
				s, err := tc.answer(calls-1, string(body))
				return []byte(s), err
			}, "https://node.example", 0, func(d time.Duration) error { waits = append(waits, d); return nil })
			var got []string
			for _, raw := range ask("eth_x", []string{`["p0"]`, `["p1"]`}) {
				got = append(got, string(raw))
			}
			if !slices.Equal(got, tc.want) || !slices.Equal(waits, tc.waits) {
				t.Errorf("it gave %q after %v, want %q after %v", got, waits, tc.want, tc.waits)
			}
		})
	}
}

// A node that refuses for good is asked four calls in all and never again,
// however many want to ask it, since one that asks on gets its address
// blocked.
func TestANodeThatKeepsRefusingIsLeftAlone(t *testing.T) {
	var calls atomic.Int32
	var waits []time.Duration
	ask := nodeAsker(func(string, []byte) ([]byte, error) {
		calls.Add(1)
		return nil, sources.ErrLimited
	}, "https://node.example", 0, func(d time.Duration) error { waits = append(waits, d); return nil })
	together(8, 4, func(int) { ask("eth_x", []string{`["p"]`}) })
	was := calls.Load()
	ask("eth_x", []string{`["p"]`})
	// Four at once may each be refused in each of the four rounds.
	if was > 16 || calls.Load() != was || !slices.Equal(waits, limitWaits) {
		t.Errorf("it asked %d times and then %d more, after %v", was, calls.Load()-was, waits)
	}
}

// Two calls refused beside each other wait once, and not one after the
// other, which would spend two of the three waits on one refusal.
func TestCallsANodeRefusedTogetherWaitOnce(t *testing.T) {
	var both sync.WaitGroup
	both.Add(2)
	var calls atomic.Int32
	var waits []time.Duration
	ask := nodeAsker(func(string, []byte) ([]byte, error) {
		if calls.Add(1) > 2 {
			return []byte(`[{"id":0,"result":"a"}]`), nil
		}
		both.Done()
		both.Wait()
		return nil, sources.ErrLimited
	}, "https://node.example", 0, func(d time.Duration) error { waits = append(waits, d); return nil })
	together(2, 2, func(int) {
		if got := ask("eth_x", []string{`["p"]`}); string(got[0]) != `"a"` {
			t.Errorf("it gave %s", got)
		}
	})
	if !slices.Equal(waits, limitWaits[:1]) {
		t.Errorf("it waited %v", waits)
	}
}

// A node with a pace is asked a call at a time, each held for as long as
// its answers take at that pace.
func TestANodeIsAskedAtItsPace(t *testing.T) {
	var at, most atomic.Int32
	var waits []time.Duration
	ask := nodeAsker(func(string, []byte) ([]byte, error) {
		most.Store(max(most.Load(), at.Add(1)))
		defer at.Add(-1)
		return []byte(`[{"id":0,"result":"a"},{"id":1,"result":"b"}]`), nil
	}, "https://node.example", 20, func(d time.Duration) error { waits = append(waits, d); return nil })
	together(6, 3, func(int) { ask("eth_x", []string{`["p"]`, `["q"]`}) })
	if most.Load() != 1 || !slices.Equal(waits, slices.Repeat([]time.Duration{100 * time.Millisecond}, 6)) {
		t.Errorf("%d calls at once, held for %v", most.Load(), waits)
	}
}

// Whatever a node answers is read without a fault: it is a stranger's
// server.
func FuzzNodeAnswers(f *testing.F) {
	for _, name := range []string{"node-blocks-ink.json", "node-receipts-ink.json", "growthepie-labels.json", "growthepie-txcount-ink-hours.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`[{"id":0,"result":{"number":"0x7fffffffffffffff","timestamp":"0x1","transactions":[{"hash":"0x","from":"0x","to":null}]}}]`))
	f.Fuzz(func(t *testing.T, body []byte) {
		ask := nodeAsker(func(string, []byte) ([]byte, error) { return body, nil }, "", 0, func(time.Duration) error { return context.Canceled })
		get := func(string) ([]byte, error) { return body, nil }
		const oracle = "0xe844701934d9c6085b292e428f41b911cc0b3872"
		if l, _ := labelsOf(get, 42161, []string{oracle}); len(l) > 0 && !strings.Contains(l[oracle], oracle) {
			t.Errorf("a label is told without its address: %q", l)
		}
		c := chainNode{id: 1, batch: 3, explorer: "https://explorer.example"}
		_, newest, ok := readMined(ask("eth_getBlockByNumber", []string{"[]"})[0])
		if ok {
			_, _ = blockMadeAt(ask, newest, madeFirst)
		}
		s := sampleOf(ask, c, 1, 9)
		w := windows{now: madeFirst, before: madeFirst, long: week * 24 * time.Hour, edges: [4]int64{5, 9, 1, 5}}
		// Whatever the hours are, the time from a jump is held against one as long
		// that is over by then.
		if days, hours, err := countsOf(get, "ink"); err == nil {
			d := windowsOf(asked{at: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), days: week}, Course{})
			d.change, w.by = 1, movedBy(days, d)
			if cut, ok := jumpIn(hours, d, true); ok && (cut.before.Add(cut.long).After(cut.now) || !cut.now.Add(cut.long).Equal(d.now.Add(d.long)) || !(cut.by > 0)) {
				t.Errorf("a jump is read as %+v", cut)
			}
		}
		// The change a sample shows against nothing, whatever is in it.
		_, _ = chainReader{get, ask, ask, c, mined{9, madeNewest}}.sendersPage("X", w, sampled{blocks: 1, each: 1}, repeated(s), false, true)
		if s.blocks > 0 && len(s.txs) != len(s.block) {
			t.Errorf("%d transactions are of %d blocks", len(s.txs), len(s.block))
		}
	})
}

// repeated is a sample as often as makes it enough to be told.
func repeated(s sampled) sampled {
	out := sampled{each: 1}
	for len(s.txs) > 0 && len(out.txs) < 2*sampleLeast {
		for i, t := range s.txs {
			out.txs, out.block = append(out.txs, t), append(out.block, out.blocks+s.block[i])
		}
		out.blocks += s.blocks
	}
	return out
}

// An address a node answered with odd letters in it is asked about in JSON all the same,
// which the fuzzing in CI found it was not.
func TestAnOddAddressIsAskedAboutInJSON(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"0xab", "\x7f\x01", "\xff", `"\`, "é\u2028"} {
		var back string
		if err := json.Unmarshal([]byte(jsonText(s)), &back); err != nil {
			t.Errorf("%q is quoted as %s: %v", s, jsonText(s), err)
		}
	}
}
