package data

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A post of 28 December 2026 said where the money of a theft would go, with
// the address in it, and the drafts had $100 million arrive there. On the
// chain $2.6 million had, and had gone on the same day. A post of the 25th
// linked the transaction of a hack, which was of January, and no draft said
// so. OnChain reads what a story itself names, a transaction or an address,
// so the drafts have what happened there from the chain and not from who
// tells of it. See
// docs/decisions/2026-12-28-what-a-story-names-is-read-on-the-chain.md.

// namedTxs and namedAddresses are the most of each read for one story, and
// namedWait how long all of them may take, beside the pages research reads.
// An address is read from namedDays before the story's first item to now, and
// no further back than namedDaysMost, logsSpan blocks in a call, the most
// the node gives, and one with more than namedMoves transfers is a trading
// contract or an exchange, of which a list of coins says nothing.
const (
	namedTxs       = 4
	namedAddresses = 3
	namedWait      = 45 * time.Second
	namedDays      = 21
	namedDaysMost  = 45
	namedMoves     = 400
	logsSpan       = 10_000
	blocksADay     = 7200
)

// toldLeast is what coins have to be worth in dollars to be told, since an
// address anybody writes about is sent dust, and coinsTold and gainersTold
// how many coins and how many accounts of a transaction are told.
// priceSure is how sure DefiLlama has to be of a price, of 1: the fake
// coins that take the names of real ones have none.
const (
	toldLeast   = 1000
	coinsTold   = 3
	gainersTold = 2
	priceSure   = 0.8
)

// llamaPricesThen is what DefiLlama says coins were worth at a second.
const llamaPricesThen = "https://coins.llama.fi/prices/historical/%d/%s"

// callWait is how long one call may take, and logsTries how often what gave
// no answer is asked again. Of the calls to the node of logNode most answer in
// half a second, and a quarter on 28 December 2026 never did, the same span as
// quick as any when it was asked again. So logNode is waited for less, logWait:
// of 48 of its answers the slowest took 2.2 seconds, and at four each what hung
// used up the time of a whole story.
const (
	callWait  = 4 * time.Second
	logWait   = 2500 * time.Millisecond
	logsTries = 5
)

// logNode is the node asked for the transfers of an address of any coin,
// logsSpan blocks at a time. On 28 December 2026 Cloudflare's gave none
// where there were some, with no error, and the others refused.
const logNode = "https://rpc.mevblocker.io"

// namedNodes are the nodes asked for what stands on Ethereum, one after the
// other for what the one before did not give. The first alone keeps up with a
// story, but on the user's Mac it had its limit spent on 27 December 2026, and
// on the 28th four of five stories came back with nothing, in times that fit
// its refusing better than any other failure. The second has old blocks and what stood
// at them too, and logNode comes last, since a quarter of its calls hang.
var namedNodes = []string{receiptNodes[0], "https://cloudflare-eth.com", logNode}

// silentMost is how many calls in a row a node may meet with an error or with
// nothing before a story asks it nothing more. logNode has no other in its place.
const silentMost = 2

// heard is what came of the calls of one story to each node, by its address,
// for the log: of a reading that ended with no answer it alone says why.
type heard struct {
	mu sync.Mutex
	of map[string]*heardOf
	// missed is what was asked for and nobody gave, in the order it was found
	// missing.
	missed []string
}

// heardOf counts the calls to one node: those it answered, refused for its
// limit, met with an error, and left with no answer at all. row is how many of
// the last two came one after the other. unfit is how many answers were none to
// what was asked, see fits.
type heardOf struct{ gave, refused, failed, silent, row, unfit int }

func newHeard() *heard {
	h := &heard{of: map[string]*heardOf{}}
	for _, n := range namedNodes {
		h.of[n] = &heardOf{}
	}
	return h
}

// left says the node at address gave nothing so often that it is asked no
// more.
func (h *heard) left(address string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.of[address]
	return n != nil && address != logNode && n.row >= silentMost
}

// hear counts a call to address that ended with got or err.
func (h *heard) hear(address string, got []byte, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.of[address]
	if n == nil {
		return
	}
	n.row++
	switch {
	case errors.Is(err, sources.ErrLimited):
		n.refused++
	case errors.Is(err, sources.ErrStatus):
		n.failed++
		return
	case err != nil:
		n.silent++
		return
	// Some nodes say it inside an answer, with the status of a good one.
	case bytes.Contains(got, []byte(`"error":`)) && limitSaid.Match(got):
		n.refused++
	default:
		n.gave++
	}
	n.row = 0
}

// unfit counts an answer of the node at address that was none.
func (h *heard) unfit(address string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := h.of[address]; n != nil {
		n.unfit++
	}
}

// miss notes that nobody gave what.
func (h *heard) miss(what string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Contains(h.missed, what) {
		h.missed = append(h.missed, what)
	}
}

// said is what was heard of each node that did not give everything, to stand
// after how a reading ended, "" where all did.
func (h *heard) said() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := ""
	for _, address := range namedNodes {
		if n := h.of[address]; n.refused+n.failed+n.silent+n.unfit > 0 {
			out += fmt.Sprintf(", %s answered %d, refused %d for its limit, met %d with an error and left %d unanswered",
				strings.TrimPrefix(address, "https://"), n.gave, n.refused, n.failed, n.silent)
			if n.unfit > 0 {
				out += fmt.Sprintf(", with %d answers that were none", n.unfit)
			}
		}
	}
	if len(h.missed) > 0 {
		out += ", and nobody gave " + strings.Join(h.missed, ", ")
	}
	return out
}

// errLeft is a call not made, see heard.left.
var errLeft = errors.New("the node gives no answer")

// noAccount is where new coins come from, and where burnt ones go.
const noAccount = "0x0000000000000000000000000000000000000000"

// A handle is a transaction or an address a story names, on the chain of
// that key of chainNodes. linked is one in a link or on a page an item leads
// to alone: an article links more than its news, and has an address for
// donations at its foot, so what is found there is told only where it moved
// a coin the story names.
type handle struct {
	chain, id string
	linked    bool
}

// otherCoin is the chains of chainNodes whose own coin is not ETH, so what a
// transaction moved of it is not told.
var otherCoin = map[string]bool{"celo": true, "fraxtal": true, "gnosis": true, "mantle": true}

func (h handle) tx() bool { return len(h.id) == 66 }

var (
	// handleSaid is a transaction or an address in a text, and what stands
	// before it. One in a link or after a chain's name and a colon, as
	// ethereum:0x, a coin, is none.
	handleSaid = regexp.MustCompile(`(^|[^0-9A-Za-z/:=?&#_])(0x(?:[0-9a-fA-F]{64}|[0-9a-fA-F]{40}))(?:[^0-9A-Za-z]|$)`)
	linkSaid   = regexp.MustCompile(`https?://[^\s"'<>)\]]+`)
	// chainNear is a chain's name, for the last one before a handle to say
	// where it is.
	chainNear = regexp.MustCompile(`(?i)\b(ethereum|mainnet|base|arbitrum(?: one)?|bnb|bsc|binance smart chain|polygon|optimism|op mainnet|avalanche|solana|tron|linea|zksync(?: era)?|gnosis|sonic|unichain|hyperliquid|hyperevm|berachain|mantle|celo|scroll|blast|ink|plasma|monad|robinhood chain|l2)\b`)
	handleID  = regexp.MustCompile(`^0x(?:[0-9a-f]{64}|[0-9a-f]{40})$`)
	coinWord  = regexp.MustCompile(`[A-Za-z0-9.+₮]+`)
)

// anyChain is the chain of a link that shows every one.
const anyChain = "any"

// chainNearMost is how many letters before a handle its chain is looked for.
const chainNearMost = 80

// chainAfter is a chain said right after a handle, as in 0x… on Base, which
// goes before the one said ahead of it.
var chainAfter = regexp.MustCompile(`(?i)^[^.;\n]{0,40}?\bon (?:the )?` + strings.TrimPrefix(chainNear.String(), `(?i)\b`))

// explorers is the chain of chainNodes whose explorer is at a host.
var explorers = func() map[string]string {
	out := map[string]string{"eth.blockscout.com": "ethereum"}
	for key, c := range chainNodes {
		out[strings.TrimPrefix(c.explorer, "https://")] = key
	}
	return out
}()

// OnChainRead is how OnChain ended where it read all the story names.
const OnChainRead = sendersRead

// ReadWhole says that how is of a reading of all the story names. What the
// nodes did stands after it, see heard.said.
func ReadWhole(how string) bool {
	how, _, _ = strings.Cut(how, ", ")
	return how == OnChainRead
}

// OnChain is what the chain says of the transactions and the addresses the
// items of a story or its note name, a sentence or more for each on a line of
// its own, and how reading it ended, for the log, empty where the story names
// none. It says only what the chain has: what was not found, or not read
// whole, is not told, since a node that has nothing and one that will not say
// answer alike. Addresses are cut short as people write them.
func OnChain(ctx context.Context, client *http.Client, items []store.Item, note string) (said, how string) {
	texts, pages, links := wordsOf(items, note)
	handles := handlesOf(texts, pages, links)
	if len(handles) == 0 {
		return "", ""
	}
	within, stop := context.WithTimeout(ctx, namedWait)
	defer stop()
	r := newNamedReader(within, client, coinsNamed(slices.Concat(texts, pages)))
	for _, it := range items {
		if from := it.At.AddDate(0, 0, -namedDays); !it.At.IsZero() && (r.from.IsZero() || from.Before(r.from)) {
			r.from = from
		}
	}
	r.among = map[string]bool{}
	for _, h := range handles {
		r.reach(h.chain)
		r.among[h.id] = true
	}
	lines, whole := make([]string, len(handles)), make([]bool, len(handles))
	together(len(handles), 2, func(i int) {
		if handles[i].tx() {
			lines[i], whole[i] = r.transaction(handles[i])
		} else {
			lines[i], whole[i] = r.address(handles[i])
		}
	})
	how = OnChainRead
	switch {
	case !slices.Contains(whole, true):
		how = sendersNoAnswer
	case slices.Contains(whole, false):
		how = sendersInPart
	}
	how += r.heard.said()
	lines = slices.DeleteFunc(lines, func(l string) bool { return l == "" })
	return strings.Join(lines, "\n"), how
}

// NamesOnChain says the items of a story or its note name something OnChain
// reads.
func NamesOnChain(items []store.Item, note string) bool {
	return len(handlesOf(wordsOf(items, note))) > 0
}

// wordsOf is the texts of a story, its items and its note, those of the pages
// they lead to, and every link of them.
func wordsOf(items []store.Item, note string) (texts, pages, links []string) {
	texts = append(texts, note)
	for _, it := range items {
		texts, links = append(texts, it.Title, it.Text), append(append(links, it.URL), it.Links...)
		for _, l := range it.Linked {
			pages, links = append(pages, l.Title, l.Text), append(links, l.URL)
		}
	}
	for _, t := range slices.Concat(texts, pages) {
		links = append(links, linkSaid.FindAllString(t, -1)...)
	}
	return texts, pages, links
}

// handlesOf is the handles of texts, then those of pages and links alone, the
// transactions and the addresses each held to the most read. A link says
// which chain one is on, and one in the explorer of a chain the app does not
// read is left out. What its words name with no chain is on the chain most of its
// links are on: the wallet that got what Arbitrum gave back to Binance was read
// on Ethereum, where it had other coins of other weeks.
func handlesOf(texts, pages, links []string) []handle {
	var linked []handle
	for _, l := range links {
		if h, ok := handleOfLink(l); ok {
			linked = append(linked, h)
		}
	}
	home, of := "ethereum", map[string]int{}
	for i, h := range linked {
		if h.chain != anyChain && !slices.ContainsFunc(linked[:i], func(o handle) bool { return o.id == h.id }) {
			of[h.chain]++
			if of[h.chain] > of[home] {
				home = h.chain
			}
		}
	}
	for i := range linked {
		if linked[i].chain == anyChain {
			linked[i].chain = home
		}
	}
	var all []handle
	add := func(h handle) {
		if h.chain != "" && !slices.ContainsFunc(all, func(o handle) bool { return o.id == h.id }) {
			all = append(all, h)
		}
	}
	for i, t := range slices.Concat(texts, pages) {
		for at := 0; at < len(t); {
			m := handleSaid.FindStringSubmatchIndex(t[at:])
			if m == nil {
				break
			}
			from, to := at+m[4], at+m[5]
			at = to
			h := handle{chain: home, id: strings.ToLower(t[from:to]), linked: i >= len(texts)}
			near := chainNear.FindAllString(t[max(0, from-chainNearMost):from], -1)
			if m := chainAfter.FindStringSubmatch(t[to:]); m != nil {
				near = append(near, m[1])
			}
			if n := len(near); n > 0 {
				h.chain = ""
				if ofEthereum(near[n-1]) {
					h.chain = "ethereum"
				}
			}
			if i := slices.IndexFunc(linked, func(l handle) bool { return l.id == h.id }); i >= 0 {
				h.chain = linked[i].chain
			}
			add(h)
		}
	}
	for _, h := range linked {
		add(h)
	}
	txs, addresses := 0, 0
	return slices.DeleteFunc(all, func(h handle) bool {
		if h.tx() {
			txs++
			return txs > namedTxs
		}
		addresses++
		// The addresses of other chains are left out: their nodes give the
		// transfers of a few minutes in a call.
		return addresses > namedAddresses || h.chain != "ethereum"
	})
}

func ofEthereum(chain string) bool {
	return strings.EqualFold(chain, "ethereum") || strings.EqualFold(chain, "mainnet")
}

// handleOfLink is the transaction or the address an explorer's page shows.
// The chain is empty for an explorer of none of chainNodes, and anyChain for
// Arkham's page of an address, which is of every chain.
func handleOfLink(link string) (handle, bool) {
	u, err := url.Parse(link)
	if err != nil {
		return handle{}, false
	}
	path := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(path) < 2 {
		return handle{}, false
	}
	kind, id := path[len(path)-2], strings.ToLower(path[len(path)-1])
	if kind != "tx" && kind != "address" || !handleID.MatchString(id) || (kind == "tx") != (len(id) == 66) {
		return handle{}, false
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	h := handle{chain: explorers[host], id: id, linked: true}
	if (host == "arkm.com" || host == "platform.arkhamintelligence.com") && kind == "address" {
		h.chain = anyChain
	}
	return h, true
}

// coinsNamed is every word of texts a coin can be called by.
func coinsNamed(texts []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range texts {
		for _, w := range coinWord.FindAllString(t, -1) {
			out[strings.Trim(w, ".")] = true
		}
	}
	return out
}

// asksOf is how the chain of that key is asked: Ethereum's nodes one after
// the other for what the one before did not give, nodeBatch at a time, and
// then once more, since a call that hung is answered the next time. Only the
// last is waited for when it refuses, the others have one to take their place.
// logs is how logNode is asked, the last of Ethereum's nodes: one asker for
// both, which stops for both where the node refuses.
func (h *heard) asksOf(chain string, post func(string, []byte) ([]byte, error), logs nodeAsk, wait func(time.Duration) error) nodeAsk {
	node := chainNodes[chain].node
	asks, batch := []nodeAsk{h.fitting(node, nodeAsker(post, node, chainNodes[chain].pace, wait))}, chainNodes[chain].batch
	if chain == "ethereum" {
		asks, batch = nil, nodeBatch
		for _, n := range namedNodes {
			if n != logNode {
				asks = append(asks, h.fitting(n, nodeAskerFor(nil, post, n, 0, wait)))
			}
		}
		asks = append(asks, logs)
		asks = append(asks, asks...)
	}
	return func(method string, params []string) []json.RawMessage {
		out := make([]json.RawMessage, len(params))
		for _, ask := range asks {
			for from := 0; from < len(params); from += batch {
				to := min(from+batch, len(params))
				askMissing(out[from:to], params[from:to], func(of []string) []json.RawMessage { return ask(method, of) })
			}
		}
		if slices.ContainsFunc(out, func(raw json.RawMessage) bool { return raw == nil }) {
			h.miss(method)
		}
		return out
	}
}

// fitting is ask of the node at address without the answers that are none, so
// the next node is asked for those: a run on the user's Mac on 29 December 2026
// ended with no answer though every node had given one.
func (h *heard) fitting(address string, ask nodeAsk) nodeAsk {
	return func(method string, params []string) []json.RawMessage {
		out := ask(method, params)
		for i, raw := range out {
			if raw != nil && !fits(method, raw) {
				h.unfit(address)
				out[i] = nil
			}
		}
		return out
	}
}

// fits says raw is an answer to method that something can be read from.
func fits(method string, raw json.RawMessage) bool {
	switch method {
	case "eth_call":
		_, ok := wordOf(raw)
		return ok
	case "eth_getBlockByNumber":
		_, _, ok := readMined(raw)
		return ok
	case "eth_getLogs":
		var of []movedCoin
		return json.Unmarshal(raw, &of) == nil
	case "eth_getTransactionReceipt", "eth_getTransactionByHash":
		return bytes.HasPrefix(raw, []byte("{"))
	}
	return true
}

// wordOf is the number a contract gave as the first word of raw.
func wordOf(raw json.RawMessage) (*big.Int, bool) {
	var s string
	if raw == nil || json.Unmarshal(raw, &s) != nil || len(s) < 66 {
		return nil, false
	}
	return new(big.Int).SetString(s[2:66], 16)
}

// askMissing fills the places of got that are nil with what ask gives for the
// params there, and asks for nothing where none is.
func askMissing(got []json.RawMessage, params []string, ask func([]string) []json.RawMessage) {
	var left []int
	var of []string
	for i, raw := range got {
		if raw == nil {
			left, of = append(left, i), append(of, params[i])
		}
	}
	if len(of) == 0 {
		return
	}
	for i, raw := range ask(of) {
		got[left[i]] = raw
	}
}

// namedReader is how OnChain reads: get asks DefiLlama, asks each chain's
// node by the chain, logs the node for the transfers of an address, and
// coins is what the story names, see coinsNamed.
type namedReader struct {
	get   func(string) ([]byte, error)
	asks  map[string]nodeAsk
	logs  nodeAsk
	coins map[string]bool
	heard *heard
	// from is the time an address is read from, zero for namedDays ago.
	from time.Time
	// among is every address the story names.
	among map[string]bool
	// post and wait are what a chain not asked yet is asked with, see reach.
	post func(string, []byte) ([]byte, error)
	wait func(time.Duration) error
}

// newNamedReader is a reader of Ethereum within ctx, of a story that names
// coins.
func newNamedReader(ctx context.Context, client *http.Client, coins map[string]bool) namedReader {
	get, _ := askers(ctx, client)
	h := newHeard()
	r := namedReader{get: get, coins: coins, asks: map[string]nodeAsk{}, heard: h,
		post: func(address string, body []byte) ([]byte, error) {
			if h.left(address) {
				return nil, errLeft
			}
			most := callWait
			if address == logNode {
				most = logWait
			}
			one, stop := context.WithTimeout(ctx, most)
			defer stop()
			_, post := askers(one, client)
			got, err := post(address, body)
			h.hear(address, got, err)
			return got, err
		},
		wait: func(d time.Duration) error { return sleep(ctx, d) },
	}
	r.logs = h.fitting(logNode, nodeAsker(r.post, logNode, 0, r.wait))
	r.reach("ethereum")
	return r
}

// reach has the chain of that key among those that can be asked.
func (r namedReader) reach(chain string) {
	if r.asks[chain] == nil {
		r.asks[chain] = r.heard.asksOf(chain, r.post, r.logs, r.wait)
	}
}

// movedCoin is a transfer of a coin as a node gives it, an event of the
// coin's contract.
type movedCoin struct {
	receiptLog
	Data  string `json:"data"`
	Block string `json:"blockNumber"`
	Tx    string `json:"transactionHash"`
}

// transfer is who sent how much of which coin to whom, in the coin's
// smallest unit. ok is false for an event that is none, like that of a
// picture, which has its number among its topics.
func (m movedCoin) transfer() (from, to string, much float64, ok bool) {
	if len(m.Topics) != 3 || m.Topics[0] != transferEvent || len(m.Topics[1]) != 66 || len(m.Topics[2]) != 66 {
		return "", "", 0, false
	}
	n, good := new(big.Int).SetString(strings.TrimPrefix(m.Data, "0x"), 16)
	if !good || n.Sign() <= 0 {
		return "", "", 0, false
	}
	much, _ = new(big.Float).SetInt(n).Float64()
	return "0x" + strings.ToLower(m.Topics[1][26:]), "0x" + strings.ToLower(m.Topics[2][26:]), much, true
}

// The contracts of WETH that tell no transfer where ETH is turned into WETH or
// back, Ethereum's and that of the chains built like Optimism, and the events
// they tell in its place.
var plainWETH = map[string]bool{"0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2": true, "0x4200000000000000000000000000000000000006": true}

const (
	wrapEvent   = "0xe1fffcc4923d04b559f4d29a8bfc6cda04eb5b0d3c460751c2402c5c5cc9109c"
	unwrapEvent = "0x7fcf532c15f0a6db0bd6d0e038bea71d30d808c7d98cb3bf7268a95bf5081b65"
)

// wrapped is whose WETH m made, or unmade, then below 0. A contract that turned
// 222 WETH into ETH for a user on 25 December 2026 read as if it had kept them.
func (m movedCoin) wrapped() (who string, much float64, ok bool) {
	if !plainWETH[strings.ToLower(m.Address)] || len(m.Topics) != 2 || m.Topics[0] != wrapEvent && m.Topics[0] != unwrapEvent || len(m.Topics[1]) != 66 {
		return "", 0, false
	}
	n, good := new(big.Int).SetString(strings.TrimPrefix(m.Data, "0x"), 16)
	if !good || n.Sign() <= 0 {
		return "", 0, false
	}
	much, _ = new(big.Float).SetInt(n).Float64()
	if m.Topics[0] == unwrapEvent {
		much = -much
	}
	return "0x" + strings.ToLower(m.Topics[1][26:]), much, true
}

// coin is what DefiLlama says of a coin: what it is called, what one was
// worth and how many decimals its amounts have.
type coin struct {
	Symbol   string  `json:"symbol"`
	Price    float64 `json:"price"`
	Decimals int     `json:"decimals"`
	Sure     float64 `json:"confidence"`
}

// coinsAt is the coins among addresses that DefiLlama knows the worth of, at
// that time, or now for the zero time, by their address, each asked for with
// prefix before it, which says its chain, see coinsOf. ok is
// false when it did not answer. What it has no sure price for is left out,
// the fake coins above all.
func (r namedReader) coinsAt(prefix string, at time.Time, addresses []string) (map[string]coin, bool) {
	out := map[string]coin{}
	for some := range slices.Chunk(addresses, coinsAsk) {
		ids := prefix + strings.Join(some, ","+prefix)
		address := llamaPrices + ids
		if !at.IsZero() {
			address = fmt.Sprintf(llamaPricesThen, at.Unix(), ids)
		}
		var a struct {
			Coins map[string]coin `json:"coins"`
		}
		body, err := r.get(address)
		if err != nil || json.Unmarshal(body, &a) != nil {
			body, err = r.get(address)
		}
		if err != nil || json.Unmarshal(body, &a) != nil {
			r.heard.miss("the price of a coin")
			return nil, false
		}
		for id, c := range a.Coins {
			if tokenName.MatchString(c.Symbol) && c.Price > 0 && c.Sure >= priceSure && c.Decimals >= 0 && c.Decimals <= 36 {
				out[strings.ToLower(strings.TrimPrefix(id, prefix))] = c
			}
		}
	}
	return out, true
}

// coinsOf is what stands before a coin's address on the chain of that key.
func coinsOf(chain string) string { return chainNodes[chain].coins + ":" }

// coinsAsk is how many coins DefiLlama is asked of at once.
const coinsAsk = 60

// A lump is how much of a coin one got or gave, and what it was worth.
type lump struct {
	coin
	much float64
	// made says the coins came from nowhere: they were made for it.
	made bool
	// unpriced says what it was worth on that day is not known, only now.
	unpriced bool
}

func (l lump) worth() float64 { return l.much * l.Price }

// said is the lump in words, with what it was worth but for a coin that
// stands for a dollar.
func (l lump) said() string {
	n := num.Figures(l.much)
	if l.much >= 999.5 {
		n = num.Words(l.much)
	}
	n += " " + l.Symbol
	var more []string
	switch {
	case l.made:
		// What was made out of nothing is worth what it takes the price down
		// to, not what the price was.
		more = append(more, "newly made")
	case !l.unpriced && math.Abs(l.Price-1) > 0.02:
		more = append(more, "worth "+amount(l.worth(), USD)+" then")
	}
	if len(more) == 0 {
		return n
	}
	return n + " (" + more[0] + ")"
}

// told is the lumps worth telling, the largest first, in words.
func (r namedReader) told(ls []lump) (words []string, named bool) {
	ls = slices.DeleteFunc(slices.Clone(ls), func(l lump) bool { return l.worth() < toldLeast })
	slices.SortStableFunc(ls, func(a, b lump) int {
		return cmp.Or(cmp.Compare(b.worth(), a.worth()), strings.Compare(a.Symbol, b.Symbol))
	})
	for _, l := range ls[:min(len(ls), coinsTold)] {
		words, named = append(words, l.said()), named || r.speaksOf(l.Symbol)
	}
	return words, named
}

// speaksOf says the story names the coin of that symbol. WETH is ETH in the
// form of a coin, and cbBTC is Bitcoin.
func (r namedReader) speaksOf(symbol string) bool {
	return r.coins[symbol] || r.coins[strings.TrimPrefix(strings.TrimPrefix(symbol, "cb"), "W")]
}

// transaction is what the chain says of the transaction h: when it was made
// and by whom, on the last of its lines, and before it one for each who came out
// of it with coins, whole false when it could not be read.
func (r namedReader) transaction(h handle) (line string, whole bool) {
	ask := r.asks[h.chain]
	var doc struct {
		receipt
		Logs []movedCoin `json:"logs"`
	}
	param := fmt.Sprintf("[%q]", h.id)
	raw := ask("eth_getTransactionReceipt", []string{param})[0]
	if raw == nil || json.Unmarshal(raw, &doc) != nil || !addressOK.MatchString(strings.ToLower(doc.From)) {
		return "", false
	}
	var tx sent
	if raw := ask("eth_getTransactionByHash", []string{param})[0]; raw == nil || json.Unmarshal(raw, &tx) != nil {
		return "", false
	}
	number, ok := hexUint(doc.Block)
	if !ok || number > math.MaxInt64/2 {
		return "", false
	}
	_, block, ok := readMined(ask("eth_getBlockByNumber", []string{blockParams(int64(number), false)})[0])
	if !ok {
		return "", false
	}
	made := fmt.Sprintf("The transaction %s on %s was made on %s by %s.",
		cutHash(h.id), chainCalled(h.chain), block.at.Format("2 January 2006 at 15:04 UTC"), num.CutAddresses(strings.ToLower(doc.From)))
	if doc.Status == "0x0" {
		return made + " It failed, so it moved nothing.", !h.linked
	}
	gains, ok := r.gains(h.chain, block.at, doc.Logs)
	if !ok {
		return "", false
	}
	if eth, _ := new(big.Int).SetString(strings.TrimPrefix(tx.Value, "0x"), 16); eth != nil && len(doc.Logs) == 0 && tx.To != nil && !otherCoin[h.chain] {
		// Coins of the chain itself leave no event, and those moved with no
		// other are the whole transaction.
		if c, ok := r.coinsAt("coingecko:", block.at, []string{"ethereum"}); ok {
			much, _ := new(big.Float).SetInt(eth).Float64()
			gains = map[string][]lump{strings.ToLower(*tx.To): {{coin: c["ethereum"], much: much / 1e18}}}
		}
	}
	who := slices.DeleteFunc(sortedBy(gains, worthOf), func(a string) bool { return worthOf(gains[a]) < toldLeast })
	who = who[:min(len(who), gainersTold)]
	codes := make([]string, len(who))
	for i, a := range who {
		codes[i] = fmt.Sprintf("[%q,\"latest\"]", a)
	}
	names := r.names(h.chain, who)
	named := false
	var got []string
	for i, raw := range ask("eth_getCode", codes) {
		words, of := r.told(gains[who[i]])
		if len(words) == 0 {
			continue
		}
		called := names[who[i]]
		if there, ok := wasThere(raw); ok && there {
			called = "the contract " + called
			if strings.HasPrefix(names[who[i]], "the token") {
				called = "the contract of " + names[who[i]]
			}
		}
		if who[i] == strings.ToLower(doc.From) {
			called = "the sender"
		}
		if called == num.CutAddresses(who[i]) {
			called = "the address " + called
		}
		got, named = append(got, called+" received "+andList(words)), named || of
	}
	if h.linked && !named {
		return "", true
	}
	for i, one := range got {
		got[i] = fmt.Sprintf("On %s %s on %s, in the transaction %s.", chainCalled(h.chain), one, longDay(block.at, 0), cutHash(h.id))
	}
	return strings.Join(append(got, made), "\n"), true
}

// names is what growthepie and DefiLlama call each of the addresses, with the
// address cut short, or the address alone. What a contract's own code is called
// says no more of whom it is than Bridge or GnosisSafe.
func (r namedReader) names(chain string, addresses []string) map[string]string {
	of := make([]part, len(addresses))
	for i, a := range addresses {
		of[i].address = a
	}
	known := namesFor(r.get, chainNodes[chain], sampled{}, nil, of, nil)
	out := map[string]string{}
	for _, a := range addresses {
		out[a] = num.CutAddresses(a)
		if known.tokens[a] != "" || known.labels[a] != "" {
			out[a] = num.CutAddresses(known.nameOf(a))
		}
	}
	return out
}

// gains is who of the transfers of one transaction came out with more of a
// coin than it went in with and with less of none, by the account: one that
// gave a coin for another only traded. Coins made in it are told as made
// whoever had them on the way: the contract of a bridge made 1.4 billion GALA
// on 18 December 2026 and passed them on at once.
func (r namedReader) gains(chain string, at time.Time, moves []movedCoin) (map[string][]lump, bool) {
	type of struct{ who, coin string }
	net, made, gave := map[of]float64{}, map[string]float64{}, map[string]bool{noAccount: true}
	var addresses []string
	for _, m := range moves {
		c := strings.ToLower(m.Address)
		if !addressOK.MatchString(c) {
			continue
		}
		if who, much, ok := m.wrapped(); ok {
			// Whoever turned ETH into WETH gave the ETH for it.
			if net[of{who, c}] += much; much > 0 {
				gave[who] = true
			}
			continue
		}
		from, to, much, ok := m.transfer()
		if !ok {
			continue
		}
		if !slices.Contains(addresses, c) {
			addresses = append(addresses, c)
		}
		net[of{from, c}] -= much
		net[of{to, c}] += much
		if from == noAccount {
			made[c] += much
		}
	}
	if len(addresses) == 0 {
		return nil, true
	}
	coins, ok := r.coinsAt(coinsOf(chain), at, addresses)
	if !ok {
		return nil, false
	}
	out := map[string][]lump{}
	for k, much := range net {
		c, known := coins[k.coin]
		if !known {
			continue
		}
		l := lump{coin: c, much: much / math.Pow10(c.Decimals), made: made[k.coin] >= much*nearlyAll}
		switch {
		case l.worth() <= -1:
			gave[k.who] = true
		case l.worth() >= 1:
			out[k.who] = append(out[k.who], l)
		}
	}
	for who := range gave {
		delete(out, who)
	}
	return out, true
}

func worthOf(ls []lump) float64 {
	sum := 0.0
	for _, l := range ls {
		sum += l.worth()
	}
	return sum
}

// sortedBy is the keys of m, the one most is largest of first.
func sortedBy[V any](m map[string]V, most func(V) float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(most(m[b]), most(m[a])), strings.Compare(a, b))
	})
	return keys
}

// address is what the chain says of the address h since r.from: the coins
// others sent it, those it fetched by transactions of its own, as a thief
// does, and those it sent on, with the days and where most of them went. A
// transaction in which it both got and gave a coin was a trade, and is told as
// none of them. whole is false when not every block could be read, and
// then nothing is told.
func (r namedReader) address(h handle) (line string, whole bool) {
	ask := r.asks[h.chain]
	_, newest, ok := readMined(ask("eth_getBlockByNumber", []string{`["latest",false]`})[0])
	if !ok {
		return "", false
	}
	days := float64(namedDays)
	if !r.from.IsZero() {
		days = min(max(newest.at.Sub(r.from).Hours()/24, 1), namedDaysMost)
	}
	word := strings.Repeat("0", 24) + h.id[2:]
	var asked []string
	for to := newest.number; to > newest.number-int64(days*blocksADay) && to > 0; to -= logsSpan {
		blocks := fmt.Sprintf(`"fromBlock":"0x%x","toBlock":"0x%x"`, max(0, to-logsSpan+1), to)
		asked = append(asked, fmt.Sprintf(`[{"topics":[%q,null,"0x%s"],%s}]`, transferEvent, word, blocks), fmt.Sprintf(`[{"topics":[%q,"0x%s"],%s}]`, transferEvent, word, blocks))
	}
	moves, ok := r.transfers(asked, namedMoves)
	if !ok {
		return "", false
	}
	if len(moves) > namedMoves {
		return "", true
	}
	return r.addressSaid(h, moves)
}

// transfers is the events the params of asked give, until there are more than
// most, ok false when some of them could not be read.
func (r namedReader) transfers(asked []string, most int) (moves []movedCoin, ok bool) {
	for some := range slices.Chunk(asked, logsAsk) {
		got := make([]json.RawMessage, len(some))
		for range logsTries {
			askMissing(got, some, func(of []string) []json.RawMessage { return r.logs("eth_getLogs", of) })
		}
		for _, raw := range got {
			var of []movedCoin
			if raw == nil || json.Unmarshal(raw, &of) != nil {
				r.heard.miss("eth_getLogs")
				return nil, false
			}
			if moves = append(moves, of...); len(moves) > most {
				return moves, true
			}
		}
	}
	return moves, true
}

// logsAsk is how many spans of blocks the node is asked of in a call.
const logsAsk = 4

// comesMost is the most transactions that brought an address coins that are
// asked who sent them. Of one with more nothing is told: what it sent alone
// reads as if it had got no more.
const comesMost = 30

// A step is a transfer from or to the address read, of a coin whose worth is
// known.
type step struct {
	coin, with, tx string
	way            way
	much           float64
	block          int64
}

// way is how coins passed an address: others sent them to it, it fetched them
// by a transaction of its own, or it sent them.
type way int

const (
	came way = iota
	fetched
	went
)

// passed is the coins of one kind that went one way past an address: how
// much, from its first block to its last, and with whom.
type passed struct {
	coin        string
	way         way
	much        float64
	first, last int64
	with        map[string]float64
}

// mostWith is whom the most of it came from or went to.
func (p passed) mostWith() string {
	return sortedBy(p.with, func(x float64) float64 { return x })[0]
}

// addressSaid is address of the transfers moves: a line for each coin that went
// one way, the one worth the most first. Each stands by itself in the words of a
// brief, since the model copied one of several in one, routers, addresses and
// all, into a draft on 29 December 2026.
func (r namedReader) addressSaid(h handle, moves []movedCoin) (line string, whole bool) {
	var addresses []string
	for _, m := range moves {
		if c := strings.ToLower(m.Address); addressOK.MatchString(c) && !slices.Contains(addresses, c) {
			addresses = append(addresses, c)
		}
	}
	if len(addresses) == 0 {
		return "", true
	}
	coins, ok := r.coinsAt(coinsOf(h.chain), time.Time{}, addresses)
	if !ok {
		return "", false
	}
	if !r.from.IsZero() {
		// A coin that fell after a hack was worth more as it was taken, so
		// which are worth telling goes by the higher of the two prices.
		before, ok := r.coinsAt(coinsOf(h.chain), r.from, addresses)
		if !ok {
			return "", false
		}
		for id, c := range before {
			if c.Price > coins[id].Price {
				coins[id] = c
			}
		}
	}
	steps, ok := r.stepsOf(h, moves, coins)
	if !ok {
		return "", false
	}
	ps := slices.Concat(passedBy(steps, came, coins), passedBy(steps, fetched, coins), passedBy(steps, went, coins))
	var with []string
	for _, p := range ps {
		if w := p.mostWith(); !slices.Contains(with, w) {
			with = append(with, w)
		}
	}
	names := r.names(h.chain, with)
	type telling struct {
		says  string
		worth float64
	}
	var said []telling
	named := false
	for _, p := range ps {
		s, l, ok := r.passedSaid(h, coins[p.coin], p, names)
		if !ok {
			return "", false
		}
		if !l.unpriced && l.worth() < toldLeast {
			continue
		}
		named = named || r.speaksOf(l.Symbol)
		said = append(said, telling{fmt.Sprintf("On %s the address %s %s.", chainCalled(h.chain), num.CutAddresses(h.id), s), p.much * coins[p.coin].Price})
	}
	if h.linked && !named {
		return "", true
	}
	slices.SortStableFunc(said, func(a, b telling) int { return cmp.Compare(b.worth, a.worth) })
	lines := make([]string, len(said))
	for i, t := range said {
		lines[i] = t.says
	}
	return strings.Join(lines, "\n"), true
}

// whose is what a reader is told of the account a, called name: who has it
// rather than which of theirs it is, its address only where the story names it
// too, and nothing where nobody knows whose it is.
func (r namedReader) whose(a, name string) string {
	owner, _, known := strings.Cut(name, " (")
	if i := strings.LastIndex(owner, " of "); i >= 0 {
		owner = owner[i+len(" of "):]
	}
	switch {
	case !known && r.among[a]:
		return num.CutAddresses(a)
	case !known:
		return ""
	}
	return owner
}

// stepsOf is the steps of moves that are no trade, ok false when a transaction
// could not be read. It is none for an address coins came to in more than
// comesMost transactions.
func (r namedReader) stepsOf(h handle, moves []movedCoin, coins map[string]coin) ([]step, bool) {
	var steps []step
	type ways struct{ in, out bool }
	of := map[string]ways{}
	for _, m := range moves {
		from, to, much, ok := m.transfer()
		c := strings.ToLower(m.Address)
		n, good := hexUint(m.Block)
		if !ok || !good || n > math.MaxInt64/2 || coins[c].Price == 0 || from == to || !handleID.MatchString(m.Tx) {
			continue
		}
		s := step{coin: c, with: to, tx: m.Tx, way: went, much: much / math.Pow10(coins[c].Decimals), block: int64(n)}
		if to == h.id {
			s.way, s.with = came, from
		}
		steps = append(steps, s)
		w := of[m.Tx]
		of[m.Tx] = ways{w.in || s.way == came, w.out || s.way == went}
	}
	steps = slices.DeleteFunc(steps, func(s step) bool { return of[s.tx].in && of[s.tx].out || s.much*coins[s.coin].Price < 1 })
	var brought []string
	for _, s := range steps {
		if s.way == came && !slices.Contains(brought, s.tx) {
			brought = append(brought, s.tx)
		}
	}
	if len(brought) > comesMost {
		return nil, true
	}
	own := map[string]bool{}
	asked := make([]string, len(brought))
	for i, id := range brought {
		asked[i] = fmt.Sprintf("[%q]", id)
	}
	for i, raw := range r.asks[h.chain]("eth_getTransactionByHash", asked) {
		var tx sent
		if raw == nil || json.Unmarshal(raw, &tx) != nil {
			return nil, false
		}
		own[brought[i]] = strings.EqualFold(tx.From, h.id)
	}
	for i := range steps {
		if own[steps[i].tx] {
			steps[i].way = fetched
		}
	}
	return steps, true
}

// passedBy is the coins of steps of that way worth telling, the largest
// first.
func passedBy(steps []step, w way, coins map[string]coin) []passed {
	by := map[string]*passed{}
	for _, s := range steps {
		if s.way != w {
			continue
		}
		p := by[s.coin]
		if p == nil {
			p = &passed{coin: s.coin, way: w, first: s.block, last: s.block, with: map[string]float64{}}
			by[s.coin] = p
		}
		p.much += s.much
		p.with[s.with] += s.much
		p.first, p.last = min(p.first, s.block), max(p.last, s.block)
	}
	var out []passed
	for _, c := range sortedBy(by, func(p *passed) float64 { return p.much * coins[p.coin].Price }) {
		if by[c].much*coins[c].Price >= toldLeast && len(out) < coinsTold {
			out = append(out, *by[c])
		}
	}
	return out
}

// mostOfIt is the share of coins with one account that is told as most of them.
// Two that got the same have half each.
const mostOfIt = 0.6

// passedSaid is what was done with p in words, and p as a lump, of what the coin was worth on its
// last day.
func (r namedReader) passedSaid(h handle, c coin, p passed, names map[string]string) (said string, l lump, ok bool) {
	var at [2]mined
	for i, raw := range r.asks[h.chain]("eth_getBlockByNumber", []string{blockParams(p.first, false), blockParams(p.last, false)}) {
		if _, at[i], ok = readMined(raw); !ok {
			return "", l, false
		}
	}
	then, ok := r.coinsAt(coinsOf(h.chain), at[1].at, []string{p.coin})
	if !ok {
		return "", l, false
	}
	t, known := then[p.coin]
	l = lump{coin: c, much: p.much, unpriced: !known}
	if known {
		l.Price = t.Price
	}
	with := p.mostWith()
	did, far := "received", r.whose(with, names[with])
	all := p.with[with] >= p.much*0.995
	switch {
	case p.way == went && with == noAccount:
		far = "burnt"
		if did = "sent"; all {
			did, far = "burnt", ""
		}
	case with == noAccount:
		far = "newly made"
		if all {
			l.made, far = true, ""
		}
	case p.way == went:
		if did = "sent"; far != "" {
			far = "to " + far
		}
	case far != "":
		far = "from " + far
	}
	if p.way == fetched {
		did = "fetched"
	}
	said = did + " " + l.said()
	switch {
	case far == "":
	case all:
		said += " " + far
	case p.with[with] >= p.much*mostOfIt:
		said += ", most of it " + far + ","
	}
	said += " " + daysSaid(at[0].at, at[1].at)
	if p.way == fetched {
		said += ", by transactions of its own"
	}
	return said, l, true
}

// daysSaid is from the day of a to the day of b.
func daysSaid(a, b time.Time) string {
	first, last := longDay(a, 0), longDay(b, 0)
	switch {
	case first == last:
		return "on " + last
	case a.Month() == b.Month() && a.Year() == b.Year():
		first = a.Format("2")
	case a.Year() == b.Year():
		first = a.Format("2 January")
	}
	return "between " + first + " and " + last
}

// cutHash is a transaction's hash cut short as num.CutAddresses does.
func cutHash(id string) string { return id[:6] + "…" + id[len(id)-4:] }

// chainCalled is what people call the chain of that key.
func chainCalled(chain string) string {
	if chain == "ethereum" {
		return "Ethereum"
	}
	return keyName(chain, "_")
}
