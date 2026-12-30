package data

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The order of the largest tokens by market cap is read at every
// collection, as the user asked on 28 December 2026: "one big thing that
// may or may not happen ever is the #1 spot changing. When ETH does that,
// then the flippening has concluded", and "ADA actually dropping out
// finally out of the top 20, that would be news". They asked for "maybe
// different sources in order to double check so that the story is actually
// legit", so a swap is told only once three agree on it: CoinGecko, whose
// list the places are of, CoinMarketCap, which counts for itself, and Coin
// Metrics, which gives the close of every day. Those closes are why no
// order of the day before is kept: they say who stood above whom on every
// day since 2019, from the first collection on. See the decision record
// 2026-12-12-stories-told-by-numbers.md, Later: tokens that swap places.

// The addresses the order is read from. None takes a key. CoinMarketCap is
// asked only once there is a swap to check.
const (
	geckoLargest = "https://api.coingecko.com/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=40&page=1"
	capLargest   = "https://pro-api.coinmarketcap.com/public-api/v3/cryptocurrency/listings/latest?start=1&limit=60&convert=USD"
	closesOf     = "https://community-api.coinmetrics.io/v4/timeseries/asset-metrics?frequency=1d&page_size=10000&ignore_unsupported_errors=true&ignore_forbidden_errors=true"
)

// What is news of the order, replayed day by day from 8 April to 27 December
// 2026: 15 stories, of which 9 still held on each of the next seven days.
const (
	// inOrder is how long two tokens stood the other way round before one
	// passing the other is news, and inOrderTop the same for the first
	// three places, which hardly ever change.
	inOrder    = 90
	inOrderTop = 30
	// A swap in the top ten is settled after settleTen closes, or at once
	// when the two are settleTenBy apart, one at the edge of the top 20,
	// where tokens stand close together, after settleEdge or settleEdgeBy.
	// In the first three places one close is enough.
	settleTen    = 3
	settleTenBy  = 0.05
	settleEdge   = 5
	settleEdgeBy = 0.10
	// ranksBack is how many closes back a swap is looked for: the longest
	// it takes to settle and the days a finding is news.
	ranksBack = 10
	// sameToken is how far apart two sites may have the market cap of one
	// token. Farther, a ticker is two tokens, or one of them is wrong:
	// Coin Metrics had FXS at $33 billion on 16 January 2026.
	sameToken = 0.25
	// unknownTo is the lowest place at which a token Coin Metrics does not
	// have can be in the way of the top 20.
	unknownTo = 25
	// movedOver is the days a finding says how both tokens moved over.
	movedOver = 30
)

// ranksDays is the closes asked for at every collection.
const ranksDays = inOrder + ranksBack + 2

// tokens is the largest tokens by market cap, on CoinGecko's list.
var tokens = site{
	Address: "https://www.coingecko.com",
	Name:    "CoinGecko",
	Section: "defi",
	kinds: map[string]kind{
		"rank": {address: fixedAddress(geckoLargest), page: fixedAddress("https://www.coingecko.com"),
			name: named("The order of the largest tokens by market cap"), unit: USD},
	},
	fixed:  []store.Place{{Kind: "rank", Subject: "tokens", Name: "Order of the top 20 tokens by market cap"}},
	unread: []string{"Prices of every token", "Trading volume", "Categories"},
	ranks:  true,
}

// A token is one of a site's list: its ticker in small letters, "" for one
// the app cannot ask of, its market cap in dollars and its place, from 1.
// id is CoinGecko's own.
type token struct {
	id, ticker, name string
	cap              float64
	place            int
}

// title is the token as a title names it, by its ticker, written as its
// name writes it, USDe.
func (t token) title() string {
	upper := strings.ToUpper(t.ticker)
	for _, w := range strings.Fields(t.name) {
		if strings.EqualFold(w, t.ticker) && strings.HasPrefix(w, upper[:min(2, len(upper))]) {
			return w
		}
	}
	return upper
}

// full is the token as a text first names it, Uniswap (UNI).
func (t token) full() string {
	if t.name == "" || strings.EqualFold(t.name, t.ticker) {
		return t.title()
	}
	// CoinGecko writes an earlier name behind one, Gram (prev. Toncoin).
	name, _, _ := strings.Cut(t.name, " (")
	return name + " (" + t.title() + ")"
}

// ticker is a ticker that can stand in an address.
var tickerOK = regexp.MustCompile(`^[a-z0-9]{1,15}$`)

// tokensMost is the most tokens a list is read for.
const tokensMost = 500

// listedTokens is all by their place, held to what a list may be. A token
// with no place or no market cap is left out. One with a ticker of more than
// letters and digits, CoinGecko's figr_heloc, or with the ticker of a larger
// one stays, with no ticker, since it holds a place of the list all the same.
func listedTokens(all []token) ([]token, error) {
	if len(all) > tokensMost {
		return nil, fmt.Errorf("it lists %d tokens, more than %d", len(all), tokensMost)
	}
	var out []token
	had := map[string]bool{}
	slices.SortStableFunc(all, func(a, b token) int { return cmp.Compare(a.place, b.place) })
	for _, t := range all {
		t.ticker, t.name = strings.ToLower(t.ticker), cleanName(t.name)
		if t.place < 1 || !(t.cap > 0) || t.cap > maxValue {
			continue
		}
		if !tickerOK.MatchString(t.ticker) || had[t.ticker] {
			t.ticker = ""
		}
		if !gecko.MatchString(t.id) {
			t.id = ""
		}
		had[t.ticker] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no token")
	}
	return out, nil
}

// parseGeckoTokens reads CoinGecko's list of tokens by market cap. It
// ranks no token that only wraps another.
func parseGeckoTokens(doc []byte) ([]token, error) {
	var v []struct {
		ID     string  `json:"id"`
		Symbol string  `json:"symbol"`
		Name   string  `json:"name"`
		Cap    float64 `json:"market_cap"`
		Rank   int     `json:"market_cap_rank"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := make([]token, 0, len(v))
	for _, c := range v {
		out = append(out, token{id: c.ID, ticker: c.Symbol, name: c.Name, cap: c.Cap, place: c.Rank})
	}
	return listedTokens(out)
}

// parseCapTokens reads CoinMarketCap's list of tokens by market cap.
func parseCapTokens(doc []byte) ([]token, error) {
	var v struct {
		Data []struct {
			Symbol string `json:"symbol"`
			Name   string `json:"name"`
			Rank   int    `json:"cmc_rank"`
			Quote  []struct {
				Symbol string  `json:"symbol"`
				Cap    float64 `json:"market_cap"`
			} `json:"quote"`
		} `json:"data"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := make([]token, 0, len(v.Data))
	for _, c := range v.Data {
		for _, q := range c.Quote {
			if q.Symbol == "USD" {
				out = append(out, token{ticker: c.Symbol, name: c.Name, cap: q.Cap, place: c.Rank})
			}
		}
	}
	return listedTokens(out)
}

// byTicker is the token of all with the ticker, and whether there is one.
func byTicker(all []token, ticker string) (token, bool) {
	i := slices.IndexFunc(all, func(t token) bool { return t.ticker != "" && t.ticker == ticker })
	if i < 0 {
		return token{}, false
	}
	return all[i], true
}

// closesAddress is the address of Coin Metrics' closes of the tokens with
// tickers from the day from on: their market cap, by the supply CoinGecko
// counts and its own price, and with prices that price too.
func closesAddress(tickers []string, from time.Time, prices bool) string {
	metrics := "CapMrktEstUSD"
	if prices {
		metrics += ",PriceUSD"
	}
	return closesOf + "&metrics=" + metrics + "&start_time=" + from.Format(time.DateOnly) + "&assets=" + url.QueryEscape(strings.Join(tickers, ","))
}

// tokenCloses is what tokens closed at, by ticker, the oldest first: their
// market caps, and their prices where they were asked for.
type tokenCloses struct{ caps, prices map[string][]point }

// parseCloses reads Coin Metrics' closes of the days before today, which
// has not closed yet. A day it has no number of is left out.
func parseCloses(doc []byte, today time.Time) (tokenCloses, error) {
	var v struct {
		Data []struct {
			Asset string    `json:"asset"`
			Time  time.Time `json:"time"`
			Cap   *string   `json:"CapMrktEstUSD"`
			Price *string   `json:"PriceUSD"`
		} `json:"data"`
		Next string `json:"next_page_token"`
	}
	if err := decode(doc, &v); err != nil {
		return tokenCloses{}, err
	}
	if v.Next != "" {
		return tokenCloses{}, fmt.Errorf("it holds %d closes and says more follow", len(v.Data))
	}
	out := tokenCloses{map[string][]point{}, map[string][]point{}}
	for _, d := range v.Data {
		at := day(d.Time)
		if !at.Before(today) {
			continue
		}
		for _, x := range []struct {
			said *string
			into map[string][]point
		}{{d.Cap, out.caps}, {d.Price, out.prices}} {
			if x.said == nil {
				continue
			}
			n, err := strconv.ParseFloat(*x.said, 64)
			if err != nil {
				return tokenCloses{}, fmt.Errorf("%q is no amount of dollars", short(*x.said))
			}
			x.into[d.Asset] = append(x.into[d.Asset], point{At: at, Value: n})
		}
	}
	if len(out.caps) == 0 {
		return tokenCloses{}, errNoSeries
	}
	for _, all := range []map[string][]point{out.caps, out.prices} {
		for ticker, points := range all {
			if _, err := checked(points); err != nil {
				return tokenCloses{}, fmt.Errorf("%s: %w", short(ticker), err)
			}
		}
	}
	return out, nil
}

// geckoCaps is the address of the market cap of the token id on CoinGecko
// at the start of each of the last days, for one Coin Metrics does not have.
func geckoCaps(id string) string {
	return "https://api.coingecko.com/api/v3/coins/" + id + "/market_chart?vs_currency=usd&interval=daily&days=" + strconv.Itoa(ranksDays+4)
}

// parseGeckoCaps reads what geckoCaps answers, as closes: the start of a day
// is the close of the day before.
func parseGeckoCaps(doc []byte) ([]point, error) {
	var v struct {
		Caps [][]*float64 `json:"market_caps"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	var out []point
	for _, c := range v.Caps {
		if len(c) != 2 || c[0] == nil || c[1] == nil || math.Abs(*c[0]) > 1e14 {
			continue
		}
		at := day(time.UnixMilli(int64(*c[0]))).AddDate(0, 0, -1)
		// The last one is of the moment it was asked, a second of its day.
		if n := len(out); n == 0 || at.After(out[n-1].At) {
			out = append(out, point{At: at, Value: *c[1]})
		}
	}
	return checked(out)
}

// An order is the market caps of tokens on days days in a row, the last of
// them the newest that closed: caps by the token and the day, and places
// the same way, from 1. A token whose closes are not known, or not of the
// token listed, is known false: it holds a place, and no swap of it is
// told. It stands at its market cap of now on every day, until fill gives
// it the ones CoinGecko has.
type order struct {
	tokens []token
	caps   [][]float64
	places [][]int
	known  []bool
	first  time.Time
	days   int
}

// orderOf is the order of tokens on the ranksDays days to the newest that
// closed, by their closes. A day's closes come one token after the other,
// so that is the newest day of the last three that nine in ten of the
// tokens have, of as many as any of the three has.
func orderOf(list []token, of tokenCloses, today time.Time) order {
	on := map[time.Time]int{}
	for _, t := range list {
		for _, p := range of.caps[t.ticker] {
			on[p.At]++
		}
	}
	recent := []time.Time{today.AddDate(0, 0, -1), today.AddDate(0, 0, -2), today.AddDate(0, 0, -3)}
	most := 0
	for _, d := range recent {
		most = max(most, on[d])
	}
	last := recent[slices.IndexFunc(recent, func(d time.Time) bool { return 10*on[d] >= 9*most })]
	o := order{tokens: list, first: last.AddDate(0, 0, 1-ranksDays), days: ranksDays}
	for _, t := range list {
		caps := o.row(of.caps[t.ticker])
		known := math.Abs(caps[o.days-1]/t.cap-1) <= sameToken
		if !known {
			for i := range caps {
				caps[i] = t.cap
			}
		}
		o.caps, o.known, o.places = append(o.caps, caps), append(o.known, known), append(o.places, make([]int, o.days))
	}
	o.rank()
	return o
}

// row is points as the days of o, 0 before the first of them. A day with
// none is as the one before.
func (o order) row(points []point) []float64 {
	caps := make([]float64, o.days)
	for _, p := range points {
		if i := int(p.At.Sub(o.first) / (24 * time.Hour)); i >= 0 && i < o.days {
			caps[i] = p.Value
		}
	}
	for i := 1; i < len(caps); i++ {
		if caps[i] == 0 {
			caps[i] = caps[i-1]
		}
	}
	return caps
}

// fill gives the token i the closes points in place of its market cap of
// now, and every token its place again.
func (o order) fill(i int, points []point) {
	o.caps[i] = o.row(points)
	o.rank()
}

// rank works out places from caps. Tokens as large as each other share one.
func (o order) rank() {
	for d := range o.days {
		for i := range o.caps {
			n := 1
			for j := range o.caps {
				if o.caps[j][d] > o.caps[i][d] {
					n++
				}
			}
			o.places[i][d] = n
		}
	}
}

// place is where the token i stood on the day d, from 1.
func (o order) place(i, d int) int { return o.places[i][d] }

// above says the token i stood above the token j on the day d.
func (o order) above(i, j, d int) bool { return o.caps[i][d] > o.caps[j][d] }

// lastNot is the last day is did not hold, of the ranksBack before the
// newest, and false when it holds on none of them or does not hold now.
func (o order) lastNot(is func(d int) bool) (int, bool) {
	last := o.days - 1
	for d := last; d >= last-ranksBack; d-- {
		if !is(d) {
			return d, d < last
		}
	}
	return 0, false
}

// A settling is what makes a new order stand: closes of it in a row, or
// one close at which it leads by over a share. is says the order holds on
// a day and lead by how much.
type settling struct {
	closes int
	by     float64
	is     func(d int) bool
	lead   func(d int) float64
}

// at says the order stood on the day d.
func (s settling) at(d int) bool {
	if !s.is(d) {
		return false
	}
	if s.lead(d) >= s.by {
		return true
	}
	for e := d; e > d-s.closes; e-- {
		if e < 0 || !s.is(e) {
			return false
		}
	}
	return true
}

// after is the first day after before the order stood, and false when it
// does not stand yet.
func (s settling) after(before, days int) (int, bool) {
	for d := before + 1; d < days; d++ {
		if s.at(d) {
			return d, true
		}
	}
	return 0, false
}

// news says the order stood on none of the long days to before, so a day
// or two of it before it came to stay do not hide it.
func (s settling) news(before, long int) bool {
	if before-long+1 < 0 {
		return false
	}
	for d := before - long + 1; d <= before; d++ {
		if s.at(d) {
			return false
		}
	}
	return true
}

// A swap is what is news of an order: the token about passing another
// inside the top ten, or, with an edge of 10 or 20, coming among as many
// of the largest, or falling out of them. Tokens are by their index.
type swap struct {
	about int
	// other is the token passed, or the one token that crossed the edge the
	// other way on the same day, -1 for none, or none that is known.
	other int
	// too are the others that passed other in the same days, the highest
	// first. One that crashes is one story, told of the highest.
	too  []int
	edge int
	fell bool
	// before is the last day it was the other way round, and settled the
	// day from which it is told.
	before, settled int
}

// tokens are all s names.
func (s swap) tokens() []int {
	out := append([]int{s.about}, s.too...)
	if s.other >= 0 {
		out = append(out, s.other)
	}
	return out
}

// swaps is every swap of o that is news and settled, what stands out most
// first and then by its place.
func (o order) swaps() []swap {
	out := append(o.crosses(10, settleTen, settleTenBy), o.crosses(20, settleEdge, settleEdgeBy)...)
	// One that fell out of the ten was passed on its way, which is no story
	// of its own.
	out = append(out, slices.DeleteFunc(o.passes(), func(s swap) bool {
		return slices.ContainsFunc(out, func(t swap) bool { return t.fell && t.about == s.other })
	})...)
	last := o.days - 1
	slices.SortStableFunc(out, func(a, b swap) int {
		return cmp.Or(cmp.Compare(o.stands(b), o.stands(a)), cmp.Compare(o.place(a.about, last), o.place(b.about, last)))
	})
	return out
}

// passes is every token that passed another inside the top ten which stood
// above it for long.
func (o order) passes() []swap {
	var out []swap
	last := o.days - 1
	for j := range o.tokens {
		var by []swap
		for i := range o.tokens {
			place := o.place(i, last)
			if i == j || place > 10 || !o.known[i] || !o.known[j] {
				continue
			}
			long, closes := inOrder, settleTen
			if place <= 3 {
				long, closes = inOrderTop, 1
			}
			over := settling{closes, settleTenBy, func(d int) bool { return o.above(i, j, d) }, func(d int) float64 { return o.caps[i][d]/o.caps[j][d] - 1 }}
			before, ok := o.lastNot(over.is)
			if !ok || !o.has(i, before-long+1) || o.place(i, before) > 10 || !over.news(before, long) {
				continue
			}
			if settled, ok := over.after(before, o.days); ok {
				by = append(by, swap{about: i, other: j, before: before, settled: settled})
			}
		}
		if len(by) == 0 {
			continue
		}
		slices.SortFunc(by, func(a, b swap) int { return cmp.Compare(o.caps[b.about][last], o.caps[a.about][last]) })
		for _, b := range by[1:] {
			by[0].too = append(by[0].too, b.about)
		}
		out = append(out, by[0])
	}
	return out
}

// crosses is every token that came among the edge largest after long
// outside them, and every one that fell out after long among them. Each is
// found by itself, since several can cross in the same days and the app
// does not know the closes of every token.
func (o order) crosses(edge, closes int, by float64) []swap {
	last := o.days - 1
	inside := func(i, d int) bool { return o.place(i, d) <= edge }
	// How far a token stands on its side is by the nearest on the other.
	nearest := func(d int) (in, out float64) {
		in = math.Inf(1)
		for j := range o.tokens {
			if inside(j, d) {
				in = min(in, o.caps[j][d])
			} else {
				out = max(out, o.caps[j][d])
			}
		}
		return in, out
	}
	var all, news []swap
	for i := range o.tokens {
		fell := !inside(i, last)
		now := settling{closes, by, func(d int) bool { return inside(i, d) != fell }, func(d int) float64 {
			in, out := nearest(d)
			if fell {
				return in/o.caps[i][d] - 1
			}
			return o.caps[i][d]/out - 1
		}}
		before, ok := o.lastNot(now.is)
		if !ok || !o.has(i, before) {
			continue
		}
		s := swap{about: i, other: -1, edge: edge, fell: fell, before: before}
		all = append(all, s)
		if !o.known[i] || !o.has(i, before-inOrder+1) || !now.news(before, inOrder) {
			continue
		}
		if s.settled, ok = now.after(before, o.days); ok {
			news = append(news, s)
		}
	}
	for n, s := range news {
		// Two that crossed on one day, one each way, changed places.
		var with, against []int
		for _, a := range all {
			switch {
			case a.before != s.before:
			case a.fell == s.fell:
				with = append(with, a.about)
			default:
				against = append(against, a.about)
			}
		}
		if len(with) == 1 && len(against) == 1 && o.known[against[0]] {
			news[n].other = against[0]
		}
	}
	// Where several fell out on one day, that is the news, and not who came
	// for them.
	return slices.DeleteFunc(news, func(s swap) bool {
		return !s.fell && s.other < 0 && slices.ContainsFunc(news, func(t swap) bool { return t.fell && t.before == s.before })
	})
}

// has says the market cap of the token i is known on the day d. Coin
// Metrics takes some tokens in long after they began, and the first days
// it has of one say nothing of where it stood before.
func (o order) has(i, d int) bool { return d >= 0 && o.caps[i][d] > 0 }

// on is the day d of o.
func (o order) on(d int) time.Time { return o.first.AddDate(0, 0, d) }

// key names what the swap s is about, after its place.
func (s swap) key(o order) string {
	about := o.tokens[s.about].ticker
	switch {
	case s.edge == 0:
		return about + "-over-" + o.tokens[s.other].ticker
	case s.fell:
		return fmt.Sprintf("%s-out-of-%d", about, s.edge)
	}
	return fmt.Sprintf("%s-in-%d", about, s.edge)
}

// id is the ID of the swap s as a finding, by what it is about and the day
// it began, so it is one item however often it is read.
func (s swap) id(o order) string {
	sum := sha256.Sum256([]byte(tokens.Address + "\nrank\n" + s.key(o) + "\n" + o.on(s.before+1).Format(time.DateOnly)))
	return "data:" + hex.EncodeToString(sum[:12])
}

// A checked swap is what CoinMarketCap has of it: the token it is about,
// and the one it is held against, which is the token passed, or at an edge
// the nearest on the other side of it that CoinMarketCap lists.
type second struct{ about, against token }

// check is s against both lists as they stand now: what CoinMarketCap has
// of it, or why s is not told. CoinMarketCap leaves out some tokens that
// CoinGecko counts, so its places say nothing, and it is asked for the
// order of two tokens.
func (s swap) check(o order, capped []token) (second, string) {
	x := o.tokens[s.about]
	same := func(t token) (token, bool) {
		u, ok := byTicker(capped, t.ticker)
		return u, ok && math.Abs(u.cap/t.cap-1) <= sameToken
	}
	about, ok := same(x)
	if !ok {
		return second{}, "CoinMarketCap does not list " + x.title() + " at that market cap"
	}
	// below says x has to stand under what it is held against.
	below := s.fell
	var against token
	if s.edge == 0 {
		y := o.tokens[s.other]
		if x.cap <= y.cap {
			return second{}, fmt.Sprintf("CoinGecko has %s no longer above %s", x.title(), y.title())
		}
		if against, ok = same(y); !ok {
			return second{}, "CoinMarketCap does not list " + y.title() + " at that market cap"
		}
	} else {
		if (x.place > s.edge) != s.fell {
			return second{}, fmt.Sprintf("CoinGecko has %s %s now", x.title(), nth(x.place))
		}
		// CoinGecko's list is by place.
		rest := slices.Clone(o.tokens)
		if s.fell {
			slices.Reverse(rest)
		}
		found := false
		for _, t := range rest {
			if (t.place > s.edge) == s.fell {
				continue
			}
			if against, found = same(t); found {
				break
			}
		}
		if !found {
			return second{}, "CoinMarketCap lists no token to hold " + x.title() + " against"
		}
	}
	if (about.cap < against.cap) != below || about.cap == against.cap {
		return second{}, fmt.Sprintf("CoinMarketCap has %s and %s the other way round", x.title(), against.title())
	}
	return second{about, against}, ""
}

// onEthereum are the tokens that live on Ethereum, by their ticker, of
// those large enough to be in the top 20 or near it, ETH first. A swap of
// two others is told, but does not go before Ethereum's own numbers.
var onEthereum = []string{"eth", "usdt", "usdc", "usds", "dai", "usde", "usd1", "pyusd", "rlusd", "link", "uni", "aave", "shib", "ena"}

// stands is how strongly a swap stands out: a first place more than
// anything a chart does, the first three more than any other, and one at
// the edge of the top 20, or with no token on Ethereum in it, least.
func (o order) stands(s swap) float64 {
	place := o.tokens[s.about].place
	switch {
	case s.edge == 0 && place == 1:
		return 4
	case s.edge == 0 && place <= 3:
		return 3
	case s.edge != 20 && slices.ContainsFunc(s.tokens(), func(i int) bool { return slices.Contains(onEthereum, o.tokens[i].ticker) }):
		return 2
	}
	return 1.5
}

// item is the swap s as a finding, with what CoinMarketCap has of it, and
// what history, the closes of its two tokens since 2019, says of when it
// was so last and of what moved, empty where it could not be read.
func (s swap) item(o order, by second, history tokenCloses) store.Item {
	const caps = " by market cap"
	x, now := o.tokens[s.about], o.tokens[s.about:s.about+1]
	var y token
	// What crossed an edge the other way is named while it is there still.
	if s.other >= 0 && (s.edge == 0 || (o.tokens[s.other].place > s.edge) != s.fell) {
		y = o.tokens[s.other]
		now = []token{x, y}
		if s.fell {
			now = []token{y, x}
		}
	}
	first, crossed := o.on(s.before+1), o.on(s.before+1).Format("2 January 2006")
	var title string
	var t strings.Builder
	var p parts
	// worth keeps the market cap a list has of a token apart, on the day it is read.
	worth := func(t token, list string) string {
		return p.of(t.title(), "market cap on "+list).on(amount(t.cap, USD), o.on(s.settled), 0)
	}
	switch {
	case s.edge == 0:
		largest := "the largest token"
		if x.place > 1 {
			largest = "the " + nth(x.place) + " largest token"
		}
		title = fmt.Sprintf("%s passes %s to become %s%s", x.title(), y.title(), largest, caps)
		fmt.Fprintf(&t, "%s has stood above %s%s since the close of %s.", x.full(), y.full(), caps, crossed)
	case s.fell:
		title = fmt.Sprintf("%s falls out of CoinGecko's top %d tokens%s", x.title(), s.edge, caps)
		fmt.Fprintf(&t, "%s has stood outside the %d largest tokens%s since the close of %s.", x.full(), s.edge, caps, crossed)
		if y.cap > 0 {
			title += ", " + y.title() + " takes its place"
			fmt.Fprintf(&t, " %s took its place.", y.full())
		}
	default:
		title = fmt.Sprintf("%s enters CoinGecko's top %d tokens%s", x.title(), s.edge, caps)
		fmt.Fprintf(&t, "%s has stood among the %d largest tokens%s since the close of %s.", x.full(), s.edge, caps, crossed)
		if y.cap > 0 {
			title += ", " + y.title() + " falls out"
			fmt.Fprintf(&t, " %s fell out.", y.full())
		}
	}
	fmt.Fprintf(&t, " On CoinGecko %s is %s now with %s", now[0].title(), nth(now[0].place), worth(now[0], "CoinGecko"))
	if len(now) > 1 {
		fmt.Fprintf(&t, ", and %s is %s with %s, %s less", now[1].title(), nth(now[1].place), worth(now[1], "CoinGecko"), apart(now[0].cap, now[1].cap))
	}
	t.WriteString(".")
	if len(s.too) > 0 {
		names := make([]string, len(s.too))
		for i, n := range s.too {
			names[i] = o.tokens[n].title()
		}
		fmt.Fprintf(&t, " %s passed %s in these days too.", strings.Join(names, " and "), y.title())
	}
	if x.ticker == "eth" && x.place == 1 {
		t.WriteString(" Ethereum's community has long called this moment the flippening.")
	}
	t.WriteString(movedText(now, history, o.on(s.settled), &p))
	if s.edge == 0 {
		t.WriteString(beforeText(x, y, history, first))
	} else {
		fmt.Fprintf(&t, " %s closed among them on %s of the %d days before.", x.title(), o.among(s), inOrder)
	}
	a, b := by.about, by.against
	switch {
	case s.edge == 0:
		fmt.Fprintf(&t, " CoinMarketCap has the two in the same order, %s %s with %s and %s %s with %s.", x.title(), nth(a.place), worth(a, "CoinMarketCap"), b.title(), nth(b.place), worth(b, "CoinMarketCap"))
	default:
		side := "outside"
		if s.fell {
			side = "among"
		}
		fmt.Fprintf(&t, " CoinMarketCap has %s %s with %s, and %s, which CoinGecko has %s them, %s with %s.", x.title(), nth(a.place), worth(a, "CoinMarketCap"), b.title(), side, nth(b.place), worth(b, "CoinMarketCap"))
	}
	if g, ok := byTicker(o.tokens, b.ticker); ok && a.place < x.place && b.place < g.place {
		t.WriteString(" It leaves some tokens out of its places that CoinGecko counts.")
	}
	return store.Item{
		ID:     s.id(o),
		Author: "Tokens by market cap",
		// A day closes at its end.
		At:      o.on(s.settled + 1),
		URL:     tokens.Address,
		Title:   title,
		Text:    t.String(),
		Kind:    "finding",
		Stands:  o.stands(s),
		Place:   tokens.fixed[0].Key() + "/" + s.key(o),
		Section: tokens.Section,

		Numbers: p.numbers,
	}
}

// among is on how many of the inOrder days to the last before s the token
// it is about closed among the largest of its edge, in words.
func (o order) among(s swap) string {
	n := 0
	for d := s.before - inOrder + 1; d <= s.before; d++ {
		if o.place(s.about, d) <= s.edge {
			n++
		}
	}
	switch n {
	case 0:
		return "none"
	case inOrder:
		return "each"
	}
	return strconv.Itoa(n)
}

// apart is how much less b is than a as a share, with a digit more where
// both would read the same.
func apart(a, b float64) string {
	c := (1 - b/a) * 100
	if c < 10 {
		return fmt.Sprintf("%.1f %%", c)
	}
	return fmt.Sprintf("%.0f %%", c)
}

// valueOn is the value of points on the day at, 0 for none.
func valueOn(points []point, at time.Time) float64 {
	i, ok := slices.BinarySearchFunc(points, at, func(p point, at time.Time) int { return p.At.Compare(at) })
	if !ok {
		return 0
	}
	return points[i].Value
}

// still is the least change over the movedOver days that is one.
const still = 0.01

// wentBy is the change c in words.
func wentBy(c float64) string {
	switch {
	case c > still:
		return fmt.Sprintf("up %.0f %%", c*100)
	case c < -still:
		return fmt.Sprintf("down %.0f %%", -c*100)
	}
	return "about the same"
}

// movedText says how the market caps of all, one or two tokens, moved over
// the movedOver days to the day at, and what their price and their number
// of tokens did to it. Of two, the one that stands higher now first, it
// says which made the swap: "USDC actually grew so much, or BNB fell so
// much". It is "" where history does not say.
func movedText(all []token, history tokenCloses, at time.Time, kept *parts) string {
	from := at.AddDate(0, 0, -movedOver)
	var said []string
	var moved []float64
	// Kept only once history says it of all.
	var told parts
	for _, t := range all {
		a, b := valueOn(history.caps[t.ticker], from), valueOn(history.caps[t.ticker], at)
		p, q := valueOn(history.prices[t.ticker], from), valueOn(history.prices[t.ticker], at)
		if a <= 0 || b <= 0 || p <= 0 || q <= 0 {
			return ""
		}
		moved = append(moved, b/a-1)
		cap := told.of(t.title(), "market cap by Coin Metrics")
		said = append(said, fmt.Sprintf("%s went from %s to %s, %s, with its price %s and its supply %s", t.title(), cap.on(amount(a, USD), from, 0), cap.on(amount(b, USD), at, 0), wentBy(b/a-1), wentBy(q/p-1), wentBy((b/q)/(a/p)-1)))
	}
	kept.numbers = append(kept.numbers, told.numbers...)
	why := ""
	if len(all) == 2 {
		x, y, a, b := all[0].title(), all[1].title(), moved[0], moved[1]
		switch {
		case a > still && b < -still:
			why = fmt.Sprintf(" So %s grew and %s fell.", x, y)
		case a > still && b <= still:
			why = fmt.Sprintf(" So %s grew, and %s hardly moved.", x, y)
		case a > still && a > b:
			why = fmt.Sprintf(" So both grew, %s more.", x)
		case a >= -still && b < -still:
			why = fmt.Sprintf(" So %s fell, and %s hardly moved.", y, x)
		case a < -still && b < a:
			why = fmt.Sprintf(" So both fell, %s more.", y)
		}
	}
	return fmt.Sprintf(" In the %d days to the close of %s %s.%s", movedOver, at.Format("2 January 2006"), strings.Join(said, ", and "), why)
}

// beforeText says when x last closed above y before the day first, in
// history, and on how many days of the year before. It is "" where history
// does not hold both.
func beforeText(x, y token, history tokenCloses, first time.Time) string {
	under := map[time.Time]float64{}
	for _, p := range history.caps[y.ticker] {
		under[p.At] = p.Value
	}
	var since, last time.Time
	days := 0
	for _, p := range history.caps[x.ticker] {
		other, ok := under[p.At]
		if !ok || !p.At.Before(first) {
			continue
		}
		if since.IsZero() {
			since = p.At
		}
		if p.Value > other {
			last = p.At
			if !p.At.Before(first.AddDate(0, 0, -year)) {
				days++
			}
		}
	}
	switch {
	case since.IsZero():
		return ""
	case last.IsZero():
		return fmt.Sprintf(" It never closed above %s before, in Coin Metrics' closes, which go back to %s.", y.title(), since.Format("2 January 2006"))
	case days == 0:
		return fmt.Sprintf(" Before that %s last closed above %s on %s.", x.title(), y.title(), last.Format("2 January 2006"))
	}
	return fmt.Sprintf(" Before that %s last closed above %s on %s, and on %s of the year before.", x.title(), y.title(), last.Format("2 January 2006"), daysName(days))
}

// historyFrom is the first day Coin Metrics has the market cap of nearly
// every large token of. Two tokens' closes since then are 5,500 rows at
// the end of 2026, under the 10,000 of a page until 2033.
var historyFrom = time.Date(2019, 6, 22, 0, 0, 0, 0, time.UTC)

// readRanks reads the order of the largest tokens and gives every swap of
// it that is news, settled and the same on both lists. A swap the source
// could not check is not told, and is looked for again at the next
// collection while it is news.
func (r Reader) readRanks(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	asked := &calls{}
	if err := st.remap(nil, &m, req.Briefs); err != nil {
		return sources.Result{}, err
	}
	on := &m.Places[0]
	on.Seen, on.Visited, on.Failed = req.Briefs, true, ""
	visit := sources.Visit{Place: on.Key(), Name: on.Name}
	items, doubt, err := r.swapped(ctx, asked, req)
	if ctx.Err() != nil {
		return sources.Result{}, ctx.Err()
	}
	if err != nil {
		on.Failed = short(err.Error())
	}
	visit.Failed, visit.Unproved, visit.Findings = on.Failed, doubt, len(items)
	return sources.Result{Map: &m, Items: items, Walk: []sources.Visit{visit}, Calls: int(asked.made.Load())}, err
}

// swapped is the swaps readRanks tells, and why one is not told.
func (r Reader) swapped(ctx context.Context, asked *calls, req sources.Request) (items []store.Item, doubt string, err error) {
	fetch := func(address string) ([]byte, error) {
		ans, err := asked.fetch(ctx, r.Client, sources.Call{Address: address})
		return ans.Body, err
	}
	today := day(r.now())
	doc, err := fetch(geckoLargest)
	if err != nil {
		return nil, "", err
	}
	list, err := parseGeckoTokens(doc)
	if err != nil {
		return nil, "", fmt.Errorf("CoinGecko answered with no list the app can read: %w", err)
	}
	var tickers []string
	for _, t := range list {
		if t.ticker != "" {
			tickers = append(tickers, t.ticker)
		}
	}
	closed := func(tickers []string, from time.Time, prices bool) (tokenCloses, error) {
		doc, err := fetch(closesAddress(tickers, from, prices))
		if err != nil {
			return tokenCloses{}, err
		}
		of, err := parseCloses(doc, today)
		if err != nil {
			return tokenCloses{}, fmt.Errorf("Coin Metrics answered with no closes the app can read: %w", err)
		}
		return of, nil
	}
	of, err := closed(tickers, today.AddDate(0, 0, -ranksDays-3), false)
	if err != nil {
		return nil, "", err
	}
	o := orderOf(list, of, today)
	if len(o.due(req)) == 0 {
		return nil, "", nil
	}
	// The few Coin Metrics does not have stand at their market cap of now
	// until there is a swap to tell. Then their own past, as CoinGecko has
	// it, says whether it is one, and since when.
	for i, t := range o.tokens {
		if o.known[i] || t.id == "" || t.place > unknownTo {
			continue
		}
		if doc, err = fetch(geckoCaps(t.id)); err != nil {
			return nil, "", err
		}
		points, err := parseGeckoCaps(doc)
		if err != nil {
			return nil, "", fmt.Errorf("CoinGecko answered with no market caps the app can read: %w", err)
		}
		o.fill(i, points)
	}
	due := o.due(req)
	if len(due) == 0 {
		return nil, "", nil
	}
	if doc, err = fetch(capLargest); err != nil {
		return nil, "", err
	}
	capped, err := parseCapTokens(doc)
	if err != nil {
		return nil, "", fmt.Errorf("CoinMarketCap answered with no list the app can read: %w", err)
	}
	in := map[int]bool{}
	for _, s := range due {
		if o.told(s, in) {
			continue
		}
		by, why := s.check(o, capped)
		if why != "" {
			doubt = why
			continue
		}
		var asked []string
		for _, i := range s.tokens() {
			in[i] = true
		}
		for _, i := range []int{s.about, s.other} {
			if i >= 0 {
				asked = append(asked, o.tokens[i].ticker)
			}
		}
		// What the closes since 2019 say is told where they can be read.
		// The swap stands without it.
		history, _ := closed(asked, historyFrom, true)
		items = append(items, s.item(o, by, history))
	}
	return items, doubt, nil
}

// due is the swaps of o to tell for req: news still, and of no token that a
// swap told in these days was about already.
func (o order) due(req sources.Request) []swap {
	all := o.swaps()
	in := map[int]bool{}
	for _, s := range all {
		if req.Seen != nil && req.Seen(s.id(o)) {
			for _, i := range s.tokens() {
				in[i] = true
			}
		}
	}
	return slices.DeleteFunc(all, func(s swap) bool {
		return o.on(s.settled+1).Before(req.Fresh) || req.Seen != nil && req.Seen(s.id(o)) || o.told(s, in)
	})
}

// told says a token of s is in, the ones a swap of these days was told of.
// A token that crashes past several and out of the top ten is one story. A
// new order of the first three places is told whatever came before it.
func (o order) told(s swap, in map[int]bool) bool {
	return o.stands(s) < 3 && slices.ContainsFunc(s.tokens(), func(i int) bool { return in[i] })
}
