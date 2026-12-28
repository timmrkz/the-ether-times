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

// What is news of the order, tried on every day of 2026 to 27 December: 19
// swaps, 9 of them in the top ten, and 12 still stood a week later. With the
// same short wait at every edge 11 of 20 were undone by then.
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

// A token is one of a site's list: its ticker in small letters, its market
// cap in dollars and its place, from 1.
type token struct {
	ticker, name string
	cap          float64
	place        int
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
// with no place, no market cap or a ticker of more than letters and digits
// is left out, and so is the smaller of two with one ticker.
func listedTokens(all []token) ([]token, error) {
	if len(all) > tokensMost {
		return nil, fmt.Errorf("it lists %d tokens, more than %d", len(all), tokensMost)
	}
	var out []token
	had := map[string]bool{}
	slices.SortStableFunc(all, func(a, b token) int { return cmp.Compare(a.place, b.place) })
	for _, t := range all {
		t.ticker, t.name = strings.ToLower(t.ticker), cleanName(t.name)
		if t.place < 1 || !(t.cap > 0) || t.cap > maxValue || !tickerOK.MatchString(t.ticker) || had[t.ticker] {
			continue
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
		out = append(out, token{ticker: c.Symbol, name: c.Name, cap: c.Cap, place: c.Rank})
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
	i := slices.IndexFunc(all, func(t token) bool { return t.ticker == ticker })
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

// An order is the market caps of tokens on days days in a row, the last of
// them the newest that closed: caps by the token and the day. A token whose
// closes are not known, or not of the token listed, known false, stands
// where it stands now on every day, so it moves nobody else's place, and
// no swap of it is told.
type order struct {
	tokens []token
	caps   [][]float64
	known  []bool
	first  time.Time
	days   int
}

// orderOf is the order of tokens on the ranksDays days to the newest that
// closed, by their closes. That is the day of the last three most of them
// have a close of, since a day's come one after the other.
func orderOf(list []token, of tokenCloses, today time.Time) order {
	on := map[time.Time]int{}
	for _, t := range list {
		for _, p := range of.caps[t.ticker] {
			on[p.At]++
		}
	}
	last := today.AddDate(0, 0, -1)
	for back := 2; back <= 3; back++ {
		if d := today.AddDate(0, 0, -back); on[d] > on[last] {
			last = d
		}
	}
	o := order{tokens: list, first: last.AddDate(0, 0, 1-ranksDays), days: ranksDays}
	for _, t := range list {
		caps := make([]float64, o.days)
		for _, p := range of.caps[t.ticker] {
			if i := int(p.At.Sub(o.first) / (24 * time.Hour)); i >= 0 && i < o.days {
				caps[i] = p.Value
			}
		}
		known := math.Abs(caps[o.days-1]/t.cap-1) <= sameToken
		for i := range caps {
			switch {
			case !known:
				caps[i] = t.cap
			case caps[i] == 0 && i > 0:
				caps[i] = caps[i-1]
			}
		}
		o.caps, o.known = append(o.caps, caps), append(o.known, known)
	}
	return o
}

// place is where the token i stood on the day d, from 1.
func (o order) place(i, d int) int {
	n := 1
	for j := range o.caps {
		if o.caps[j][d] > o.caps[i][d] {
			n++
		}
	}
	return n
}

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

// A swap is the token mover passing the token passed, both by their index.
// Before is the last day it stood the other way round, and settled the day
// from which it is told. Of a token that came among the largest, edge is
// how many those are, 10 or 20, 0 for one passing another inside the ten,
// out says that passed is the one that fell out for it, and only that
// falling out is the news, since mover was among them not long before.
type swap struct {
	mover, passed   int
	before, settled int
	edge            int
	out, only       bool
}

// A settling is what makes a new order stand: closes of it in a row, or
// one close at which it leads by over a share. is says the order holds on
// a day and lead by how much, nil for no such share.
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
	if s.lead != nil && s.lead(d) >= s.by {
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

// swaps is every swap of o that is news and settled, the highest place
// first.
func (o order) swaps() []swap {
	var out []swap
	last := o.days - 1
	for i := range o.tokens {
		if !o.known[i] || o.place(i, last) > 20 {
			continue
		}
		if s, ok := o.came(i, 10, settleTen, settleTenBy); ok {
			out = append(out, s)
			continue
		}
		if s, ok := o.came(i, 20, settleEdge, settleEdgeBy); ok {
			out = append(out, s)
			continue
		}
		if s, ok := o.passes(i); ok {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b swap) int { return cmp.Compare(o.place(a.mover, last), o.place(b.mover, last)) })
	return out
}

// passes is the token i passing another inside the top ten that stood
// above it for long, the largest it passed.
func (o order) passes(i int) (swap, bool) {
	last := o.days - 1
	place := o.place(i, last)
	if place > 10 {
		return swap{}, false
	}
	long, closes := inOrder, settleTen
	if place <= 3 {
		long, closes = inOrderTop, 1
	}
	best, found := swap{}, false
	for j := range o.tokens {
		if j == i || !o.known[j] {
			continue
		}
		over := settling{closes, settleTenBy, func(d int) bool { return o.above(i, j, d) }, func(d int) float64 { return o.caps[i][d]/o.caps[j][d] - 1 }}
		before, ok := o.lastNot(over.is)
		if !ok || !o.has(i, before-long+1) || o.place(i, before) > 10 || !over.news(before, long) {
			continue
		}
		settled, ok := over.after(before, o.days)
		if ok && (!found || o.above(j, best.passed, last)) {
			best, found = swap{mover: i, passed: j, before: before, settled: settled}, true
		}
	}
	return best, found
}

// came is the token i coming among the edge largest, when it was not one
// of them for long, or when the one that fell out for it was. Where not
// exactly one fell out, the swap is with the largest token left outside.
func (o order) came(i, edge, closes int, by float64) (swap, bool) {
	last := o.days - 1
	// How far a token stands inside is by the largest one outside.
	inside := settling{closes, by, func(d int) bool { return o.place(i, d) <= edge }, func(d int) float64 {
		most := 0.0
		for j := range o.tokens {
			if o.place(j, d) > edge {
				most = max(most, o.caps[j][d])
			}
		}
		return o.caps[i][d]/most - 1
	}}
	before, ok := o.lastNot(inside.is)
	if !ok || !o.has(i, before) {
		return swap{}, false
	}
	fresh := o.has(i, before-inOrder+1) && inside.news(before, inOrder)
	outside, fell := -1, []int{}
	for j := range o.tokens {
		if o.place(j, last) <= edge {
			continue
		}
		if outside < 0 || o.above(j, outside, last) {
			outside = j
		}
		if o.known[j] && o.place(j, before) <= edge {
			fell = append(fell, j)
		}
	}
	s := swap{mover: i, passed: outside, before: before, edge: edge, out: len(fell) == 1}
	if s.out {
		s.passed = fell[0]
	}
	if s.passed < 0 || !o.known[s.passed] {
		return swap{}, false
	}
	if fresh {
		s.settled, ok = inside.after(before, o.days)
		return s, ok
	}
	// The news is what fell out, from the day it did, whichever came for it.
	gone := settling{closes: closes, is: func(d int) bool { return o.place(s.passed, d) > edge }}
	if s.before, ok = o.lastNot(gone.is); !ok || !s.out || !gone.news(s.before, inOrder) {
		return swap{}, false
	}
	s.only = true
	s.settled, ok = gone.after(s.before, o.days)
	return s, ok
}

// has says the market cap of the token i is known on the day d. Coin
// Metrics takes some tokens in long after they began, and the first days
// it has of one say nothing of where it stood before.
func (o order) has(i, d int) bool { return d >= 0 && o.caps[i][d] > 0 }

// on is the day d of o.
func (o order) on(d int) time.Time { return o.first.AddDate(0, 0, d) }

// key names what the swap s is about, after its place.
func (s swap) key(o order) string {
	switch {
	case s.only:
		return fmt.Sprintf("%s-out-of-%d", o.tokens[s.passed].ticker, s.edge)
	case s.edge > 0:
		return fmt.Sprintf("%s-in-%d", o.tokens[s.mover].ticker, s.edge)
	}
	return o.tokens[s.mover].ticker + "-over-" + o.tokens[s.passed].ticker
}

// id is the ID of the swap s as a finding, by what it is about and the day
// it began, so it is one item however often it is read.
func (s swap) id(o order) string {
	sum := sha256.Sum256([]byte(tokens.Address + "\nrank\n" + s.key(o) + "\n" + o.on(s.before+1).Format(time.DateOnly)))
	return "data:" + hex.EncodeToString(sum[:12])
}

// doubted is why the swap s is not told, "" when both lists have the two
// tokens in its order now. second is CoinMarketCap's list.
func (s swap) doubted(o order, second []token) string {
	x, y := o.tokens[s.mover], o.tokens[s.passed]
	if x.cap <= y.cap || s.edge > 0 && (x.place > s.edge || y.place <= s.edge) {
		return fmt.Sprintf("CoinGecko has %s no longer past %s", x.title(), y.title())
	}
	a, hasA := byTicker(second, x.ticker)
	b, hasB := byTicker(second, y.ticker)
	switch {
	case !hasA || !hasB:
		return fmt.Sprintf("CoinMarketCap does not list both %s and %s", x.title(), y.title())
	case math.Abs(a.cap/x.cap-1) > sameToken || math.Abs(b.cap/y.cap-1) > sameToken:
		return fmt.Sprintf("CoinMarketCap counts %s or %s otherwise", x.title(), y.title())
	case a.cap <= b.cap:
		return fmt.Sprintf("CoinMarketCap has %s not past %s", x.title(), y.title())
	}
	return ""
}

// ranksStand is how strongly a swap stands out: a first place more than
// anything a chart does, the first three more than any other, and one at
// the edge of the top 20 least.
func ranksStand(place, edge int) float64 {
	switch {
	case place == 1:
		return 4
	case place <= 3:
		return 3
	case edge == 20:
		return 1.5
	}
	return 2
}

// item is the swap s as a finding, with what CoinMarketCap's list second
// has of both, and what history, their closes since 2019, says of when it
// was so last and of what moved, empty where it could not be read.
func (s swap) item(o order, second []token, history tokenCloses) store.Item {
	x, y := o.tokens[s.mover], o.tokens[s.passed]
	const by = " by market cap"
	first, crossed := o.on(s.before+1), o.on(s.before+1).Format("2 January 2006")
	largest := "the largest token"
	if x.place > 1 {
		largest = "the " + nth(x.place) + " largest token"
	}
	var title string
	var t strings.Builder
	switch {
	case s.edge == 0:
		title = fmt.Sprintf("%s passes %s to become %s%s", x.title(), y.title(), largest, by)
		fmt.Fprintf(&t, "%s has stood above %s%s since the close of %s.", x.full(), y.full(), by, crossed)
	case s.only:
		title = fmt.Sprintf("%s falls out of CoinGecko's top %d tokens%s, %s takes its place", y.title(), s.edge, by, x.title())
		fmt.Fprintf(&t, "%s has stood outside the %d largest tokens%s since the close of %s, and %s among them.", y.full(), s.edge, by, crossed, x.full())
	default:
		title = fmt.Sprintf("%s enters CoinGecko's top %d tokens%s", x.title(), s.edge, by)
		fmt.Fprintf(&t, "%s has stood among the %d largest tokens%s since the close of %s.", x.full(), s.edge, by, crossed)
		if s.out {
			title += ", " + y.title() + " falls out"
			fmt.Fprintf(&t, " %s fell out.", y.full())
		}
	}
	fmt.Fprintf(&t, " On CoinGecko %s is %s now with %s, and %s is %s with %s, %s less.", x.title(), nth(x.place), amount(x.cap, USD), y.title(), nth(y.place), amount(y.cap, USD), apart(x.cap, y.cap))
	if x.ticker == "eth" && x.place == 1 {
		t.WriteString(" Ethereum's community has long called this moment the flippening.")
	}
	t.WriteString(movedText(x, y, history, o.on(s.settled)))
	switch {
	case s.edge == 0:
		t.WriteString(beforeText(x, y, history, first))
	case s.only:
		fmt.Fprintf(&t, " %s closed outside them on %s of the %d days before.", y.title(), o.outside(s.passed, s.before, s.edge), inOrder)
	default:
		fmt.Fprintf(&t, " %s closed outside them on %s of the %d days before.", x.title(), o.outside(s.mover, s.before, s.edge), inOrder)
	}
	a, _ := byTicker(second, x.ticker)
	b, _ := byTicker(second, y.ticker)
	fmt.Fprintf(&t, " CoinMarketCap has the two in the same order, %s %s with %s and %s %s with %s", x.title(), nth(a.place), amount(a.cap, USD), y.title(), nth(b.place), amount(b.cap, USD))
	if a.place != x.place || b.place != y.place {
		t.WriteString(". It leaves some tokens out of its places that CoinGecko counts")
	}
	t.WriteString(".")
	return store.Item{
		ID:     s.id(o),
		Author: "Tokens by market cap",
		// A day closes at its end.
		At:      o.on(s.settled + 1),
		URL:     tokens.Address,
		Title:   title,
		Text:    t.String(),
		Kind:    "finding",
		Stands:  ranksStand(x.place, s.edge),
		Place:   tokens.fixed[0].Key() + "/" + s.key(o),
		Section: tokens.Section,
	}
}

// outside is on how many of the inOrder days to the day d the token i did
// not close among the edge largest, in words.
func (o order) outside(i, d, edge int) string {
	n := 0
	for e := d - inOrder + 1; e <= d; e++ {
		if o.place(i, e) > edge {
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

// movedText says how the market caps of x and y moved over the movedOver
// days to the day at, what their price and what their number of tokens did
// to it, and which of the two made the swap: "USDC actually grew so much,
// or BNB fell so much". It is "" where history does not say.
func movedText(x, y token, history tokenCloses, at time.Time) string {
	from := at.AddDate(0, 0, -movedOver)
	var said []string
	var moved [2]float64
	for i, t := range []token{x, y} {
		a, b := valueOn(history.caps[t.ticker], from), valueOn(history.caps[t.ticker], at)
		p, q := valueOn(history.prices[t.ticker], from), valueOn(history.prices[t.ticker], at)
		if a <= 0 || b <= 0 || p <= 0 || q <= 0 {
			return ""
		}
		moved[i] = b/a - 1
		said = append(said, fmt.Sprintf("%s went from %s to %s, %s, with its price %s and its supply %s", t.title(), amount(a, USD), amount(b, USD), wentBy(moved[i]), wentBy(q/p-1), wentBy((b/q)/(a/p)-1)))
	}
	way := func(c float64) int {
		switch {
		case c > still:
			return 1
		case c < -still:
			return -1
		}
		return 0
	}
	a, b := way(moved[0]), way(moved[1])
	why := ""
	switch {
	case a > 0 && b < 0:
		why = fmt.Sprintf(" So %s grew and %s fell.", x.title(), y.title())
	case a > 0 && b == 0:
		why = fmt.Sprintf(" So %s grew, and %s hardly moved.", x.title(), y.title())
	case a == 0 && b < 0:
		why = fmt.Sprintf(" So %s fell, and %s hardly moved.", y.title(), x.title())
	case a > 0 && moved[0] > moved[1]:
		why = fmt.Sprintf(" So both grew, %s more.", x.title())
	case a < 0 && moved[0] > moved[1]:
		why = fmt.Sprintf(" So both fell, %s more.", y.title())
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
	tickers := make([]string, len(list))
	for i, t := range list {
		tickers[i] = t.ticker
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
	var second []token
	had := map[string]bool{}
	for _, s := range o.swaps() {
		// Two tokens can have come for one that fell out.
		if had[s.id(o)] {
			continue
		}
		had[s.id(o)] = true
		if o.on(s.settled+1).Before(req.Fresh) || req.Seen != nil && req.Seen(s.id(o)) {
			continue
		}
		if second == nil {
			if doc, err = fetch(capLargest); err != nil {
				return nil, "", err
			}
			if second, err = parseCapTokens(doc); err != nil {
				return nil, "", fmt.Errorf("CoinMarketCap answered with no list the app can read: %w", err)
			}
		}
		if why := s.doubted(o, second); why != "" {
			doubt = why
			continue
		}
		// What the closes since 2019 say is told where they can be read.
		// The swap stands without it.
		history, _ := closed([]string{o.tokens[s.mover].ticker, o.tokens[s.passed].ticker}, historyFrom, true)
		items = append(items, s.item(o, second, history))
	}
	return items, doubt, nil
}
