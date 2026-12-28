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
	"sync"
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
	// pace is how many answers a second are asked of a node that refused
	// calls when it was asked for more, just under what it gave on 27
	// December 2026. Half as much is read of it, so that what became of
	// the transactions is still read before sendersWait is over. 0 is a
	// node that refused none.
	pace int
}

// chainNodes is the chains whose blocks can be read, by their key on
// growthepie, or on ETHBEAT for one growthepie does not follow. A chain
// that is no EVM chain, like Starknet, answers other calls and is not
// here, and nor is one too quiet to sample, like BOB, with a transaction in 22
// blocks, or Scroll. The addresses are fixed: an answer never says which host is asked.
var chainNodes = map[string]chainNode{
	"arbitrum":   {42161, "https://arb1.arbitrum.io/rpc", 30, "arbitrum", "https://arbiscan.io", "", 28},
	"base":       {8453, "https://mainnet.base.org", 5, "base", "https://basescan.org", "", 20},
	"celo":       {42220, "https://forno.celo.org", 10, "celo", "https://celoscan.io", "", 0},
	"ethereum":   {1, "https://ethereum-rpc.publicnode.com", 3, "ethereum", "https://etherscan.io", "https://rpc.mevblocker.io", 0},
	"fraxtal":    {252, "https://rpc.frax.com", 30, "fraxtal", "https://fraxscan.com", "", 0},
	"gnosis":     {100, "https://rpc.gnosischain.com", 10, "xdai", "https://gnosisscan.io", "", 0},
	"ink":        {57073, "https://rpc-gel.inkonchain.com", 10, "ink", "https://explorer.inkonchain.com", "", 0},
	"linea":      {59144, "https://rpc.linea.build", 30, "linea", "https://lineascan.build", "", 0},
	"mantle":     {5000, "https://rpc.mantle.xyz", 30, "mantle", "https://mantlescan.xyz", "", 35},
	"optimism":   {10, "https://mainnet.optimism.io", 10, "optimism", "https://optimistic.etherscan.io", "", 0},
	"robinhood":  {4663, "https://rpc.mainnet.chain.robinhood.com", 30, "robinhood", "https://robinhoodchain.blockscout.com", "", 24},
	"unichain":   {130, "https://mainnet.unichain.org", 10, "unichain", "https://uniscan.xyz", "", 0},
	"worldchain": {480, "https://worldchain-mainnet.g.alchemy.com/public", 10, "wc", "https://worldscan.org", "", 0},
	"zksync_era": {324, "https://mainnet.era.zksync.io", 100, "era", "https://explorer.zksync.io", "", 0},
}

// sendersKinds is the kinds of place whose number the transactions of a
// chain make: the transactions themselves, and the accounts that sent one.
var sendersKinds = map[string]bool{"txcount": true, "project-activity": true, "daa": true}

// A sample is enough at sampleEnough transactions, and stops at
// sampleCalls calls for each of the two times or when sendersWait is over.
// Under sampleLeast it says nothing, since a handful of transactions names
// anybody. An account behind a tenth of a time's transactions is then
// seen about 160 times. Each time is read with sampleAtOnce calls at once:
// with four, Arbitrum's node refused every other one.
const (
	sampleEnough = 1600
	sampleLeast  = 200
	sampleCalls  = 60
	sampleAtOnce = 2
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

// A contract, an account or an outcome is told when it moved by partTold
// of the change left between all that rose and all that fell, whichever
// way it moved, and sendersTold is how many contracts and accounts of
// either way are told one by one. The outcome is looked up of receiptsRead
// transactions of each of the two times and of receiptsEach of each
// account told, receiptsAsk or more in a call. An account calls many addresses at
// sweepLeast.
const (
	sendersTold  = 4
	partTold     = 0.1
	receiptsRead = 200
	receiptsEach = 20
	receiptsAsk  = 10
	sweepLeast   = 20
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

// nodeAsker is how the node is asked with post, where it has a pace at
// most so many answers a second, a call at a time. When it refuses one
// for its limit, no other call goes to it until the next of limitWaits
// has passed, and what it refused is asked again. One it refuses after
// the last of them is the end: it is asked nothing more, since the
// node knows the user's address, and one that asks on is what gets
// blocked. wait says when the time is over.
func nodeAsker(post func(string, []byte) ([]byte, error), node string, pace int, wait func(time.Duration) error) nodeAsk {
	return nodeAskerFor(limitWaits, post, node, pace, wait)
}

// nodeAskerFor is nodeAsker with waits in place of limitWaits, none for a node
// that has another to take its place.
func nodeAskerFor(waits []time.Duration, post func(string, []byte) ([]byte, error), node string, pace int, wait func(time.Duration) error) nodeAsk {
	// held is locked by a wait, and read locked by a call, so a call on
	// its way ends before a wait begins.
	var held sync.RWMutex
	// waited is how many of waits have passed, and done that the
	// node is asked nothing more.
	waited, done := 0, false
	one := func(method string, ask []string) (got []json.RawMessage, refused []int, since int, ok bool) {
		if pace == 0 {
			held.RLock()
			defer held.RUnlock()
			if done {
				return nil, nil, 0, false
			}
			got, refused = askChain(post, node, method, ask)
			return got, refused, waited, true
		}
		held.Lock()
		defer held.Unlock()
		if done {
			return nil, nil, 0, false
		}
		atOnce(func() { got, refused = askChain(post, node, method, ask) }, func() {
			if wait(time.Duration(len(ask))*time.Second/time.Duration(pace)) != nil {
				done = true
			}
		})
		return got, refused, waited, true
	}
	// after says whether to ask again what was refused, once the wait for
	// it is over. since is how many waits there were when it was asked:
	// one more by now is the wait of a call refused beside it.
	after := func(since int) bool {
		held.Lock()
		defer held.Unlock()
		if done || waited > since {
			return !done
		}
		if waited == len(waits) || wait(waits[waited]) != nil {
			done = true
			return false
		}
		waited++
		return true
	}
	return func(method string, params []string) []json.RawMessage {
		out := make([]json.RawMessage, len(params))
		left := make([]int, len(params))
		for i := range left {
			left[i] = i
		}
		for {
			ask := make([]string, len(left))
			for i, k := range left {
				ask[i] = params[k]
			}
			got, refused, since, ok := one(method, ask)
			if !ok {
				return out
			}
			for i, raw := range got {
				out[left[i]] = raw
			}
			again := make([]int, len(refused))
			for i, k := range refused {
				again[i] = left[k]
			}
			if left = again; len(left) == 0 || !after(since) {
				return out
			}
		}
	}
}

// limitSaid is how a node says inside its answer that its limit is spent.
// Any other error would be the same a second later.
var limitSaid = regexp.MustCompile(`(?i)limit|too many|capacity`)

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
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err != nil || json.Unmarshal(body, &a) != nil {
		return out, nil
	}
	for _, r := range a {
		switch {
		case r.ID == nil || *r.ID < 0 || *r.ID >= len(out) || out[*r.ID] != nil:
		case r.Error != nil:
			if limitSaid.MatchString(r.Error.Message) && !slices.Contains(refused, *r.ID) {
				refused = append(refused, *r.ID)
			}
		case string(r.Result) != "null":
			out[*r.ID] = r.Result
		}
	}
	return out, refused
}

// enough is how much of most is read of the chain.
func (c chainNode) enough(most int) int {
	if c.pace > 0 {
		return most / 2
	}
	return most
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
	for next, round := 0, 0; len(s.txs) < c.enough(sampleEnough) && round < sampleCalls/sampleAtOnce && int64(len(seen)) < n; round++ {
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
	// share is its part of all that rose, or of all that fell when it fell,
	// 0.4 for 40 %. It is no share of the change left between the two: on
	// Ink one contract's calls rose by 86 % of that while another's fell by
	// 68 %, in the week to 15 December 2026.
	share float64
}

func (p part) rose() bool { return p.now > p.before }

// changes is the keys of the two samples that surely rose and those that
// surely fell, the largest change first.
func changes(before, now map[string]tally) (rose, fell []part) {
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range now {
		keys[k] = true
	}
	var more, less float64
	for k := range keys {
		by := now[k].many - before[k].many
		more, less = more+max(0, by), less+max(0, -by)
	}
	for k := range keys {
		b, n := before[k], now[k]
		if !surely(b, n, partSure) {
			continue
		}
		if p := (part{address: k, before: b.many, now: n.many}); p.rose() {
			p.share = (n.many - b.many) / more
			rose = append(rose, p)
		} else {
			p.share = (b.many - n.many) / less
			fell = append(fell, p)
		}
	}
	for _, list := range [][]part{rose, fell} {
		slices.SortFunc(list, func(a, b part) int {
			return cmp.Or(cmp.Compare(b.share, a.share), strings.Compare(a.address, b.address))
		})
	}
	return rose, fell
}

// told is the parts large enough beside the change by to be told one by
// one.
func told(parts []part, by float64) []part {
	n := 0
	for n < min(sendersTold, len(parts)) && math.Abs(parts[n].now-parts[n].before) >= partTold*by {
		n++
	}
	return parts[:n]
}

// chainKey is a chain's key on growthepie from a finding's subject.
func chainKey(host, subject string) string {
	key := strings.ToLower(subject)
	if host == "ethbeat.org" {
		key = cmp.Or(ethbeatChains[key], key)
	}
	return key
}

// How senders ended, for the log: it read the page, or all of it that
// sendersWait left time for, the node did not answer, it gave too few transactions, or they did not move as the number
// did.
const (
	sendersRead      = "read"
	sendersInPart    = "read in part"
	sendersNoAnswer  = "no answer"
	sendersFewRead   = "too few read"
	sendersOtherwise = "moved otherwise"
	// sendersNobody is a fund whose size many small buyers made, see fundOf.
	sendersNobody = "nobody large"
	// sendersHour is said after either of the first two where the page is from
	// the hour the change began.
	sendersHour = ", from the hour it began"
)

// sendersSaid is what the blocks of a chain say: the page of it, and of that
// who made the change, for the drafts, see Behind.Who, or what they show where
// nobody worth naming did, see Behind.Nobody.
type sendersSaid struct {
	page        store.Linked
	who, nobody string
}

// senders says who made the change of the finding it of a chain and what
// their transactions did, read from the chain's own blocks: those from the hour
// it began, see jumpIn, or where it began in none, those of the day that made
// the change, where course found one, against the same day of the week before,
// or else those of the finding's days against as many before, as its title
// compares. fetch asks growthepie, whose answer course is read from too. how
// says how it ended, empty when the finding is of no such number or the chain
// has no node here, and there is a page only where it is sendersRead or
// sendersInPart, either with sendersHour. Every answer is untrusted, read by
// code made for it, and the page gives only numbers, addresses, and names held
// to their form.
func senders(ctx context.Context, client *http.Client, fetch func(string) ([]byte, error), host, kind, subject string, it store.Item, course Course) (says sendersSaid, how string) {
	key := chainKey(host, subject)
	c, ok := chainNodes[key]
	if !ok || !sendersKinds[kind] {
		return sendersSaid{}, ""
	}
	within, stop := context.WithTimeout(ctx, sendersWait)
	defer stop()
	get, post := askers(within, client)
	wait := func(d time.Duration) error { return sleep(within, d) }
	r := chainReader{get: get, ask: nodeAsker(post, c.node, c.pace, wait), c: c}
	r.receipts = r.ask
	if c.receipts != "" {
		r.receipts = nodeAsker(post, c.receipts, 0, wait)
	}
	_, r.newest, ok = readMined(r.ask("eth_getBlockByNumber", []string{`["latest",false]`})[0])
	if !ok {
		return sendersSaid{}, sendersNoAnswer
	}
	w := windowsOf(it, course)
	// The hours count transactions, and one account that sends many is one
	// active address.
	if kind != "daa" {
		if days, hours, err := countsOf(fetch, key); err == nil {
			w.by = movedBy(days, w)
			if cut, ok := jumpIn(hours, w, wentUp(it)); ok {
				w = cut
			}
		}
	}
	edges := []time.Time{w.now, w.now.Add(w.long), w.before, w.before.Add(w.long)}
	at := make([]int64, len(edges))
	found := make([]bool, len(edges))
	together(len(edges), len(edges), func(i int) { at[i], found[i] = blockMadeAt(r.ask, r.newest, edges[i]) })
	if slices.Contains(found, false) || at[1] <= at[0] || at[3] <= at[2] {
		return sendersSaid{}, sendersNoAnswer
	}
	copy(w.edges[:], at)
	var now, before sampled
	atOnce(func() { now = sampleOf(r.ask, c, at[0], at[1]-at[0]) }, func() { before = sampleOf(r.ask, c, at[2], at[3]-at[2]) })
	name := keyName(key, "_")
	if m := chainTold.FindStringSubmatch(it.Title); m != nil {
		name = m[1]
	}
	says, how = r.sendersPage(name, w, before, now, kind == "daa", it)
	if how == sendersRead && within.Err() != nil {
		how = sendersInPart
	}
	if w.cut && says.page.Text != "" {
		how += sendersHour
	}
	return says, how
}

// windows is the two times whose blocks are compared, each long. change is
// how far the dashboard has the second off the first, and 0 where it was
// not told.
type windows struct {
	now, before time.Time
	long        time.Duration
	change      float64
	// by is how many transactions more or fewer the later one had, by
	// growthepie, 0 for not known, and edges the first block of the later one and
	// the one after its last, and those of the other.
	by    float64
	edges [4]int64
	// cut says now is the hour the number jumped, see jumpIn.
	cut bool
}

// windowsOf is the times a finding is read at.
func windowsOf(it store.Item, course Course) windows {
	midnight := func(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }
	if course.Shape == CourseDay && !course.Day.IsZero() {
		d := midnight(course.Day)
		return windows{now: d, before: d.AddDate(0, 0, -week), long: 24 * time.Hour, change: course.change}
	}
	end := it.At
	if !course.end.IsZero() {
		end = course.end
	}
	from := midnight(end).AddDate(0, 0, 1-week)
	return windows{now: from, before: from.AddDate(0, 0, -max(week, movedDays(it))), long: week * 24 * time.Hour, change: changeOf(it.Title)}
}

// day says one day is held against another.
func (w windows) day() bool { return !w.cut && w.long == 24*time.Hour }

// said is the time that begins at from, "on 18 December 2026", "from 9
// December to 15 December 2026" or, of a number that jumped, "in the 138 hours
// from 06:00 UTC on 22 December 2026".
func (w windows) said(from time.Time) string {
	if w.cut {
		return fmt.Sprintf("in the %d hours from %s", int(w.long.Hours()), from.Format("15:04 UTC on 2 January 2006"))
	}
	if w.day() {
		return "on " + from.Format("2 January 2006")
	}
	return "from " + from.Format("2 January") + " to " + from.Add(w.long-time.Hour).Format("2 January 2006")
}

// sendersPage is what the two samples say of who made the change: the
// contracts first, since what they were called held from one sample of Ink
// to another while the accounts that stood first did not.
func (r chainReader) sendersPage(name string, w windows, before, now sampled, accountsOnly bool, it store.Item) (says sendersSaid, how string) {
	if max(len(before.txs), len(now.txs)) < sampleLeast || min(before.blocks, now.blocks) == 0 {
		return sendersSaid{}, sendersFewRead
	}
	// pairs is the samples the contracts are counted in.
	pairsBefore, pairsNow := before, now
	if accountsOnly {
		pairsBefore, pairsNow = onceEach(before, now, func(t sent) string { return t.From + called(t) })
		before, now = onceEach(before, now, sender)
	}
	total := func(s sampled) tally { return s.counted(func(sent) string { return "all" })["all"] }
	was, is := total(before).many, total(now).many
	up := wentUp(it)
	if !surely(total(before), total(now), wholeSure) || is > was != up {
		return sendersSaid{}, sendersOtherwise
	}
	// The accounts of a few blocks are those that send often, more than
	// those of a day are, so how far they moved is another number than the
	// dashboard's.
	if !accountsOnly && w.change != 0 && was > 0 && (is/was-1)/w.change < sampleShare {
		return sendersSaid{}, sendersOtherwise
	}
	by := math.Abs(is - was)
	// growthepie counted every block. A number twice the sample's or more is of
	// something else, as the transactions of a finding about addresses.
	if !accountsOnly && w.by > by/2 && w.by < 2*by {
		by = w.by
	}
	m := said{thing: "transactions", moved: "rise", more: "more", by: by}
	if accountsOnly {
		m.thing = "accounts"
	}
	if !up {
		m.moved, m.more = "fall", "fewer"
	}
	if w.cut {
		m.began = " that began on " + w.now.Format("2 January at about 15:04 UTC")
	}
	rose, fell := changes(pairsBefore.counted(called), pairsNow.counted(called))
	var callers []part
	if !accountsOnly {
		more, less := changes(before.counted(sender), now.counted(sender))
		if callers = more; !up {
			callers = less
		}
		callers = r.exactly(w, callers)
	}
	single, more, less := told(callers, by), told(rose, by), told(fell, by)
	// calls is how often each function of a contract told was called in
	// the time it was called more.
	calls := map[string]map[string]int{}
	for _, a := range slices.Concat(more, less) {
		calls[a.address] = functionsOf(pairsNow, a.address)
		if !a.rose() {
			calls[a.address] = functionsOf(pairsBefore, a.address)
		}
	}
	side := now
	if !up {
		side = before
	}
	at := more
	if !up {
		at = less
	}
	var names calledNames
	var did, few string
	var known map[string]*seen
	together(4, 4, func(i int) {
		switch i {
		case 0:
			names = namesFor(r.get, r.c, side, single, slices.Concat(more, less), calls)
		case 1:
			did = outcomesText(r.receipts, r.get, r.c, before, now, m)
		case 2:
			if !accountsOnly {
				known = r.seenOf(w, side, up, at, single)
			}
		case 3:
			few = r.fewOf(w, side, m, up, callers)
		}
	})
	if len(single) == 0 && len(more) == 0 && len(less) == 0 && did == "" {
		return sendersSaid{}, sendersOtherwise
	}

	var b strings.Builder
	if w.cut {
		fmt.Fprintf(&b, "The %s began on %s. This is about the time from then on, held against as long before it. ", m.moved, w.now.Format("2 January 2006 at about 15:04 UTC"))
	}
	if w.day() {
		fmt.Fprintf(&b, "This is about one day, %s, which made most of the %s, and not about the whole week. ", w.now.Format("2 January 2006"), m.moved)
	}
	if accountsOnly {
		fmt.Fprintf(&b, "%s accounts sent a transaction in %s blocks of %s itself %s, against %s in as many blocks %s.",
			num.Thousands(int(is)), num.Thousands(now.blocks), name, w.said(w.now), num.Thousands(int(was)), w.said(w.before))
	} else {
		fmt.Fprintf(&b, "%s had about %s transactions %s, against about %s %s, %s %s. This and all below is worked out from %s and %s of its own blocks, spread over the days.",
			name, about(is), w.said(w.now), about(was), w.said(w.before), about(math.Abs(is-was)), m.more, num.Thousands(now.blocks), num.Thousands(before.blocks))
	}
	lists := []struct {
		head, way string
		parts     []part
	}{{"Called more than before", "rose", more}, {"Called less than before", "fell", less}}
	if !up {
		slices.Reverse(lists)
	}
	for _, l := range lists {
		if len(l.parts) == 0 {
			continue
		}
		b.WriteString("\n" + l.head + ", the largest change first:")
		for i, a := range l.parts {
			s := pairsNow
			if !a.rose() {
				s = pairsBefore
			}
			// What went against the change is no part of it.
			made := percent(a.share) + " of all that " + l.way
			if a.rose() == up {
				made = m.made(a)
			}
			fmt.Fprintf(&b, " %d. %s: %s, %s", i+1, names.called(a.address), m.against(a), made)
			if !accountsOnly {
				fmt.Fprintf(&b, ", from %s in the blocks read", plural(sendersTo(s, a.address), "account"))
			}
			b.WriteString(names.calling(calls[a.address]))
			b.WriteString(".")
			if k := known[a.address]; k != nil && k.said() != "" {
				b.WriteString(" " + k.said())
			}
		}
	}
	if did != "" {
		b.WriteString("\n" + did)
	}
	// moved is how each account told moved tokens, see handled.
	moved := make([]string, len(single))
	if len(callers) > 0 {
		b.WriteString("\n" + cmp.Or(few, m.surely(callers)+"."))
		for i, a := range single {
			fmt.Fprintf(&b, " %d. %s: %s. %s", i+1, a.address, m.against(a), names.did(side, a.address))
			var seen string
			if moved[i], seen = handled(r.receipts, r.c, side, a.address); moved[i] != "" {
				b.WriteString(" " + moved[i] + seen)
			}
			if k := known[a.address]; k != nil && k.said() != "" {
				b.WriteString(" " + k.said())
			}
		}
	}
	who := whoSaid(names, side, m, at, single, moved, few, known)
	var nobody string
	if who == "" && names.whole {
		nobody = "In a sample of " + name + "'s blocks " + w.said(w.now) + ": " + nobodySaid(names, m, at, callers, single)
	}
	first := slices.Concat(more, less, single)
	if !up {
		first = slices.Concat(less, more, single)
	}
	link := r.c.explorer
	if len(first) > 0 {
		link += "/address/" + first[0].address
	}
	return sendersSaid{store.Linked{
		URL:   link,
		Title: "Who made the " + m.moved + " on " + name + ", from its own blocks",
		Text:  b.String(),
	}, who, nobody}, sendersRead
}

// whoSaid is who made the change, for the drafts, one a line, so a draft can
// be given one: the few accounts that made it together, see fewOf, the accounts
// whose doing is known, see deed, or that alone made a third of it, the
// contracts a source has a name for, and those the chain says something of, see
// byAge. It is "" where there is none. That the token of
// half a chain was called more is no news of it, so that is not told. Each says
// how much of the change it was, so whatever is left out is not hidden.
//
// The lines are short and plain, as a brief would say them, and what they were
// counted from is on the page: a draft copied "by a sample of ZKsync Era's
// blocks" whole, in the user's test of 28 December 2026. Two drafts of that
// test told an account with no word of what it did, which tells a reader
// nothing.
func whoSaid(n calledNames, s sampled, m said, contracts, accounts []part, moved []string, few string, known map[string]*seen) string {
	var out []string
	if few != "" {
		out = append(out, few)
	}
	named := false
	add := func(line, did string) { out = append(out, strings.TrimSpace(line+" "+did)) }
	of := func(a part) seen { return *cmp.Or(known[a.address], &seen{}) }
	nameless := byAge(n, m, contracts, accounts, of)
	for i, a := range accounts {
		did := cmp.Or(moved[i], n.deed(s, a.address))
		// One that made nearly all the calls of a contract told below is told
		// with it, where most of its own are those.
		if did == "" && slices.ContainsFunc(nameless, func(g []part) bool {
			return mostlyFrom(s, addressesOf(g)) == a.address && slices.Contains(addressesOf(g), mostlyOne(s, a.address))
		}) {
			continue
		}
		// Nor is one told alone that is only one of the few. The largest whose
		// doing is known is told with them: given a line of its own, a draft was
		// headed "Single account drives ZKsync Era growth", which had made 19 % of
		// it, in the user's test of 28 December 2026.
		if few != "" && (did == "" || m.share(a) < 0.5) {
			if did != "" && !named {
				named = true
				out[0] += fmt.Sprintf(" One of them, %s, sent %s. %s", a.address, m.briefly(a), did)
			}
			continue
		}
		if k := of(a); m.share(a) >= partSeen {
			did = strings.TrimSpace(seen{since: k.since}.said() + " " + cmp.Or(did, k.did))
		}
		if did == "" && m.share(a) < aloneMuch {
			continue
		}
		add(fmt.Sprintf("The account %s sent %s, %s%s.", a.address, m.briefly(a), m.made(a), m.began), did)
	}
	for _, a := range contracts {
		if n.named(a.address) && n.tokens[a.address] == "" {
			add(fmt.Sprintf("%s was called by %s, %s%s.", n.nameOf(a.address), m.briefly(a), m.made(a), m.began), of(a).said())
		}
	}
	for _, g := range nameless {
		names := addressesOf(g)
		// What came of the transactions is said where it is true of each.
		k := of(g[0])
		for _, a := range g {
			if of(a).did != k.did {
				k.did = ""
			}
		}
		to := "the address " + names[0]
		switch {
		case len(g) > 1:
			to = fmt.Sprintf("%d contracts, %s", len(g), andList(names))
		case k.code:
			to = "the contract " + names[0]
		}
		if from := mostlyFrom(s, names); from != "" {
			k.did = strings.TrimSpace("Nearly all of them came from one account, " + from + ". " + k.did)
		}
		// The date is a sentence of its own: beside the day the change began, a
		// draft told the calls as made since the contract was.
		switch {
		case len(g) > 1:
			k.did = strings.TrimSpace(k.did + " Each contract was made on " + k.since + " or later.")
		case k.since != "":
			k.did = strings.TrimSpace(k.did + " The contract was made on " + k.since + " or later.")
		}
		all := allOf(g)
		add(fmt.Sprintf("%s, %s%s, went to %s.", m.briefly(all), m.made(all), m.began, to), k.did)
	}
	return sentences(out, "\n")
}

// aloneMuch is how much of a change one account made that is worth telling
// though nothing says what it did.
const aloneMuch = 1. / 3

// deed is what an account did where a source has a name for the contract or
// the token most of its transactions went to, "" for none. A function's name is
// none: that an account "called transferFrom" tells a reader nothing.
func (n calledNames) deed(s sampled, from string) string {
	if one := mostlyOne(s, from); one != "" && n.named(one) {
		return "Most of them went to " + n.nameOf(one) + "."
	}
	return ""
}

// madeOf is how much of a change one made, share of what the number itself moved
// by, so a reader who sees both can check it, by the word moved calls it. One
// can make more than the whole, where others went the other way. It says nothing
// of the rest: told that who made it is not known, a draft said that "most of
// the rise came from unknown sources".
func madeOf(share float64, moved string) string {
	switch {
	case share > 2-nearlyAll:
		return "more than the whole " + moved
	case share >= nearlyAll:
		return "nearly all of the " + moved
	}
	return "about " + percent(share) + " of the " + moved
}

// surely is that accounts moved, and how much of the change they made.
func (m said) surely(accounts []part) string {
	return fmt.Sprintf("%s surely sent %s than before, %s", accountsSaid(len(accounts)), m.more, m.made(allOf(accounts)))
}

// made is madeOf for p. A part's own share is of all that rose, which the
// thousands of accounts a few blocks catch by chance swell: told by it, 17
// accounts of Ink made 53 % of its rise of 22 December 2026, and by the chain's
// own count of what each sent it was 88 %.
//
// One that moved by more than the number did is told beside it, since "more than
// the whole rise" after how many it sent reads as if those were more.
func (m said) made(p part) string {
	if m.share(p) > 2-nearlyAll {
		return fmt.Sprintf("a larger %s than the whole chain's of about %s", m.moved, about(m.by))
	}
	return madeOf(m.share(p), m.moved)
}

func (m said) share(p part) float64 { return math.Abs(p.now-p.before) / m.by }

// nearlyAll is how much of a change is told as nearly all of it.
const nearlyAll = 0.9

// nobodySaid is what the blocks show where nobody worth naming made the
// change, for the user to judge: how many accounts did, and what they called.
func nobodySaid(n calledNames, m said, contracts, callers, large []part) string {
	var out []string
	if len(callers) > 0 {
		line := m.surely(callers)
		if len(large) == 0 {
			line += ", and none of them a tenth of the " + m.moved
		}
		out = append(out, line+".")
	}
	for _, a := range large {
		out = append(out, fmt.Sprintf("%s made %s, and no source says what it did.", a.address, m.made(a)))
	}
	for _, a := range contracts {
		called := n.briefly(a.address)
		if !n.named(a.address) {
			called = "a contract no source has a name for, " + a.address
		}
		out = append(out, fmt.Sprintf("%s, called %s, %s.", m.against(a), called, m.made(a)))
	}
	if len(out) == 0 {
		return "No account and no contract stands out."
	}
	return sentences(out, " ")
}

// sentences joins lines of the app's own words, each with a capital and its
// addresses cut short, with between between them.
func sentences(lines []string, between string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = cutAddresses(strings.ToUpper(l[:1]) + l[1:])
	}
	return strings.Join(out, between)
}

// mostlyOne is the address more than half of an account's transactions went
// to, "" for none.
func mostlyOne(s sampled, from string) string {
	to, _ := madeBy(s, from)
	all := 0
	for _, k := range to {
		all += k
	}
	if all == 0 {
		return ""
	}
	if one := mostFirst(to)[0]; 2*to[one] > all {
		return one
	}
	return ""
}

// named says a source has a name for the contract at address, which says
// more than that it is a proxy.
func (n calledNames) named(address string) bool {
	c := n.code[address]
	return n.tokens[address] != "" || n.labels[address] != "" || c.behind() != "" || c.name() != "" && !strings.HasSuffix(c.name(), "Proxy")
}

// wholeAddress is an address in a text.
var wholeAddress = regexp.MustCompile(`0x[0-9a-fA-F]{40}`)

// cutAddresses is s with each address cut short the way explorers and
// wallets write it, 0xde36…e537, as the user asked on 27 December 2026.
func cutAddresses(s string) string {
	return wholeAddress.ReplaceAllStringFunc(s, func(a string) string { return a[:6] + "…" + a[38:] })
}

// about is a number worked out from a sample, held to two figures, since
// it is no more exact than that, so x is above 0.
func about(x float64) string {
	p := math.Pow(10, math.Floor(math.Log10(x))-1)
	return num.Words(math.Round(x/p) * p)
}

// said is the words of a page: what it counts, and which way it moved. began
// says when the change did, where that is known, and by is how much it moved.
type said struct {
	thing, moved, more, began string
	by                        float64
}

// against is how many there were in the days of the finding, and before.
// None in the blocks read is said as that and no more: an account of
// Gnosis Chain with none in 40 blocks of a week had some in 80 others.
func (m said) against(p part) string {
	was, is := "about "+about(p.before)+" before", "about "+about(p.now)+" "+m.thing
	if p.before <= 0 {
		was = "none in the earlier blocks read"
	}
	if p.now <= 0 {
		is = "no " + m.thing + " in the blocks read"
	}
	return is + ", against " + was
}

// briefly is against as a brief says it, with nothing of the time before where
// the blocks read had none then: that is no proof that there were none.
func (m said) briefly(p part) string {
	is := "about " + about(max(p.now, p.before)) + " " + m.thing
	switch {
	case p.now <= 0:
		return is + " before and none in the blocks read"
	case p.before <= 0:
		return is
	case p.rose():
		return is + ", up from about " + about(p.before)
	}
	return "about " + about(p.now) + " " + m.thing + ", down from about " + about(p.before)
}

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

// onceEach is the two samples with one transaction of each key, the first
// read, of as many blocks of each: how many accounts a sample holds grows
// with its blocks, but not evenly, since many send more than once.
func onceEach(before, now sampled, key func(sent) string) (was, is sampled) {
	blocks := min(before.blocks, now.blocks)
	one := func(s sampled) sampled {
		out := sampled{blocks: blocks, each: 1}
		seen := map[string]bool{}
		for i, t := range s.txs {
			if k := key(t); s.block[i] < blocks && !seen[k] {
				seen[k] = true
				out.txs, out.block = append(out.txs, t), append(out.block, s.block[i])
			}
		}
		return out
	}
	return one(before), one(now)
}

// changeOf is the change a finding's title tells, a share, 0 for none.
func changeOf(title string) float64 {
	m := changeTold.FindStringSubmatch(title)
	if m == nil {
		return 0
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
	if err != nil {
		return 0
	}
	if m[1] == "down" {
		f = -f
	}
	return f / 100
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

// functionsOf is how often each function of a contract was called in a
// sample, a call with none under "".
func functionsOf(s sampled, address string) map[string]int {
	by := map[string]int{}
	for _, t := range s.txs {
		if called(t) == address {
			by[function(t)]++
		}
	}
	return by
}

// growthepieLabels is what growthepie calls the 10,000 contracts called
// the most on the chains it follows, with no key, 1.9 MB: the name, the
// project and the kind of use, each only where it has one. People send the
// labels in and some are wrong, so the page says whose word it is.
const growthepieLabels = "https://api.growthepie.com/v1/labels/full.json"

// labelsOf is what growthepie's labels say of the addresses of a chain,
// each in the words of the page, for those it has a name of, and whether it
// answered. The answer is untrusted.
func labelsOf(get func(string) ([]byte, error), chain int64, addresses []string) (out map[string]string, answered bool) {
	out = map[string]string{}
	if len(addresses) == 0 {
		return out, true
	}
	body, err := get(growthepieLabels)
	if err != nil {
		return out, false
	}
	t, at, ok := readTable(body, "address", "chain_id", "name", "owner_project_clear", "usage_category")
	if !ok {
		return out, false
	}
	on := fmt.Sprintf("eip155:%d", chain)
	for _, r := range t.Data.Rows {
		word := func(i int) string { s, _ := r[at[i]].(string); return clip(s) }
		address := strings.ToLower(word(0))
		if word(1) != on || !slices.Contains(addresses, address) {
			continue
		}
		name := word(2)
		if !labelName.MatchString(name) {
			continue
		}
		if project := word(3); labelName.MatchString(project) {
			name += " of " + project
		}
		name += " (" + address + "), as growthepie labels it"
		if kind := strings.ReplaceAll(word(4), "_", " "); kind != "" {
			name += labelKind + kind
		}
		out[address] = name
	}
	return out, true
}

// labelKind stands before the kind of use a label gives, which a draft has no
// use for, see briefly.
const labelKind = ", under "

// labelName is the form of a label, with no link in it: 12 of the 5,691 names and
// projects of 27 December 2026 had another.
var labelName = regexp.MustCompile(`^[\p{L}\p{N}](?:[\p{L}\p{N}_ .,'&+()#|-]|/[A-Z]){0,59}$`)

// calledNames is what free sources call the contracts and calls told.
type calledNames struct {
	tokens, functions, labels map[string]string
	code                      map[string]sourcifyCode
	// whole says every source answered for every contract asked about, so one
	// without a name here has none there.
	whole bool
}

// namesFor reads the names of the contracts the page tells: those the
// accounts called the most, and those of what, with the calls made, which
// calls has of each of what.
func namesFor(get func(string) ([]byte, error), c chainNode, s sampled, top, what []part, calls map[string]map[string]int) calledNames {
	n := calledNames{code: map[string]sourcifyCode{}}
	var ask, functions []string
	add := func(list *[]string, s string, most int) {
		if s != "" && !slices.Contains(*list, s) && len(*list) < most {
			*list = append(*list, s)
		}
	}
	for _, a := range what {
		add(&ask, a.address, traceAsk)
		by := calls[a.address]
		for _, k := range mostFirst(by)[:min(2, len(by))] {
			add(&functions, k, traceAsk)
		}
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
	// Those of what are asked first, and they are no more than traceCode.
	answered := make([]bool, len(code)+2)
	var wg sources.Group
	wg.Go(func() { n.tokens, answered[len(code)] = tokenSymbols(get, c.coins, ask) })
	wg.Go(func() { n.labels, answered[len(code)+1] = labelsOf(get, c.id, ask) })
	wg.Go(func() { n.functions = signatures(get, "function", functions) })
	for i := range code {
		wg.Go(func() {
			var missing bool
			code[i], missing = codeOf(get, c.id, ask[i])
			answered[i] = missing || code[i].name() != ""
		})
	}
	wg.Wait()
	n.whole = !slices.Contains(answered, false)
	for i, k := range code {
		if k.name() != "" {
			n.code[ask[i]] = k
		}
	}
	return n
}

// madeBy is how often an account of a sample called each contract, and
// each function, a transaction that calls none under "".
func madeBy(s sampled, from string) (to, by map[string]int) {
	to, by = map[string]int{}, map[string]int{}
	for _, t := range s.txs {
		if t.From != from {
			continue
		}
		if t.To != nil {
			to[*t.To]++
		}
		by[function(t)]++
	}
	return to, by
}

// called is what a contract or account called is said as.
func (n calledNames) called(address string) string {
	if t := n.tokens[address]; t != "" {
		return "the token " + t + " (" + address + ")"
	}
	if l := n.labels[address]; l != "" {
		return l
	}
	if c, ok := n.code[address]; ok {
		s := c.name() + " (" + address + "), the name of its verified code on Sourcify"
		if c.behind() != "" {
			s += ", a proxy for the code of " + c.behind()
		}
		return s
	}
	return address
}

// briefly is called without the kind of use a label has.
func (n calledNames) briefly(address string) string {
	s, _, _ := strings.Cut(n.called(address), labelKind)
	return s
}

// nameOf is briefly without who gave the name, for a line a draft is written
// from, which is told once of all of them that somebody did, see whoText in
// internal/stories. A proxy is told by the code behind it.
func (n calledNames) nameOf(address string) string {
	c := n.code[address]
	if n.tokens[address] == "" && n.labels[address] == "" && c.behind() != "" {
		return c.behind() + " (" + address + ")"
	}
	name, _, found := strings.Cut(n.briefly(address), "), ")
	if found {
		name += ")"
	}
	return name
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
	return out + n.calling(by) + "."
}

// calling says which functions were called, up to two that a tenth of the
// transactions called, or that most called none. It is "" where no list
// has their names.
func (n calledNames) calling(by map[string]int) string {
	all := 0
	for _, k := range by {
		all += k
	}
	if 2*by[""] > all {
		return ", most of them with no function called"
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
	if len(calls) == 0 {
		return ""
	}
	return ", calling " + andList(calls)
}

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
	asks := slices.Collect(slices.Chunk(params, max(receiptsAsk, c.batch)))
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

// tradeEvent is the names of the events exchanges log at a trade, whole,
// since a name with one of these words in it is often no trade, like
// SwapFeeUpdated, ExchangeRateUpdated or FilledRelay.
var tradeEvent = regexp.MustCompile(`^(?i:(log_?)?swap(ped|executed)?|token(s_?swapped|swap|exchange|exchangeunderlying)|exchanged?|(log)?trade|(rfq|limit)?orderfilled|ordersmatched)$`)

// The outcomes of a transaction, in the words the page has for them, the
// first that fits.
const (
	outFailed = "failed"
	outTraded = "traded on an exchange"
	outTokens = "moved tokens and logged no trade by a name known"
	outEther  = "only sent the chain's own coin"
	outNone   = "went through and left no event, so no standard token moved"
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
		case len(moved) > 0 && len(events) > 0 && (value == "" || function(of[i]) != ""):
			outs[outTokens]++
		case value != "" && function(of[i]) == "":
			outs[outEther]++
		case left == 0 && value == "":
			outs[outNone]++
		default:
			outs[outOther]++
		}
	}
	return outs, tokens
}

// eventsOf is the names of the events the receipts read log the most.
func eventsOf(get func(string) ([]byte, error), read []receipt) map[string]string {
	seen := map[string]int{}
	for _, r := range read {
		for _, l := range r.Logs {
			if len(l.Topics) > 0 && topicOK.MatchString(strings.ToLower(l.Topics[0])) {
				seen[strings.ToLower(l.Topics[0])]++
			}
		}
	}
	often := mostFirst(seen)
	return signatures(get, "event", often[:min(len(often), traceAsk/2)])
}

// outcomesText says what the transactions that made the change did: how
// much of it each outcome made, worked out from the receipts of as many
// transactions of either time.
func outcomesText(ask nodeAsk, get func(string) ([]byte, error), c chainNode, before, now sampled, m said) string {
	var of [2][]sent
	var read [2][]receipt
	both := [2]sampled{before, now}
	atOnce(func() { of[0], read[0] = receiptsOf(ask, c, both[0].txs, c.enough(receiptsRead)) }, func() { of[1], read[1] = receiptsOf(ask, c, both[1].txs, c.enough(receiptsRead)) })
	if min(len(read[0]), len(read[1])) < c.enough(receiptsRead)/3 {
		return ""
	}
	events := eventsOf(get, slices.Concat(read[0], read[1]))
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
	b, n := stands(was, 0), stands(is, 1)
	by := math.Abs(float64(len(now.txs))*now.each - float64(len(before.txs))*before.each)
	rose, fell := changes(b, n)
	var parts []string
	for _, o := range slices.Concat(rose, fell) {
		if d := math.Abs(o.now - o.before); d >= partTold*by && o.address != outOther {
			more := "more"
			if !o.rose() {
				more = "fewer"
			}
			had := "none of the earlier ones read"
			if o.before > 0 {
				had = "about " + about(o.before) + " before"
			}
			parts = append(parts, fmt.Sprintf("%s %s %s, against %s", about(d), more, o.address, had))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	out := fmt.Sprintf("What the %s did, by the receipts of %d transactions: about %s.", m.thing, len(read[0])+len(read[1]), strings.Join(parts, ". About "))
	tokens, share := tokensIs, len(read[1])
	if m.more == "fewer" {
		tokens, share = tokensWas, len(read[0])
	}
	list := mostFirst(tokens)
	list = list[:min(len(list), traceTokens)]
	symbols, _ := tokenSymbols(get, c.coins, list)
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
// many addresses to one, or from one to many, and seen, for the page, by how
// many of them. It never says why: many
// wallets emptied into one and an exchange that gathers what was paid in
// look the same.
func handled(ask nodeAsk, c chainNode, s sampled, from string) (says, seen string) {
	var own []sent
	for _, t := range s.txs {
		if t.From == from {
			own = append(own, t)
		}
	}
	if len(own) < receiptsEach {
		return "", ""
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
		return "", ""
	}
	for _, way := range []struct {
		many, one  map[string]int
		says, seen string
	}{
		{givers, takers, "It gathered tokens from many addresses into one, %s.", " %d transfers looked up came from %d different addresses, nearly all into that one."},
		{takers, givers, "It handed out tokens to many addresses from one, %s.", " %d transfers looked up went to %d different addresses, nearly all out of that one."},
	} {
		top := mostFirst(way.one)[0]
		if 4*len(way.many) >= 3*with && 4*way.one[top] >= 3*with {
			return fmt.Sprintf(way.says, "0x"+top[26:]), fmt.Sprintf(way.seen, with, len(way.many))
		}
	}
	return "", ""
}
