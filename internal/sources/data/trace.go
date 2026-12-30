package data

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
)

// Most contracts that burned the most in a spike have no name anywhere:
// of the seven behind the spike of 4 December 2026, ultrasound.money
// names none and Sourcify has the code of two. So the user chose on 22
// December 2026 that the page say what they did: traceText reads the
// receipts of the blocks of the spike that burned the most, transaction
// by transaction, and says which contracts their gas was used on, how
// many accounts called them, what the contracts their calls reached
// logged, by name, and which tokens they moved. On 4 December that is
// what makes the story: the contract that used the most gas, named
// nowhere, made Aave's Pool V3 log LiquidationCall 16 times in the hour
// after ETH fell 6.3 %, and the user asked the same day that the page
// carry what proves it. A name is given where a free source has one:
// ultrasound.money, DefiLlama's tokens, a contract's verified code on
// Sourcify, and Sourcify's list of event names. The receipts come from
// two public nodes that keep old blocks, one after the other, so no one
// service decides whether the page says it, as the user asked on 21
// December 2026.

// The addresses traceText reads besides the nodes, which are asked with
// a POST.
const (
	sourcifyContract = "https://sourcify.dev/server/v2/contract/%d/%s?fields=compilation.name,devdoc,proxyResolution"
	sourcifyList     = "https://api.4byte.sourcify.dev/signature-database/v1/lookup?filter=true&"
	sourcifyEvents   = sourcifyList + "event="
)

// receiptNodes are the public nodes asked for a block's receipts, in
// turn: on 22 December 2026 both gave the receipts of the blocks of 4
// December, about a megabyte a block, with no key, where
// ethereum-rpc.publicnode.com, Cloudflare's, Ankr's and 1RPC's did not.
// A block whose receipts are over breakdownMost, 4 MB, is not read.
var receiptNodes = []string{"https://eth.drpc.org", "https://rpc.mevblocker.io"}

// traceBlocks is how many of the spike's blocks are read, the most
// burned first: the three of 4 December 2026 burned 16.3 to 17.6 ETH
// each, and the transactions of the same contract used the most gas in
// all three. traceContracts is how many contracts the page tells, the
// most gas first, traceEvents how many kinds of events it names for
// each and traceTokens how many tokens.
const (
	traceBlocks    = 3
	traceContracts = 4
	traceEvents    = 5
	traceTokens    = 6
)

// traceWait is the longest the trace may take, receipts and names
// together: each call may take sources.Timeout, and two nodes, then the
// names, each waiting that long, would hold research a minute and a
// half. On 4 December 2026 it took about 1.5 s.
const traceWait = 15 * time.Second

// traceAsk is the most addresses asked of DefiLlama in one call, about
// 3 kB of address, and traceCode the most contracts asked of Sourcify.
const (
	traceAsk  = 60
	traceCode = 8
)

// The events every token logs, which the page tells as the tokens moved
// or not at all: a transfer and an approval of ERC-20.
const (
	transferEvent = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	approvalEvent = "0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925"
)

// The forms of what the answers give: a number of a node in hex, an
// event's hash, an event's name, a contract's name in its code, and a
// token's symbol.
var (
	hexNumber = regexp.MustCompile(`^0x[0-9a-f]{1,16}$`)
	topicOK   = regexp.MustCompile(`^0x[0-9a-f]{64}$`)
	eventName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)
	codeName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	tokenName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,19}$`)
)

// receipt is what a node says a transaction did: who sent it, to which
// contract, the gas it used, whether it went through, and what the
// contracts it reached logged.
type receipt struct {
	Block   string       `json:"blockNumber"`
	From    string       `json:"from"`
	To      *string      `json:"to"`
	GasUsed string       `json:"gasUsed"`
	Status  string       `json:"status"`
	Logs    []receiptLog `json:"logs"`
}

// receiptLog is an event a transaction logged: of which contract, and its
// topics, the first what it is.
type receiptLog struct {
	Address string   `json:"address"`
	Topics  []string `json:"topics"`
}

// readReceipts is the receipts of block number from the first node of
// receiptNodes that gives them, with the node's host, ok false when none
// did.
func readReceipts(post func(string, []byte) ([]byte, error), number int64) ([]receipt, string, bool) {
	tag := "0x" + strconv.FormatInt(number, 16)
	ask := fmt.Appendf(nil, `{"jsonrpc":"2.0","id":1,"method":"eth_getBlockReceipts","params":[%s]}`, jsonText(tag))
	for _, node := range receiptNodes {
		body, err := post(node, ask)
		if err != nil {
			continue
		}
		if rs, ok := parseReceipts(body, tag); ok {
			return rs, strings.TrimPrefix(node, "https://"), true
		}
	}
	return nil, "", false
}

// parseReceipts is the receipts of a node's answer, ok only when there
// are some and each is of the block tag asked for.
func parseReceipts(body []byte, tag string) ([]receipt, bool) {
	var a struct {
		Result []receipt `json:"result"`
	}
	if json.Unmarshal(body, &a) != nil || len(a.Result) == 0 {
		return nil, false
	}
	for _, r := range a.Result {
		if r.Block != tag {
			return nil, false
		}
	}
	return a.Result, true
}

// hexUint is a number of the node, 0 and false for one it cannot read.
func hexUint(s string) (uint64, bool) {
	if !hexNumber.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s[2:], 16, 64)
	return n, err == nil
}

// logged is an event a contract logged: the contract and the event's
// hash.
type logged struct {
	by, event string
}

// gasTaker is a contract the transactions of the blocks were sent to: in
// how many blocks, how many transactions from how many accounts, how
// many of them failed, the gas they used in all, what the contracts
// they reached logged and the tokens they moved, each with how often.
type gasTaker struct {
	address string
	blocks  map[int64]bool
	txs     int
	failed  int
	from    map[string]bool
	gas     uint64
	events  map[logged]int
	tokens  map[string]int
}

// gasTakers is the contracts the transactions of blocks were sent to,
// the most gas used first. A transaction that makes a contract, or
// whose sender, contract or gas the node gave in no form it knows, is
// passed over, and so is a log of no form it knows.
func gasTakers(blocks map[int64][]receipt) []*gasTaker {
	by := map[string]*gasTaker{}
	for number, rs := range blocks {
		for _, r := range rs {
			if r.To == nil {
				continue
			}
			to, sender := strings.ToLower(*r.To), strings.ToLower(r.From)
			gas, ok := hexUint(r.GasUsed)
			if !contractAddress.MatchString(to) || !contractAddress.MatchString(sender) || !ok {
				continue
			}
			g := by[to]
			if g == nil {
				g = &gasTaker{address: to, blocks: map[int64]bool{}, from: map[string]bool{}, events: map[logged]int{}, tokens: map[string]int{}}
				by[to] = g
			}
			g.blocks[number] = true
			g.txs++
			g.from[sender] = true
			g.gas += gas
			if r.Status != "0x1" {
				g.failed++
			}
			for _, l := range r.Logs {
				address := strings.ToLower(l.Address)
				if len(l.Topics) == 0 || !contractAddress.MatchString(address) {
					continue
				}
				event := strings.ToLower(l.Topics[0])
				switch {
				case !topicOK.MatchString(event) || event == approvalEvent:
				case event == transferEvent && len(l.Topics) == 3:
					g.tokens[address]++
				default:
					g.events[logged{address, event}]++
				}
			}
		}
	}
	out := slices.Collect(maps.Values(by))
	slices.SortFunc(out, func(a, b *gasTaker) int {
		return cmp.Or(cmp.Compare(b.gas, a.gas), strings.Compare(a.address, b.address))
	})
	return out
}

// shownEvents is the events of g the page tells, the most logged first.
func shownEvents(g *gasTaker) []logged {
	keys := slices.Collect(maps.Keys(g.events))
	slices.SortFunc(keys, func(a, b logged) int {
		return cmp.Or(cmp.Compare(g.events[b], g.events[a]), strings.Compare(a.by, b.by), strings.Compare(a.event, b.event))
	})
	return keys[:min(len(keys), traceEvents)]
}

// traceNames is what the free sources call the contracts, events and
// tokens of the blocks: tokens by DefiLlama, events by Sourcify's list
// of names, and contracts by their verified code on Sourcify.
// unverified is a contract Sourcify answered it has no code of.
type traceNames struct {
	tokens     map[string]string
	events     map[string]string
	code       map[string]sourcifyCode
	unverified map[string]bool
}

// sourcifyCode is what a contract's verified code says of itself: its
// name, the title and author its comments give, and the name of the
// code it hands its calls to, when it is a proxy.
type sourcifyCode struct {
	Compilation struct {
		Name string `json:"name"`
	} `json:"compilation"`
	Devdoc struct {
		Title  string `json:"title"`
		Author string `json:"author"`
	} `json:"devdoc"`
	Proxy struct {
		IsProxy bool `json:"isProxy"`
		Behind  []struct {
			Name string `json:"name"`
		} `json:"implementations"`
	} `json:"proxyResolution"`
}

// name is the name of the code, "" when it is not a name.
func (c sourcifyCode) name() string {
	if codeName.MatchString(c.Compilation.Name) {
		return c.Compilation.Name
	}
	return ""
}

// behind is the name of the code a proxy hands its calls to, "" when it
// is no proxy or does not say: FluidLiquidityProxy hands them to
// FluidLiquidityDummyImpl, and Aave's Pool V3 to PoolInstance.
func (c sourcifyCode) behind() string {
	if c.Proxy.IsProxy && len(c.Proxy.Behind) > 0 && codeName.MatchString(c.Proxy.Behind[0].Name) {
		return c.Proxy.Behind[0].Name
	}
	return ""
}

// readNames asks DefiLlama for the tokens among the contracts, Sourcify's
// list for the names of the events, and Sourcify for the code of each
// contract named nowhere else, all at once. A source that does not
// answer names nothing.
func readNames(fetch func(string) ([]byte, error), takers []*gasTaker, named map[string]string) traceNames {
	n := traceNames{code: map[string]sourcifyCode{}, unverified: map[string]bool{}}
	var ask, events, code []string
	seen := map[string]bool{}
	add := func(a string) {
		if !seen[a] && len(ask) < traceAsk {
			seen[a] = true
			ask = append(ask, a)
		}
	}
	for _, g := range takers {
		add(g.address)
		if named[g.address] == "" {
			code = append(code, g.address)
		}
	}
	for _, g := range takers {
		for _, e := range shownEvents(g) {
			add(e.by)
			if named[e.by] == "" && !slices.Contains(code, e.by) && len(code) < traceCode {
				code = append(code, e.by)
			}
			if !slices.Contains(events, e.event) {
				events = append(events, e.event)
			}
		}
		for _, t := range mostFirst(g.tokens) {
			add(t)
		}
	}
	var mu sync.Mutex
	var wg sources.Group
	wg.Go(func() {
		n.tokens, _ = tokenSymbols(fetch, "ethereum", ask)
	})
	if len(events) > 0 {
		wg.Go(func() {
			n.events = signatures(fetch, "event", events)
		})
	}
	for _, address := range code {
		wg.Go(func() {
			c, missing := codeOf(fetch, 1, address)
			mu.Lock()
			defer mu.Unlock()
			if missing {
				n.unverified[address] = true
			} else if c.name() != "" {
				n.code[address] = c
			}
		})
	}
	wg.Wait()
	return n
}

// tokenSymbols is the symbols DefiLlama has for the addresses that are
// tokens of the chain it calls by that name, by their address, and whether
// it answered.
func tokenSymbols(fetch func(string) ([]byte, error), chain string, addresses []string) (symbols map[string]string, answered bool) {
	symbols = map[string]string{}
	if len(addresses) == 0 {
		return symbols, true
	}
	body, err := fetch(llamaPrices + chain + ":" + strings.Join(addresses, ","+chain+":"))
	if err != nil {
		return symbols, false
	}
	var a struct {
		Coins map[string]struct {
			Symbol string `json:"symbol"`
		} `json:"coins"`
	}
	if json.Unmarshal(body, &a) != nil {
		return symbols, false
	}
	for id, c := range a.Coins {
		address := strings.ToLower(strings.TrimPrefix(id, chain+":"))
		if slices.Contains(addresses, address) && tokenName.MatchString(c.Symbol) {
			symbols[address] = c.Symbol
		}
	}
	return symbols, true
}

// signature is a name Sourcify's list has for a hash, and whether a
// contract whose code it verified has it.
type signature struct {
	Name     string `json:"name"`
	Verified bool   `json:"hasVerifiedContract"`
}

// signatures is the names Sourcify's list has for the hashes, of events or
// of the functions a call starts with, as kind says, "event" or
// "function". An event is known by the whole of its hash, which no name is
// made to match, so the first name is its own. A function is known by four
// bytes of it, which many names are made to match, so only the one name a
// verified contract has counts.
func signatures(fetch func(string) ([]byte, error), kind string, hashes []string) map[string]string {
	names := map[string]string{}
	if len(hashes) == 0 {
		return names
	}
	body, err := fetch(sourcifyList + kind + "=" + strings.Join(hashes, ","))
	if err != nil {
		return names
	}
	var a struct {
		Result map[string]map[string][]signature `json:"result"`
	}
	if json.Unmarshal(body, &a) != nil {
		return names
	}
	for _, h := range hashes {
		found := a.Result[kind][h]
		if kind == "function" {
			found = slices.DeleteFunc(found, func(f signature) bool { return !f.Verified })
		}
		if len(found) == 0 || kind == "function" && len(found) > 1 {
			continue
		}
		if name, _, _ := strings.Cut(found[0].Name, "("); eventName.MatchString(name) {
			names[h] = name
		}
	}
	return names
}

// codeOf is the verified code Sourcify has of a contract of the chain of
// that id, missing when it answers that it has none.
func codeOf(fetch func(string) ([]byte, error), chain int64, address string) (c sourcifyCode, missing bool) {
	body, err := fetch(fmt.Sprintf(sourcifyContract, chain, address))
	if err != nil {
		return sourcifyCode{}, errors.Is(err, sources.ErrMissing)
	}
	if json.Unmarshal(body, &c) != nil {
		return sourcifyCode{}, false
	}
	c.Devdoc.Title, c.Devdoc.Author = clip(c.Devdoc.Title), clip(c.Devdoc.Author)
	return c, false
}

// mostFirst is the keys of counts, the most counted first.
func mostFirst(counts map[string]int) []string {
	keys := slices.Collect(maps.Keys(counts))
	slices.SortFunc(keys, func(a, b string) int { return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b)) })
	return keys
}

// traceText says what the blocks of the spike that burned the most were
// used for: each block read, with its transactions and the gas they
// used, then the contracts their transactions used the most gas on,
// what each is called where a free source names it, and what it did:
// what the contracts its transactions reached logged, by name, and the
// tokens they moved. named is ultrasound.money's names of the burners.
// Nothing when no block could be read.
func traceText(fetch func(string) ([]byte, error), post func(string, []byte) ([]byte, error), blocks []ultrasoundBlock, named map[string]string, day time.Time) string {
	blocks = blocks[:min(len(blocks), traceBlocks)]
	read := make([][]receipt, len(blocks))
	nodes := make([]string, len(blocks))
	var wg sources.Group
	for i, bl := range blocks {
		wg.Go(func() {
			if rs, node, ok := readReceipts(post, bl.Number); ok {
				read[i], nodes[i] = rs, node
			}
		})
	}
	wg.Wait()
	byNumber := map[int64][]receipt{}
	var said, from []string
	for i, bl := range blocks {
		if nodes[i] == "" {
			continue
		}
		byNumber[bl.Number] = read[i]
		var used uint64
		for _, r := range read[i] {
			gas, _ := hexUint(r.GasUsed)
			used += gas
		}
		said = append(said, fmt.Sprintf("block %d at %s, %s using %s gas", bl.Number, bl.MinedAt.UTC().Format("15:04"), plural(len(read[i]), "transaction"), num.Words(float64(used))))
		if !slices.Contains(from, nodes[i]) {
			from = append(from, nodes[i])
		}
	}
	if len(byNumber) == 0 {
		return ""
	}
	takers := gasTakers(byNumber)
	takers = takers[:min(len(takers), traceContracts)]
	if len(takers) == 0 {
		return ""
	}
	names := readNames(fetch, takers, named)
	told := map[string]bool{}
	var b strings.Builder
	fmt.Fprintf(&b, "Transaction by transaction, the %s of %s that burned the most ETH, read from %s: %s. The contracts their transactions used the most gas on, the most first:",
		plural(len(byNumber), "block"), day.Format("2 January 2006"), andList(from), strings.Join(said, ", "))
	for i, g := range takers {
		fmt.Fprintf(&b, " %d. %s", i+1, contractName(g.address, true, told, named, names))
		in := fmt.Sprintf("all %d blocks", len(byNumber))
		if len(g.blocks) < len(byNumber) {
			in = fmt.Sprintf("%d of the %d blocks", len(g.blocks), len(byNumber))
		}
		if len(byNumber) == 1 {
			in = "the block"
		}
		fmt.Fprintf(&b, " in %s: %s from %s used %s gas", in, plural(g.txs, "transaction"), plural(len(g.from), "account"), num.Words(float64(g.gas)))
		if g.failed > 0 {
			fmt.Fprintf(&b, ", and %d of them failed", g.failed)
		}
		b.WriteString(".")
		var logs []string
		for _, e := range shownEvents(g) {
			what := names.events[e.event]
			if what == "" {
				what = "an event Sourcify's list does not name, " + e.event[:10] + ","
			}
			logs = append(logs, fmt.Sprintf("%s logged %s %s", contractName(e.by, false, told, named, names), what, howOften(g.events[e])))
		}
		if len(logs) > 0 {
			fmt.Fprintf(&b, " In them %s.", andList(logs))
		}
		var tokens []string
		for _, t := range mostFirst(g.tokens) {
			if s := names.tokens[t]; s != "" && !slices.Contains(tokens, s) && len(tokens) < traceTokens {
				tokens = append(tokens, s)
			}
		}
		if len(tokens) > 0 {
			fmt.Fprintf(&b, " They moved the tokens %s, as DefiLlama names them.", andList(tokens))
		}
	}
	return b.String()
}

// contractName is what a contract is called and by whom: ultrasound.money's
// name, a token's symbol on DefiLlama, or the name of its verified code
// on Sourcify, with the title and author the code gives, or its address
// alone and that Sourcify has no code of it, where it answered so, each
// ending in a comma where more is said of it. A contract told before,
// as told keeps them, is said by its name alone. first says it starts a
// sentence.
func contractName(address string, first bool, told map[string]bool, named map[string]string, names traceNames) string {
	the := "the"
	if first {
		the = "The"
	}
	again := told[address]
	told[address] = true
	c, verified := names.code[address]
	switch {
	case named[address] != "" && again:
		return named[address]
	case named[address] != "":
		return fmt.Sprintf("%s (%s), as ultrasound.money names it,", named[address], address)
	case names.tokens[address] != "" && again:
		return the + " token " + names.tokens[address]
	case names.tokens[address] != "":
		return fmt.Sprintf("%s token %s (%s)", the, names.tokens[address], address)
	case verified && again:
		return c.name()
	case verified:
		s := fmt.Sprintf("%s (%s), the name of its verified code on Sourcify", c.name(), address)
		if c.behind() != "" {
			s += ", a proxy for the code of " + c.behind()
		}
		if c.Devdoc.Title != "" && c.Devdoc.Title != c.name() {
			s += ", whose title says " + strconv.Quote(c.Devdoc.Title)
		}
		if c.Devdoc.Author != "" {
			s += ", by " + c.Devdoc.Author + " as its code says"
		}
		return s + ","
	case names.unverified[address] && !again:
		return the + " contract " + address + ", whose code Sourcify does not have,"
	}
	return the + " contract " + address
}

// howOften is how often, in words: once, 16 times.
func howOften(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// plural is n things in words: 1 block, 3 blocks.
func plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// andList is words joined as a sentence lists them: USDC, cbBTC and
// USDT.
func andList(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}
