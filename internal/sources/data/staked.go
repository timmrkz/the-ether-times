package data

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A token that stands for staked ETH is worth the ETH behind it, and one
// that trades away from that further than its own history makes usual is
// news, as Tim asked on 18 December 2026, issue #239. No exchange the app
// reads trades one against ETH, so its price is Chainlink's, whose feed
// on Ethereum says it at least once a day and whenever it moved by the
// feed's threshold, 0.5 % for stETH, and keeps every price it gave. How
// much ETH stands behind a token, one for a stETH and more each day for
// the others, is what the token's own contract says. Both are read from
// Ethereum itself, see node.go and the decision record
// 2026-12-18-prices-read-from-exchanges.md, Later: staked ETH off its
// peg.

// A stake is a token that stands for staked ETH: the contract of its
// Chainlink price in ETH, and the token's contract with what it is asked
// for the ETH behind one, none for a token held at one.
type stake struct {
	feed string
	rate contractRead
}

// stakes are the tokens read, by the subject of their place, the name of
// their feed's page: those with pegSupply or more behind them that
// Chainlink prices against ETH, on 23 December 2026 stETH with $14.6
// billion, weETH with $3 billion and rETH with $0.7 billion. Binance's
// WBETH, with $5.6 billion, has no such feed.
var stakes = map[string]stake{
	"steth-eth": {feed: "0x86392dC19c0b719886221c78AB11eb8Cf5c52812"},
	"weeth-eth": {feed: "0x5c9C449BbC9a6075A2c061dF312a35fd1E05fF22",
		rate: contractRead{"0xCd5fE23C85820F7B72D0926FC9b05b43E359b7ee", "679aefce"}}, // getRate
	"reth-eth": {feed: "0x536218f9E9Eb48863970252233c8F271f554C2d0",
		rate: contractRead{"0xae78736Cd615f374D3085123A210448E74Fc6393", "e6aa216c"}}, // getExchangeRate
}

// What a feed is asked: its newest price, and one by its number, a
// round.
const (
	latestRound = "feaf968c"
	oneRound    = "9a6fc8f5"
)

// How far back a feed is read: rateDays of prices, kept on the map from
// then on, which roundsMost rounds held at every feed on 23 December
// 2026, and after that the newest roundsNew, more than two months of
// quiet days, or a break, of which 10 October 2025 had 27 at stETH. What
// stood behind a token between two times it was asked is taken from the
// line between them: read so over the year to 23 December 2026 it was
// within 0.05 % of what the contracts said.
const (
	rateDays   = 380
	roundsMost = 500
	roundsNew  = 64
)

// staked is Chainlink's prices of the tokens that stand for staked ETH,
// every one at every collection.
var staked = site{
	Address: "https://data.chain.link",
	Name:    "Chainlink",
	Section: "defi",
	kinds: map[string]kind{
		"staked": {
			address: fixedAddress(receiptNodes[0]),
			page:    func(feed string) string { return "https://data.chain.link/feeds/ethereum/mainnet/" + feed },
			name:    func(name string) string { return stakedAs + name },
			unit:    PegETH,
			parse: func(doc []byte) ([]point, error) {
				got, err := readNode(doc, 1)
				if err != nil {
					return nil, err
				}
				return roundPoints(got[0])
			},
		},
	},
	fixed: []store.Place{
		{Kind: "staked", Subject: "steth-eth", Name: "stETH"},
		{Kind: "staked", Subject: "weeth-eth", Name: "weETH"},
		{Kind: "staked", Subject: "reth-eth", Name: "rETH"},
	},
	stakes: stakes,
}

// stakedAs stands before a token's name in the name of its series, whose
// numbers are what one ETH staked trades at and not one token.
const stakedAs = "ETH staked as "

// roundPoints is the prices a feed gave, of the answers of its rounds,
// each its number, the price, and when it began and ended. A round the
// feed does not have is left out.
func roundPoints(rounds [][]byte) ([]point, error) {
	var out []point
	for _, r := range rounds {
		if r == nil {
			continue
		}
		price, err := ether(r, 1)
		if err != nil {
			return nil, err
		}
		if price == 0 {
			return nil, errNoAnswer
		}
		at, err := moment(r, 3)
		if err != nil {
			return nil, err
		}
		out = append(out, point{At: at, Value: price})
	}
	return checked(out)
}

// backing is how much ETH stood behind one of a token, at each time it was
// asked, the oldest first.
type backing []point

// at is the ETH behind one at the time t, on the line between the times
// asked around it, and whether t is not before the first of them.
func (b backing) at(t time.Time) (float64, bool) {
	if len(b) == 0 || t.Before(b[0].At) {
		return 0, false
	}
	for i := 1; i < len(b); i++ {
		if t.Before(b[i].At) {
			share := t.Sub(b[i-1].At).Seconds() / b[i].At.Sub(b[i-1].At).Seconds()
			return b[i-1].Value + share*(b[i].Value-b[i-1].Value), true
		}
	}
	return b[len(b)-1].Value, true
}

// farthest is the price of each day of prices that was farthest from the
// ETH behind the token, as a share of it, with the time it was given.
func farthest(prices []point, b backing) map[time.Time]point {
	out := map[time.Time]point{}
	for _, p := range prices {
		rate, ok := b.at(p.At)
		if !ok || !(rate > 0) {
			continue
		}
		p.Value /= rate
		if old, ok := out[day(p.At)]; !ok || math.Abs(p.Value-1) > math.Abs(old.Value-1) {
			out[day(p.At)] = p
		}
	}
	return out
}

// newestNodes are asked for what stands at the newest block, which a public
// node has though it keeps no old ones: PublicNode's, which refuses old
// blocks with no token, between the two of receiptNodes. On 27 December 2026
// the first of those had its limit spent and the second did not answer, one
// ask after they had given the ETH behind each token, and every price of the
// day was lost.
var newestNodes = []string{receiptNodes[0], "https://ethereum-rpc.publicnode.com", receiptNodes[1]}

// nodesFor is the nodes that have the blocks all is asked at.
func nodesFor(all []readsAt) []string {
	if slices.ContainsFunc(all, func(a readsAt) bool { return a.block != "latest" }) {
		return receiptNodes
	}
	return newestNodes
}

// askNodes asks each node that has the blocks in turn for all of asked, until
// one gives an answer the app can read.
func (r Reader) askNodes(ctx context.Context, asked *calls, all []readsAt) ([][][]byte, error) {
	body, err := askNode(all)
	if err != nil {
		return nil, err
	}
	var failed []error
	for _, node := range nodesFor(all) {
		ans, err := asked.fetch(ctx, r.Client, sources.Call{Method: http.MethodPost, Address: node,
			Header: http.Header{"Content-Type": {"application/json"}}, Body: body})
		if err == nil {
			var got [][][]byte
			if got, err = readNode(ans.Body, len(all)); err == nil {
				return got, nil
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Fetch names the host itself, and what cannot be read has none.
		host := strings.TrimPrefix(node, "https://")
		if !strings.HasPrefix(err.Error(), host) {
			err = fmt.Errorf("%s: %w", host, err)
		}
		failed = append(failed, err)
	}
	return nil, errors.Join(failed...)
}

// stood is what one ask of the nodes says of every token: the ETH behind
// one now and before, and its feed's newest round.
type stood struct {
	behind backing
	newest []byte
}

// readStood asks for the ETH behind each token of places now and at two
// times before, back to rateDays ago, and for its feed's newest round.
func (r Reader) readStood(ctx context.Context, asked *calls, st site, places []store.Place, now time.Time) ([]stood, error) {
	var all []readsAt
	for i := range nodeBatch {
		at := readsAt{block: "latest", reads: []contractRead{{multicall, clock}}}
		if i > 0 {
			at.block = blockBefore(now.AddDate(0, 0, -rateDays*i/(nodeBatch-1)))
		}
		for _, p := range places {
			if s := st.stakes[p.Subject]; s.rate.to != "" {
				at.reads = append(at.reads, s.rate)
			}
		}
		if i == 0 {
			for _, p := range places {
				at.reads = append(at.reads, contractRead{st.stakes[p.Subject].feed, latestRound})
			}
		}
		all = append(all, at)
	}
	got, err := r.askNodes(ctx, asked, all)
	if err != nil {
		return nil, err
	}
	out := make([]stood, len(places))
	for i := range slices.Backward(got) {
		if len(got[i]) != len(all[i].reads) {
			return nil, errNoAnswer
		}
		at, err := moment(got[i][0], 0)
		if err == nil {
			err = notAhead([]point{{At: at}}, now)
		}
		if err != nil {
			return nil, err
		}
		next := 1
		for j, p := range places {
			rate := 1.0
			if st.stakes[p.Subject].rate.to != "" {
				answer := got[i][next]
				next++
				if rate, err = ether(answer, 0); err != nil {
					// This token alone cannot be read.
					continue
				}
			}
			out[j].behind = append(out[j].behind, point{At: at, Value: rate})
		}
		if i == 0 {
			for j := range places {
				out[j].newest = got[i][next+j]
			}
		}
	}
	return out, nil
}

// rounds are the reads of the newest n rounds of the feed whose newest is
// newest. A round's number is that of the contract behind the feed, in
// its last 8 bytes, after the count of the contracts there were.
func rounds(feed string, newest []byte, n int) []contractRead {
	if len(newest) < 32 {
		return nil
	}
	last := binary.BigEndian.Uint64(newest[24:32])
	out := make([]contractRead, 0, n)
	for i := range min(uint64(n), last) {
		id := slices.Clone(newest[:32])
		binary.BigEndian.PutUint64(id[24:], last-i)
		out = append(out, contractRead{feed, oneRound + hex.EncodeToString(id)})
	}
	return out
}

// readStaked reads every token of st: the newest prices of its feed, all
// of the last year where the map keeps none or the newest do not reach
// back to what it keeps, and what stands out in them from the day Since
// falls on.
func (r Reader) readStaked(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	now := r.now()
	asked := &calls{}
	m.Series = maps.Clone(m.Series)
	if m.Series == nil {
		m.Series = map[string]store.Series{}
	}
	if err := st.remap(nil, &m, req.Briefs); err != nil {
		return sources.Result{}, err
	}
	places := m.Places
	stand, err := r.readStood(ctx, asked, st, places, now)
	if err != nil {
		return sources.Result{Map: &m, Calls: int(asked.made.Load())}, err
	}
	res := sources.Result{Map: &m}
	failed := 0
	var why []error
	fail := func(i int, err error) {
		places[i].Failed = short(err.Error())
		failed++
		// One ask is of every token, so one that failed is said once.
		if !slices.ContainsFunc(why, func(w error) bool { return w.Error() == err.Error() }) {
			why = append(why, err)
		}
	}
	days := make([]map[time.Time]point, len(places))
	left := make([]int, len(places))
	for i := range places {
		left[i], places[i].Failed = i, ""
	}
	for _, n := range []int{roundsNew, roundsMost} {
		var all []readsAt
		var of, again []int
		for _, i := range left {
			if n < roundsMost && len(m.Series[places[i].Key()].Values) == 0 {
				again = append(again, i)
				continue
			}
			reads := rounds(st.stakes[places[i].Subject].feed, stand[i].newest, n)
			if len(reads) == 0 || len(stand[i].behind) < nodeBatch {
				fail(i, errNoAnswer)
				continue
			}
			all, of = append(all, readsAt{"latest", reads}), append(of, i)
		}
		if len(all) > 0 {
			got, err := r.askNodes(ctx, asked, all)
			if ctx.Err() != nil {
				return sources.Result{}, ctx.Err()
			}
			for j, i := range of {
				if err != nil {
					fail(i, err)
					continue
				}
				prices, err := roundPoints(got[j])
				if err == nil {
					err = notAhead(prices, now)
				}
				if err != nil {
					fail(i, err)
					continue
				}
				kept := m.Series[places[i].Key()]
				if first := slices.MinFunc(prices, byTime); n < roundsMost && len(prices) == n && first.At.After(kept.Day(len(kept.Values))) {
					again = append(again, i)
					continue
				}
				days[i] = farthest(prices, stand[i].behind)
			}
		}
		left = again
	}
	from := req.Since.UTC().Truncate(24 * time.Hour)
	seen := func(id string) bool { return req.Seen != nil && req.Seen(id) }
	for i := range places {
		p := &places[i]
		p.Seen, p.Visited = req.Briefs, true
		v := sources.Visit{Place: p.Key(), Name: p.Name, Failed: p.Failed}
		if p.Failed == "" {
			s := withDays(m.Series[p.Key()], days[i])
			m.Series[p.Key()] = s
			// The page is the token's own, where the node is every token's.
			ser := st.series(*p)
			ser.Address = ser.Page
			if it, ok := stakedFound(s, days[i], from, ser, seen); ok && !it.At.Before(req.Fresh) {
				it.Place, it.Section = p.Key(), st.Section
				res.Items = append(res.Items, it)
				v.Findings = 1
			}
		}
		res.Walk = append(res.Walk, v)
	}
	res.Calls = int(asked.made.Load())
	if failed == len(places) {
		return res, errors.Join(why...)
	}
	slices.SortStableFunc(res.Items, func(a, b store.Item) int { return cmp.Compare(b.Stands, a.Stands) })
	return res, nil
}

func byTime(a, b point) int { return a.At.Compare(b.At) }

// withDays is the series kept of a token with days, the farthest it stood
// on each, and only the last rateDays of it. A day read again keeps the
// farthest of both.
func withDays(kept store.Series, days map[time.Time]point) store.Series {
	all := maps.Clone(days)
	for i, x := range kept.Values {
		at := kept.Day(i)
		if p, ok := all[at]; !ok || math.Abs(x-1) > math.Abs(p.Value-1) {
			all[at] = point{At: at, Value: x}
		}
	}
	s := Daily(slices.Collect(maps.Values(all)), PegETH)
	if old := len(s.Values) - rateDays; old > 0 {
		s.First, s.Values = s.Day(old), s.Values[old:]
	}
	return s
}

// stakedLeast is how far from the ETH behind it a token must trade to be
// told. Its feed is the price of many markets already, so nearer than a
// coin's one exchange, see pegLeast.
const stakedLeast = 0.005

// pegETH says what one ETH staked as a token trades at to the thousandth,
// 0.986 ETH, since what stands behind the token is known to 0.05 %.
func pegETH(x float64) string { return fmt.Sprintf("%.3f ETH", x) }

// stakedFound is the day of s from the day from on that stands out most
// and priceBar or more, as a finding of the token ser, dated by the price
// that day was farthest at, of days, and whether there is one. seen says
// an item was told already.
func stakedFound(s store.Series, days map[time.Time]point, from time.Time, ser series, seen func(id string) bool) (store.Item, bool) {
	o, ok := strongestOff(s, store.Series{}, from, stakedLeast, func(o offPeg) bool { return o.toldAt(ser, seen) })
	if !ok || o.stands() < priceBar {
		return store.Item{}, false
	}
	if p, ok := days[o.at]; ok {
		o.at = p.At
	}
	said := fmt.Sprintf("%.1f %% %s", 100*math.Abs(o.off()), o.way())
	var p parts
	return o.finding(ser, s, &p,
		strings.TrimPrefix(ser.Name, stakedAs)+" "+said+" the ETH behind it",
		fmt.Sprintf("One %s traded at %s on %s, %s the ETH it stands for, by Chainlink's price of it.", ser.Name, p.of(ser.About, ser.Name+" by Chainlink's price").on(pegETH(o.close), o.at, 0), o.at.Format("2 January 2006"), said)), true
}
