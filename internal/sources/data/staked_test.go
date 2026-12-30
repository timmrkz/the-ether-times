package data

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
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

// stakedRecord is testdata/chainlink-staked.json, read from Ethereum on 23
// December 2026 at block 26,695,419: the 500 newest prices each feed gave,
// their round, price in wei and time, and what the tokens' contracts said
// stood behind one, every 108,000 blocks back over 600 days.
type stakedRecord struct {
	Rounds map[string][][3]any `json:"rounds"`
	Blocks []struct {
		Number int64             `json:"number"`
		Time   int64             `json:"time"`
		Behind map[string]string `json:"behind"`
	} `json:"blocks"`
}

// abi is n as a word of an answer, written here by hand rather than by the
// reader's own code.
func abi(n string) string {
	x, ok := new(big.Int).SetString(n, 10)
	if !ok {
		panic(n)
	}
	h := x.Text(16)
	return strings.Repeat("0", 64-len(h)) + h
}

// node answers as Ethereum's nodes do, from the record, as they were at
// now: a round given since is not there. silent are contracts whose reads
// fail, dated the time the newest price of a feed says once, clock the time
// the newest block says, when not now, and fresh the sources.Request.Fresh
// of a reading. asks counts the reads of each call it was asked.
type node struct {
	t      testing.TB
	rec    stakedRecord
	now    time.Time
	silent map[string]bool
	dated  map[string]time.Time
	clock  time.Time
	fresh  time.Time
	asks   [][]int
}

func newNode(t testing.TB, now time.Time) *node {
	t.Helper()
	b, err := testdata.ReadFile("testdata/chainlink-staked.json")
	if err != nil {
		t.Fatal(err)
	}
	n := &node{t: t, now: now, silent: map[string]bool{}}
	if err := json.Unmarshal(b, &n.rec); err != nil {
		t.Fatal(err)
	}
	return n
}

// answer is the node's answer to body, a POST of the reader's.
func (n *node) answer(body string) string {
	var calls []struct {
		ID     int               `json:"id"`
		Params []json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal([]byte(body), &calls); err != nil || len(calls) == 0 || len(calls) > 3 {
		n.t.Errorf("asked %.200q, %v, want one to three calls", body, err)
		return ""
	}
	var out []string
	var reads []int
	for _, c := range calls {
		var to struct{ To, Data string }
		var block string
		if json.Unmarshal(c.Params[0], &to) != nil || json.Unmarshal(c.Params[1], &block) != nil || to.To != "0xcA11bde05977b3631167028862bE2a173976CA11" {
			n.t.Errorf("asked %.200q", body)
			return ""
		}
		answers := n.reads(strings.TrimPrefix(to.Data, "0x82ad56cb"), block)
		reads = append(reads, len(answers))
		// A list of whether each went through, and its answer.
		at, offsets, rest := 32*len(answers), "", ""
		for _, a := range answers {
			ok := "1"
			if a == "" {
				ok = "0"
			}
			one := abi(ok) + abi("64") + abi(strconv.Itoa(len(a)/2)) + a
			offsets += abi(strconv.Itoa(at))
			rest += one
			at += len(one) / 2
		}
		out = append(out, `{"jsonrpc":"2.0","id":`+strconv.Itoa(c.ID)+`,"result":"0x`+abi("32")+abi(strconv.Itoa(len(answers)))+offsets+rest+`"}`)
	}
	n.asks = append(n.asks, reads)
	// A node may answer a batch in any order.
	slices.Reverse(out)
	return "[" + strings.Join(out, ",") + "]"
}

// reads is the answer to each read of data at block, "" for one that
// failed.
func (n *node) reads(data, block string) []string {
	num := func(at int) int {
		x, err := strconv.ParseInt(data[2*at:2*at+64], 16, 64)
		if err != nil {
			n.t.Fatalf("a call holds %q for a number", data[2*at:2*at+64])
		}
		return int(x)
	}
	var out []string
	for i := range num(32) {
		one := 64 + num(64+32*i)
		to := strings.ToLower("0x" + data[2*one+24:2*one+64])
		if num(one+32) != 1 {
			n.t.Error("a read that fails would fail the whole call")
		}
		what := one + num(one+64)
		out = append(out, n.read(to, data[2*what+64:2*what+64+2*num(what)], block))
	}
	return out
}

func (n *node) read(to, ask, block string) string {
	if n.silent[to] {
		return ""
	}
	at := n.now.Unix()
	if block != "latest" {
		number, err := strconv.ParseInt(strings.TrimPrefix(block, "0x"), 16, 64)
		if err != nil {
			n.t.Errorf("asked for block %q", block)
		}
		at = time.Date(2026, 12, 23, 20, 18, 35, 0, time.UTC).Unix() - 12*(26_695_419-number)
	}
	if ask == "0f28c97d" {
		if block == "latest" && !n.clock.IsZero() {
			at = n.clock.Unix()
		}
		return abi(strconv.FormatInt(at, 10))
	}
	for token, answer := range map[string]string{"0xcd5fe23c85820f7b72d0926fc9b05b43e359b7ee": "679aefce", "0xae78736cd615f374d3085123a210448e74fc6393": "e6aa216c"} {
		if to != token || ask != answer {
			continue
		}
		// Between two blocks of the record, 15 days apart, on the line
		// between them.
		for i, b := range n.rec.Blocks {
			if b.Time > at {
				continue
			}
			wei := weiOf(b.Behind, token)
			if i > 0 {
				next := n.rec.Blocks[i-1]
				wei += (weiOf(next.Behind, token) - wei) * float64(at-b.Time) / float64(next.Time-b.Time)
			}
			return abi(strconv.FormatInt(int64(wei), 10))
		}
		n.t.Errorf("asked what stood behind %s at %s", token, time.Unix(at, 0).UTC())
		return ""
	}
	for feed, rounds := range n.rec.Rounds {
		if strings.ToLower(feed) != to {
			continue
		}
		for _, r := range slices.Backward(rounds) {
			given := strconv.FormatInt(int64(r[2].(float64)), 10)
			if int64(r[2].(float64)) > n.now.Unix() || ask != "feaf968c" && ask != "9a6fc8f5"+abi(r[0].(string)) {
				continue
			}
			if at, ok := n.dated[to]; ok && ask != "feaf968c" {
				given = strconv.FormatInt(at.Unix(), 10)
				delete(n.dated, to)
			}
			return abi(r[0].(string)) + abi(r[1].(string)) + abi(given) + abi(given) + abi(r[0].(string))
		}
		return ""
	}
	n.t.Errorf("asked %s for %s", to, ask)
	return ""
}

// weiOf is what stood behind one token, by its address in small letters.
func weiOf(behind map[string]string, token string) float64 {
	for k, v := range behind {
		if strings.ToLower(k) == token {
			x, _ := strconv.ParseFloat(v, 64)
			return x
		}
	}
	return 0
}

// instead has the server of apis answer as n, but for the nodes that are
// down, and any other address as it does.
func (n *node) instead(down ...string) func(address string) (int, string, bool) {
	return func(address string) (int, string, bool) {
		host, body, _ := strings.Cut(address, " ")
		if !slices.Contains([]string{"https://eth.drpc.org/", "https://ethereum-rpc.publicnode.com/", "https://rpc.mevblocker.io/"}, host) {
			return 0, "", false
		}
		if slices.Contains(down, host) {
			return http.StatusServiceUnavailable, "", true
		}
		return 0, n.answer(body), true
	}
}

// readStakes reads Chainlink's prices of staked ETH at now from n, for a
// brief whose window began a day before.
func readStakes(t *testing.T, n *node, m *store.Map, seen map[string]bool, down ...string) (sources.Result, error) {
	t.Helper()
	a := serve(t)
	a.instead = n.instead(down...)
	r := a.reader(1)
	r.Now = func() time.Time { return n.now }
	return r.Read(context.Background(), sources.Request{
		Source: store.Source{Kind: store.KindData, Address: "https://data.chain.link"},
		Since:  n.now.AddDate(0, 0, -1), Fresh: n.fresh, Map: m, Briefs: 3,
		Seen: func(id string) bool { return seen[id] },
	})
}

func titles(items []store.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	slices.Sort(out)
	return out
}

// On 4 December 2026 ETH fell 6 % in an hour and stETH and weETH traded
// further under the ETH behind them than on any day of the year before,
// and rETH did the day after. Each is told once, however often it is
// read, and from the second reading on only the newest prices are asked.
func TestStakedETHOffItsPegIsTold(t *testing.T) {
	t.Parallel()
	n := newNode(t, december(5).Add(11*time.Hour))
	res, err := readStakes(t, n, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"stETH 1.4 % under the ETH behind it", "weETH 1.7 % under the ETH behind it"}
	if got := titles(res.Items); !slices.Equal(got, want) {
		t.Fatalf("told %q, want %q", got, want)
	}
	for _, it := range res.Items {
		keptApart(t, it.Text, it.Numbers)
	}
	if want := [][]int{{6, 3, 3}, {500, 500, 500}}; !slices.EqualFunc(n.asks, want, slices.Equal) {
		t.Errorf("asked %v reads, want %v", n.asks, want)
	}
	i := slices.IndexFunc(res.Items, func(it store.Item) bool { return strings.HasPrefix(it.Title, "weETH") })
	it := res.Items[i]
	if want := "One ETH staked as weETH traded at 0.983 ETH on 4 December 2026, 1.7 % under the ETH it stands for, by Chainlink's price of it. A close this far under came on no day of the 365 days before."; it.Text != want {
		t.Errorf("said %q, want %q", it.Text, want)
	}
	if it.URL != "https://data.chain.link/feeds/ethereum/mainnet/weeth-eth" || it.Place != "staked/weeth-eth" || it.Section != "defi" || it.Kind != "finding" || !day(it.At).Equal(december(4)) || it.At.Equal(december(4)) {
		t.Errorf("finding %+v", it)
	}
	if it.Series == nil || it.Series.Unit != PegETH || !it.Series.Day(len(it.Series.Values)-1).Equal(december(3)) {
		t.Errorf("series %+v, want its days up to 3 December", it.Series)
	}

	seen := map[string]bool{}
	for _, it := range res.Items {
		seen[it.ID] = true
	}
	n.asks = nil
	again, err := readStakes(t, n, res.Map, seen)
	if err != nil || len(again.Items) != 0 {
		t.Errorf("told %q again, %v", titles(again.Items), err)
	}
	if want := [][]int{{6, 3, 3}, {64, 64, 64}}; !slices.EqualFunc(n.asks, want, slices.Equal) {
		t.Errorf("asked %v reads, want %v", n.asks, want)
	}

	n.now = december(6).Add(11 * time.Hour)
	next, err := readStakes(t, n, again.Map, seen)
	if want := []string{"rETH 6.6 % under the ETH behind it"}; err != nil || !slices.Equal(titles(next.Items), want) {
		t.Errorf("the day after told %q, %v, want %q", titles(next.Items), err, want)
	}
	// What is kept a little at a time is what is read whole.
	whole, err := readStakes(t, n, nil, seen)
	if err != nil {
		t.Fatal(err)
	}
	for key, s := range whole.Map.Series {
		kept := next.Map.Series[key]
		if len(s.Values) < 365 || len(kept.Values) < len(s.Values) {
			t.Fatalf("%s: kept %d days, read whole %d", key, len(kept.Values), len(s.Values))
		}
		if !slices.EqualFunc(kept.Values[len(kept.Values)-365:], s.Values[len(s.Values)-365:], func(a, b float64) bool { return a-b < 5e-4 && b-a < 5e-4 }) {
			t.Errorf("%s: kept other days than read whole", key)
		}
	}
}

// A token that is worth more ETH each day is not over its peg, and one
// that trades a little apart, as each does on most days, is no news.
func TestStakedETHAtItsPegIsNoNews(t *testing.T) {
	t.Parallel()
	for _, now := range []time.Time{december(3), december(23).Add(18 * time.Hour)} {
		res, err := readStakes(t, newNode(t, now), nil, nil)
		if err != nil || len(res.Items) != 0 {
			t.Errorf("%s: told %q, %v", now.Format(time.DateOnly), titles(res.Items), err)
		}
		for key, s := range res.Map.Series {
			if last := s.Values[len(s.Values)-1]; last < 0.95 || last > 1.002 {
				t.Errorf("%s: %s stands at %v of the ETH behind it", now.Format(time.DateOnly), key, last)
			}
		}
	}
}

// After weeks without a Collect the newest prices do not reach back to
// the days kept, and the feed is read whole again.
func TestStakedETHIsReadWholeAfterAGap(t *testing.T) {
	t.Parallel()
	n := newNode(t, december(5).Add(11*time.Hour).AddDate(0, 0, -120))
	res, err := readStakes(t, n, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.now, n.asks = december(5).Add(11*time.Hour), nil
	res, err = readStakes(t, n, res.Map, nil)
	if err != nil || len(res.Items) != 2 {
		t.Errorf("told %q, %v, want stETH and weETH", titles(res.Items), err)
	}
	if want := [][]int{{6, 3, 3}, {64, 64, 64}, {500, 500, 500}}; !slices.EqualFunc(n.asks, want, slices.Equal) {
		t.Errorf("asked %v reads, want %v", n.asks, want)
	}
}

// One node that does not answer leaves the other. One token that cannot
// be read fails alone, and with no node the source fails and keeps what
// it had.
func TestStakedETHIsReadWithWhatAnswers(t *testing.T) {
	t.Parallel()
	n := newNode(t, december(5).Add(11*time.Hour))
	first := "https://eth.drpc.org/"
	res, err := readStakes(t, n, nil, nil, first)
	if err != nil || len(res.Items) != 2 {
		t.Errorf("with one node told %q, %v", titles(res.Items), err)
	}
	for _, silent := range []string{"0xcd5fe23c85820f7b72d0926fc9b05b43e359b7ee", "0x5c9c449bbc9a6075a2c061df312a35fd1e05ff22"} {
		n.silent = map[string]bool{silent: true}
		one, err := readStakes(t, n, nil, nil)
		if want := []string{"stETH 1.4 % under the ETH behind it"}; err != nil || !slices.Equal(titles(one.Items), want) {
			t.Errorf("without %s told %q, %v, want %q", silent, titles(one.Items), err, want)
		}
		for _, p := range one.Map.Places {
			if failed := p.Failed != ""; failed != (p.Name == "weETH") {
				t.Errorf("without %s, %s failed: %q", silent, p.Name, p.Failed)
			}
		}
	}
	n.silent = nil
	none, err := readStakes(t, n, res.Map, nil, first, "https://rpc.mevblocker.io/")
	if err == nil || none.Map == nil || len(none.Map.Series["staked/steth-eth"].Values) < 365 {
		t.Errorf("with no node: %v, the map %+v", err, none.Map)
	}
}

// The newest prices are asked of a third node too, which has no old blocks and
// is never asked for one. On 27 December 2026 the first two gave the ETH
// behind the tokens and nothing one ask later, and Sources said why three
// times over.
func TestStakedETHIsReadFromANodeWithoutOldBlocks(t *testing.T) {
	t.Parallel()
	n := newNode(t, december(5).Add(11*time.Hour))
	const newest = "https://ethereum-rpc.publicnode.com/"
	read := func(down ...string) (sources.Result, error) {
		a := serve(t)
		all, asks := n.instead(), 0
		a.instead = func(address string) (int, string, bool) {
			host, body, node := strings.Cut(address, " ")
			if !node {
				return all(address)
			}
			if asks++; asks > 1 && slices.Contains(down, host) {
				return http.StatusTooManyRequests, "", true
			}
			if old := strings.Contains(body, `"0x1`) && host == newest; old {
				t.Errorf("%s is asked for an old block", host)
			}
			return all(address)
		}
		r := a.reader(1)
		r.Now = func() time.Time { return n.now }
		return r.Read(context.Background(), sources.Request{Source: store.Source{Kind: store.KindData, Address: "https://data.chain.link"}, Since: n.now.AddDate(0, 0, -1), Briefs: 3})
	}
	first, second := "https://eth.drpc.org/", "https://rpc.mevblocker.io/"
	if res, err := read(first, second); err != nil || len(res.Items) != 2 {
		t.Errorf("with the third node alone told %q, %v", titles(res.Items), err)
	}
	_, err := read(first, newest, second)
	if err == nil || strings.Count(err.Error(), "eth.drpc.org") != 1 || !errors.Is(err, sources.ErrLimited) {
		t.Errorf("with no node it says %q", err)
	}
}

// One price dated in the future would put every day kept after today, and
// the token would never be told again. It fails for that reading, keeps
// what it had, and is told once the nodes answer right. So is every token
// when a block says it was made in the future.
func TestStakedETHDatedInTheFutureIsNotKept(t *testing.T) {
	t.Parallel()
	steth := "0x86392dc19c0b719886221c78ab11eb8cf5c52812"
	n := newNode(t, december(3).Add(11*time.Hour))
	first, err := readStakes(t, n, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.now = december(5).Add(11 * time.Hour)
	late := n.now.AddDate(14, 0, 0)
	for _, c := range []struct {
		what          string
		dated         map[string]time.Time
		clock         time.Time
		told          []string
		failed, fails bool
	}{
		{"a price dated in 2040", map[string]time.Time{steth: late}, time.Time{}, []string{"weETH 1.7 % under the ETH behind it"}, true, false},
		{"a block dated in 2040", nil, late, nil, false, true},
		{"right answers after them", nil, time.Time{}, []string{"stETH 1.4 % under the ETH behind it", "weETH 1.7 % under the ETH behind it"}, false, false},
	} {
		n.dated, n.clock = c.dated, c.clock
		res, err := readStakes(t, n, first.Map, nil)
		if (err != nil) != c.fails || !slices.Equal(titles(res.Items), c.told) {
			t.Errorf("%s: told %q, %v, want %q", c.what, titles(res.Items), err, c.told)
		}
		for _, p := range res.Map.Places {
			if failed := p.Failed != ""; !c.fails && failed != (c.failed && p.Name == "stETH") {
				t.Errorf("%s: %s failed: %q", c.what, p.Name, p.Failed)
			}
		}
		for key, s := range res.Map.Series {
			if last := s.Day(len(s.Values) - 1); last.After(n.now) {
				t.Errorf("%s: %s is kept up to %s", c.what, key, last)
			}
		}
		first = res
	}
}

// A break from before what is still news for the brief is not told, also
// when it was earlier on the same day: stETH and weETH broke at 23:12 and
// 23:17 UTC.
func TestAStakedETHBreakTooOldForTheBriefIsNotTold(t *testing.T) {
	t.Parallel()
	n := newNode(t, december(5).Add(11*time.Hour))
	n.fresh = december(4).Add(23*time.Hour + 30*time.Minute)
	if res, err := readStakes(t, n, nil, nil); err != nil || len(res.Items) != 0 {
		t.Errorf("told %q, %v", titles(res.Items), err)
	}
}

// A day read again, once part of it is out of the newest prices, keeps
// the farthest its token stood.
func TestADayReadAgainKeepsTheFarthest(t *testing.T) {
	t.Parallel()
	kept := store.Series{Unit: PegETH, First: december(3), Values: []float64{0.98, 0.999}}
	got := withDays(kept, map[time.Time]point{december(3): {At: december(3), Value: 0.99}, december(4): {At: december(4), Value: 0.97}})
	if want := []float64{0.98, 0.97}; !slices.Equal(got.Values, want) || !got.First.Equal(december(3)) {
		t.Errorf("kept %v from %s, want %v", got.Values, got.First, want)
	}
}

// FuzzNode reads a node's answer, which is outside bytes: it is refused or
// read, never past its end.
func FuzzNode(f *testing.F) {
	raw, err := testdata.ReadFile("testdata/node-rounds.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(raw)
	f.Add([]byte(`[{"id":0,"result":"0x` + abi("32") + abi("1") + abi("32") + abi("1") + abi("64") + abi("4294967295") + `"}]`))
	f.Add([]byte(`[{"id":0,"result":"0x` + abi("32") + abi("4294967295") + `"}]`))
	f.Add([]byte(`[{"id":0,"error":{"code":31,"message":"Batch of more than 3 requests are not allowed"}}]`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		got, err := readNode(doc, 1)
		if err != nil {
			return
		}
		if len(got) != 1 || len(got[0]) == 0 {
			t.Fatalf("read %v of %q", got, doc)
		}
		points, err := roundPoints(got[0])
		if err == nil && len(points) == 0 {
			t.Fatalf("read no price of %q", doc)
		}
		for _, r := range got[0] {
			_ = rounds("0x86392dC19c0b719886221c78AB11eb8Cf5c52812", r, 3)
		}
	})
}

// The recorded answer of a node, the 12 newest prices of stETH, is read as
// the feed gave them.
func TestANodesAnswerIsRead(t *testing.T) {
	t.Parallel()
	points, err := staked.kinds["staked"].parse(fixture(t, "https://eth.drpc.org"))
	if err != nil || len(points) != 12 {
		t.Fatalf("read %v, %v", points, err)
	}
	if p := points[0]; p.Value != 0.9990896624203439 || !p.At.Equal(time.Date(2026, 12, 23, 16, 16, 35, 0, time.UTC)) {
		t.Errorf("the newest is %+v", p)
	}
	free, err := hex.DecodeString(abi("1") + abi("0") + abi("1787000000") + abi("1787000000") + abi("1"))
	if err != nil {
		t.Fatal(err)
	}
	if points, err := roundPoints([][]byte{free}); err == nil {
		t.Errorf("a price of nothing is read as %v", points)
	}
	if got := blockBefore(time.Date(2026, 12, 23, 20, 19, 35, 0, time.UTC)); got != "0x1975700" {
		t.Errorf("a minute after block 0x19756fb is block %s, want 0x1975700", got)
	}
}
