package data

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/num"
	"ethertimes/internal/store"
)

// The fees DefiLlama counts for a fund of tokenized treasuries are a rate on
// its size, mostly what its holders earn. So why they rose is who bought into
// it: of the five data stories of 28 December 2026 one was BlackRock BUIDL's
// place among the fees, and what had happened was that Grove, which puts Sky's
// money to work, had bought half a billion dollars of it in a month. The coin
// of such a fund is made for whoever buys and burnt for whoever sells, so its
// contract says who did, and DefiLlama's lists of what the large investors
// hold say whose account that is.

// fundCategory is what DefiLlama calls such a fund, and llamaPools its list
// of what earns on every chain, with the coin of each, 13 MB.
const (
	fundCategory = "RWA"
	llamaPools   = "https://yields.llama.fi/pools"
	llamaPoolsOf = 40 << 20
	fundWait     = 40 * time.Second
)

// A fund's size moved when it is fundMoved larger or smaller in the
// fundDays before. fundTold is how many of those who made it do are told.
const (
	fundMoved = 0.1
	fundDays  = monthDays
	fundTold  = 3
	// fundMoves is the most transfers of its coin read.
	fundMoves = 20_000
)

// The investors DefiLlama lists the coins of are asked for theirs, the
// largest investorsAsked of those with as much on Ethereum as was bought,
// once that is investorLeast dollars, investorsAtOnce at a time. One is the
// buyer where what it holds of that coin grew by the same, to sameBuy.
const (
	investorLeast   = 20e6
	investorsAsked  = 16
	investorsAtOnce = 4
	investorMost    = 20 << 20
	sameBuy         = 0.03
)

// investors is what DefiLlama calls those that hold the coins of others.
var investors = []string{"Onchain Capital Allocator", "Risk Curators", "CDP", "Basis Trading", "RWA", "Yield", "Treasury Manager", "Stablecoin Issuer"}

// The two calls of a coin that are asked: how much there is of it, and how
// much an account has.
const (
	supplyCall  = "0x18160ddd"
	balanceCall = "0x70a08231"
)

// fundSaid is what the chain says of who made the size of a fund move: size
// says how far it did, who has a line for each, and coin is the contract of its
// coin, whose page has them all. numbers are those of size and who.
type fundSaid struct {
	size, who, coin string
	numbers         []store.Given
}

// fundOf is who made the fund of that slug larger or smaller in the month to
// at, how says how reading that ended, for the log, empty for no fund.
// Nothing is said where the size did not move, or not everything was read.
func fundOf(ctx context.Context, client *http.Client, fetch func(string) ([]byte, error), most func(string, int64) ([]byte, error), subject string, at time.Time) (says fundSaid, how string) {
	if !slug.MatchString(subject) {
		return fundSaid{}, ""
	}
	body, err := fetch(summaryOf("protocol-fees", subject))
	var s llamaSummary
	if err != nil || json.Unmarshal(body, &s) != nil || s.Category != fundCategory || !slices.Contains(s.Chains, "Ethereum") {
		return fundSaid{}, ""
	}
	body, err = most(llamaPools, llamaPoolsOf)
	if err != nil {
		return fundSaid{}, sendersNoAnswer
	}
	token := fundCoin(body, subject)
	if token == "" {
		return fundSaid{}, ""
	}
	within, stop := context.WithTimeout(ctx, fundWait)
	defer stop()
	r := newNamedReader(within, client)
	says, how = r.fund(most, clip(s.Name), token, at)
	return says, how + r.heard.said()
}

// fundCoin is the coin of the largest pool on Ethereum of the project of that
// slug, "" for none.
func fundCoin(doc []byte, project string) string {
	var a struct {
		Data []struct {
			Chain   string   `json:"chain"`
			Project string   `json:"project"`
			Size    float64  `json:"tvlUsd"`
			Coins   []string `json:"underlyingTokens"`
		} `json:"data"`
	}
	if json.Unmarshal(doc, &a) != nil {
		return ""
	}
	token, size := "", 0.0
	for _, p := range a.Data {
		if p.Project != project || p.Chain != "Ethereum" || len(p.Coins) != 1 || p.Size <= size {
			continue
		}
		if c := strings.ToLower(p.Coins[0]); addressOK.MatchString(c) && c != noAccount {
			token, size = c, p.Size
		}
	}
	return token
}

// fund is fundOf for the fund of that name, whose coin is token.
func (r namedReader) fund(most func(string, int64) ([]byte, error), name, token string, at time.Time) (says fundSaid, how string) {
	ask := r.asks["ethereum"]
	to := day(at).Add(24 * time.Hour)
	from := to.AddDate(0, 0, -fundDays)
	_, newest, ok := readMined(ask("eth_getBlockByNumber", []string{`["latest",false]`})[0])
	if !ok {
		return fundSaid{}, sendersNoAnswer
	}
	first, ok1 := blockMadeAt(ask, newest, from)
	last, ok2 := blockMadeAt(ask, newest, to)
	coins, ok3 := r.coinsAt(coinsOf("ethereum"), minTime(to, newest.at), []string{token})
	c, ok4 := coins[token]
	if !ok1 || !ok2 || !ok3 || !ok4 || last <= first {
		return fundSaid{}, sendersNoAnswer
	}
	made, more, ok := r.boughtOf(token, first, last)
	if !ok {
		return fundSaid{}, sendersNoAnswer
	}
	now, ok := r.coinCall(c, token, supplyCall, last)
	if !ok {
		return fundSaid{}, sendersNoAnswer
	}
	net := more / math.Pow10(c.Decimals)
	before := now - net
	if before <= 0 || math.Abs(net)/before < fundMoved {
		return fundSaid{}, sendersOtherwise
	}
	moved := "rise"
	if net < 0 {
		moved = "fall"
	}
	who := slices.DeleteFunc(sortedBy(made, func(b *buy) float64 { return b.much * net }), func(a string) bool {
		return made[a].much/math.Pow10(c.Decimals)/net < partTold
	})
	who = who[:min(len(who), fundTold)]
	if len(who) == 0 {
		return fundSaid{}, sendersNobody
	}
	names := r.investorsOf(most, c, made, who, from, to)
	var p parts
	var said []string
	for _, a := range who {
		b := made[a]
		much := b.much / math.Pow10(c.Decimals)
		var in [2]mined
		for i, raw := range ask("eth_getBlockByNumber", []string{blockParams(b.first, false), blockParams(b.last, false)}) {
			if _, in[i], ok = readMined(raw); !ok {
				return fundSaid{}, sendersNoAnswer
			}
		}
		held, ok := r.coinCall(c, token, balanceCall+strings.Repeat("0", 24)+a[2:], last)
		if !ok {
			return fundSaid{}, sendersNoAnswer
		}
		line := num.CutAddresses(a)
		holds := p.of(cmp.Or(names[a], line), c.Symbol+" it held on Ethereum")
		if names[a] != "" {
			line = names[a] + " (" + line + ")"
		}
		had := "none"
		if was := held - much; was*c.Price >= toldLeast {
			had = holds.on(amount(was*c.Price, USD), in[0].at, 0)
		}
		line += fmt.Sprintf(" made %s of the fund's coin %s on Ethereum: %s what it held of it went from %s to %s",
			madeOf(much/net, moved), c.Symbol, daysSaid(in[0].at, in[1].at), had, holds.on(amount(max(held, 0)*c.Price, USD), in[1].at, 0))
		said = append(said, line+".")
	}
	size := p.of(name, "size of its coin "+c.Symbol+" on Ethereum")
	return fundSaid{
		size: fmt.Sprintf("The fees DefiLlama counts for a fund go with its size. On Ethereum its coin %s went from %s to %s in the %d days to %s, what was sold taken off. What the fund has on other chains is not counted.",
			c.Symbol, size.on(amount(before*c.Price, USD), day(at).AddDate(0, 0, -fundDays), 0), size.on(amount(now*c.Price, USD), day(at), 0), fundDays, longDay(at, 0)),
		who:  strings.Join(said, "\n"),
		coin: token,

		numbers: p.numbers,
	}, sendersRead
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// A buy is how much more of a coin an account has than it had, in the coin's
// smallest unit, below 0 for less, from the first block it moved in to the
// last.
type buy struct {
	much        float64
	first, last int64
}

// boughtOf is the buys of a coin from block first to block last, by the
// account, and how much more of the coin there is. All its transfers are read
// and not only those from nowhere, since half of what was made of BUIDL in
// December 2026 went to an account that passed it on. ok is false when a block
// could not be read, or the coin moves more than fundMoves times: such a one
// is money, and who holds it says nothing of a fund.
func (r namedReader) boughtOf(token string, first, last int64) (by map[string]*buy, more float64, ok bool) {
	var asked []string
	for to := last; to > first; to -= logsSpan {
		asked = append(asked, fmt.Sprintf(`[{"topics":[%q],"address":%s,"fromBlock":"0x%x","toBlock":"0x%x"}]`, transferEvent, jsonText(token), max(first+1, to-logsSpan+1), to))
	}
	moves, ok := r.transfers(asked, fundMoves)
	if !ok || len(moves) > fundMoves {
		return nil, 0, false
	}
	by = map[string]*buy{}
	for _, m := range moves {
		from, to, much, ok := m.transfer()
		n, good := hexUint(m.Block)
		if !ok || !good || n > math.MaxInt64/2 || strings.ToLower(m.Address) != token {
			continue
		}
		for who, x := range map[string]float64{from: -much, to: much} {
			if who == noAccount {
				more -= x
				continue
			}
			b := by[who]
			if b == nil {
				b = &buy{first: int64(n), last: int64(n)}
				by[who] = b
			}
			b.much += x
			b.first, b.last = min(b.first, int64(n)), max(b.last, int64(n))
		}
	}
	return by, more, true
}

// coinCall is the number the coin c at address answers call with, as of a
// block, in whole coins.
func (r namedReader) coinCall(c coin, address, call string, block int64) (float64, bool) {
	raw := r.asks["ethereum"]("eth_call", []string{fmt.Sprintf(`[{"to":%s,"data":%s},"0x%x"]`, jsonText(address), jsonText(call), block)})[0]
	n, ok := wordOf(raw)
	if !ok {
		return 0, false
	}
	x, _ := new(big.Float).SetInt(n).Float64()
	return x / math.Pow10(c.Decimals), true
}

// investorsOf is whose the accounts who are, for those that got as much of
// the coin c between from and to as one investor DefiLlama lists got more of
// it, and no other did.
func (r namedReader) investorsOf(most func(string, int64) ([]byte, error), c coin, made map[string]*buy, who []string, from, to time.Time) map[string]string {
	names := map[string]string{}
	worth := func(a string) float64 { return made[a].much / math.Pow10(c.Decimals) * c.Price }
	least := math.Inf(1)
	for _, a := range who {
		if w := worth(a); w >= investorLeast {
			least = min(least, w)
		}
	}
	if math.IsInf(least, 1) {
		return names
	}
	body, err := most(llamaAll, investorMost)
	if err != nil {
		return names
	}
	var all []struct {
		Slug     string             `json:"slug"`
		Category string             `json:"category"`
		Chains   map[string]float64 `json:"chainTvls"`
	}
	if json.Unmarshal(body, &all) != nil {
		return names
	}
	var ask []string
	size := map[string]float64{}
	for _, p := range all {
		if slices.Contains(investors, p.Category) && p.Chains["Ethereum"] >= least && slug.MatchString(p.Slug) {
			ask, size[p.Slug] = append(ask, p.Slug), p.Chains["Ethereum"]
		}
	}
	slices.SortFunc(ask, func(a, b string) int { return cmp.Or(cmp.Compare(size[b], size[a]), strings.Compare(a, b)) })
	ask = ask[:min(len(ask), investorsAsked)]
	type grew struct {
		name string
		by   float64
	}
	got := make([]grew, len(ask))
	together(len(ask), investorsAtOnce, func(i int) {
		if body, err := most("https://api.llama.fi/protocol/"+ask[i], investorMost); err == nil {
			got[i].name, got[i].by = investorGrew(body, c.Symbol, from, to)
		}
	})
	// Two accounts that got as much are not both the one investor.
	alike := func(a string) bool {
		for b := range made {
			if b != a && math.Abs(worth(b)/worth(a)-1) <= 2*sameBuy {
				return true
			}
		}
		return false
	}
	for _, a := range who {
		var same []string
		for _, g := range got {
			if g.name != "" && worth(a) >= investorLeast && math.Abs(g.by/worth(a)-1) <= sameBuy {
				same = append(same, g.name)
			}
		}
		if len(same) == 1 && !alike(a) {
			names[a] = same[0]
		}
	}
	return names
}

// investorGrew is an investor's name and by how many dollars what it holds of
// the coin on Ethereum grew between from and to, "" for one with none.
func investorGrew(doc []byte, symbol string, from, to time.Time) (name string, by float64) {
	var a struct {
		Name   string `json:"name"`
		Chains map[string]struct {
			Days []struct {
				Date int64              `json:"date"`
				Held map[string]float64 `json:"tokens"`
			} `json:"tokensInUsd"`
		} `json:"chainTvls"`
	}
	if json.Unmarshal(doc, &a) != nil {
		return "", 0
	}
	var was, is float64
	seen := false
	for _, d := range a.Chains["Ethereum"].Days {
		if at := time.Unix(d.Date, 0); !at.After(from) {
			was = d.Held[symbol]
		} else if !at.After(to) {
			is, seen = d.Held[symbol], true
		}
	}
	if name = clip(a.Name); !seen || !tokenName.MatchString(symbol) {
		return "", 0
	}
	return name, is - was
}
