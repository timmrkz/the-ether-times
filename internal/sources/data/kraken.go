package data

import (
	"encoding/json"
	"errors"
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

// kraken is Kraken's exchange, read through its public API, which needs
// no key. It gives only an asset's newest 720 daily candles, about two
// years, so its history starts there, and its newest 720 hourly ones,
// 30 days, so its hours are kept as they come, see venue.plan. Its ticker
// says every product's price at the day's open and its range of the
// last 24 hours in one call, so a collection a day after the last asks
// for no daily candles at all.
var kraken = site{
	Address: "https://www.kraken.com",
	Name:    "Kraken",
	Section: "defi",
	// 1 and 3: ETH against bitcoin, see crosses. 2: coins held at a
	// dollar, see pegs.go. 4: only the layer 2s ETHBEAT lists too, see
	// layerTokens.
	version: 4,
	kinds: exchangeKinds(kind{
		address: func(product string) string {
			return krakenCandles(product, time.Time{}, time.Time{})
		},
		page:  krakenPage,
		name:  func(name string) string { return name },
		unit:  Price,
		parse: parseKrakenCandles,
	}, true),
	kept: map[string]keep{
		llamaAll:        {most: llamaAllMost, cut: protocolsCut},
		llamaChains:     {most: llamaChainsMost, cut: assetsIndexCut},
		llamaStableList: {most: pegsMost, cut: pegsCut},
		ethbeatProjects: {most: sources.MaxAnswer, cut: runningCut},
	},
	venue: &venue{
		stats:     krakenTicker,
		pairs:     krakenPairs,
		quotes:    krakenQuotes,
		candles:   krakenCandles,
		most:      720,
		opens:     krakenOpensAddress,
		readTicks: krakenTicks,
		hours:     krakenHoursFrom,
		recent:    true,
		// Kraken names no limit for its public calls, and its own guide
		// to reading history waits a second between them.
		every: time.Second,
	},
}

// Kraken's ticker of every pair, and its list of pairs, which names each
// by the asset's symbol, ETH/USD, where the ticker of every pair keys
// some by older names, XETHZUSD.
const (
	krakenTicker = "https://api.kraken.com/0/public/Ticker"
	krakenPairs  = "https://api.kraken.com/0/public/AssetPairs"
)

// krakenPairsMost is the most of Kraken's list of pairs read, 0.7 MB on
// 20 December 2026.
const krakenPairsMost = 4 << 20

// krakenPairsCut is what a site keeps of Kraken's list of pairs: the
// pairs against the dollar that trade, with what krakenQuotes reads of
// them, the same document smaller.
func krakenPairsCut(doc []byte) ([]byte, error) {
	type pair struct {
		Name   string `json:"wsname"`
		Quote  string `json:"quote"`
		Status string `json:"status"`
	}
	var listed map[string]pair
	if err := krakenAnswer(doc, &listed); err != nil {
		return nil, err
	}
	kept := map[string]pair{}
	for key, p := range listed {
		if p.Quote == "ZUSD" && p.Status == "online" && krakenProduct.MatchString(p.Name) {
			kept[key] = p
		}
	}
	if len(kept) == 0 {
		return nil, errors.New("it lists no pair against the dollar")
	}
	return json.Marshal(struct {
		Error  []string        `json:"error"`
		Result map[string]pair `json:"result"`
	}{[]string{}, kept})
}

// krakenProduct is a pair of Kraken against the dollar as Kraken names
// it, ETH/USD. The reader names it as Coinbase does, ETH-USD, so one
// asset is one subject on every exchange, see krakenPair.
var krakenProduct = regexp.MustCompile(`^[A-Z0-9]{1,15}/USD$`)

// krakenPair is Kraken's name of the product, ETH/USD for ETH-USD and
// ETH/BTC for ETH-BTC, which Kraken takes for its own ETH/XBT.
func krakenPair(product string) string {
	return strings.Replace(product, "-", "/", 1)
}

// krakenTicked is the product a pair of Kraken's ticker is, as asked by
// krakenPair, ETH-USD for ETH/USD, and whether it is one the reader
// reads: a pair against the dollar, or one of crosses.
func krakenTicked(name string) (string, bool) {
	product := strings.Replace(name, "/", "-", 1)
	if krakenProduct.MatchString(name) || slices.ContainsFunc(crosses, func(p store.Place) bool { return p.Subject == product }) {
		return product, true
	}
	return "", false
}

// krakenOpensAddress is the address of the ticker of the products, which
// says what each opened at today and its range of the last 24 hours.
func krakenOpensAddress(products []string) string {
	pairs := make([]string, len(products))
	for i, p := range products {
		pairs[i] = krakenPair(p)
	}
	return krakenTicker + "?pair=" + url.QueryEscape(strings.Join(pairs, ","))
}

// krakenCandles is the address of a product's daily candles from the day
// from on, the newest 720 for none. Kraken gives no more than those, and
// no end: span holds them to the days asked.
func krakenCandles(product string, from, _ time.Time) string {
	u := "https://api.kraken.com/0/public/OHLC?pair=" + url.QueryEscape(krakenPair(product)) + "&interval=1440"
	if !from.IsZero() {
		u += "&since=" + strconv.FormatInt(from.Add(-time.Second).Unix(), 10)
	}
	return u
}

// krakenHoursFrom is the address of a product's hourly candles from the
// hour from on, the newest 720 for none. Kraken gives no more than those,
// and no end: growHours holds them to the hours asked.
func krakenHoursFrom(product string, from, _ time.Time) string {
	u := krakenHours(product)
	if !from.IsZero() {
		u += "&since=" + strconv.FormatInt(from.Add(-time.Second).Unix(), 10)
	}
	return u
}

// krakenPage is the page of a product's price on Kraken, the asset in
// dollars.
func krakenPage(product string) string {
	base, q, _ := strings.Cut(product, "-")
	return "https://www.kraken.com/convert/" + url.PathEscape(strings.ToLower(base)) + "/" + url.PathEscape(strings.ToLower(q))
}

// krakenAnswer reads Kraken's answer into its result, or the errors it
// gives in its place.
func krakenAnswer(doc []byte, result any) error {
	var v struct {
		Error  []string        `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := decode(doc, &v); err != nil {
		return err
	}
	if len(v.Error) > 0 {
		return errors.New(short(strings.Join(v.Error, ", ")))
	}
	if len(v.Result) == 0 {
		return errors.New("it gives no result")
	}
	return decode(v.Result, result)
}

// krakenNumber reads a number Kraken gives as a string.
func krakenNumber(s string) (float64, bool) {
	x, err := strconv.ParseFloat(s, 64)
	return x, err == nil && x > 0 && x <= maxValue
}

// krakenQuotes reads Kraken's ticker of every pair with its list of
// pairs: the pairs against the dollar that are traded and traded today,
// by their asset's symbol.
func krakenQuotes(ticker, pairs []byte) (map[string]quote, error) {
	var listed map[string]struct {
		Name   string `json:"wsname"`
		Quote  string `json:"quote"`
		Status string `json:"status"`
	}
	if err := krakenAnswer(pairs, &listed); err != nil {
		return nil, err
	}
	var ticks map[string]struct {
		Last   []string `json:"c"`
		Volume []string `json:"v"`
	}
	if err := krakenAnswer(ticker, &ticks); err != nil {
		return nil, err
	}
	out := map[string]quote{}
	for key, p := range listed {
		t, ok := ticks[key]
		if !ok || p.Quote != "ZUSD" || p.Status != "online" || !krakenProduct.MatchString(p.Name) || len(t.Last) == 0 || len(t.Volume) < 2 {
			continue
		}
		last, ok1 := krakenNumber(t.Last[0])
		volume, ok2 := krakenNumber(t.Volume[1])
		if !ok1 || !ok2 {
			continue
		}
		base, _, _ := strings.Cut(p.Name, "/")
		out[base] = quote{product: base + "-USD", last: last, volume: volume * last}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no pair against the dollar")
	}
	return out, nil
}

// A tick is what Kraken's ticker says of a pair: the price it opened at
// today, its last price, the dollars it traded in the last 24 hours and
// its lowest and highest price in them, each 0 where the ticker gives
// none.
type tick struct {
	open, last, volume float64
	low, high          float64
}

// krakenTicks reads Kraken's ticker of the pairs asked, keyed by their
// names as asked, by product, ETH-USD.
func krakenTicks(doc []byte) (map[string]tick, error) {
	var ticks map[string]struct {
		Open   string   `json:"o"`
		Last   []string `json:"c"`
		Volume []string `json:"v"`
		Low    []string `json:"l"`
		High   []string `json:"h"`
	}
	if err := krakenAnswer(doc, &ticks); err != nil {
		return nil, err
	}
	out := map[string]tick{}
	for name, t := range ticks {
		product, ok := krakenTicked(name)
		if !ok {
			continue
		}
		var k tick
		if x, ok := krakenNumber(t.Open); ok {
			k.open = x
		}
		if len(t.Last) > 0 {
			if x, ok := krakenNumber(t.Last[0]); ok {
				k.last = x
			}
		}
		if len(t.Volume) > 1 {
			if x, ok := krakenNumber(t.Volume[1]); ok {
				k.volume = x * k.last
			}
		}
		if len(t.Low) > 1 && len(t.High) > 1 {
			lo, ok1 := krakenNumber(t.Low[1])
			hi, ok2 := krakenNumber(t.High[1])
			if ok1 && ok2 && hi >= lo {
				k.low, k.high = lo, hi
			}
		}
		out[product] = k
	}
	if len(out) == 0 {
		return nil, errors.New("it gives no pair against the dollar")
	}
	return out, nil
}

// parseKrakenCandles reads Kraken's candles of a pair, each [time, open,
// high, low, close, average, volume, trades], into their closes. The
// answer holds them under the pair's name, beside "last".
func parseKrakenCandles(doc []byte) ([]point, error) {
	var v map[string]json.RawMessage
	if err := krakenAnswer(doc, &v); err != nil {
		return nil, err
	}
	var points []point
	for name, raw := range v {
		if name == "last" {
			continue
		}
		var rows [][]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if len(r) < 5 {
				return nil, errors.New("a candle is not a time and four prices")
			}
			at, ok := r[0].(float64)
			closed, okc := r[4].(string)
			if !ok || at != math.Trunc(at) || math.Abs(at) > 1e11 || !okc {
				return nil, errors.New("a candle is not a time and four prices")
			}
			x, err := strconv.ParseFloat(closed, 64)
			if err != nil {
				return nil, err
			}
			points = append(points, point{At: time.Unix(int64(at), 0).UTC(), Value: x})
		}
	}
	return checked(points)
}
