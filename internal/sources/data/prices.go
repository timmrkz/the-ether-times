package data

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A site of prices is an exchange: its places are the assets it lists
// against the dollar that DefiLlama counts as Ethereum's, all of them
// read at every collection rather than walked, and each asset's daily
// closes kept on the site's map from the day it was listed, and its
// hourly closes of the last year where the exchange gives them, or as
// they come where it gives only its recent ones, see hours.go, so a
// collection asks only for the days it lacks. What stands out in them
// is told by the rules of a dashboard's numbers, read as prices are, see
// the decision record 2026-12-18-prices-read-from-exchanges.md.

// A venue is how an exchange is asked: the address of every product's
// last price, and of its list of products where the prices do not say
// it, read together into a quote for each asset by its symbol, the
// address of a product's daily candles over a span, and the most
// candles one call gives. The site's kind "price" reads the candles and
// names a product's page.
type venue struct {
	stats   string
	pairs   string
	quotes  func(stats, pairs []byte) (map[string]quote, error)
	candles func(product string, from, to time.Time) string
	most    int
	// older says the venue gives candles older than its newest most,
	// asked a call at a time back to the listing.
	older bool
	// opens is the address of what many products did today in one call:
	// the price each opened at, the close of yesterday, and its range of
	// the last 24 hours, and readTicks reads it by product. A day a
	// collection lacks then costs no call an asset. Nil for a venue that
	// has none.
	opens     func(products []string) string
	readTicks func(doc []byte) (map[string]tick, error)
	// hours is the address of a product's hourly candles from one hour
	// to another, most a call, for a venue whose hours are kept, see
	// growHours. Nil for a venue that keeps none.
	hours func(product string, from, to time.Time) string
	// recent says the venue gives only its newest most hours, as Kraken
	// does, so an asset's hours are asked only when its range of the
	// last 24 hours could hold a move that stands out or before the
	// hours kept run out, a few a collection, see venue.plan. Coinbase
	// gives a year, read back a little at each collection, see fill.go,
	// and its new hours asked with the day the daily closes lack.
	recent bool
	// every is the time kept between two calls, under the exchange's
	// limit of requests.
	every time.Duration
}

// A quote is an exchange's product of an asset against the dollar, its
// last price, and the dollars it traded in the last 24 hours.
type quote struct {
	product string
	last    float64
	volume  float64
}

// The addresses the asset list is read from: DefiLlama's protocols, its
// index of chains, its chains with their tokens, and its prices, beside
// ETHBEAT's list of layer 2s, ethbeatProjects.
const (
	llamaAll         = "https://api.llama.fi/protocols"
	llamaAllMost     = 32 << 20
	llamaChainTokens = "https://api.llama.fi/v2/chains"
	llamaPrices      = "https://coins.llama.fi/prices/current/"
)

// The assets, see ethereumAssets: an app's token counts once its protocol
// holds assetLeast, assetShare of it on Ethereum and the chains on it, and
// an asset is a venue's product of the same symbol only when their prices
// are within priceTolerance of each other. assetsMost is the most assets a
// venue reads.
const (
	assetLeast     = 100_000_000
	assetShare     = 0.5
	priceTolerance = 0.2
	assetsMost     = 200
)

// priceBar is how strongly a price's finding must stand out to be told:
// a move seen about once a year, or rarer, as Tim's proposal chose on 18
// December 2026, about one story in two days over 80 assets.
const priceBar = 2.5

// tokenOver is how much a token's price is told to stand out by less than
// it was found to, 7 days in powers of ten. Its rarity is counted in days,
// and a dashboard's in weeks, so a token's fall seen once a year stood at
// 2.6 beside a layer 2's transactions seen once in two years at 2.0. From
// 22 to 26 December 2026 four of the ten data stories the app queued were a
// price or a coin off its dollar, and the user rejected all four. ETH's own price, a coin off
// its dollar and a gap between exchanges are news by the day.
var tokenOver = math.Log10(week)

// pricesAtOnce is how many assets of a venue are read at once.
const pricesAtOnce = 4

// historyMost is the most calls an asset's daily history takes, 300 days
// each on Coinbase, back to 2015.
const historyMost = 14

// coinbase is Coinbase's exchange, read through its public API, which
// needs no key.
var coinbase = site{
	Address: "https://www.coinbase.com",
	Name:    "Coinbase",
	Section: "defi",
	// 1 and 3: ETH against bitcoin, see crosses. 2: coins held at a
	// dollar, see pegs.go. 4: only the layer 2s ETHBEAT lists too, see
	// layerTokens.
	version: 4,
	kinds: exchangeKinds(kind{
		address: func(product string) string {
			return coinbaseCandles(product, time.Time{}, time.Time{})
		},
		page:  coinbasePage,
		name:  func(name string) string { return name },
		unit:  Price,
		parse: parseCoinbaseCandles,
	}, true),
	kept: map[string]keep{
		llamaAll:        {most: llamaAllMost, cut: protocolsCut},
		llamaChains:     {most: llamaChainsMost, cut: assetsIndexCut},
		llamaStableList: {most: pegsMost, cut: pegsCut},
		ethbeatProjects: {most: sources.MaxAnswer, cut: runningCut},
	},
	venue: &venue{
		stats:   "https://api.exchange.coinbase.com/products/stats",
		quotes:  func(stats, _ []byte) (map[string]quote, error) { return coinbaseQuotes(stats) },
		candles: coinbaseCandles,
		hours:   coinbaseHours,
		most:    300,
		older:   true,
		// Coinbase allows 10 requests a second from one address, and
		// bursts of 15: 8 a second keep under it.
		every: time.Second / 8,
	},
}

// product is a product of an exchange against the dollar as the reader
// asks for it, AAVE-USD.
var product = regexp.MustCompile(`^[A-Z0-9]{1,15}-USD$`)

// crosses are the products against bitcoin that the reader reads on
// every exchange beside those against the dollar, as Tim asked on 18
// December 2026: ETH against bitcoin, named as Coinbase names it, so it
// is one subject on every exchange. They are places of the kind cross,
// so a build that knows no such kind drops them from the map rather than
// read them in dollars, and their moves are told by the rules of prices,
// in bitcoin.
var crosses = []store.Place{{Kind: "cross", Subject: "ETH-BTC", Name: "ETH/BTC", Page: geckoPage("ethereum") + "/btc"}}

// exchangeKinds is the kinds of an exchange whose products are read by
// k: its assets' prices, the crosses, in bitcoin, and, with pegs, the
// coins held at a dollar, see pegs.go.
func exchangeKinds(k kind, pegs bool) map[string]kind {
	cross := k
	cross.unit = PriceBTC
	out := map[string]kind{"price": k, "cross": cross}
	if pegs {
		out["peg"] = k
	}
	return out
}

// quoted is the asset a product is priced in, USD for ETH-USD and BTC
// for ETH-BTC.
func quoted(product string) string {
	_, q, _ := strings.Cut(product, "-")
	return q
}

func coinbaseCandles(product string, from, to time.Time) string {
	u := "https://api.exchange.coinbase.com/products/" + url.PathEscape(product) + "/candles?granularity=86400"
	if !from.IsZero() {
		u += "&start=" + from.UTC().Format(time.RFC3339) + "&end=" + to.UTC().Format(time.RFC3339)
	}
	return u
}

func coinbasePage(product string) string {
	base, q, _ := strings.Cut(product, "-")
	if q != "USD" {
		return "https://www.coinbase.com/converter/" + url.PathEscape(strings.ToLower(base)) + "/" + url.PathEscape(strings.ToLower(q))
	}
	return "https://www.coinbase.com/price/" + url.PathEscape(strings.ToLower(base))
}

// coinbaseQuotes reads Coinbase's last day of every product, the products
// against the dollar that traded, by their asset's symbol.
func coinbaseQuotes(doc []byte) (map[string]quote, error) {
	var v map[string]struct {
		Day struct {
			Last   string `json:"last"`
			Volume string `json:"volume"`
		} `json:"stats_24hour"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := map[string]quote{}
	for id, s := range v {
		if !product.MatchString(id) {
			continue
		}
		last, err1 := strconv.ParseFloat(s.Day.Last, 64)
		volume, err2 := strconv.ParseFloat(s.Day.Volume, 64)
		if err1 != nil || err2 != nil || !(last > 0) || last > maxValue || !(volume > 0) {
			continue
		}
		base, _, _ := strings.Cut(id, "-")
		out[base] = quote{product: id, last: last, volume: volume * last}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no product against the dollar")
	}
	return out, nil
}

// parseCoinbaseCandles reads Coinbase's candles, each [time, low, high,
// open, close, volume], into their closes.
func parseCoinbaseCandles(doc []byte) ([]point, error) {
	var rows [][]float64
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	points := make([]point, 0, len(rows))
	for _, r := range rows {
		if len(r) < 5 || r[0] != math.Trunc(r[0]) || math.Abs(r[0]) > 1e11 {
			return nil, errors.New("a candle is not a time and four prices")
		}
		points = append(points, point{At: time.Unix(int64(r[0]), 0).UTC(), Value: r[4]})
	}
	return checked(points)
}

// An asset is what DefiLlama counts as Ethereum's: its CoinGecko ID, its
// symbol and its name.
type asset struct {
	gecko, symbol, name string
}

// gecko is a CoinGecko ID as the reader asks DefiLlama for its price.
var gecko = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// symbolOK is a symbol the reader can ask an exchange for.
var symbolOK = regexp.MustCompile(`^[A-Z0-9]{1,15}$`)

// The categories of protocol whose token is no app's of Ethereum: an
// exchange's, a chain's and a bridge's, which other chains' money fills.
var notApps = []string{"CEX", "Chain", "Bridge", "Canonical Bridge", "Cross Chain Bridge"}

// tvlKinds are the parts of a protocol's TVL DefiLlama names beside its
// chains, which no chain holds.
var tvlKinds = []string{"staking", "pool2", "borrowed", "doublecounted", "liquidstaking", "vesting", "treasury", "offers", "dcAndLsOverlap"}

// protocolsCut is what the reader keeps of DefiLlama's protocols: each
// with assetLeast/10 or more locked, with its name, symbol, CoinGecko ID,
// parent, category and what it holds on each chain, about 200 KB of the
// 10 MB.
type cutProtocol struct {
	Name     string             `json:"name"`
	Symbol   string             `json:"symbol,omitempty"`
	Gecko    string             `json:"gecko_id,omitempty"`
	Parent   string             `json:"parentProtocol,omitempty"`
	Category string             `json:"category,omitempty"`
	Chains   map[string]float64 `json:"chainTvls"`
}

// A cutParent is a parent of protocols as the reader keeps it from
// DefiLlama's index: its ID, name, symbol and CoinGecko ID.
type cutParent struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Symbol string `json:"symbol,omitempty"`
	Gecko  string `json:"gecko_id,omitempty"`
}

// or is the string p points to, or none.
func or(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// protocolsCut cuts DefiLlama's protocols to what ethereumAssets reads.
func protocolsCut(doc []byte) ([]byte, error) {
	var v []struct {
		Name     string             `json:"name"`
		Symbol   *string            `json:"symbol"`
		Gecko    *string            `json:"gecko_id"`
		Parent   *string            `json:"parentProtocol"`
		Category *string            `json:"category"`
		TVL      float64            `json:"tvl"`
		Chains   map[string]float64 `json:"chainTvls"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		return nil, err
	}
	var out []cutProtocol
	for _, p := range v {
		if !(p.TVL >= assetLeast/10) || p.TVL > maxValue {
			continue
		}
		c := cutProtocol{Name: p.Name, Symbol: or(p.Symbol), Gecko: or(p.Gecko), Parent: or(p.Parent), Category: or(p.Category), Chains: map[string]float64{}}
		for name, tvl := range p.Chains {
			if !strings.Contains(name, "-") && !slices.Contains(tvlKinds, name) && tvl > 0 && tvl <= maxValue {
				c.Chains[name] = tvl
			}
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no protocol")
	}
	return json.Marshal(out)
}

// assetsIndexCut is what the reader of prices keeps of DefiLlama's index
// of everything it lists: the chains on Ethereum, as llamaChainsCut keeps
// them, and every parent of protocols with a symbol and a CoinGecko ID.
func assetsIndexCut(doc []byte) ([]byte, error) {
	chains, err := llamaChainsCut(doc)
	if err != nil {
		return nil, err
	}
	var v struct {
		Parents []struct {
			ID     string  `json:"id"`
			Name   string  `json:"name"`
			Symbol *string `json:"symbol"`
			Gecko  *string `json:"gecko_id"`
		} `json:"parentProtocols"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		return nil, err
	}
	var out struct {
		Chains  json.RawMessage `json:"chainCoingeckoIds"`
		Parents []cutParent     `json:"parentProtocols"`
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal(chains, &c); err != nil {
		return nil, err
	}
	out.Chains = c["chainCoingeckoIds"]
	for _, p := range v.Parents {
		if or(p.Gecko) != "" && or(p.Symbol) != "" {
			out.Parents = append(out.Parents, cutParent{ID: p.ID, Name: p.Name, Symbol: or(p.Symbol), Gecko: or(p.Gecko)})
		}
	}
	return json.Marshal(out)
}

// ethereumAssets is every asset DefiLlama counts as Ethereum's, by its
// CoinGecko ID: ETH, the token of each app, a protocol or its parent,
// with assetLeast or more locked, assetShare of it on Ethereum and the
// chains on it, and the token of each chain on Ethereum that ETHBEAT lists
// too, see layerTokens. protocols is the cut of its protocols, config its
// index of chains, chains its chains with their tokens, and projects
// ETHBEAT's layer 2s and 3s.
func ethereumAssets(protocols, config, chains, projects []byte) (map[string]asset, error) {
	on, err := sources.ParseChains(config)
	if err != nil {
		return nil, err
	}
	var v []cutProtocol
	if err := decode(protocols, &v); err != nil {
		return nil, err
	}
	var index struct {
		Parents []cutParent `json:"parentProtocols"`
	}
	if err := decode(config, &index); err != nil {
		return nil, err
	}
	layers, err := layerTokens(projects)
	if err != nil {
		return nil, err
	}
	parents := map[string]cutParent{}
	for _, p := range index.Parents {
		parents[p.ID] = p
	}
	type held struct {
		all, eth float64
		asset    asset
	}
	apps := map[string]*held{}
	for _, p := range v {
		if slices.Contains(notApps, p.Category) {
			continue
		}
		a, key := asset{gecko: p.Gecko, symbol: p.Symbol, name: p.Name}, "protocol:"+p.Name
		if par, ok := parents[p.Parent]; ok && p.Parent != "" {
			a, key = asset{gecko: par.Gecko, symbol: par.Symbol, name: par.Name}, "parent:"+par.ID
		}
		h := apps[key]
		if h == nil {
			h = &held{asset: a}
			apps[key] = h
		}
		for chain, tvl := range p.Chains {
			h.all += tvl
			if _, ok := slices.BinarySearch(on, chain); ok {
				h.eth += tvl
			}
		}
	}
	out := map[string]asset{"ethereum": {gecko: "ethereum", symbol: "ETH", name: "Ether"}}
	add := func(a asset) {
		a.symbol = strings.ToUpper(strings.TrimSpace(a.symbol))
		a.name = cleanName(a.name)
		if _, ok := out[a.gecko]; ok || !gecko.MatchString(a.gecko) || !symbolOK.MatchString(a.symbol) || a.name == "" || len(out) >= assetsMost {
			return
		}
		out[a.gecko] = a
	}
	for _, key := range slices.Sorted(maps.Keys(apps)) {
		if h := apps[key]; h.all >= assetLeast && h.eth >= assetShare*h.all {
			add(h.asset)
		}
	}
	var tokens []struct {
		Name   string  `json:"name"`
		Gecko  *string `json:"gecko_id"`
		Symbol *string `json:"tokenSymbol"`
	}
	if err := decode(chains, &tokens); err != nil {
		return nil, err
	}
	for _, c := range tokens {
		if _, ok := slices.BinarySearch(on, c.Name); ok && c.Name != "Ethereum" && c.Gecko != nil && c.Symbol != nil && layers(c.Name, *c.Symbol) {
			add(asset{gecko: *c.Gecko, symbol: *c.Symbol, name: c.Name})
		}
	}
	return out, nil
}

// layerTokens reads ETHBEAT's layer 2s and 3s, projects, and says whether
// one of them that still runs has the token symbol of the chain name:
// ETHBEAT names it as the project's own or as what its fees are paid in, or
// it lists the chain and the token bears the chain's name, as MegaETH's
// MEGA does.
//
// DefiLlama alone is not enough. On 26 December 2026 it still had Movement
// as a layer 2, a chain of its own by then, and its token's jump of 42 %
// stood in Queued: "Nothing should be ranked high or even collected in the
// first place that is not about Ethereum". It names an exchange's token,
// Bitget's, as Morph's too, and the tokens of a dozen layer 2s that ended.
func layerTokens(projects []byte) (func(name, symbol string) bool, error) {
	v, err := readEthbeatProjects(projects)
	if err != nil {
		return nil, fmt.Errorf("ETHBEAT's layer 2s: %w", err)
	}
	fold := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	tokens, names := map[string]bool{}, map[string]bool{}
	for _, p := range v {
		if !p.running() {
			continue
		}
		names[fold(p.Name)] = true
		for _, t := range slices.Concat(p.Gas, p.Associated) {
			tokens[fold(t)] = true
		}
	}
	return func(name, symbol string) bool {
		name, symbol = fold(name), fold(symbol)
		return symbol != "" && (tokens[symbol] || strings.HasPrefix(name, symbol) && (names[name] || names[symbol]))
	}, nil
}

// parseLlamaPrices reads DefiLlama's current prices, by CoinGecko ID.
func parseLlamaPrices(doc []byte) (map[string]float64, error) {
	var v struct {
		Coins map[string]struct {
			Price float64 `json:"price"`
		} `json:"coins"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for id, c := range v.Coins {
		if g, ok := strings.CutPrefix(id, "coingecko:"); ok && c.Price > 0 && c.Price <= maxValue {
			out[g] = c.Price
		}
	}
	return out, nil
}

// remapPrices reads the venue's places again: every asset DefiLlama
// counts as Ethereum's that the venue lists against the dollar at a
// price within priceTolerance of DefiLlama's, so a token that shares
// its symbol with another is never read for it. Each place already on
// the map keeps when it was visited. It asks for answers through fetch.
func (st site) remapPrices(fetch func(address string) ([]byte, error), m *store.Map, briefs int) error {
	var docs [7][]byte
	stables := ""
	if _, ok := st.kinds["peg"]; ok {
		stables = llamaStableList
	}
	// Without DefiLlama's stablecoins the assets are still mapped, and
	// the coins the map had are kept, see below.
	var stablesErr error
	for i, address := range []string{llamaAll, llamaChains, llamaChainTokens, st.venue.stats, st.venue.pairs, stables, ethbeatProjects} {
		if address == "" {
			continue
		}
		doc, err := fetch(address)
		if err != nil && address == stables {
			stablesErr = err
			continue
		}
		if err != nil {
			return fmt.Errorf("the assets of %s could not be read: %w", st.Name, err)
		}
		docs[i] = doc
	}
	assets, err := ethereumAssets(docs[0], docs[1], docs[2], docs[6])
	if err != nil {
		return fmt.Errorf("Ethereum's assets could not be read: %w", err)
	}
	quotes, err := st.venue.quotes(docs[3], docs[4])
	if err != nil {
		return fmt.Errorf("%s's prices could not be read: %w", st.Name, err)
	}
	var listed []asset
	for _, id := range slices.Sorted(maps.Keys(assets)) {
		if _, ok := quotes[assets[id].symbol]; ok {
			listed = append(listed, assets[id])
		}
	}
	ids := make([]string, len(listed))
	for i, a := range listed {
		ids[i] = "coingecko:" + a.gecko
	}
	doc, err := fetch(llamaPrices + strings.Join(ids, ","))
	if err != nil {
		return fmt.Errorf("DefiLlama's prices could not be read: %w", err)
	}
	llamas, err := parseLlamaPrices(doc)
	if err != nil {
		return fmt.Errorf("DefiLlama's prices could not be read: %w", err)
	}
	known := map[string]store.Place{}
	for _, p := range m.Places {
		known[p.Key()] = p
	}
	var places []store.Place
	for _, a := range listed {
		q, want := quotes[a.symbol], llamas[a.gecko]
		if !(want > 0) || math.Abs(q.last/want-1) > priceTolerance {
			continue
		}
		p := store.Place{Kind: "price", Subject: q.product, Name: a.symbol, Page: geckoPage(a.gecko)}
		if old, ok := known[p.Key()]; ok {
			p.Seen, p.Visited, p.Failed = old.Seen, old.Visited, old.Failed
		}
		places = append(places, p)
	}
	if len(places) == 0 {
		return fmt.Errorf("%s lists none of Ethereum's assets", st.Name)
	}
	var added []store.Place
	if _, ok := st.kinds["cross"]; ok {
		added = slices.Clone(crosses)
	}
	if stables != "" {
		pegs, err := pegPlaces(docs[5], quotes, func(product string) bool {
			_, ok := known[store.Place{Kind: "peg", Subject: product}.Key()]
			return ok
		})
		if stablesErr != nil || err != nil {
			stablesErr = fmt.Errorf("DefiLlama's stablecoins could not be read, so the coins mapped before are kept: %w", errors.Join(stablesErr, err))
			pegs = nil
			for _, p := range m.Places {
				if p.Kind == "peg" {
					pegs = append(pegs, p)
				}
			}
		}
		added = append(added, pegs...)
	}
	for _, p := range added {
		// A product read as an asset is read once.
		if slices.ContainsFunc(places, func(q store.Place) bool { return q.Subject == p.Subject }) {
			continue
		}
		if old, ok := known[p.Key()]; ok {
			p.Seen, p.Visited, p.Failed = old.Seen, old.Visited, old.Failed
		}
		places = append(places, p)
	}
	slices.SortFunc(places, func(a, b store.Place) int { return cmp.Compare(a.Name, b.Name) })
	m.Places, m.Unread, m.Mapped, m.Unmapped, m.Version = places, nil, briefs, "", st.version
	if stablesErr != nil {
		m.Unmapped = short(stablesErr.Error())
	}
	return nil
}

// grow is the daily closes of product kept, with the days up to the one
// before today it lacks, asked of the venue through fetch from the day
// after its last, and up to back calls further into its history: for
// none kept back from today, or back from the first kept while kept is
// not Whole, until the venue has no older ones. A day that closed is
// final, so a day kept is never asked again. known is the closes of days
// already known by the day, the price a product opened at today, which
// is yesterday's close, or the close of a day's last hour: when it holds
// every day lacking, nothing is asked for them. With none kept and no
// call back, the series of none. A call back that fails gives what was
// read with its error, so the next collection goes on from it.
func (v venue) grow(fetch func(address string) ([]byte, error), k kind, product string, kept store.Series, known map[time.Time]float64, today time.Time, back int) (store.Series, error) {
	end := today.AddDate(0, 0, -1)
	var points []point
	for i, x := range kept.Values {
		points = append(points, point{At: kept.Day(i), Value: x})
	}
	if n := len(kept.Values); n > 0 && !kept.Day(n).After(end) {
		var add []point
		for d := kept.Day(n); !d.After(end); d = d.AddDate(0, 0, 1) {
			c := known[d]
			if !(c > 0) {
				add = nil
				break
			}
			add = append(add, point{At: d, Value: c})
		}
		points = append(points, add...)
		// A call asks for at most most days, both ends counted.
		for from := kept.Day(n); add == nil && !from.After(end); from = from.AddDate(0, 0, v.most) {
			to := from.AddDate(0, 0, v.most-1)
			if to.After(end) {
				to = end
			}
			got, err := v.span(fetch, k, product, from, to)
			if err != nil && !errors.Is(err, errNoSeries) {
				return store.Series{}, err
			}
			points = append(points, got...)
		}
	}
	// A venue that gives only its recent days has nothing older than
	// what it gave.
	partial := !kept.Whole && (v.older || len(kept.Values) == 0)
	if len(kept.Values) == 0 {
		if back == 0 {
			return store.Series{Unit: k.unit}, nil
		}
		partial = true
	}
	to := today
	if len(kept.Values) > 0 {
		to = kept.First.AddDate(0, 0, -1)
	}
	var failed error
	for ; partial && back > 0; back-- {
		from := to.AddDate(0, 0, 1-v.most)
		got, err := v.span(fetch, k, product, from, to)
		if errors.Is(err, errNoSeries) {
			partial = false
			break
		}
		if err != nil {
			if len(points) > 0 {
				failed = err
				break
			}
			return store.Series{}, err
		}
		points = append(points, got...)
		if !v.older || len(got) < v.most/2 || from.Before(firstDay) {
			partial = false
		}
		to = from.AddDate(0, 0, -1)
	}
	points = slices.DeleteFunc(points, func(p point) bool { return !p.At.Before(today) })
	if len(points) == 0 {
		return store.Series{}, errNoSeries
	}
	s := Daily(points, k.unit)
	s.Whole = !partial
	return s, failed
}

// opened says the venue's one call for many products gives what the
// asset p lacks today: on a venue that keeps its recent hours, every
// asset at every collection, for the range of its last 24 hours, and on
// any other an asset whose kept days end the day before yesterday and
// whose hours are not kept, since hours kept give the day by themselves,
// with the close the exchange's chart shows.
func (v venue) opened(p store.Place, kept map[string]store.Series, today time.Time) bool {
	if v.opens == nil {
		return false
	}
	if v.recent {
		return true
	}
	s := kept[p.Key()]
	if n := len(s.Values); n == 0 || !s.Day(n).Equal(today.AddDate(0, 0, -1)) {
		return false
	}
	return v.hours == nil || len(kept[hoursKey(p)].Values) == 0
}

// grew says a read of a series brought something: more values, older
// ones, or that it is whole.
func grew(before, after store.Series) bool {
	return len(after.Values) != len(before.Values) || !after.First.Equal(before.First) || after.Whole != before.Whole
}

// span is the venue's candles of product from one day to another, held
// to the days asked.
func (v venue) span(fetch func(address string) ([]byte, error), k kind, product string, from, to time.Time) ([]point, error) {
	doc, err := fetch(v.candles(product, from, to))
	if err != nil {
		return nil, err
	}
	got, err := k.parse(doc)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(got, func(p point) bool { return p.At.Before(from) || p.At.After(to) }), nil
}

// ticked is what each product of places did today, from the venue's one
// call for many: the price it opened at and its range of the last 24
// hours, for the products it gives what they lack, see venue.opened.
// None when the venue has no such call, no product needs it, or the
// call failed: each asset then asks for its candles. stale is true when
// the venue answered but refused the list, which Kraken does whole for
// one pair it no longer knows, so the map is read again at the next
// collection and the pair left out.
func (st site) ticked(fetch func(address string) ([]byte, error), places []store.Place, kept map[string]store.Series, today time.Time) (ticks map[string]tick, stale bool) {
	v := st.venue
	if v.opens == nil {
		return nil, false
	}
	var products []string
	for _, p := range places {
		if v.opened(p, kept, today) {
			products = append(products, p.Subject)
		}
	}
	if len(products) == 0 {
		return nil, false
	}
	doc, err := fetch(v.opens(products))
	if err != nil {
		return nil, false
	}
	ticks, err = v.readTicks(doc)
	if err != nil {
		return nil, true
	}
	return ticks, false
}

// A pacer keeps every calls of a venue apart: each call takes the next
// free moment and waits for it, however many ask at once. Each asker
// brings its own clock and its own way of waiting.
type pacer struct {
	mu    sync.Mutex
	next  time.Time
	every time.Duration
}

// take waits through wait for the next free moment of p, by the clock
// now.
func (p *pacer) take(ctx context.Context, now func() time.Time, wait func(ctx context.Context, d time.Duration) error) error {
	p.mu.Lock()
	t := now()
	at := p.next
	if at.Before(t) {
		at = t
	}
	p.next = at.Add(p.every)
	p.mu.Unlock()
	if d := at.Sub(t); d > 0 {
		return wait(ctx, d)
	}
	return ctx.Err()
}

// pacers is a pacer for each exchange's host, which every site that asks
// the host takes its turn from, so a venue and the gaps between venues,
// read side by side, keep under the host's limit together.
type pacers struct {
	mu sync.Mutex
	by map[string]*pacer
	// words is the addresses of CoinGecko's pages, asked for once for
	// every exchange, see gecko.go.
	words geckoWords
}

// live is the pacers of every reader of the app's own, see Reader.paced.
var live = &pacers{}

// pacers is the pacers r takes its turns from.
func (r Reader) pacers() *pacers {
	switch {
	case r.paced != nil:
		return r.paced
	case r.Wait == nil:
		return live
	}
	return &pacers{}
}

// get is the pacer of host, every apart, made the first time it is
// asked for.
func (ps *pacers) get(host string, every time.Duration) *pacer {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if p, ok := ps.by[host]; ok {
		return p
	}
	p := &pacer{every: every}
	if ps.by == nil {
		ps.by = map[string]*pacer{}
	}
	ps.by[host] = p
	return p
}

// fetch asks an address of one of the venues, each at its host's pace,
// any other at once. Once a venue's host says its limit of requests is
// spent, it is asked nothing more by this fetch, a collection's read,
// since an exchange bans an address for longer each time it is asked on,
// as Binance does. asked counts what it asks.
func (ps *pacers) fetch(ctx context.Context, r Reader, asked *calls, venues ...*venue) func(address string) ([]byte, error) {
	every := map[string]time.Duration{}
	for _, v := range venues {
		if u, err := url.Parse(v.stats); err == nil {
			every[u.Host] = v.every
		}
	}
	now, wait := r.now, r.Wait
	if wait == nil {
		now, wait = time.Now, sleep
	}
	var mu sync.Mutex
	limited := map[string]error{}
	return func(address string) ([]byte, error) {
		u, err := url.Parse(address)
		if err != nil {
			return nil, err
		}
		e, paced := every[u.Host]
		if paced {
			mu.Lock()
			err := limited[u.Host]
			mu.Unlock()
			if err != nil {
				return nil, err
			}
			if err := ps.get(u.Host, e).take(ctx, now, wait); err != nil {
				return nil, err
			}
		}
		ans, err := asked.fetch(ctx, r.Client, sources.Call{Address: address})
		if paced && errors.Is(err, sources.ErrLimited) {
			mu.Lock()
			limited[u.Host] = err
			mu.Unlock()
		}
		return ans.Body, err
	}
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// readPrices reads every asset of the venue st: its map again from
// DefiLlama and the venue every remap briefs, then each asset's days it
// lacks, and what stands out in them from a day before since on.
func (r Reader) readPrices(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	now := r.now()
	asked := &calls{}
	m.Kept, m.Series, m.Ranges = maps.Clone(m.Kept), maps.Clone(m.Series), maps.Clone(m.Ranges)
	if m.Series == nil {
		m.Series = map[string]store.Series{}
	}
	if m.Mapped < 0 || req.Briefs-m.Mapped >= remap || m.Version < st.version || pagesLost(m) {
		// The map's answers are asked one after another here, so the
		// lock get takes on what the map keeps is only ever this one's.
		var mu sync.Mutex
		fetch := func(address string) ([]byte, error) { return st.get(ctx, r.Client, asked, &m, &mu, now, address) }
		if err := st.remap(fetch, &m, req.Briefs); err != nil {
			if ctx.Err() != nil || len(m.Places) == 0 {
				return sources.Result{}, err
			}
			m.Unmapped = short(err.Error())
		}
	}
	// Only the assets on the map are kept.
	for key := range m.Series {
		if !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == key || hoursKey(p) == key }) {
			delete(m.Series, key)
		}
	}
	for key := range m.Ranges {
		if !slices.ContainsFunc(m.Places, func(p store.Place) bool { return p.Key() == key }) {
			delete(m.Ranges, key)
		}
	}
	// Keeping every asset up to date for a day takes the one call for
	// many products and a call an asset, and is never cut.
	asked.start(req.Calls)
	asked.atLeast(len(m.Places) + 1)
	fetch := r.pacers().fetch(ctx, r, asked, st.venue)
	today := now.UTC().Truncate(24 * time.Hour)
	// The day Since falls on closes after it: its move is the window's.
	from := req.Since.UTC().Truncate(24 * time.Hour)
	ticks, stale := st.ticked(fetch, m.Places, m.Series, today)
	if stale {
		m.Mapped = -1
	}
	if st.venue.recent {
		if m.Ranges == nil {
			m.Ranges = map[string]store.Range{}
		}
		for _, p := range m.Places {
			if r := ranged(m.Ranges[p.Key()], ticks[p.Subject], now); !r.From.IsZero() {
				m.Ranges[p.Key()] = r
			}
		}
	}
	v := st.venue
	// The map, its remap and the tickers were read in the room too, so
	// what they took is not the fill's.
	keep := v.keep(m.Places, m.Series, m.Ranges, now)
	left := v.room(m.Places, m.Series, today, req.Room.Left(), len(keep))
	type read struct {
		series, hours store.Series
		// hoursRead says the hours of a venue that gives only its recent
		// ones were read, so its range starts again.
		hoursRead bool
		found     []found
		err       error
	}
	got := make([]read, len(m.Places))
	// each does work for every place in its turn, pricesAtOnce at a time.
	// spent says the read's cut-off was, as the turn was given, see begun.
	each := func(work func(i int, p store.Place, spent bool)) {
		var wg sources.Group
		at := make(chan struct{}, pricesAtOnce)
		for _, i := range turns(m.Places) {
			at <- struct{}{}
			spent := asked.spent()
			wg.Go(func() {
				defer func() { <-at }()
				work(i, m.Places[i], spent)
			})
		}
		wg.Wait()
	}
	// First what keeps every asset up to date: the days it lacks, on
	// Coinbase with the hours since the last kept, asked with the day the
	// daily closes lack, so a collection later the same day asks nothing.
	// Hours that could not be read leave the days to their own call. An
	// asset that lacks many days asks many calls, after weeks without a
	// Collect, so once the read's cut-off is spent the rest are left as
	// they are for the next collection, see calls.
	each(func(i int, p store.Place, spent bool) {
		k := st.kinds[p.Kind]
		fetch := begun(spent, fetch)
		known := map[time.Time]float64{}
		if o := ticks[p.Subject].open; o > 0 {
			known[today.AddDate(0, 0, -1)] = o
		}
		h, kept := m.Series[hoursKey(p)], m.Series[p.Key()]
		lacks := len(kept.Values) > 0 && !kept.Day(len(kept.Values)).After(today.AddDate(0, 0, -1))
		if v.hours != nil && !v.recent && lacks && len(h.Values) > 0 {
			grown, err := v.growHours(fetch, k, p.Subject, h, now, 0)
			if err == nil {
				maps.Copy(known, dayCloses(grown))
				if o := ticks[p.Subject].open; o > 0 {
					known[today.AddDate(0, 0, -1)] = o
				}
			}
			if len(grown.Values) > 0 {
				h = grown
			}
		}
		s, err := v.grow(fetch, k, p.Subject, kept, known, today, 0)
		got[i] = read{series: s, hours: h, err: err}
	})
	// Then the recent hours a venue will not give for long, see keep, and
	// what is missing, as many calls as fit in the room, planned
	// again with the calls a round left, since an asset's history may
	// end before the calls planned for it. What failed, or read nothing
	// new, is not asked again at this collection, so a round always
	// asks less than the one before, and one call that fails costs one
	// call.
	//
	// The fill ends with the room too, see sources.Room: a call it would
	// ask after the room is over is not made, but for the first, so the
	// history fills with no room as well. The calls of one asset are asked one after
	// another, so once few assets are left to fill they take the time
	// the exchange takes to answer, longer than its pace.
	skip := map[string]bool{}
	for i, p := range m.Places {
		if got[i].err != nil {
			skip[p.Key()], skip[hoursKey(p)] = true, true
		}
	}
	var mu sync.Mutex
	// ask reads what plan has for each asset, back or on from what was
	// read of it, through get.
	ask := func(plan map[string]fill, get func(address string) ([]byte, error)) {
		each(func(i int, p store.Place, _ bool) {
			k := st.kinds[p.Kind]
			f := plan[p.Key()]
			done := func(key string, before, after store.Series, err error) {
				if err != nil || !grew(before, after) {
					mu.Lock()
					skip[key] = true
					mu.Unlock()
				}
			}
			if f.hours > 0 {
				// What a failed call left read is kept, and the next
				// collection goes on from it.
				grown, err := v.growHours(get, k, p.Subject, got[i].hours, now, f.hours)
				done(hoursKey(p), got[i].hours, grown, err)
				if len(grown.Values) > 0 {
					got[i].hours, got[i].hoursRead = grown, v.recent
				}
			}
			if f.days > 0 {
				s, err := v.grow(get, k, p.Subject, got[i].series, nil, today, f.days)
				done(p.Key(), got[i].series, s, err)
				if len(s.Values) > 0 {
					got[i].series = s
				} else if err != nil && !errors.Is(err, sources.ErrRoomOver) && len(got[i].series.Values) == 0 {
					got[i].err = err
				}
			}
		})
	}
	// The recent hours that would be lost are no work that can wait, so
	// they are read before the room is filled.
	maps.DeleteFunc(keep, func(key string, _ fill) bool { return skip[key] })
	ask(keep, fetch)
	// They are counted, being the exchange's own upkeep, but asked after
	// what the cut-off is on, so they are never cut. The history filled
	// below is neither counted nor cut: its bound is the room, time the
	// slowest source takes anyway, and counted it would raise what the
	// exchange usually asks.
	calls := int(asked.made.Load())
	req.Room.Fill(func() {
		for first := true; ctx.Err() == nil && (first || req.Room.Left() > 0); first = false {
			held := maps.Clone(m.Series)
			for i, p := range m.Places {
				held[p.Key()], held[hoursKey(p)] = got[i].series, got[i].hours
			}
			plan := v.plan(m.Places, held, m.Ranges, now, left, first, skip)
			if len(plan) == 0 {
				break
			}
			var used atomic.Int64
			ask(plan, func(address string) ([]byte, error) {
				if !req.Room.Take() {
					return nil, sources.ErrRoomOver
				}
				used.Add(1)
				return fetch(address)
			})
			if left -= int(used.Load()); left <= 0 {
				break
			}
		}
	})
	// Then what stands out, in each asset read, and for a token only what
	// is its own rather than the market's, see market.go.
	var days, hours market
	for i, p := range m.Places {
		if p.Kind == "price" && got[i].err == nil {
			days = append(days, upTo(got[i].series, today, ticks[p.Subject].last))
			hours = append(hours, got[i].hours)
		}
	}
	// held is how many tokens have a finding that is the market's alone,
	// and quietly ETH's own when it stands out less than priceBar.
	var held atomic.Int64
	quietly := make([][]found, len(m.Places))
	each(func(i int, p store.Place, _ bool) {
		s, h := got[i].series, got[i].hours
		if got[i].err != nil || len(s.Values) == 0 {
			return
		}
		told := hoursFrom(m.Series[hoursKey(p)], req.Since, req.Fresh)
		k := st.kinds[p.Kind]
		page := k.page(p.Subject)
		ser := series{Address: page, Name: k.name(p.Name), About: p.Name, Page: cmp.Or(p.Page, page), Unit: k.unit}
		seen := func(id string) bool { return req.Seen != nil && req.Seen(id) }
		// A coin held at a dollar is news for how far it is from it.
		if p.Kind == "peg" {
			if f, ok := pegFound(s, h, from, told, ser, st.Name, seen); ok {
				f.item.Place, f.item.Section = p.Key(), st.Section
				got[i].found = []found{f}
			}
			return
		}
		// One finding an asset, the day's or the hours', whichever
		// stands out more, so one asset never takes two of the few a
		// collection keeps.
		var best *found
		token, eth := p.Kind == "price" && p.Name != marketAsset, p.Kind == "price" && p.Name == marketAsset
		stands, bar, marketOnly := 0.0, priceBar, false
		if eth {
			bar = 0
		}
		// not says a finding that stands out so far is not to be told.
		not := func(own bool, id string, stands float64) bool {
			if seen(id) {
				return true
			}
			marketOnly = marketOnly || !own && stands >= priceBar
			return !own
		}
		// A history still being read could tell a record or a round
		// number it is not, so its days tell nothing until it is whole.
		if f, ok := strongest(s, from, prices, func(f Finding) bool {
			// A round number is dated the day before the first one read.
			return f.Day.Before(req.Fresh) || not(!token || days.ownDays(f), f.Item(ser).ID, f.stands(0))
		}); ok && s.Whole && f.stands(0) >= bar {
			stands = f.stands(0)
			best = &found{item: f.Item(ser), weight: ruleWeight[f.Rule], claim: f.claim(ser.Page)}
			if p.Kind == "price" {
				a, b := f.span()
				best.item.Text += days.said(st.Name, a, b)
			}
		}
		if mv, ok := strongestHour(h, told, func(m hourMove) bool {
			return not(!token || hours.ownHours(m, days), m.item(ser, st.Name, s).ID, m.stands())
		}); ok && mv.stands() >= bar && (best == nil || mv.stands() > stands) {
			stands = mv.stands()
			best = &found{item: mv.item(ser, st.Name, s), weight: ruleWeight[RuleMove], claim: mv.claim(ser.Page)}
			if p.Kind == "price" {
				a, b := mv.span()
				best.item.Text += hours.said(st.Name, a, b)
			}
		}
		if best != nil {
			best.item.Place, best.item.Section = p.Key(), st.Section
			if stands < priceBar {
				quietly[i] = []found{*best}
				return
			}
			got[i].found = []found{*best}
		}
		if best == nil && marketOnly {
			held.Add(1)
		}
	})
	if held.Load() >= marketHeld {
		for i, f := range quietly {
			got[i].found = append(got[i].found, f...)
		}
	}
	// What one exchange's closes say is told once the price of all markets
	// says it too.
	var claimed []*found
	for i, p := range m.Places {
		for j := range got[i].found {
			// ETH in bitcoin has no price of all markets of its own.
			if p.Kind == "cross" {
				got[i].found[j].claim = nil
			}
			claimed = append(claimed, &got[i].found[j])
		}
	}
	unproved := prove(fetch, claimed)
	if err := ctx.Err(); err != nil {
		return sources.Result{}, err
	}
	var all []found
	var failed []error
	visits := []sources.Visit{}
	cut := false
	for i := range m.Places {
		p := &m.Places[i]
		if errors.Is(got[i].err, errCallsSpent) {
			cut = true
			continue
		}
		p.Seen, p.Visited, p.Failed = req.Briefs, true, ""
		v := sources.Visit{Place: p.Key(), Name: p.Name}
		if err := got[i].err; err != nil {
			p.Failed = short(err.Error())
			v.Failed = p.Failed
			failed = append(failed, fmt.Errorf("%s: %w", p.Name, err))
		} else {
			if s := got[i].series; len(s.Values) > 0 {
				m.Series[p.Key()] = s
			}
			if h := got[i].hours; len(h.Values) > 0 {
				m.Series[hoursKey(*p)] = h
				// The range starts again from where the hours read end.
				if got[i].hoursRead {
					m.Ranges[p.Key()] = rangeFrom(h, ticks[p.Subject], now)
				}
			}
			for _, f := range got[i].found {
				if v.Unproved = unproved[f.item.ID]; v.Unproved == "" {
					v.Findings++
					if p.Kind == "price" && p.Name != marketAsset {
						f.item.Stands -= tokenOver
					}
					all = append(all, f)
				}
			}
		}
		visits = append(visits, v)
	}
	if len(failed) > 0 && len(failed) == len(visits) {
		return sources.Result{Map: &m, Walk: visits, Calls: calls}, errors.Join(failed...)
	}
	slices.SortStableFunc(all, func(a, b found) int { return cmp.Compare(b.item.Stands, a.item.Stands) })
	res := sources.Result{Map: &m, Walk: visits, Calls: calls, More: cut}
	for _, f := range all {
		res.Items = append(res.Items, f.item)
	}
	return res, nil
}
