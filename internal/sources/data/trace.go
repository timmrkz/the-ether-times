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
// blocks of the spike that burned the most, transaction by transaction,
// and says to which contracts their transactions allowed the most gas,
// how many accounts called
// them, with which methods, and which tokens the calls name. A name is
// given where a free source has one: ultrasound.money, DefiLlama's
// tokens, or the contract's verified code on Sourcify. Research reads
// on from there, and a contract no one names is still told by what it
// did. A block comes from a public node of Ethereum, and from Routescan
// when that does not answer, so no one service decides whether the page
// says it, as the user asked on 21 December 2026.

// The addresses traceText reads. A block is asked of the node with a
// POST, of Routescan with its number on the end of the address.
const (
	publicNode       = "https://ethereum-rpc.publicnode.com"
	routescanBlock   = "https://api.routescan.io/v2/network/mainnet/evm/1/etherscan/api?module=proxy&action=eth_getBlockByNumber&boolean=true&tag="
	sourcifyContract = "https://sourcify.dev/server/v2/contract/1/%s?fields=compilation.name,devdoc"
	sourcifyMethods  = "https://api.4byte.sourcify.dev/signature-database/v1/lookup?filter=true&function="
)

// traceBlocks is how many of the spike's blocks are read, the most
// burned first: the three of 4 December 2026 burned 16.3 to 17.6 ETH
// each, about half a megabyte of transactions each, and the
// transactions of the same contract allowed the most gas in all three. traceContracts is how many
// contracts the page tells, the most gas first, and traceTokens how many
// tokens it names for each.
const (
	traceBlocks    = 3
	traceContracts = 4
	traceTokens    = 6
)

// traceWait is the longest the trace may take, blocks and names
// together: each call may take sources.Timeout, and a node, then
// Routescan, then the names, each waiting that long, would hold research
// a minute and a half. On 4 December 2026 it took 1.1 s.
const traceWait = 15 * time.Second

// traceAsk is the most addresses asked of DefiLlama in one call, about
// 3 kB of address. The calls of the four contracts of 4 December 2026
// named 31.
const traceAsk = 60

// The forms of what the answers give: a number of the node in hex, a
// method's first four bytes, a method's name, a contract's name in its
// code, and a token's symbol.
var (
	hexNumber  = regexp.MustCompile(`^0x[0-9a-f]{1,16}$`)
	selectorOK = regexp.MustCompile(`^0x[0-9a-f]{8}$`)
	methodName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)
	codeName   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	tokenName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,19}$`)
	hexInput   = regexp.MustCompile(`^0x[0-9a-f]*$`)
)

// nodeBlock is a block as the node gives it, with what traceText reads
// of each transaction: who sent it, to which contract, the most gas it
// allowed, and its call.
type nodeBlock struct {
	Number  string `json:"number"`
	GasUsed string `json:"gasUsed"`
	Txs     []struct {
		From  string  `json:"from"`
		To    *string `json:"to"`
		Gas   string  `json:"gas"`
		Input string  `json:"input"`
	} `json:"transactions"`
}

// readBlock is the block of number from the node, or from Routescan when
// the node does not answer, with the name of the one that answered, ok
// false when neither did with that block.
func readBlock(fetch func(string) ([]byte, error), post func(string, []byte) ([]byte, error), number int64) (nodeBlock, string, bool) {
	tag := "0x" + strconv.FormatInt(number, 16)
	ask := fmt.Appendf(nil, `{"jsonrpc":"2.0","id":1,"method":"eth_getBlockByNumber","params":[%q,true]}`, tag)
	if body, err := post(publicNode, ask); err == nil {
		if b, ok := parseBlock(body, tag); ok {
			return b, "ethereum-rpc.publicnode.com", true
		}
	}
	if body, err := fetch(routescanBlock + tag); err == nil {
		if b, ok := parseBlock(body, tag); ok {
			return b, "Routescan", true
		}
	}
	return nodeBlock{}, "", false
}

// parseBlock is the block of an answer of the node, ok only when it is
// the block tag asked for.
func parseBlock(body []byte, tag string) (nodeBlock, bool) {
	var a struct {
		Result *nodeBlock `json:"result"`
	}
	if json.Unmarshal(body, &a) != nil || a.Result == nil || a.Result.Number != tag {
		return nodeBlock{}, false
	}
	return *a.Result, true
}

// hexUint is a number of the node, 0 and false for one it cannot read.
func hexUint(s string) (uint64, bool) {
	if !hexNumber.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s[2:], 16, 64)
	return n, err == nil
}

// gasTaker is a contract the transactions of the blocks went to: in how
// many blocks, how many transactions from how many accounts, the gas
// they allowed in all, the methods they called and the addresses their
// calls name, each with how often.
type gasTaker struct {
	address string
	blocks  map[int64]bool
	txs     int
	from    map[string]bool
	gas     uint64
	methods map[string]int
	words   map[string]int
	// given is the methods called with more than their four bytes.
	given map[string]bool
}

// gasTakers is the contracts the transactions of blocks went to, the
// most gas they allowed first. A transaction that makes a contract, or
// whose sender, contract or gas the node gave in no form it knows, is
// passed over.
func gasTakers(blocks map[int64]nodeBlock) []*gasTaker {
	by := map[string]*gasTaker{}
	for number, b := range blocks {
		for _, tx := range b.Txs {
			if tx.To == nil {
				continue
			}
			to, sender, input := strings.ToLower(*tx.To), strings.ToLower(tx.From), strings.ToLower(tx.Input)
			if !contractAddress.MatchString(to) || !contractAddress.MatchString(sender) {
				continue
			}
			gas, ok := hexUint(tx.Gas)
			if !ok {
				continue
			}
			g := by[to]
			if g == nil {
				g = &gasTaker{address: to, blocks: map[int64]bool{}, from: map[string]bool{}, methods: map[string]int{}, words: map[string]int{}, given: map[string]bool{}}
				by[to] = g
			}
			g.blocks[number] = true
			g.txs++
			g.from[sender] = true
			g.gas += gas
			if len(input) >= 10 && hexInput.MatchString(input) {
				g.methods[input[:10]]++
				if len(input) > 10 {
					g.given[input[:10]] = true
				}
				for _, w := range namedAddresses(input[10:]) {
					g.words[w]++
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

// namedAddresses is the words of a call, after its method, that hold an
// address: twelve bytes of nothing, then twenty not mostly nothing. A
// number fills the word from its right, so an amount up to about 10^36
// leaves more than ten noughts at the start of the twenty and is passed
// over, and so is the four bytes of a method followed by noughts, while
// an address made to start with eight noughts, as
// 0x0000000071727de22e5e9d8baf0edac6f37da032 does, is kept.
func namedAddresses(data string) []string {
	var out []string
	for i := 0; i+64 <= len(data); i += 64 {
		w := data[i : i+64]
		if strings.Trim(w[:24], "0") != "" {
			continue
		}
		a := w[24:]
		if len(a)-len(strings.TrimLeft(a, "0")) > 10 || len(a)-len(strings.TrimRight(a, "0")) > 10 {
			continue
		}
		out = append(out, "0x"+a)
	}
	return out
}

// traceNames is what the free sources call the contracts, methods and
// tokens of the blocks: tokens by DefiLlama, methods by Sourcify's list
// of names, and contracts by their verified code on Sourcify. unverified
// is a contract Sourcify answered it has no code of.
type traceNames struct {
	tokens  map[string]string
	methods map[string]string
	// unfit is a method whose only names on the list do not fit its
	// calls.
	unfit      map[string]bool
	code       map[string]sourcifyCode
	unverified map[string]bool
}

// sourcifyCode is what a contract's verified code says of itself: its
// name, and the title and author its comments give.
type sourcifyCode struct {
	Compilation struct {
		Name string `json:"name"`
	} `json:"compilation"`
	Devdoc struct {
		Title  string `json:"title"`
		Author string `json:"author"`
	} `json:"devdoc"`
}

// readNames asks DefiLlama for the tokens among the contracts and the
// addresses their calls name, Sourcify's list for the names of their
// methods, and Sourcify for the code of each contract named nowhere
// else, all at once. A source that does not answer names nothing.
func readNames(fetch func(string) ([]byte, error), takers []*gasTaker, named map[string]string) traceNames {
	n := traceNames{tokens: map[string]string{}, methods: map[string]string{}, unfit: map[string]bool{}, code: map[string]sourcifyCode{}, unverified: map[string]bool{}}
	var ask, methods []string
	given := map[string]bool{}
	seen := map[string]bool{}
	add := func(a string) {
		if !seen[a] && len(ask) < traceAsk {
			seen[a] = true
			ask = append(ask, "ethereum:"+a)
		}
	}
	for _, g := range takers {
		add(g.address)
	}
	for _, g := range takers {
		for _, w := range mostFirst(g.words) {
			add(w)
		}
		for _, m := range mostFirst(g.methods)[:min(len(g.methods), 2)] {
			if selectorOK.MatchString(m) && !slices.Contains(methods, m) {
				methods = append(methods, m)
			}
			given[m] = given[m] || g.given[m]
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Go(func() {
		body, err := fetch(llamaPrices + strings.Join(ask, ","))
		if err != nil {
			return
		}
		var a struct {
			Coins map[string]struct {
				Symbol string `json:"symbol"`
			} `json:"coins"`
		}
		if json.Unmarshal(body, &a) != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for id, c := range a.Coins {
			address := strings.ToLower(strings.TrimPrefix(id, "ethereum:"))
			if seen[address] && tokenName.MatchString(c.Symbol) {
				n.tokens[address] = c.Symbol
			}
		}
	})
	if len(methods) > 0 {
		wg.Go(func() {
			body, err := fetch(sourcifyMethods + strings.Join(methods, ","))
			if err != nil {
				return
			}
			var a struct {
				Result struct {
					Function map[string][]struct {
						Name string `json:"name"`
					} `json:"function"`
				} `json:"result"`
			}
			if json.Unmarshal(body, &a) != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, m := range methods {
				found := a.Result.Function[m]
				for _, f := range found {
					// Four bytes are easily made to match: a name that
					// takes nothing, for a method called with more, is
					// one made to match, as IBribe2MuchZ7650399733()
					// was for 0xca8bd1f9 on 4 December 2026.
					name, params, _ := strings.Cut(f.Name, "(")
					if methodName.MatchString(name) && (params != ")" || !given[m]) {
						n.methods[m] = name
						break
					}
				}
				if len(found) > 0 && n.methods[m] == "" {
					n.unfit[m] = true
				}
			}
		})
	}
	for _, g := range takers {
		if named[g.address] != "" {
			continue
		}
		wg.Go(func() {
			body, err := fetch(fmt.Sprintf(sourcifyContract, g.address))
			mu.Lock()
			defer mu.Unlock()
			var c sourcifyCode
			switch {
			case errors.Is(err, sources.ErrMissing):
				n.unverified[g.address] = true
			case err == nil && json.Unmarshal(body, &c) == nil && codeName.MatchString(c.Compilation.Name):
				c.Devdoc.Title, c.Devdoc.Author = clip(c.Devdoc.Title), clip(c.Devdoc.Author)
				n.code[g.address] = c
			}
		})
	}
	wg.Wait()
	return n
}

// mostFirst is the keys of counts, the most counted first.
func mostFirst(counts map[string]int) []string {
	keys := slices.Collect(maps.Keys(counts))
	slices.SortFunc(keys, func(a, b string) int { return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b)) })
	return keys
}

// traceText says what the blocks of the spike that burned the most
// went to: each block read, with its transactions and the gas they
// used, then the contracts their transactions allowed the most gas, what
// each is called where a free source names it, and what it did. named is
// ultrasound.money's names of the burners. Nothing when no block could be
// read.
func traceText(fetch func(string) ([]byte, error), post func(string, []byte) ([]byte, error), blocks []ultrasoundBlock, named map[string]string, day time.Time) string {
	blocks = blocks[:min(len(blocks), traceBlocks)]
	read := make([]nodeBlock, len(blocks))
	venues := make([]string, len(blocks))
	var wg sync.WaitGroup
	for i, bl := range blocks {
		wg.Go(func() {
			if b, venue, ok := readBlock(fetch, post, bl.Number); ok {
				read[i], venues[i] = b, venue
			}
		})
	}
	wg.Wait()
	byNumber := map[int64]nodeBlock{}
	var said, from []string
	for i, bl := range blocks {
		if venues[i] == "" {
			continue
		}
		byNumber[bl.Number] = read[i]
		one := fmt.Sprintf("block %d at %s, %s", bl.Number, bl.MinedAt.UTC().Format("15:04"), plural(len(read[i].Txs), "transaction"))
		if used, ok := hexUint(read[i].GasUsed); ok {
			one += " using " + num.Words(float64(used)) + " gas"
		}
		said = append(said, one)
		if !slices.Contains(from, venues[i]) {
			from = append(from, venues[i])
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
	var b strings.Builder
	fmt.Fprintf(&b, "Transaction by transaction, the %s of %s that burned the most ETH, read from %s: %s.",
		plural(len(byNumber), "block"), day.Format("2 January 2006"), andList(from), strings.Join(said, ", "))
	b.WriteString(" A transaction says the most gas it may use, and a block does not say what each used, so the contracts are told by the gas their transactions allowed, the most first:")
	for i, g := range takers {
		fmt.Fprintf(&b, " %d. %s", i+1, takerName(g, named, names))
		in := fmt.Sprintf("all %d blocks", len(byNumber))
		if len(g.blocks) < len(byNumber) {
			in = fmt.Sprintf("%d of the %d blocks", len(g.blocks), len(byNumber))
		}
		if len(byNumber) == 1 {
			in = "the block"
		}
		fmt.Fprintf(&b, ", in %s: %s from %s allowed %s gas", in, plural(g.txs, "transaction"), plural(len(g.from), "account"), num.Words(float64(g.gas)))
		var calls, unknown, unfit []string
		for _, m := range mostFirst(g.methods)[:min(len(g.methods), 2)] {
			if !selectorOK.MatchString(m) {
				continue
			}
			switch {
			case names.methods[m] != "":
				calls = append(calls, fmt.Sprintf("%s (%s)", names.methods[m], m))
			case names.unfit[m]:
				unfit = append(unfit, m)
			default:
				unknown = append(unknown, m)
			}
		}
		switch {
		case len(unknown) == 1:
			calls = append(calls, unknown[0]+", a method Sourcify's list of names does not know")
		case len(unknown) > 1:
			calls = append(calls, andList(unknown)+", methods Sourcify's list of names does not know")
		}
		switch {
		case len(unfit) == 1:
			calls = append(calls, unfit[0]+", a method whose names on Sourcify's list do not fit its calls")
		case len(unfit) > 1:
			calls = append(calls, andList(unfit)+", methods whose names on Sourcify's list do not fit their calls")
		}
		if len(calls) > 0 {
			fmt.Fprintf(&b, ", calling %s", strings.Join(calls, " and "))
		}
		var tokens []string
		for _, w := range mostFirst(g.words) {
			if t := names.tokens[w]; t != "" && w != g.address && !slices.Contains(tokens, t) && len(tokens) < traceTokens {
				tokens = append(tokens, t)
			}
		}
		if len(tokens) > 0 {
			fmt.Fprintf(&b, ", and the calls name the tokens %s, as DefiLlama calls them", andList(tokens))
		}
		b.WriteString(".")
	}
	return b.String()
}

// takerName is what a contract is called and by whom: ultrasound.money's
// name, a token's symbol on DefiLlama, or the name of its verified code
// on Sourcify, with the title and author the code gives, or its address
// alone and that Sourcify has no code of it, where it answered so.
func takerName(g *gasTaker, named map[string]string, names traceNames) string {
	if name := named[g.address]; name != "" {
		return fmt.Sprintf("%s (%s), as ultrasound.money names it", name, g.address)
	}
	if t := names.tokens[g.address]; t != "" {
		return fmt.Sprintf("The token %s (%s), as DefiLlama names it", t, g.address)
	}
	if c, ok := names.code[g.address]; ok {
		s := fmt.Sprintf("%s (%s), the name of its verified code on Sourcify", c.Compilation.Name, g.address)
		if c.Devdoc.Title != "" {
			s += ", whose title says " + strconv.Quote(c.Devdoc.Title)
		}
		if c.Devdoc.Author != "" {
			s += ", by " + c.Devdoc.Author + " as its code says"
		}
		return s
	}
	if names.unverified[g.address] {
		return "The contract " + g.address + ", whose code Sourcify does not have"
	}
	return "The contract " + g.address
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
