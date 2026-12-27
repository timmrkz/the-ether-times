package data

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Neither growthepie nor DefiLlama names what made the transactions of
// Ink, Fraxtal or ZKsync Era, so a story of them said the number and
// never why, and on 27 December 2026 the user said: "We need to figure out
// what the reason for data is on chain. The data is there. The app is just
// not able to look for it in the right place." The chain's own node has
// it. So senders reads blocks spread over the days that moved and over as
// many days before, counts their transactions by the account that sent
// them and by the contract they called, and says who made the change and
// what their transactions did. That day it said of Ink that 19 accounts made
// half of its rise, and that most of it was calls that left nothing.

// chainNode is how a chain's blocks are read: its number among EVM
// chains, by which Sourcify knows it, its public node, how many blocks the
// node gives in one call, what DefiLlama calls it, and its explorer, where
// a person can look at an account. Each node is the one the chain's own
// documents name, free and with no key, asked on 27 December 2026.
type chainNode struct {
	id              int64
	node            string
	batch           int
	coins, explorer string
	// receipts is the node asked for what became of a transaction, where
	// node keeps that for the last days alone.
	receipts string
}

// chainNodes is the chains whose blocks can be read, by their key on
// growthepie, or on ETHBEAT for one growthepie does not follow. A chain
// that is no EVM chain, like Starknet, answers other calls and is not
// here, and nor is one too quiet to sample, like BOB, with a transaction in 22
// blocks, or Scroll. The addresses are fixed: an answer never says which host is asked.
var chainNodes = map[string]chainNode{
	"arbitrum":   {42161, "https://arb1.arbitrum.io/rpc", 10, "arbitrum", "https://arbiscan.io", ""},
	"base":       {8453, "https://mainnet.base.org", 5, "base", "https://basescan.org", ""},
	"celo":       {42220, "https://forno.celo.org", 10, "celo", "https://celoscan.io", ""},
	"ethereum":   {1, "https://ethereum-rpc.publicnode.com", 3, "ethereum", "https://etherscan.io", "https://rpc.mevblocker.io"},
	"fraxtal":    {252, "https://rpc.frax.com", 30, "fraxtal", "https://fraxscan.com", ""},
	"gnosis":     {100, "https://rpc.gnosischain.com", 10, "xdai", "https://gnosisscan.io", ""},
	"ink":        {57073, "https://rpc-gel.inkonchain.com", 10, "ink", "https://explorer.inkonchain.com", ""},
	"linea":      {59144, "https://rpc.linea.build", 30, "linea", "https://lineascan.build", ""},
	"mantle":     {5000, "https://rpc.mantle.xyz", 30, "mantle", "https://mantlescan.xyz", ""},
	"optimism":   {10, "https://mainnet.optimism.io", 10, "optimism", "https://optimistic.etherscan.io", ""},
	"robinhood":  {4663, "https://rpc.mainnet.chain.robinhood.com", 30, "robinhood", "https://robinhoodchain.blockscout.com", ""},
	"unichain":   {130, "https://mainnet.unichain.org", 10, "unichain", "https://uniscan.xyz", ""},
	"worldchain": {480, "https://worldchain-mainnet.g.alchemy.com/public", 10, "wc", "https://worldscan.org", ""},
	"zksync_era": {324, "https://mainnet.era.zksync.io", 100, "era", "https://explorer.zksync.io", ""},
}

// sendersKinds is the kinds of place whose number the transactions of a
// chain make: the transactions themselves, and the accounts that sent one.
var sendersKinds = map[string]bool{"txcount": true, "project-activity": true, "daa": true}

// A sample is enough at sampleEnough transactions, and stops at
// sampleCalls calls for each of the two times or when sendersWait is over.
// Under sampleLeast it says nothing, since a handful of transactions names
// anybody. An account behind a tenth of a time's transactions is then
// seen about 80 times.
const (
	sampleEnough = 800
	sampleLeast  = 200
	sampleCalls  = 60
	sampleAtOnce = 4
	sendersWait  = 25 * time.Second
)

// The change of the sample has to be the number's own: the same way, and
// sampleShare of it at least. Else the blocks read are not where the
// number moved, and who sent them says nothing of it.
const sampleShare = 0.5

// A sample is off by chance. The whole change has to be more than
// wholeSure times what it may be off by, and that of one account,
// contract or outcome more than partSure times, since the largest of many
// is large by chance more often than one.
const (
	wholeSure = 2
	partSure  = 3
)

// The change is made by few when sendersFew accounts or less made
// fewShare of it. sendersTold is how many of them, and of the contracts,
// the page tells one by one. The outcome is looked up of receiptsRead
// transactions of each of the two times and of receiptsEach of each
// account told, receiptsAsk in a call. An outcome is told when it made
// outcomeTold of the change, and an account calls many addresses, or takes
// tokens from many or gives them to many, at sweepLeast.
const (
	sendersFew    = 20
	fewShare      = 0.5
	sendersTold   = 4
	receiptsRead  = 200
	receiptsEach  = 20
	receiptsAsk   = 10
	sweepLeast    = 20
	outcomeTold   = 0.1
	contractShare = 0.05
)

// systemSenders is the accounts a chain's own software sends from, once a
// block or so, which no dashboard counts: the OP Stack's and Arbitrum's.
var systemSenders = map[string]bool{
	"0xdeaddeaddeaddeaddeaddeaddeaddeaddead0001": true,
	"0x00000000000000000000000000000000000a4b05": true,
}

// The forms of what a node gives: an account or contract, and a
// transaction's hash.
var addressOK = regexp.MustCompile(`^0x[0-9a-f]{40}$`)

// sent is a transaction as its block gives it.
type sent struct {
	Hash  string  `json:"hash"`
	From  string  `json:"from"`
	To    *string `json:"to"`
	Input string  `json:"input"`
	Value string  `json:"value"`
}

// chainBlock is a block with its transactions, or without them, as asked.
type chainBlock struct {
	Number string          `json:"number"`
	Time   string          `json:"timestamp"`
	Txs    json.RawMessage `json:"transactions"`
}

// nodeAsk asks a chain's node for method of each of the params in one
// call, and gives the answers by the place of their params, nil where
// there is none.
type nodeAsk = func(method string, params []string) []json.RawMessage

// limitWaits is how long is waited before what a node refused for its
// limit of requests is asked again: they count by the second.
var limitWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// nodeAsker is how the node is asked with post. What it refuses, as those
// of Arbitrum and Mantle do after some calls at once, it is asked
// again after each of limitWaits, until wait says the time is over.
func nodeAsker(post func(string, []byte) ([]byte, error), node string, wait func(time.Duration) error) nodeAsk {
	return func(method string, params []string) []json.RawMessage {
		out := make([]json.RawMessage, len(params))
		left := make([]int, len(params))
		for i := range left {
			left[i] = i
		}
		for try := 0; ; try++ {
			ask := make([]string, len(left))
			for i, k := range left {
				ask[i] = params[k]
			}
			got, refused := askChain(post, node, method, ask)
			for i, raw := range got {
				out[left[i]] = raw
			}
			again := make([]int, len(refused))
			for i, k := range refused {
				again[i] = left[k]
			}
			if left = again; len(left) == 0 || try == len(limitWaits) || wait(limitWaits[try]) != nil {
				return out
			}
		}
	}
}

// askChain asks a node for method of each of the params in one call. It
// gives the answers by the place of their params, nil where there is none,
// and the places the node refused.
func askChain(post func(string, []byte) ([]byte, error), node, method string, params []string) (out []json.RawMessage, refused []int) {
	var b strings.Builder
	b.WriteByte('[')
	for i, p := range params {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, i, method, p)
	}
	b.WriteByte(']')
	out = make([]json.RawMessage, len(params))
	body, err := post(node, []byte(b.String()))
	if errors.Is(err, sources.ErrLimited) {
		for i := range params {
			refused = append(refused, i)
		}
		return out, refused
	}
	var a []struct {
		ID     *int            `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err != nil || json.Unmarshal(body, &a) != nil {
		return out, nil
	}
	for _, r := range a {
		switch {
		case r.ID == nil || *r.ID < 0 || *r.ID >= len(out) || out[*r.ID] != nil:
		case r.Error != nil:
			if !slices.Contains(refused, *r.ID) {
				refused = append(refused, *r.ID)
			}
		case string(r.Result) != "null":
			out[*r.ID] = r.Result
		}
	}
	return out, refused
}

// blockParams is the params that ask for block number, with its
// transactions or without.
func blockParams(number int64, whole bool) string {
	return fmt.Sprintf(`["0x%x",%t]`, number, whole)
}

// mined is a block's number and when it was made.
type mined struct {
	number int64
	at     time.Time
}

// readMined reads a block's number and time, false for one that is none.
func readMined(raw json.RawMessage) (chainBlock, mined, bool) {
	var b chainBlock
	if raw == nil || json.Unmarshal(raw, &b) != nil {
		return b, mined{}, false
	}
	n, ok := hexUint(b.Number)
	at, ok2 := hexUint(b.Time)
	if !ok || !ok2 || n > math.MaxInt64/2 || at > maxValue {
		return b, mined{}, false
	}
	return b, mined{int64(n), time.Unix(int64(at), 0).UTC()}, true
}

// blockMadeAt is the number of the chain's block made at that time, to within
// blockNear, found from the newest one by how fast blocks were made in
// between, a call a step.
func blockMadeAt(ask nodeAsk, newest mined, at time.Time) (int64, bool) {
	if !at.Before(newest.at) {
		return newest.number, true
	}
	b, back := newest, max(1, newest.number/1000)
	for range blockSteps {
		to := min(max(1, b.number-back), newest.number)
		_, next, ok := readMined(ask("eth_getBlockByNumber", []string{blockParams(to, false)})[0])
		if !ok {
			return 0, false
		}
		off := next.at.Sub(at)
		if off.Abs() <= blockNear {
			return next.number, true
		}
		a := max(1e-3, b.at.Sub(next.at).Seconds()/float64(max(1, b.number-next.number)))
		if next.number > b.number {
			a = max(1e-3, next.at.Sub(b.at).Seconds()/float64(next.number-b.number))
		}
		b, back = next, int64(off.Seconds()/a)
		if back == 0 {
			return next.number, true
		}
	}
	return 0, false
}

const (
	blockNear  = 10 * time.Minute
	blockSteps = 10
)

// sampled is the transactions of the blocks read of a span, and how many
// of the span's each stands for.
type sampled struct {
	blocks int
	each   float64
	txs    []sent
	// block is which of the blocks read each of txs is of, by the order
	// they were read in.
	block []int
}

// spread is the i-th block of a sample of the span of n blocks: each new
// one falls in the widest gap the others left, by the golden ratio, so a
// sample that stops early still covers the whole span.
func spread(i int, n int64) int64 {
	_, f := math.Modf(float64(i) * (math.Sqrt(5) - 1) / 2)
	return int64(f * float64(n))
}

// sampleOf reads blocks of the n from first on until their transactions
// are enough.
func sampleOf(ask nodeAsk, c chainNode, first, n int64) sampled {
	var s sampled
	seen := map[int64]bool{}
	for next, round := 0, 0; len(s.txs) < sampleEnough && round < sampleCalls/sampleAtOnce && int64(len(seen)) < n; round++ {
		asks := make([][]string, sampleAtOnce)
		for i := range asks {
			for range c.batch {
				k := spread(next, n)
				next++
				if !seen[k] {
					seen[k] = true
					asks[i] = append(asks[i], blockParams(first+k, true))
				}
			}
		}
		got := make([][]json.RawMessage, len(asks))
		together(len(asks), sampleAtOnce, func(i int) {
			if len(asks[i]) > 0 {
				got[i] = ask("eth_getBlockByNumber", asks[i])
			}
		})
		before := s.blocks
		for _, g := range got {
			for _, raw := range g {
				b, _, ok := readMined(raw)
				var txs []sent
				if !ok || json.Unmarshal(b.Txs, &txs) != nil {
					continue
				}
				s.blocks++
				for _, t := range txs {
					t.From = strings.ToLower(t.From)
					if !addressOK.MatchString(t.From) || systemSenders[t.From] {
						continue
					}
					if t.To != nil {
						to := strings.ToLower(*t.To)
						t.To = &to
						if !addressOK.MatchString(to) {
							continue
						}
					}
					s.txs, s.block = append(s.txs, t), append(s.block, s.blocks-1)
				}
			}
		}
		if s.blocks == before {
			break
		}
	}
	if s.blocks > 0 {
		s.each = float64(n) / float64(s.blocks)
	}
	return s
}

// tally is how many transactions a span has of one kind, and how far off
// that may be, squared, by how much the blocks read differ from each
// other.
type tally struct{ many, off float64 }

// counted is how many of a sample's transactions each key has, as many as
// the whole span would have.
func (s sampled) counted(key func(sent) string) map[string]tally {
	last, in := map[string]int{}, map[string]float64{}
	sum, squares := map[string]float64{}, map[string]float64{}
	for i, t := range s.txs {
		k := key(t)
		if k == "" {
			continue
		}
		if b, ok := last[k]; !ok || b != s.block[i] {
			last[k], in[k] = s.block[i], 0
		}
		// The square of a block's count grows by this with each one more.
		squares[k] += 2*in[k] + 1
		in[k]++
		sum[k]++
	}
	m := make(map[string]tally, len(sum))
	for k, n := range sum {
		m[k] = tally{n * s.each, s.each * s.each * (squares[k] - n*n/float64(s.blocks))}
	}
	return m
}

// surely says a change is more than the blocks read may be off by, that
// many times over.
func surely(before, now tally, times float64) bool {
	return math.Abs(now.many-before.many) > times*math.Sqrt(before.off+now.off)
}

func sender(t sent) string { return t.From }

func called(t sent) string {
	if t.To == nil {
		return ""
	}
	return *t.To
}

// function is the four bytes a call starts with, which say what it asks
// of the contract, empty for a plain transfer.
func function(t sent) string {
	if len(t.Input) < 10 {
		return ""
	}
	f := strings.ToLower(t.Input[:10])
	if !hexNumber.MatchString(f) {
		return ""
	}
	return f
}

// part is what one account or contract did to the number.
type part struct {
	address     string
	before, now float64
	// share is its part of the whole change, 0.4 for 40 %.
	share float64
}

// changes is what each key of the two samples surely did to the whole
// change by, the largest part first.
func changes(before, now map[string]tally, by float64) []part {
	var out []part
	add := func(k string) {
		if b, n := before[k], now[k]; surely(b, n, partSure) {
			out = append(out, part{k, b.many, n.many, (n.many - b.many) / by})
		}
	}
	for k := range now {
		add(k)
	}
	for k := range before {
		if _, ok := now[k]; !ok {
			add(k)
		}
	}
	slices.SortFunc(out, func(a, b part) int {
		return cmp.Or(cmp.Compare(b.share, a.share), strings.Compare(a.address, b.address))
	})
	return out
}

// chainKey is a chain's key on growthepie from a finding's subject.
func chainKey(host, subject string) string {
	key := strings.ToLower(subject)
	if host == "ethbeat.org" {
		key = cmp.Or(ethbeatChains[key], key)
	}
	return key
}

// How senders ended, for the log: it read the page, the node did not
// answer, it gave too few transactions, or they did not move as the number
// did.
const (
	sendersRead      = "read"
	sendersNoAnswer  = "no answer"
	sendersFewRead   = "too few read"
	sendersOtherwise = "moved otherwise"
)

// senders says who made the change of the finding it of a chain and what
// their transactions did, read from the chain's own blocks: those of the
// day that made the change, where course found one, against the same day of
// the week before, or else those of the finding's days against as many
// before, as its title compares. how says how it ended, empty when the
// finding is of no such number or the chain has no node here, and there is
// a page only where it is sendersRead. Every answer is untrusted, read by code made for it, and the page gives only numbers,
// addresses, and names held to their form.
func senders(ctx context.Context, client *http.Client, host, kind, subject string, it store.Item, course Course) (page store.Linked, how string) {
	c, ok := chainNodes[chainKey(host, subject)]
	if !ok || !sendersKinds[kind] {
		return store.Linked{}, ""
	}
	within, stop := context.WithTimeout(ctx, sendersWait)
	defer stop()
	get, post := askers(within, client)
	wait := func(d time.Duration) error { return sleep(within, d) }
	ask := nodeAsker(post, c.node, wait)
	_, newest, ok := readMined(ask("eth_getBlockByNumber", []string{`["latest",false]`})[0])
	if !ok {
		return store.Linked{}, sendersNoAnswer
	}
	w := windowsOf(it, course)
	edges := []time.Time{w.now, w.now.Add(w.long), w.before, w.before.Add(w.long)}
	at := make([]int64, len(edges))
	found := make([]bool, len(edges))
	together(len(edges), len(edges), func(i int) { at[i], found[i] = blockMadeAt(ask, newest, edges[i]) })
	if slices.Contains(found, false) || at[1] <= at[0] || at[3] <= at[2] {
		return store.Linked{}, sendersNoAnswer
	}
	var now, before sampled
	atOnce(func() { now = sampleOf(ask, c, at[0], at[1]-at[0]) }, func() { before = sampleOf(ask, c, at[2], at[3]-at[2]) })
	name := keyName(chainKey(host, subject), "_")
	if m := chainTold.FindStringSubmatch(it.Title); m != nil {
		name = m[1]
	}
	if kind == "daa" {
		before, now = accountsOf(before, now)
	}
	return sendersPage(get, nodeAsker(post, cmp.Or(c.receipts, c.node), wait), c, name, w, before, now, kind == "daa", it)
}

// windows is the two times whose blocks are compared, each long.
type windows struct {
	now, before time.Time
	long        time.Duration
}

// windowsOf is the times a finding is read at.
func windowsOf(it store.Item, course Course) windows {
	day := it.At.UTC().Truncate(24 * time.Hour)
	if course.Shape == CourseDay && !course.Day.IsZero() {
		d := course.Day.UTC().Truncate(24 * time.Hour)
		return windows{d, d.AddDate(0, 0, -week), 24 * time.Hour}
	}
	from := day.AddDate(0, 0, 1-week)
	return windows{from, from.AddDate(0, 0, -max(week, movedDays(it))), week * 24 * time.Hour}
}

func (w windows) said(from time.Time) string {
	if w.long <= 24*time.Hour {
		return from.Format("2 January 2006")
	}
	return from.Format("2 January") + " to " + from.Add(w.long-time.Hour).Format("2 January 2006")
}

// sendersPage is what the two samples say of who made the change.
func sendersPage(get func(string) ([]byte, error), ask nodeAsk, c chainNode, name string, w windows, before, now sampled, accountsOnly bool, it store.Item) (page store.Linked, how string) {
	total := func(s sampled) tally { return s.counted(func(sent) string { return "all" })["all"] }
	was, is := total(before).many, total(now).many
	by := is - was
	up := wentUp(it)
	if max(len(before.txs), len(now.txs)) < sampleLeast || min(before.blocks, now.blocks) == 0 {
		return store.Linked{}, sendersFewRead
	}
	if !surely(total(before), total(now), wholeSure) || by > 0 != up {
		return store.Linked{}, sendersOtherwise
	}
	if told, ok := changeOf(it.Title); ok && !accountsOnly && w.long > 24*time.Hour && was > 0 && math.Abs(by/was) < sampleShare*told {
		return store.Linked{}, sendersOtherwise
	}
	m := said{thing: "transactions", moved: "rise", more: "more"}
	if !up {
		m.moved, m.more = "fall", "fewer"
	}
	accounts := changes(before.counted(sender), now.counted(sender), by)
	contracts := changes(before.counted(called), now.counted(called), by)
	few, sum := 0, 0.0
	for few < min(sendersFew, len(accounts)) && sum < fewShare && accounts[few].share > 0 {
		sum += accounts[few].share
		few++
	}
	var b strings.Builder
	switch {
	case accountsOnly:
		m.thing = "accounts"
		fmt.Fprintf(&b, "%s has %s active accounts by its own blocks: in %s blocks of %s %s accounts sent a transaction, and in as many of %s %s.",
			name, m.more, num.Thousands(before.blocks), w.said(w.before), num.Thousands(int(was)), w.said(w.now), num.Thousands(int(is)))
	case sum >= fewShare:
		fmt.Fprintf(&b, "%s made %s of the %s in transactions on %s.", accountsSaid(few), percent(min(1, sum)), m.moved, name)
	default:
		fmt.Fprintf(&b, "No few accounts made the %s in transactions on %s.", m.moved, name)
		if few > 0 {
			fmt.Fprintf(&b, " Those that surely sent %s, %s, made %s of it.", m.more, strings.ToLower(accountsSaid(few)), percent(sum))
		}
	}
	if !accountsOnly {
		fmt.Fprintf(&b, " %s blocks of %s and %s of %s, spread over the days, were read from %s itself: about %s transactions in the days before and %s in these, %s %s.",
			num.Thousands(before.blocks), w.said(w.before), num.Thousands(now.blocks), w.said(w.now), name, about(was), about(is), about(math.Abs(by)), m.more)
	}
	side := now
	if !up {
		side = before
	}
	top := accounts[:min(few, sendersTold)]
	if accountsOnly {
		top = nil
	}
	what := contracts[:min(len(contracts), sendersTold)]
	for i, a := range what {
		if a.share < contractShare {
			what = what[:i]
			break
		}
	}
	names := namesFor(get, c, side, top, what)
	did := outcomesText(ask, get, c, before, now, m)
	if len(top) == 0 && len(what) == 0 && did == "" {
		return store.Linked{}, sendersOtherwise
	}
	if did != "" {
		b.WriteString("\n" + did)
	}
	if len(top) > 0 {
		b.WriteString("\nThe accounts, the largest part first:")
		for i, a := range top {
			fmt.Fprintf(&b, " %d. %s: %s transactions, %s, %s of the %s. %s", i+1, shortened(a.address), about(a.now), had(a.before), percent(a.share), m.moved, names.did(side, a.address))
			if s := handled(ask, c, side, a.address); s != "" {
				b.WriteString(" " + s)
			}
		}
	}
	if len(what) > 0 {
		b.WriteString("\nWhere the transactions went, the largest part first:")
		for i, a := range what {
			fmt.Fprintf(&b, " %d. %s: %s %s, %s, %s of the %s", i+1, names.called(a.address), about(a.now), m.thing, had(a.before), percent(a.share), m.moved)
			if !accountsOnly {
				fmt.Fprintf(&b, ", from %s in the blocks read", plural(sendersTo(side, a.address), "account"))
			}
			b.WriteString(".")
		}
	}
	link := c.explorer
	if first := slices.Concat(top, what); len(first) > 0 {
		link += "/address/" + first[0].address
	}
	return store.Linked{
		URL:   link,
		Title: "Who made the " + m.moved + " on " + name + ", from its own blocks",
		Text:  b.String(),
	}, sendersRead
}

// about is a number worked out from a sample, held to two figures, since
// it is no more exact than that, and no where the blocks read hold none.
func about(x float64) string {
	if x <= 0 {
		return "no"
	}
	p := math.Pow(10, math.Floor(math.Log10(x))-1)
	return num.Words(math.Round(x/p) * p)
}

// had is how many there were of something before.
func had(x float64) string {
	if x <= 0 {
		return "none before"
	}
	return about(x) + " before"
}

// said is the words of a page: what it counts, and which way it moved.
type said struct{ thing, moved, more string }

func accountsSaid(n int) string {
	if n == 1 {
		return "One account"
	}
	return fmt.Sprintf("%d accounts", n)
}

// chainTold is the chain a finding's title names, "Weekly transactions on
// Ink up 30 % in a week" or "Daily active addresses on Ink, weekly average
// up 57 % in a week".
var chainTold = regexp.MustCompile(` on ([A-Z][A-Za-z0-9 .-]{0,39}?)(?:,| up | down | at | falls | passes | climbs )`)

// wentUp says the number of the finding went up.
func wentUp(it store.Item) bool {
	if m := changeTold.FindStringSubmatch(it.Title); m != nil {
		return m[1] == "up"
	}
	return !it.Quiet
}

// accountsOf is the two samples with one transaction of each account, the
// first read, of as many blocks of each: how many accounts a sample holds
// grows with its blocks, but not evenly, since many send more than once.
func accountsOf(before, now sampled) (was, is sampled) {
	blocks := min(before.blocks, now.blocks)
	one := func(s sampled) sampled {
		out := sampled{blocks: blocks, each: 1}
		seen := map[string]bool{}
		for i, t := range s.txs {
			if s.block[i] < blocks && !seen[t.From] {
				seen[t.From] = true
				out.txs, out.block = append(out.txs, t), append(out.block, s.block[i])
			}
		}
		return out
	}
	return one(before), one(now)
}

// changeOf is the change a finding's title tells, a share.
func changeOf(title string) (float64, bool) {
	m := changeTold.FindStringSubmatch(title)
	if m == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
	return f / 100, err == nil
}

// sendersTo is how many accounts of a sample called a contract.
func sendersTo(s sampled, address string) int {
	from := map[string]bool{}
	for _, t := range s.txs {
		if called(t) == address {
			from[t.From] = true
		}
	}
	return len(from)
}

// calledNames is what free sources call the contracts and calls told.
type calledNames struct {
	tokens, functions map[string]string
	code              map[string]sourcifyCode
}

// namesFor reads the names of the contracts the page tells: those the
// accounts called the most, and those of what, with the calls made.
func namesFor(get func(string) ([]byte, error), c chainNode, s sampled, top, what []part) calledNames {
	n := calledNames{code: map[string]sourcifyCode{}}
	var ask, functions []string
	add := func(list *[]string, s string, most int) {
		if s != "" && !slices.Contains(*list, s) && len(*list) < most {
			*list = append(*list, s)
		}
	}
	for _, a := range what {
		add(&ask, a.address, traceAsk)
	}
	for _, a := range top {
		to, by := madeBy(s, a.address)
		for _, k := range mostFirst(to)[:min(2, len(to))] {
			add(&ask, k, traceAsk)
		}
		for _, k := range mostFirst(by)[:min(2, len(by))] {
			add(&functions, k, traceAsk)
		}
	}
	code := make([]sourcifyCode, min(len(ask), traceCode))
	var wg sources.Group
	wg.Go(func() { n.tokens = tokenSymbols(get, c.coins, ask) })
	wg.Go(func() { n.functions = signatures(get, "function", functions) })
	for i := range code {
		wg.Go(func() { code[i], _ = codeOf(get, c.id, ask[i]) })
	}
	wg.Wait()
	for i, k := range code {
		if k.name() != "" {
			n.code[ask[i]] = k
		}
	}
	return n
}

// madeBy is how often an account of a sample called each contract, and
// each function.
func madeBy(s sampled, from string) (to, by map[string]int) {
	to, by = map[string]int{}, map[string]int{}
	for _, t := range s.txs {
		if t.From != from {
			continue
		}
		if t.To != nil {
			to[*t.To]++
		}
		if f := function(t); f != "" {
			by[f]++
		}
	}
	return to, by
}

// called is what a contract or account called is said as.
func (n calledNames) called(address string) string {
	if t := n.tokens[address]; t != "" {
		return "the token " + t + " (" + shortened(address) + ")"
	}
	if c, ok := n.code[address]; ok {
		s := c.name() + " (" + shortened(address) + "), the name of its verified code on Sourcify"
		if c.behind() != "" {
			s += ", a proxy for the code of " + c.behind()
		}
		return s
	}
	return shortened(address)
}

// did is what the transactions of an account did, by where they went and
// what they called.
func (n calledNames) did(s sampled, from string) string {
	to, by := madeBy(s, from)
	all := 0
	for _, k := range to {
		all += k
	}
	if all == 0 {
		return "It made new contracts."
	}
	var out string
	first := mostFirst(to)[0]
	switch {
	case len(to) >= sweepLeast && 2*to[first] < all:
		out = fmt.Sprintf("In the blocks read it called %d different addresses, %s each on average", len(to), howOften(int(math.Round(float64(all)/float64(len(to))))))
	default:
		out = fmt.Sprintf("In the blocks read %s of its transactions went to %s", percent(float64(to[first])/float64(all)), n.called(first))
	}
	var calls []string
	for _, f := range mostFirst(by) {
		if len(calls) == 2 || 10*by[f] < all {
			break
		}
		if name := n.functions[f]; name != "" {
			calls = append(calls, name)
		}
	}
	if len(calls) > 0 {
		out += ", calling " + andList(calls)
	}
	return out + "."
}

// shortened is an address as an explorer shortens it.
func shortened(address string) string { return address[:6] + "…" + address[len(address)-4:] }

// receiptsOf looks up the receipts of up to most of the transactions,
// spread over all of them, each with its transaction.
func receiptsOf(ask nodeAsk, c chainNode, txs []sent, most int) (of []sent, read []receipt) {
	var asked []sent
	var params []string
	n := min(most, len(txs))
	for i := range n {
		if t := txs[i*len(txs)/n]; topicOK.MatchString(t.Hash) {
			asked = append(asked, t)
			params = append(params, `["`+t.Hash+`"]`)
		}
	}
	asks := slices.Collect(slices.Chunk(params, receiptsAsk))
	got := make([][]json.RawMessage, len(asks))
	together(len(asks), sampleAtOnce, func(i int) { got[i] = ask("eth_getTransactionReceipt", asks[i]) })
	for i, raw := range slices.Concat(got...) {
		var r receipt
		if raw != nil && json.Unmarshal(raw, &r) == nil && r.Status != "" {
			of, read = append(of, asked[i]), append(read, r)
		}
	}
	return of, read
}

// tradeEvent is the names of the events the exchanges log at a trade.
var tradeEvent = regexp.MustCompile(`(?i)swap|exchange|trade|fill`)

// The outcomes of a transaction, in the words the page has for them, the
// first that fits.
const (
	outFailed = "failed"
	outTraded = "traded on an exchange"
	outTokens = "moved tokens with no trade"
	outEther  = "only sent the chain's own coin"
	outNone   = "went through and left no event, so they moved no token"
	outOther  = "did something else"
)

// outcomesOf is how many of the receipts had each outcome, and in how many
// of them each token moved.
func outcomesOf(of []sent, read []receipt, events map[string]string) (outs, tokens map[string]int) {
	outs, tokens = map[string]int{}, map[string]int{}
	for i, r := range read {
		trade, left := false, 0
		moved := map[string]bool{}
		for _, l := range r.Logs {
			if len(l.Topics) == 0 {
				continue
			}
			if feeOf(l.Topics) {
				continue
			}
			left++
			event := strings.ToLower(l.Topics[0])
			if a := strings.ToLower(l.Address); event == transferEvent && addressOK.MatchString(a) {
				moved[a] = true
			}
			trade = trade || tradeEvent.MatchString(events[event])
		}
		for a := range moved {
			tokens[a]++
		}
		switch value := strings.Trim(of[i].Value, "0x"); {
		case r.Status == "0x0":
			outs[outFailed]++
		case trade:
			outs[outTraded]++
		case len(moved) > 0 && (value == "" || function(of[i]) != ""):
			outs[outTokens]++
		case value != "" && function(of[i]) == "":
			outs[outEther]++
		case left == 0:
			outs[outNone]++
		default:
			outs[outOther]++
		}
	}
	return outs, tokens
}

// outcomesText says what the transactions that made the change did: how
// much of it each outcome made, worked out from the receipts of as many
// transactions of either time.
func outcomesText(ask nodeAsk, get func(string) ([]byte, error), c chainNode, before, now sampled, m said) string {
	var of [2][]sent
	var read [2][]receipt
	both := [2]sampled{before, now}
	atOnce(func() { of[0], read[0] = receiptsOf(ask, c, both[0].txs, receiptsRead) }, func() { of[1], read[1] = receiptsOf(ask, c, both[1].txs, receiptsRead) })
	if min(len(read[0]), len(read[1])) < receiptsRead/3 {
		return ""
	}
	seen := map[string]int{}
	for _, r := range slices.Concat(read[0], read[1]) {
		for _, l := range r.Logs {
			if len(l.Topics) > 0 && topicOK.MatchString(strings.ToLower(l.Topics[0])) {
				seen[strings.ToLower(l.Topics[0])]++
			}
		}
	}
	often := mostFirst(seen)
	events := signatures(get, "event", often[:min(len(often), traceAsk/2)])
	was, tokensWas := outcomesOf(of[0], read[0], events)
	is, tokensIs := outcomesOf(of[1], read[1], events)
	// A count of receipts is off by about its root.
	stands := func(outs map[string]int, i int) map[string]tally {
		each := float64(len(both[i].txs)) * both[i].each / float64(len(read[i]))
		m := map[string]tally{}
		for k, v := range outs {
			m[k] = tally{float64(v) * each, float64(v) * each * each}
		}
		return m
	}
	by := float64(len(now.txs))*now.each - float64(len(before.txs))*before.each
	did := changes(stands(was, 0), stands(is, 1), by)
	var parts []string
	none := false
	for _, o := range did {
		if o.share < outcomeTold || o.address == outOther {
			continue
		}
		none = none || o.address == outNone && o.share >= fewShare
		parts = append(parts, fmt.Sprintf("%s %s %s, %s", about(math.Abs(o.now-o.before)), m.more, o.address, had(o.before)))
	}
	if len(parts) == 0 {
		return ""
	}
	out := fmt.Sprintf("What the %s did, worked out from the receipts of %d transactions: about %s.", m.thing, len(read[0])+len(read[1]), strings.Join(parts, ". About "))
	if none {
		out += " A call that goes through and leaves nothing is what a bot often makes when it looks for a trade and finds none."
	}
	tokens, share := tokensIs, len(read[1])
	if by < 0 {
		tokens, share = tokensWas, len(read[0])
	}
	list := mostFirst(tokens)
	list = list[:min(len(list), traceTokens)]
	symbols := tokenSymbols(get, c.coins, list)
	var said []string
	for _, a := range list {
		if s := symbols[a]; s != "" && !slices.Contains(said, s) && float64(tokens[a]) >= 0.05*float64(share) {
			said = append(said, s)
		}
	}
	if len(said) > 0 {
		out += " The tokens moved the most, as DefiLlama names them: " + andList(said) + "."
	}
	return out
}

// bootloader is the account ZKsync's software takes the fee of each
// transaction to and gives back what is left of it from, each an event of
// its own as if tokens had moved.
const bootloader = "0x0000000000000000000000000000000000000000000000000000000000008001"

// feeOf says an event is that of a fee.
func feeOf(topics []string) bool {
	return len(topics) == 3 && (topics[1] == bootloader || topics[2] == bootloader)
}

// handled says of an account whether its transactions took tokens from
// many addresses to one, as emptying wallets does, or from one to many, as
// a payout does.
func handled(ask nodeAsk, c chainNode, s sampled, from string) string {
	var own []sent
	for _, t := range s.txs {
		if t.From == from {
			own = append(own, t)
		}
	}
	if len(own) < receiptsEach {
		return ""
	}
	_, read := receiptsOf(ask, c, own, receiptsEach)
	givers, takers := map[string]int{}, map[string]int{}
	with := 0
	for _, r := range read {
		var moves [][]string
		for _, l := range r.Logs {
			if len(l.Topics) == 3 && !feeOf(l.Topics) && strings.ToLower(l.Topics[0]) == transferEvent && topicOK.MatchString(strings.ToLower(l.Topics[1])) && topicOK.MatchString(strings.ToLower(l.Topics[2])) {
				moves = append(moves, l.Topics)
			}
		}
		// A trade moves tokens several times, in and out of the pools.
		if len(moves) == 1 {
			givers[strings.ToLower(moves[0][1])]++
			takers[strings.ToLower(moves[0][2])]++
			with++
		}
	}
	if 4*with < 3*receiptsEach {
		return ""
	}
	for _, way := range []struct {
		many, one map[string]int
		says      string
	}{
		{givers, takers, "In %d of them looked up, tokens went from %d different addresses, nearly all into one, %s, as when many wallets are emptied into one."},
		{takers, givers, "In %d of them looked up, tokens went to %d different addresses, nearly all out of one, %s, as in a payout to many."},
	} {
		top := mostFirst(way.one)[0]
		if 4*len(way.many) >= 3*with && 4*way.one[top] >= 3*with {
			return fmt.Sprintf(way.says, with, len(way.many), shortened("0x"+top[26:]))
		}
	}
	return ""
}
