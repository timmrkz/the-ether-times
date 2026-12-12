// Package data reads the series of the dashboards that measure Ethereum,
// DefiLlama, growthepie and ETHBEAT, each through its free public API, and
// gives what stands out in a series as an item, a finding. A series is a
// source of its own, store.KindData, whose address is the API's own
// address of it. The reader knows every address it reads by name, see
// Series, and refuses any other, so a source can never point it at a host
// of somebody else's choosing.
//
// The reader reads the whole series in one call and keeps no history of
// its own. The rules, Notable, are plain arithmetic over the series, and
// the model never writes a number, see the decision record
// 2026-12-12-stories-told-by-numbers.md.
package data

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A series of the dashboards the reader knows: the address it is read
// from, the name Sources and the finding give it, the page of its chart,
// its unit, and the parser of its API's answer.
type series struct {
	Address string
	Name    string
	Page    string
	Unit    string
	// Flow is how a number counted anew each day becomes a series, Sum or
	// Mean of the week, see Week, empty for a level like a TVL.
	Flow  string
	parse func(doc []byte) ([]point, error)
}

// The units of a series.
const (
	USD   = "usd"
	Count = "count"
)

// known is every series the reader reads, by its address.
var known = []series{
	{Address: "https://api.llama.fi/v2/historicalChainTvl/Ethereum", Name: "DeFi TVL on Ethereum",
		Page: "https://defillama.com/chain/ethereum", Unit: USD, parse: parseLlamaTVL},
	{Address: "https://stablecoins.llama.fi/stablecoincharts/Ethereum", Name: "Stablecoins on Ethereum",
		Page: "https://defillama.com/stablecoins/Ethereum", Unit: USD, parse: parseLlamaStablecoins},
	{Address: "https://api.llama.fi/overview/dexs/ethereum?excludeTotalDataChartBreakdown=true", Name: "Weekly DEX volume on Ethereum",
		Page: "https://defillama.com/dexs/chain/ethereum", Unit: USD, Flow: Sum, parse: parseLlamaOverview},
	{Address: "https://api.llama.fi/overview/fees/ethereum?excludeTotalDataChartBreakdown=true", Name: "Weekly fees paid on Ethereum",
		Page: "https://defillama.com/fees/chain/ethereum", Unit: USD, Flow: Sum, parse: parseLlamaOverview},
	{Address: "https://api.growthepie.com/v1/metrics/chains/ethereum/txcount.json", Name: "Weekly transactions on Ethereum",
		Page: "https://www.growthepie.com/fundamentals/transaction-count", Unit: Count, Flow: Sum, parse: parseGrowthepie},
	{Address: "https://api.growthepie.com/v1/metrics/chains/ethereum/daa.json", Name: "Daily active addresses on Ethereum, weekly average",
		Page: "https://www.growthepie.com/fundamentals/daily-active-addresses", Unit: Count, Flow: Mean, parse: parseGrowthepie},
	{Address: "https://api.ethbeat.org/v1/tvs?range=max", Name: "Value secured by layer 2s",
		Page: "https://ethbeat.org/scaling/value-secured", Unit: USD, parse: parseEthbeatTVS},
	{Address: "https://api.ethbeat.org/v1/activity?range=max", Name: "Weekly operations on layer 2s",
		Page: "https://ethbeat.org/scaling/activity", Unit: Count, Flow: Sum, parse: parseEthbeatActivity},
}

// Starting is every series the reader knows, as sources, which the app
// adds once, see collect.AddStarting.
func Starting() []store.Source {
	out := make([]store.Source, 0, len(known))
	for _, s := range known {
		out = append(out, store.Source{Kind: store.KindData, Address: s.Address})
	}
	return out
}

// series is points as the series the rules read: one value a day, and a
// flow as its week.
func (s series) series(points []point) store.Series {
	daily := Daily(points, s.Unit)
	if s.Flow != "" {
		return Week(daily, s.Flow)
	}
	return daily
}

func find(address string) (series, bool) {
	i := slices.IndexFunc(known, func(s series) bool { return s.Address == address })
	if i < 0 {
		return series{}, false
	}
	return known[i], true
}

// Title is how Sources names a series, its address for one it does not
// know.
func Title(address string) string {
	if s, ok := find(address); ok {
		return s.Name
	}
	return address
}

// Page is the dashboard's page of a series, "" for one it does not know.
func Page(address string) string {
	s, _ := find(address)
	return s.Page
}

// lag is the days a dashboard's series runs behind: its newest day is
// still revised and left out, and some publish a day only the day after.
// A finding about a day the brief before already had is one item, and the
// collection drops it as seen.
const lag = 3

// Reader reads a series and gives what stands out in it.
type Reader struct {
	Client *http.Client
	// Now is the time the series is read at, time.Now when nil. A value
	// dated after its day is a broken answer, see ahead.
	Now func() time.Time
}

// ahead is how far past the moment it is read a series may be dated: a
// dashboard dates a day at its start in its own time, which may already
// be the next day in UTC.
const ahead = 24 * time.Hour

// Read reads the whole series of req's source and gives a finding about
// a day from lag days before req.Since on, when one stands out, see
// Notable. A series that did not change since the cursor's answer costs
// nothing and gives nothing.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	s, ok := find(req.Source.Address)
	if !ok {
		return sources.Result{}, fmt.Errorf("%q is no series the app knows", req.Source.Address)
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{
		Address:    s.Address,
		Validators: sources.ParseValidators(req.Source.Cursor),
	})
	if err != nil {
		return sources.Result{Cursor: req.Source.Cursor}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	points, err := s.parse(ans.Body)
	if err != nil {
		return sources.Result{Cursor: req.Source.Cursor}, fmt.Errorf("%s answered with no series the app can read: %w", s.Name, err)
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	// One value dated in the future would stretch the series to its day,
	// copies of the last value up to it, and nothing would ever stand
	// out again. The source says so instead.
	latest := now().Add(ahead)
	for _, p := range points {
		if p.At.After(latest) {
			return sources.Result{Cursor: req.Source.Cursor}, fmt.Errorf("%s answered with a value dated %s, after today", s.Name, p.At.Format("2 January 2006"))
		}
	}
	daily := s.series(points)
	from := req.Since.UTC().Truncate(24*time.Hour).AddDate(0, 0, -lag)
	res := sources.Result{Cursor: ans.Validators.Cursor()}
	if f, ok := Notable(daily, from); ok {
		res.Items = []store.Item{f.Item(s)}
	}
	return res, nil
}
