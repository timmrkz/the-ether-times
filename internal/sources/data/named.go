package data

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/num"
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
// quick as any when it was asked again.
const (
	callWait  = 4 * time.Second
	logsTries = 5
)

// logNode is the node asked for the transfers of an address of any coin,
// logsSpan blocks at a time. On 28 December 2026 Cloudflare's gave none
// where there were some, with no error, and the others refused.
const logNode = "https://rpc.mevblocker.io"

// noAccount is where new coins come from, and where burnt ones go.
const noAccount = "0x0000000000000000000000000000000000000000"

// A handle is a transaction or an address a story names, on the chain of
// that key of chainNodes. linked is one in a link alone: an article links
// more than its news, so what is found there is told only where it moved a
// coin the story names.
type handle struct {
	chain, id string
	linked    bool
}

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

// chainNearMost is how many letters before a handle its chain is looked for.
const chainNearMost = 80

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

// OnChain is what the chain says of the transactions and the addresses the
// items of a story or its note name, a sentence or more for each on a line of
// its own, and how reading it ended, for the log, empty where the story names
// none. It says only what the chain has: what was not found, or not read
// whole, is not told, since a node that has nothing and one that will not say
// answer alike. Addresses are cut short as people write them.
func OnChain(ctx context.Context, client *http.Client, items []store.Item, note string) (said, how string) {
	texts, links := wordsOf(items, note)
	handles := handlesOf(texts, links)
	if len(handles) == 0 {
		return "", ""
	}
	within, stop := context.WithTimeout(ctx, namedWait)
	defer stop()
	r := newNamedReader(within, client, coinsNamed(texts))
	for _, it := range items {
		if from := it.At.AddDate(0, 0, -namedDays); !it.At.IsZero() && (r.from.IsZero() || from.Before(r.from)) {
			r.from = from
		}
	}
	for _, h := range handles {
		r.reach(h.chain)
	}
	lines, whole := make([]string, len(handles)), make([]bool, len(handles))
	together(len(handles), 2, func(i int) {
		if handles[i].tx() {
			lines[i], whole[i] = r.transaction(handles[i])
		} else {
			lines[i], whole[i] = r.address(handles[i])
		}
	})
	how = sendersRead
	switch {
	case !slices.Contains(whole, true):
		how = sendersNoAnswer
	case slices.Contains(whole, false):
		how = sendersInPart
	}
	lines = slices.DeleteFunc(lines, func(l string) bool { return l == "" })
	return strings.Join(lines, "\n"), how
}

// wordsOf is the texts of a story, its items, the pages they lead to and its
// note, and every link of them.
func wordsOf(items []store.Item, note string) (texts, links []string) {
	texts = append(texts, note)
	for _, it := range items {
		texts, links = append(texts, it.Title, it.Text), append(append(links, it.URL), it.Links...)
		for _, l := range it.Linked {
			texts, links = append(texts, l.Title, l.Text), append(links, l.URL)
		}
	}
	for _, t := range texts {
		links = append(links, linkSaid.FindAllString(t, -1)...)
	}
	return texts, links
}

// handlesOf is the handles of texts, then those of links alone, the
// transactions and the addresses each held to the most read. A link says
// which chain one is on, and one in the explorer of a chain the app does not
// read is left out.
func handlesOf(texts, links []string) []handle {
	var linked []handle
	for _, l := range links {
		if h, ok := handleOfLink(l); ok {
			linked = append(linked, h)
		}
	}
	var all []handle
	add := func(h handle) {
		if h.chain != "" && !slices.ContainsFunc(all, func(o handle) bool { return o.id == h.id }) {
			all = append(all, h)
		}
	}
	for _, t := range texts {
		for at := 0; at < len(t); {
			m := handleSaid.FindStringSubmatchIndex(t[at:])
			if m == nil {
				break
			}
			from, to := at+m[4], at+m[5]
			at = to
			h := handle{chain: "ethereum", id: strings.ToLower(t[from:to])}
			near := chainNear.FindAllString(t[max(0, from-chainNearMost):from], -1)
			if n := len(near); n > 0 && !ofEthereum(near[n-1]) {
				h.chain = ""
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
// The chain is empty for an explorer of none of chainNodes. Arkham's page of
// an address is of every chain, so it is Ethereum's too.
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
		h.chain = "ethereum"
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
// the other for what the one before did not give, nodeBatch at a time.
func asksOf(chain string, post func(string, []byte) ([]byte, error), wait func(time.Duration) error) nodeAsk {
	nodes, batch, pace := []string{chainNodes[chain].node}, chainNodes[chain].batch, chainNodes[chain].pace
	if chain == "ethereum" {
		nodes, batch, pace = receiptNodes, nodeBatch, 0
	}
	asks := make([]nodeAsk, len(nodes))
	for i, n := range nodes {
		asks[i] = nodeAsker(post, n, pace, wait)
	}
	return func(method string, params []string) []json.RawMessage {
		out := make([]json.RawMessage, len(params))
		for _, ask := range asks {
			for from := 0; from < len(params); from += batch {
				to := min(from+batch, len(params))
				askMissing(out[from:to], params[from:to], func(of []string) []json.RawMessage { return ask(method, of) })
			}
		}
		return out
	}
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
	// from is the time an address is read from, zero for namedDays ago.
	from time.Time
	// post and wait are what a chain not asked yet is asked with, see reach.
	post func(string, []byte) ([]byte, error)
	wait func(time.Duration) error
}

// newNamedReader is a reader of Ethereum within ctx, of a story that names
// coins.
func newNamedReader(ctx context.Context, client *http.Client, coins map[string]bool) namedReader {
	get, _ := askers(ctx, client)
	r := namedReader{get: get, coins: coins, asks: map[string]nodeAsk{},
		post: func(address string, body []byte) ([]byte, error) {
			one, stop := context.WithTimeout(ctx, callWait)
			defer stop()
			_, post := askers(one, client)
			return post(address, body)
		},
		wait: func(d time.Duration) error { return sleep(ctx, d) },
	}
	r.logs = nodeAsker(r.post, logNode, 0, r.wait)
	r.reach("ethereum")
	return r
}

// reach has the chain of that key among those that can be asked.
func (r namedReader) reach(chain string) {
	if r.asks[chain] == nil {
		r.asks[chain] = asksOf(chain, r.post, r.wait)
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
		body, err := r.get(address)
		if err != nil {
			return nil, false
		}
		var a struct {
			Coins map[string]coin `json:"coins"`
		}
		if json.Unmarshal(body, &a) != nil {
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
	case math.Abs(l.Price-1) > 0.02:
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
		words = append(words, l.said())
		// WETH is ETH in the form of a coin, and cbBTC is Bitcoin.
		plain := strings.TrimPrefix(strings.TrimPrefix(l.Symbol, "cb"), "W")
		named = named || r.coins[l.Symbol] || r.coins[plain]
	}
	return words, named
}

// transaction is what the chain says of the transaction h: when it was made
// and by whom, and who came out of it with coins, whole false when it could
// not be read.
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
	line = fmt.Sprintf("On %s the transaction %s, which the story names, was made on %s by %s.",
		chainCalled(h.chain), cutHash(h.id), block.at.Format("2 January 2006 at 15:04 UTC"), cutAddresses(strings.ToLower(doc.From)))
	if doc.Status == "0x0" {
		return line + " It failed, so it moved nothing.", !h.linked
	}
	gains, ok := r.gains(h.chain, block.at, doc.Logs)
	if !ok {
		return "", false
	}
	if eth, _ := new(big.Int).SetString(strings.TrimPrefix(tx.Value, "0x"), 16); eth != nil && len(doc.Logs) == 0 && tx.To != nil {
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
		got, named = append(got, called+" received "+andList(words)), named || of
	}
	if h.linked && !named {
		return "", true
	}
	if len(got) > 0 {
		line += " In it " + strings.Join(got, ", and ") + "."
	}
	return line, true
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
		out[a] = cutAddresses(a)
		if known.tokens[a] != "" || known.labels[a] != "" {
			out[a] = cutAddresses(known.nameOf(a))
		}
	}
	return out
}

// gains is who of the transfers of one transaction came out with more of a
// coin than it went in with and with less of none, by the account: one that
// gave a coin for another only traded.
func (r namedReader) gains(chain string, at time.Time, moves []movedCoin) (map[string][]lump, bool) {
	type of struct{ who, coin string }
	net, made := map[of]float64{}, map[of]float64{}
	var addresses []string
	for _, m := range moves {
		from, to, much, ok := m.transfer()
		if !ok {
			continue
		}
		c := strings.ToLower(m.Address)
		if !addressOK.MatchString(c) {
			continue
		}
		if !slices.Contains(addresses, c) {
			addresses = append(addresses, c)
		}
		net[of{from, c}] -= much
		net[of{to, c}] += much
		if from == noAccount {
			made[of{to, c}] += much
		}
	}
	if len(addresses) == 0 {
		return nil, true
	}
	coins, ok := r.coinsAt(coinsOf(chain), at, addresses)
	if !ok {
		return nil, false
	}
	out, gave := map[string][]lump{}, map[string]bool{noAccount: true}
	for k, much := range net {
		c, known := coins[k.coin]
		if !known {
			continue
		}
		l := lump{coin: c, much: much / math.Pow10(c.Decimals), made: made[k] >= much*nearlyAll}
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

// address is what the chain says of the address h since r.from:
// the coins others sent it and the ones it sent on, with the days and where
// most of them went. A transaction in which it both got and gave a coin was a
// trade, and coins that came by one it sent itself are its own, so neither is
// told as coming in. whole is false when not every block could be read, and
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
// asked who sent them. One with more is told by what it sent alone.
const comesMost = 30

// A step is a transfer from or to the address read, of a coin whose worth is
// known.
type step struct {
	coin, with, tx string
	in             bool
	much           float64
	block          int64
}

// passed is the coins of one kind that went one way past an address: how
// much, from its first block to its last, and with whom.
type passed struct {
	coin        string
	in          bool
	much        float64
	first, last int64
	with        map[string]float64
}

// mostWith is whom the most of it came from or went to.
func (p passed) mostWith() string {
	return sortedBy(p.with, func(x float64) float64 { return x })[0]
}

// addressSaid is address of the transfers moves.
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
	steps, ok := r.stepsOf(h, moves, coins)
	if !ok {
		return "", false
	}
	ps := append(passedBy(steps, true, coins), passedBy(steps, false, coins)...)
	var with []string
	for _, p := range ps {
		if w := p.mostWith(); !slices.Contains(with, w) {
			with = append(with, w)
		}
	}
	names := r.names(h.chain, with)
	var came, went []string
	named := false
	for _, p := range ps {
		s, l, ok := r.passedSaid(h, coins[p.coin], p, names)
		if !ok {
			return "", false
		}
		_, of := r.told([]lump{l})
		named = named || of
		if p.in {
			came = append(came, s)
		} else {
			went = append(went, s)
		}
	}
	if len(came)+len(went) == 0 || h.linked && !named {
		return "", true
	}
	var did []string
	if len(came) > 0 {
		did = append(did, "received "+andList(came))
	}
	if len(went) > 0 {
		did = append(did, "sent "+andList(went))
	}
	return fmt.Sprintf("On %s the address %s, which the story names, %s.", chainCalled(h.chain), cutAddresses(h.id), strings.Join(did, ". It ")), true
}

// stepsOf is the steps of moves that are no trade and nothing the address
// fetched itself, ok false when a transaction could not be read.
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
		s := step{coin: c, with: from, tx: m.Tx, in: to == h.id, much: much / math.Pow10(coins[c].Decimals), block: int64(n)}
		if !s.in {
			s.with = to
		}
		steps = append(steps, s)
		w := of[m.Tx]
		of[m.Tx] = ways{w.in || s.in, w.out || !s.in}
	}
	steps = slices.DeleteFunc(steps, func(s step) bool { return of[s.tx].in && of[s.tx].out || s.much*coins[s.coin].Price < 1 })
	var came []string
	for _, s := range steps {
		if s.in && !slices.Contains(came, s.tx) {
			came = append(came, s.tx)
		}
	}
	own := map[string]bool{}
	if len(came) > comesMost {
		return slices.DeleteFunc(steps, func(s step) bool { return s.in }), true
	}
	asked := make([]string, len(came))
	for i, id := range came {
		asked[i] = fmt.Sprintf("[%q]", id)
	}
	for i, raw := range r.asks[h.chain]("eth_getTransactionByHash", asked) {
		var tx sent
		if raw == nil || json.Unmarshal(raw, &tx) != nil {
			return nil, false
		}
		own[came[i]] = strings.EqualFold(tx.From, h.id)
	}
	return slices.DeleteFunc(steps, func(s step) bool { return own[s.tx] }), true
}

// passedBy is the coins of steps of that way worth telling, the largest
// first.
func passedBy(steps []step, in bool, coins map[string]coin) []passed {
	by := map[string]*passed{}
	for _, s := range steps {
		if s.in != in {
			continue
		}
		p := by[s.coin]
		if p == nil {
			p = &passed{coin: s.coin, in: in, first: s.block, last: s.block, with: map[string]float64{}}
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

// passedSaid is p in words and as a lump, of what the coin was worth on its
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
	l = lump{coin: c, much: p.much}
	if t, known := then[p.coin]; known {
		l.Price = t.Price
	}
	far := "to"
	if p.in {
		far = "from"
	}
	said = l.said()
	if with := p.mostWith(); p.with[with] >= p.much/2 {
		part := ", most of it "
		if p.with[with] >= p.much*0.995 {
			part = " "
		}
		said += part + far + " " + names[with]
	}
	return said + " " + daysSaid(at[0].at, at[1].at), l, true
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

// cutHash is a transaction's hash cut short as cutAddresses does.
func cutHash(id string) string { return id[:6] + "…" + id[len(id)-4:] }

// chainCalled is what people call the chain of that key.
func chainCalled(chain string) string {
	if chain == "ethereum" {
		return "Ethereum"
	}
	return keyName(chain, "_")
}
