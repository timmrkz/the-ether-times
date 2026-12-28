package data

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The address of Coin Metrics' answer the reader reads: the ETH held on
// the exchanges whose addresses it knows, SplyExNtv, at the end of every
// day since Ethereum began on 30 July 2015, from its community API,
// which needs no key. The whole history is asked, 4,169 days and 0.76 MB
// on 28 December 2026, 0.14 MB as it comes compressed, since there was
// hardly any ETH on exchanges in 2015: read from 2019 on, a low of 2026
// would be told as the lowest there ever was. Two more numbers a day,
// what moved in and out, are left alone: one exchange moving its own
// coins makes a day of them. It changes once a day, so it is read about
// once a day and kept, see coinmetricsCut.
const coinmetricsHeld = "https://community-api.coinmetrics.io/v4/timeseries/asset-metrics?assets=eth&metrics=SplyExNtv&frequency=1d&paging_from=start&page_size=10000"

// coinmetricsPage is Coin Metrics' own chart of the same numbers, which
// opens on them: its charts take what to draw from the link, as JSON in
// base64 after #cfg:, in version 7 of their form, as its Save writes it.
// Without the parts under extra the chart opens empty.
var coinmetricsPage = "https://charts.coinmetrics.io/crypto-data/#cfg:" + base64.StdEncoding.EncodeToString([]byte(
	`{"title":"ETH held on exchanges","version":7,`+
		`"config":{"selections":{"pairs":[{"asset":"eth","metric":"SplyExNtv","isInChart":true}],"axis":[]},"chartSettings":{}},`+
		`"extra":{"chartOptions":{"chartType":"line","data":{"type":"formula","initialData":[{"name":"ETH held on exchanges","code":"ETH.SplyExNtv","displayMode":"left"}]}}}}`))

// heldRules is how the rules read the ETH held on exchanges: its level
// and its month, never its day or its week, since one exchange that
// moves its coins to an address Coin Metrics does not know yet makes a
// day look like news. A whole million fallen under, a low or a high of a
// year and a rare move of 30 days are what the count is right about, see
// the decision record.
var heldRules = rules{spans: []int{30}, round: 1e6}

// heldBar lets through a move of 30 days seen at most twice in the two
// years before, beside every low, high and round number, and with a bar
// a walk brings no move of its week, see kind.bar. The rules then tell
// it about 7 times a year from 2019 to 2026. The day it grew or shrank
// over 30 days again, which ETH's supply is read for, came every second
// month, once for 1,687 ETH, and is not told.
const heldBar = 1

// coinmetrics is Coin Metrics, which knows the addresses of the large
// exchanges and counts the ETH on them. Its one place is visited on
// every walk. Less ETH on exchanges is no worse news than more: it is
// ETH people took into their own hands or staked.
var coinmetrics = site{
	Address: "https://coinmetrics.io",
	Name:    "Coin Metrics",
	Section: "protocol",
	kinds: map[string]kind{
		"exchange_supply": {address: fixedAddress(coinmetricsHeld), page: fixedAddress(coinmetricsPage),
			name: named("ETH on the exchanges Coin Metrics counts"), unit: ETH, either: true,
			parse: parseCoinmetrics, rules: &heldRules, bar: heldBar},
	},
	fixed: []store.Place{{Kind: "exchange_supply", Subject: "ethereum", Name: "ETH held on exchanges"}},
	kept:  map[string]keep{coinmetricsHeld: {most: sources.MaxAnswer, cut: coinmetricsCut}},
	unread: []string{
		"ETH that moved to and from exchanges",
		"Active addresses",
		"ETH that moved a day",
		"Hash rate and difficulty",
	},
}

// coinmetricsDays is Coin Metrics' answer as the reader reads it and
// keeps it: a row a day, its value a number in a string, none on a day
// it did not count. Next is where a second page of days would start.
type coinmetricsDays struct {
	Data []coinmetricsDay `json:"data"`
	Next string           `json:"next_page_token,omitempty"`
}

type coinmetricsDay struct {
	Asset string    `json:"asset"`
	Time  time.Time `json:"time"`
	Held  *string   `json:"SplyExNtv"`
}

// coinmetricsCut is what is kept of Coin Metrics' answer: each day and
// its value to the whole ETH, about 280 KB of 0.76 MB, which the parser
// reads as it reads the answer. An answer it cannot read is kept by no
// one.
func coinmetricsCut(doc []byte) ([]byte, error) {
	points, err := parseCoinmetrics(doc)
	if err != nil {
		return nil, err
	}
	out := coinmetricsDays{Data: make([]coinmetricsDay, 0, len(points))}
	for _, p := range points {
		held := strconv.FormatFloat(p.Value, 'f', 0, 64)
		out.Data = append(out.Data, coinmetricsDay{Asset: "eth", Time: p.At, Held: &held})
	}
	return json.Marshal(out)
}

// parseCoinmetrics reads the ETH held on exchanges at the end of each
// day, dated by the midnight the day starts at. A day with no value is
// left out. An answer about another coin is refused, and so is one of
// which more pages follow, whose newest days would be missing.
func parseCoinmetrics(doc []byte) ([]point, error) {
	var days coinmetricsDays
	if err := decode(doc, &days); err != nil {
		return nil, err
	}
	if days.Next != "" {
		return nil, fmt.Errorf("it holds %d days and says more follow", len(days.Data))
	}
	out := make([]point, 0, len(days.Data))
	for _, d := range days.Data {
		if d.Asset != "eth" {
			return nil, fmt.Errorf("it is about %q, not eth", short(d.Asset))
		}
		if d.Held == nil {
			continue
		}
		v, err := strconv.ParseFloat(*d.Held, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is no amount of ETH", short(*d.Held))
		}
		out = append(out, point{At: d.Time.UTC(), Value: v})
	}
	return checked(out)
}
