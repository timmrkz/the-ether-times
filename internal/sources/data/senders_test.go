package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// madeUp is a chain of the tests, a block every 2 seconds up to newest,
// with the transactions that in gives of a block by its number and time.
type madeUp struct {
	in func(n int64, at time.Time) []madeTx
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

// serveChain is serve with Fraxtal's node, which has the blocks of c, the
// token of the tests as DefiLlama names it, and the functions called as
// Sourcify's list does.
func serveChain(t testing.TB, c madeUp) *apis {
	t.Helper()
	a := serve(t)
	a.instead = func(address string) (int, string, bool) {
		if body, ok := strings.CutPrefix(address, chainNodes["fraxtal"].node+"/ "); ok {
			return 0, c.answer(t, body), true
		}
		switch {
		case strings.HasPrefix(address, llamaPrices+"fraxtal:"):
			return 0, `{"coins":{"fraxtal:` + account("c", 7) + `":{"symbol":"frxUSD"}}}`, true
		case strings.HasPrefix(address, sourcifyList+"function="):
			return 0, `{"ok":true,"result":{"function":{"0x7ccc3ebc":[{"name":"scan()","hasVerifiedContract":true}],"0x11112222":[{"name":"join_tg_invmru(address)","hasVerifiedContract":false}]},"event":{}}}`, true
		case strings.HasPrefix(address, "https://sourcify.dev/server/v2/contract/252/"+account("b", 1)):
			return 0, `{"compilation":{"name":"ScanVault"}}`, true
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
	b := Breakdown(context.Background(), breakdownClient(serveChain(t, c)), it)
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
			"One account made 6",
			"4 December to 10 December 2026", "11 December to 17 December 2026", "about 300k transactions in the days before",
			" more went through and left no event, so they moved no token",
			" more moved tokens with no trade, none before",
			"names them: frxUSD.",
			"1. 0xa000…0001: 300k transactions, none before",
			"In the blocks read 100 % of its transactions went to ScanVault (0xb000…0001), the name of its verified code on Sourcify, calling scan.",
			"2. the token frxUSD (0xc000…0007)", "none before",
		}},
		{"a fall", "Weekly transactions on Fraxtal down 60 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return bots(n)
			}
			return []madeTx{usual(n)}
		}, []string{
			"One account made 6", " of the fall in transactions on Fraxtal",
			"1. 0xa000…0001: no transactions, 300k before",
			"In the blocks read 100 % of its transactions went to ScanVault",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{tc.in}, "txcount", tc.title)
			if how != "read" || page.URL != "https://fraxscan.com/address/"+account("a", 1) {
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
		{"emptied", func(n int64) [][2]string { return [][2]string{{account("d", n), one}} }, "tokens went from 20 different addresses, nearly all into one, 0xe000…0005"},
		{"paid out", func(n int64) [][2]string { return [][2]string{{one, account("d", n)}} }, "tokens went to 20 different addresses, nearly all out of one, 0xe000…0005"},
		{"emptied, with ZKsync's fee", func(n int64) [][2]string {
			fee := "0x" + bootloader[26:]
			return [][2]string{{account("a", 2), fee}, {account("d", n), one}, {fee, account("a", 2)}}
		}, "tokens went from 20 different addresses, nearly all into one, 0xe000…0005"},
		{"a trade", func(n int64) [][2]string { return [][2]string{{account("d", n), one}, {one, account("d", n)}} }, ""},
		{"the same two", func(int64) [][2]string { return [][2]string{{account("d", 1), one}} }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{func(n int64, at time.Time) []madeTx {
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
		{"hardly any", "txcount", "Weekly transactions on Fraxtal up 30 % in a week", func(n int64, _ time.Time) []madeTx {
			if n%50 > 0 {
				return nil
			}
			return []madeTx{usual(n)}
		}, "too few read"},
		// One block in 300 is full of one account's: the few read tell
		// more of which blocks they are than of the week.
		{"by chance", "txcount", "Weekly transactions on Fraxtal up 30 % in a week", func(n int64, at time.Time) []madeTx {
			if at.Before(moveBegan) {
				return []madeTx{usual(n)}
			}
			return append(burst(n, 300), usual(n))
		}, "moved otherwise"},
		{"another number", "fees", "Weekly fees on Fraxtal up 30 % in a week", bot, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page, how := readChain(t, madeUp{tc.in}, tc.place, tc.title)
			if how != tc.want || strings.HasPrefix(page.Title, "Who made") {
				t.Errorf("it ended %q with the page %q, want %q and none", how, page.Title, tc.want)
			}
		})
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
		{"tokens", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(transferEvent, from, to)}, "moved tokens with no trade"},
		{"ETH", sent{Input: "0x", Value: "0xde0b6b3a7640000"}, "0x1", nil, "only sent the chain's own coin"},
		// ZKsync logs a transfer of ETH like one of a token.
		{"ETH on ZKsync", sent{Input: "0x", Value: "0x5"}, "0x1", []receiptLog{event(transferEvent, from, to)}, "only sent the chain's own coin"},
		{"nothing", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", nil, "went through and left no event, so they moved no token"},
		{"a fee alone", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(transferEvent, from, bootloader)}, "went through and left no event, so they moved no token"},
		{"another event", sent{Input: "0x7ccc3ebc", Value: "0x0"}, "0x1", []receiptLog{event(from)}, "did something else"},
	} {
		outs, _ := outcomesOf([]sent{tc.tx}, []receipt{{Status: tc.status, Logs: tc.logs}}, map[string]string{swap: "Swap"})
		if len(outs) != 1 || outs[tc.want] != 1 {
			t.Errorf("%s: %v, want %q", tc.name, outs, tc.want)
		}
	}
}

// One full block among those read is chance, and its account is not named
// for a rise that many made.
func TestOneFullBlockNamesNobody(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return append(burst(n, 30), usual(n), madeTx{from: account("3", n), to: account("b", 2), input: "0x"}, madeTx{from: account("4", n), to: account("b", 2), input: "0x"})
	}}, "txcount", "Weekly transactions on Fraxtal up 200 % in a week")
	if how != "read" || !strings.HasPrefix(page.Text, "No few accounts made the rise") || strings.Contains(page.Text, "0xa000…0001") || !strings.Contains(page.Text, "0xb000…0002") {
		t.Errorf("it ended %q\n%s", how, page.Text)
	}
}

// What says nothing is left out: a contract with a small part of the
// change, and transactions of which only that they did something is known.
func TestWhatSaysNothingIsLeftOut(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{func(n int64, at time.Time) []madeTx {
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
	if how != "read" || !strings.Contains(page.Text, "1. 0xb000…0002") || strings.Contains(page.Text, "0xb000…0003") || strings.Contains(page.Text, "something else") {
		t.Errorf("it ended %q\n%s", how, page.Text)
	}
}

// Active addresses are counted by account, and the page says which
// contract the new ones called.
func TestNewAccountsAreToldByWhatTheyCalled(t *testing.T) {
	t.Parallel()
	page, how := readChain(t, madeUp{func(n int64, at time.Time) []madeTx {
		if at.Before(moveBegan) {
			return []madeTx{usual(n)}
		}
		return []madeTx{usual(n), {from: account("3", n), to: account("b", 1), input: "0x"}}
	}}, "daa", "Daily active addresses on Fraxtal, weekly average up 100 % in a week")
	if how != "read" || page.URL != "https://fraxscan.com/address/"+account("b", 1) || !strings.HasPrefix(page.Text, "Fraxtal has more active accounts by its own blocks: ") || !strings.Contains(page.Text, "1. ScanVault (0xb000…0001)") || strings.Contains(page.Text, "The accounts, the largest") {
		t.Errorf("it ended %q, %s\n%s", how, page.URL, page.Text)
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
		{"Weekly transactions on Ink up 30 % in a week", Course{}, windows{day(12, 9), day(12, 2), 7 * 24 * time.Hour}},
		{"Weekly transactions on Ink up 30 % in 30 days", Course{}, windows{day(12, 9), day(11, 9), 7 * 24 * time.Hour}},
		{"Weekly transactions on Ink up 30 % in a week", Course{Shape: CourseDay, Day: day(12, 12)}, windows{day(12, 12), day(12, 5), 24 * time.Hour}},
	} {
		if got := windowsOf(store.Item{Title: tc.title, At: day(12, 15)}, tc.course); got != tc.want {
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
			}, "https://node.example", func(d time.Duration) error { waits = append(waits, d); return nil })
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

// Whatever a node answers is read without a fault: it is a stranger's
// server.
func FuzzNodeAnswers(f *testing.F) {
	for _, name := range []string{"node-blocks-ink.json", "node-receipts-ink.json"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`[{"id":0,"result":{"number":"0x7fffffffffffffff","timestamp":"0x1","transactions":[{"hash":"0x","from":"0x","to":null}]}}]`))
	f.Fuzz(func(t *testing.T, body []byte) {
		ask := nodeAsker(func(string, []byte) ([]byte, error) { return body, nil }, "", func(time.Duration) error { return context.Canceled })
		get := func(string) ([]byte, error) { return body, nil }
		c := chainNode{id: 1, batch: 3, explorer: "https://explorer.example"}
		_, newest, ok := readMined(ask("eth_getBlockByNumber", []string{"[]"})[0])
		if ok {
			_, _ = blockMadeAt(ask, newest, madeFirst)
		}
		s := sampleOf(ask, c, 1, 9)
		w := windows{madeFirst, madeFirst, week * 24 * time.Hour}
		// The change a sample shows against nothing, whatever is in it.
		_, _ = sendersPage(get, ask, c, "X", w, sampled{blocks: 1, each: 1}, repeated(s), false, store.Item{Title: "up 1 % in a week"})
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
