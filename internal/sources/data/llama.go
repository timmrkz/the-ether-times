package data

import (
	"fmt"
	"net/url"
	"regexp"

	"ethertimes/internal/store"
)

// The addresses of DefiLlama's answers the reader reads.
const (
	llamaTVL          = "https://api.llama.fi/v2/historicalChainTvl/Ethereum"
	llamaStableTotal  = "https://stablecoins.llama.fi/stablecoincharts/Ethereum"
	llamaStableList   = "https://stablecoins.llama.fi/stablecoins"
	llamaFeesOverview = "https://api.llama.fi/overview/fees/ethereum?excludeTotalDataChartBreakdown=true"
	llamaDexsOverview = "https://api.llama.fi/overview/dexs/ethereum?excludeTotalDataChartBreakdown=true"
)

// slug is what DefiLlama names a protocol by in its addresses. A slug
// the reader builds an address from must be one, so an answer can never
// lead it anywhere but a protocol's page of the same API.
var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9.+()_-]{0,79}$`)

// llamaProtocolPage is DefiLlama's page of one protocol, by its slug,
// which a place of the protocol and a finding about it on a list link to.
func llamaProtocolPage(slug string) string {
	return "https://defillama.com/protocol/" + url.PathEscape(slug)
}

// protocolAddress is the address of a protocol's chart of the kind, fees
// or dexs.
func protocolAddress(kind, subject string) string {
	return "https://api.llama.fi/summary/" + kind + "/" + url.PathEscape(subject) + "?excludeTotalDataChartBreakdown=true"
}

func fixedAddress(address string) func(string) string { return func(string) string { return address } }
func named(name string) func(string) string           { return func(string) string { return name } }

// llama is DefiLlama: Ethereum's TVL and stablecoins, its fees and DEX
// volume, the lists of protocols, categories, DEXs and stablecoins, and
// the fees and volume of every protocol on Ethereum its index names.
var llama = site{
	Address: "https://defillama.com",
	Name:    "DefiLlama",
	Section: "defi",
	kinds: map[string]kind{
		"tvl": {address: fixedAddress(llamaTVL), page: fixedAddress("https://defillama.com/chain/ethereum"),
			name: named("DeFi TVL on Ethereum"), unit: USD, parse: parseLlamaTVL},
		"stablecoins": {address: fixedAddress(llamaStableTotal), page: fixedAddress(llamaStablecoinsPage),
			name: named("Stablecoins on Ethereum"), unit: USD, parse: parseLlamaStablecoins},
		"fees": {address: fixedAddress(llamaFeesOverview), page: fixedAddress(llamaFeesPage),
			name: named("Weekly fees paid on Ethereum"), unit: USD, flow: Sum, parse: parseLlamaOverview},
		"dexs": {address: fixedAddress(llamaDexsOverview), page: fixedAddress(llamaDexsPage),
			name: named("Weekly DEX volume on Ethereum"), unit: USD, flow: Sum, parse: parseLlamaOverview},
		"fees-list": {address: fixedAddress(llamaFeesOverview), boards: llamaFees,
			board: func(string) string { return "llama-fees" }},
		"fees-categories": {address: fixedAddress(llamaFeesOverview), boards: llamaFees,
			board: func(string) string { return "llama-fees-categories" }},
		"fees-category": {address: fixedAddress(llamaFeesOverview), boards: llamaFees,
			board: func(c string) string { return "llama-fees:" + c }},
		"dexs-list": {address: fixedAddress(llamaDexsOverview), boards: llamaDexs,
			board: func(string) string { return "llama-dexs" }},
		"stablecoin-list": {address: fixedAddress(llamaStableList), boards: llamaStablecoins,
			board: func(string) string { return "llama-stablecoins" }},
		"protocol-fees": {address: func(s string) string { return protocolAddress("fees", s) },
			page: llamaProtocolPage,
			name: func(n string) string { return "Weekly fees paid to " + n }, unit: USD, flow: Sum, parse: parseLlamaOverview},
		"protocol-volume": {address: func(s string) string { return protocolAddress("dexs", s) },
			page: llamaProtocolPage,
			name: func(n string) string { return "Weekly volume on " + n }, unit: USD, flow: Sum, parse: parseLlamaOverview},
	},
	fixed: []store.Place{
		{Kind: "tvl", Name: "DeFi TVL on Ethereum"},
		{Kind: "stablecoins", Name: "Stablecoins on Ethereum"},
		{Kind: "fees", Name: "Fees paid on Ethereum"},
		{Kind: "dexs", Name: "DEX volume on Ethereum"},
		{Kind: "fees-list", Name: "Fees on Ethereum by protocol"},
		{Kind: "fees-categories", Name: "Fees on Ethereum by kind of protocol"},
		{Kind: "dexs-list", Name: "DEX volume on Ethereum by DEX"},
		{Kind: "stablecoin-list", Name: "Stablecoins on Ethereum by supply"},
	},
	// DefiLlama has no index of its own parts. These are the sections of
	// its site no kind of place reads yet, as its menu names them.
	unread: []string{"TVL by protocol", "Yields", "Lending and borrowing", "Perps", "Options", "Bridges", "Treasuries", "Raises", "Hacks", "Unlocks", "ETF flows", "Chain assets"},
	index: []index{
		{address: llamaFeesOverview, read: func(doc []byte) (listed, error) { return llamaPlaces(doc, "protocol-fees", true) }},
		{address: llamaDexsOverview, read: func(doc []byte) (listed, error) { return llamaPlaces(doc, "protocol-volume", false) }},
	},
}

// llamaPlaces is the places an overview's protocols make: a chart of
// the kind for each protocol with a slug and a number over the last 30
// days, and, with categories, the list of each category with at least
// categoryLeast of them.
func llamaPlaces(doc []byte, kind string, categories bool) (listed, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return listed{}, err
	}
	var out []store.Place
	count := map[string]int{}
	var order []string
	for _, r := range rows {
		if r.Month <= 0 {
			continue
		}
		if slug.MatchString(r.Slug) {
			out = append(out, store.Place{Kind: kind, Subject: r.Slug, Name: r.Name})
		}
		if r.Group != "" {
			if count[r.Group] == 0 {
				order = append(order, r.Group)
			}
			count[r.Group]++
		}
	}
	if categories {
		for _, c := range order {
			if count[c] >= categoryLeast {
				out = append(out, store.Place{Kind: "fees-category", Subject: c, Name: "Fees on Ethereum in " + c})
			}
		}
	}
	return listed{places: out}, nil
}

// The boards of DefiLlama's answers, see board.
const (
	llamaFeesPage        = "https://defillama.com/fees/chain/ethereum"
	llamaDexsPage        = "https://defillama.com/dexs/chain/ethereum"
	llamaStablecoinsPage = "https://defillama.com/stablecoins/Ethereum"
	// categoryLeast is the fewest protocols of a category that make it a
	// board of its own.
	categoryLeast = 5
)

// llamaProtocols reads the protocols of DefiLlama's /overview/{kind}/{chain}:
// each with its category, and its totals over the last 7 and 30 days and
// the spans before them. A total the API does not know is null, and one
// below zero counts as none.
func llamaProtocols(doc []byte) ([]row, error) {
	var v struct {
		Protocols []struct {
			Name          string   `json:"name"`
			Slug          string   `json:"slug"`
			Category      string   `json:"category"`
			Total7d       *float64 `json:"total7d"`
			Total14dto7d  *float64 `json:"total14dto7d"`
			Total30d      *float64 `json:"total30d"`
			Total60dto30d *float64 `json:"total60dto30d"`
		} `json:"protocols"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if len(v.Protocols) > maxRows {
		return nil, fmt.Errorf("it lists %d, more than %d", len(v.Protocols), maxRows)
	}
	rows := make([]row, 0, len(v.Protocols))
	for _, p := range v.Protocols {
		rows = append(rows, row{Name: p.Name, Slug: p.Slug, Group: p.Category, Month: or0(p.Total30d), MonthBefore: or0(p.Total60dto30d), Week: or0(p.Total7d), WeekBefore: or0(p.Total14dto7d)})
	}
	return checkedRows(rows)
}

func or0(p *float64) float64 {
	if p == nil {
		return 0
	}
	// A total below zero, fees a protocol paid back, counts as none, as
	// a day's fees below zero does in a chart.
	return max(*p, 0)
}

// llamaFees is the boards of the fees paid on Ethereum: every protocol,
// every category, and the protocols of each category with at least
// categoryLeast of them.
func llamaFees(doc []byte) ([]board, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return nil, err
	}
	name := "fees paid on Ethereum"
	out := []board{{Key: "llama-fees", Name: name, Of: "protocols", Page: llamaFeesPage, RowPage: llamaProtocolPage, Unit: USD, Flow: true, Rows: rows}}
	sums := map[string]*row{}
	var order []string
	byCat := map[string][]row{}
	for _, r := range rows {
		c := r.Group
		if c == "" {
			continue
		}
		if sums[c] == nil {
			sums[c] = &row{Name: c}
			order = append(order, c)
		}
		s := sums[c]
		s.Month += r.Month
		s.MonthBefore += r.MonthBefore
		s.Week += r.Week
		s.WeekBefore += r.WeekBefore
		byCat[c] = append(byCat[c], r)
	}
	all := make([]row, 0, len(order))
	for _, c := range order {
		all = append(all, *sums[c])
	}
	if len(all) > 0 {
		out = append(out, board{Key: "llama-fees-categories", Name: name, Of: "kinds of protocol", Page: llamaFeesPage, Unit: USD, Flow: true, Rows: all})
	}
	for _, c := range order {
		if len(byCat[c]) >= categoryLeast {
			out = append(out, board{Key: "llama-fees:" + c, Name: name + " in " + c, Of: "protocols", Page: llamaFeesPage, RowPage: llamaProtocolPage, Unit: USD, Flow: true, Rows: byCat[c]})
		}
	}
	return out, nil
}

// llamaDexs is the board of the DEXs on Ethereum by their volume.
func llamaDexs(doc []byte) ([]board, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return nil, err
	}
	return []board{{Key: "llama-dexs", Name: "DEX volume on Ethereum", Of: "DEXs", Page: llamaDexsPage, RowPage: llamaProtocolPage, Unit: USD, Flow: true, Rows: rows}}, nil
}

// llamaStablecoins is the board of DefiLlama's /stablecoins: each dollar
// stablecoin by its supply on Ethereum, now, a week and a month before.
// A stablecoin pegged to anything else is left out, since its supply is
// not in dollars.
func llamaStablecoins(doc []byte) ([]board, error) {
	type pegged struct {
		USD *float64 `json:"peggedUSD"`
	}
	var v struct {
		Assets []struct {
			Name    string `json:"name"`
			PegType string `json:"pegType"`
			Chains  struct {
				Ethereum *struct {
					Current pegged `json:"current"`
					Week    pegged `json:"circulatingPrevWeek"`
					Month   pegged `json:"circulatingPrevMonth"`
				} `json:"Ethereum"`
			} `json:"chainCirculating"`
		} `json:"peggedAssets"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if len(v.Assets) > maxRows {
		return nil, fmt.Errorf("it lists %d, more than %d", len(v.Assets), maxRows)
	}
	var rows []row
	for _, a := range v.Assets {
		e := a.Chains.Ethereum
		if a.PegType != "peggedUSD" || e == nil {
			continue
		}
		now := or0(e.Current.USD)
		rows = append(rows, row{Name: a.Name, Month: now, MonthBefore: or0(e.Month.USD), Week: now, WeekBefore: or0(e.Week.USD)})
	}
	rows, err := checkedRows(rows)
	if err != nil {
		return nil, err
	}
	return []board{{Key: "llama-stablecoins", Name: "stablecoins on Ethereum", Of: "stablecoins", Page: llamaStablecoinsPage, Unit: USD, Rows: rows}}, nil
}
