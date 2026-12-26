package data

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
)

// binance is Binance's exchange, read through data-api.binance.vision,
// the host Binance serves its public market data from. It needs no key,
// and it answers in places where api.binance.com turns some away, a
// cloud machine among them. Binance trades no asset against the dollar,
// so each asset is read against Tether's USDT, a coin held at a dollar,
// and named as on the other exchanges, ETH-USD, so one asset is one
// subject on every exchange, see binanceSymbol. Its prices are said in
// USDT, never with a dollar sign. It gives an asset's daily and hourly
// candles back to its listing, 1000 a call, read back a little at each
// collection, see fill.go. A day after the last collection an asset's
// new hours give its last close, and an asset with no hours kept yet
// takes it from the one call for what each product opened at today, see
// venue.opened.
var binance = site{
	Address: "https://www.binance.com",
	Name:    "Binance",
	Section: "defi",
	// 1 and 2: ETH against bitcoin, see crosses. 3: only the layer 2s
	// ETHBEAT lists too, see layerTokens.
	version: 3,
	kinds: exchangeKinds(kind{
		address: func(product string) string {
			return binanceCandles(product, time.Time{}, time.Time{})
		},
		page:  binancePage,
		name:  func(name string) string { return name },
		unit:  PriceUSDT,
		parse: parseBinanceCandles,
	}, false),
	kept: map[string]keep{
		llamaAll:        {most: llamaAllMost, cut: protocolsCut},
		llamaChains:     {most: llamaChainsMost, cut: assetsIndexCut},
		ethbeatProjects: {most: sources.MaxAnswer, cut: runningCut},
	},
	venue: &venue{
		stats:     binanceTicker,
		quotes:    func(stats, _ []byte) (map[string]quote, error) { return binanceQuotes(stats) },
		candles:   binanceCandles,
		hours:     binanceHours,
		most:      1000,
		older:     true,
		opens:     binanceOpensAddress,
		readTicks: binanceTicks,
		// Binance allows 6000 of its weight a minute from one address,
		// and a call of candles weighs 2: 20 calls a second use 2400.
		every: time.Second / 20,
	},
}

// binanceAPI is Binance's public market data, and binanceTicker its last
// 24 hours of every product, in its short form, about 1 MB.
const (
	binanceAPI    = "https://data-api.binance.vision/api/v3/"
	binanceTicker = binanceAPI + "ticker/24hr?type=MINI"
)

// binanceSymbolOK is a product of Binance against Tether's USDT as
// Binance names it, ETHUSDT.
var binanceSymbolOK = regexp.MustCompile(`^[A-Z0-9]{1,15}USDT$`)

// binanceSymbol is Binance's name of the product, ETHUSDT for ETH-USD,
// and ETHBTC for ETH-BTC.
func binanceSymbol(product string) string {
	base, q, _ := strings.Cut(product, "-")
	if q == "USD" {
		q = "USDT"
	}
	return base + q
}

// binanceKlines is the address of a product's candles of interval, from
// the time from to the time to, both counted, or its newest 1000 for
// none.
func binanceKlines(product, interval string, from, to time.Time) string {
	u := binanceAPI + "klines?symbol=" + url.QueryEscape(binanceSymbol(product)) + "&interval=" + interval + "&limit=1000"
	if !from.IsZero() {
		u += "&startTime=" + strconv.FormatInt(from.UnixMilli(), 10) + "&endTime=" + strconv.FormatInt(to.UnixMilli(), 10)
	}
	return u
}

// binanceCandles is the address of a product's daily candles from the
// day from to the day to.
func binanceCandles(product string, from, to time.Time) string {
	return binanceKlines(product, "1d", from, to)
}

// binanceHours is the address of a product's hourly candles from the
// hour from to the hour to.
func binanceHours(product string, from, to time.Time) string {
	return binanceKlines(product, "1h", from, to)
}

// binanceOpensAddress is the address of what the products did today, the
// day that began at midnight UTC: what each opened at, yesterday's close.
// Binance takes up to 100 products a call: with more, the call is refused
// and each asset asks for its own candles.
func binanceOpensAddress(products []string) string {
	symbols := make([]string, len(products))
	for i, p := range products {
		symbols[i] = binanceSymbol(p)
	}
	b, _ := json.Marshal(symbols)
	return binanceAPI + "ticker/tradingDay?type=MINI&symbols=" + url.QueryEscape(string(b))
}

// binancePage is the page of a product's trading on Binance, its chart
// against USDT.
func binancePage(product string) string {
	base, _, _ := strings.Cut(product, "-")
	return "https://www.binance.com/en/trade/" + url.PathEscape(base+"_"+binanceQuote(product))
}

// binanceQuote is what Binance trades the product against, USDT for a
// product against the dollar.
func binanceQuote(product string) string {
	if q := quoted(product); q != "USD" {
		return q
	}
	return "USDT"
}

// binanceTicked is the product a symbol of Binance's ticker is, ETH-USD
// for ETHUSDT, and whether it is one the reader reads: a product
// against USDT, or one of crosses.
func binanceTicked(symbol string) (string, bool) {
	if p, ok := binanceProduct(symbol); ok {
		return p, true
	}
	for _, c := range crosses {
		if binanceSymbol(c.Subject) == symbol {
			return c.Subject, true
		}
	}
	return "", false
}

// binanceProduct is the product of a symbol of Binance against USDT,
// ETH-USD for ETHUSDT, and whether it is one.
func binanceProduct(symbol string) (string, bool) {
	if !binanceSymbolOK.MatchString(symbol) {
		return "", false
	}
	return strings.TrimSuffix(symbol, "USDT") + "-USD", true
}

// binanceQuotes reads Binance's last 24 hours of every product: those
// against USDT that traded in them, by their asset's symbol. A product
// no longer traded keeps its last 24 hours of trading, which ended long
// before the others', so a product counts only when it ended within a
// day of the newest.
func binanceQuotes(doc []byte) (map[string]quote, error) {
	var v []struct {
		Symbol string `json:"symbol"`
		Last   string `json:"lastPrice"`
		Volume string `json:"quoteVolume"`
		Closed int64  `json:"closeTime"`
		Count  int64  `json:"count"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	var newest int64
	for _, t := range v {
		newest = max(newest, t.Closed)
	}
	out := map[string]quote{}
	for _, t := range v {
		p, ok := binanceProduct(t.Symbol)
		if !ok || t.Count <= 0 || newest-t.Closed > (24*time.Hour).Milliseconds() {
			continue
		}
		last, ok1 := krakenNumber(t.Last)
		volume, ok2 := krakenNumber(t.Volume)
		if !ok1 || !ok2 {
			continue
		}
		out[strings.TrimSuffix(p, "-USD")] = quote{product: p, last: last, volume: volume}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no product against USDT")
	}
	return out, nil
}

// binanceTicks reads what each product asked did today, by product,
// ETH-USD: the price it opened at, its last price and the dollars it
// traded. Binance's range is of the day, not of the last 24 hours, so
// none is read, as no venue that keeps a year of hours needs one.
func binanceTicks(doc []byte) (map[string]tick, error) {
	var v []struct {
		Symbol string `json:"symbol"`
		Open   string `json:"openPrice"`
		Last   string `json:"lastPrice"`
		Volume string `json:"quoteVolume"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := map[string]tick{}
	for _, t := range v {
		p, ok := binanceTicked(t.Symbol)
		if !ok {
			continue
		}
		var k tick
		if x, ok := krakenNumber(t.Open); ok {
			k.open = x
		}
		if x, ok := krakenNumber(t.Last); ok {
			k.last = x
		}
		if x, ok := krakenNumber(t.Volume); ok {
			k.volume = x
		}
		out[p] = k
	}
	if len(out) == 0 {
		return nil, errors.New("it gives no product against USDT")
	}
	return out, nil
}

// parseBinanceCandles reads Binance's candles, each [open time in
// milliseconds, open, high, low, close, ...], into their closes.
func parseBinanceCandles(doc []byte) ([]point, error) {
	var rows [][]any
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	points := make([]point, 0, len(rows))
	for _, r := range rows {
		if len(r) < 5 {
			return nil, errors.New("a candle is not a time and four prices")
		}
		at, ok := r[0].(float64)
		closed, okc := r[4].(string)
		if !ok || at != math.Trunc(at) || math.Abs(at) > 1e14 || !okc {
			return nil, errors.New("a candle is not a time and four prices")
		}
		x, err := strconv.ParseFloat(closed, 64)
		if err != nil {
			return nil, err
		}
		points = append(points, point{At: time.UnixMilli(int64(at)).UTC(), Value: x})
	}
	return checked(points)
}
