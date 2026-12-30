package data

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The addresses of DefiLlama's answers the reader reads.
const (
	llamaTVL          = "https://api.llama.fi/v2/historicalChainTvl/Ethereum"
	llamaStableTotal  = "https://stablecoins.llama.fi/stablecoincharts/Ethereum"
	llamaStableList   = "https://stablecoins.llama.fi/stablecoins"
	llamaFeesOverview = "https://api.llama.fi/overview/fees/ethereum?excludeTotalDataChartBreakdown=true"
	llamaDexsOverview = "https://api.llama.fi/overview/dexs/ethereum?excludeTotalDataChartBreakdown=true"
	// llamaTagged is DefiLlama's list of every protocol it follows, the
	// one answer that carries the tags its site sorts DEXs by, like Prop
	// AMM, which the overview of DEX volume leaves out. It is about 7 MB,
	// so it is read under llamaTaggedMost, about once a day, and kept on
	// the map between, cut to the tagged protocols, llamaTaggedCut.
	llamaTagged     = "https://api.llama.fi/lite/protocols2"
	llamaTaggedMost = 16 << 20
	// llamaOptionsOverview is the notional volume of every options venue
	// DefiLlama follows, on every chain, with the chains each runs on.
	llamaOptionsOverview = "https://api.llama.fi/overview/options?dataType=dailyNotionalVolume&excludeTotalDataChartBreakdown=true"
	llamaOptionsPage     = "https://defillama.com/options/notional-volume"
	// llamaChains is DefiLlama's index of everything it lists, which says
	// of each chain the chain it runs on. It is about 9 MB, so it is kept
	// like llamaTagged, cut to the chains that run on Ethereum,
	// llamaChainsCut.
	llamaChains     = "https://api.llama.fi/config"
	llamaChainsMost = 32 << 20
)

// slug is what DefiLlama names a protocol by in its addresses. A slug
// the reader builds an address from must be one, so an answer can never
// lead it anywhere but a protocol's page of the same API.
var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9.+()_-]{0,79}$`)

// llamaProtocolPage is DefiLlama's page of one protocol, by its slug,
// which a place of the protocol and a finding about it on the list of
// options venues link to. It counts every chain the protocol runs on,
// so a finding of a list of Ethereum's alone links the list's page,
// which lists each protocol's numbers on Ethereum: the report of 18
// December 2026 read "Weekly Change -48.26%" there, Aave V3's own week
// on Ethereum, near the -48.15 % its overview gave a day later.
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
// volume, the lists of protocols, categories, DEXs, stablecoins and
// options venues, and the fees and volume of every protocol on Ethereum
// its index names.
var llama = site{
	Address: "https://defillama.com",
	Name:    "DefiLlama",
	Section: "defi",
	// 1: the kinds of DEX, by DefiLlama's tags, 17 December 2026. 2: the
	// options venues, the same day. 3: what each protocol holds on
	// Ethereum, 21 December 2026, which the kept list of every protocol
	// did not hold before. 4: what the protocols of each category hold
	// on each chain, 22 December 2026, kept of the same list.
	version: 4,
	// The largest protocols, see llamaLargest, each from its own chart. A
	// chart kept longer than lag holds nothing fresh to tell.
	core: &core{chart: keep{most: sources.MaxAnswer, cut: llamaChartCut, serves: lag * 24 * time.Hour}},
	kept: map[string]keep{
		llamaTagged: {most: llamaTaggedMost, cut: llamaTaggedCut},
		llamaChains: {most: llamaChainsMost, cut: llamaChainsCut},
		// Ethereum's shares, see shares.go.
		llamaChainTokens: {most: sources.MaxAnswer, cut: heldCut, serves: sharesServe},
		llamaStableHeld:  {most: sources.MaxAnswer, cut: heldCut, serves: sharesServe},
	},
	shares: llamaShares,
	// The prop AMMs, alone and beside the other kinds of DEX, read on
	// every Collect, as the user chose on 17 December 2026, and the
	// options venues, as the user asked the same day.
	followed: []string{"dexs-kind/Prop AMM", "dexs-kinds/", "options-list/"},
	kinds: map[string]kind{
		"tvl": {address: fixedAddress(llamaTVL), page: fixedAddress("https://defillama.com/chain/ethereum"),
			name: named("DeFi TVL on Ethereum"), unit: USD, parse: parseLlamaTVL},
		"stablecoins": {address: fixedAddress(llamaStableTotal), page: fixedAddress(llamaStablecoinsPage),
			name: named("Stablecoins on Ethereum"), unit: USD, parse: parseLlamaStablecoins},
		"fees": {address: fixedAddress(llamaFeesOverview), page: fixedAddress(llamaFeesPage),
			name: named("Weekly fees on Ethereum"), unit: USD, flow: Sum, parse: parseLlamaOverview},
		"dexs": {address: fixedAddress(llamaDexsOverview), page: fixedAddress(llamaDexsPage),
			name: named("Weekly DEX volume on Ethereum"), unit: USD, flow: Sum, parse: parseLlamaOverview},
		"fees-list": {address: fixedAddress(llamaFeesOverview), boards: llamaFees,
			board: func(string) string { return "llama-fees" }},
		"fees-category": {address: fixedAddress(llamaFeesOverview), boards: llamaFees,
			board: func(c string) string { return "llama-fees:" + c }},
		"dexs-list": {address: fixedAddress(llamaDexsOverview), boards: llamaDexs,
			board: func(string) string { return "llama-dexs" }},
		"dexs-kinds": {address: fixedAddress(llamaDexsOverview), with: fixedAddress(llamaTagged), pair: llamaDexKinds,
			board: func(string) string { return "llama-dexs-kinds" }},
		"dexs-kind": {address: fixedAddress(llamaDexsOverview), with: fixedAddress(llamaTagged), pair: llamaDexKinds,
			board: func(t string) string { return "llama-dexs:" + t }},
		"options-list": {address: fixedAddress(llamaOptionsOverview), with: fixedAddress(llamaChains), pair: llamaOptions,
			board: func(string) string { return "llama-options" }, bar: llamaOptionsBar},
		"tvl-list": {address: fixedAddress(llamaTagged), boards: llamaTVLs,
			board: func(string) string { return "llama-tvl" }},
		"stablecoin-list": {address: fixedAddress(llamaStableList), boards: llamaStablecoins,
			board: func(string) string { return "llama-stablecoins" }},
		"protocol-fees": {address: func(s string) string { return protocolAddress("fees", s) },
			page: llamaProtocolPage,
			name: func(n string) string { return "Weekly fees of " + n }, unit: USD, flow: Sum, parse: parseLlamaOverview,
			split: func(s string) string { return splitAddress("fees", s) }},
		"protocol-volume": {address: func(s string) string { return protocolAddress("dexs", s) },
			page: llamaProtocolPage,
			name: func(n string) string { return "Weekly volume on " + n }, unit: USD, flow: Sum, parse: parseLlamaOverview,
			split: func(s string) string { return splitAddress("dexs", s) }},
	},
	fixed: []store.Place{
		{Kind: "tvl", Name: "DeFi TVL on Ethereum"},
		{Kind: "stablecoins", Name: "Stablecoins on Ethereum"},
		{Kind: "fees", Name: "Fees on Ethereum"},
		{Kind: "dexs", Name: "DEX volume on Ethereum"},
		{Kind: "tvl-list", Name: "TVL on Ethereum by protocol"},
		{Kind: "fees-list", Name: "Fees on Ethereum by protocol"},
		{Kind: "dexs-list", Name: "DEX volume on Ethereum by DEX"},
		{Kind: "dexs-kinds", Name: "DEX volume on Ethereum by kind of DEX"},
		{Kind: "stablecoin-list", Name: "Stablecoins on Ethereum by supply"},
		{Kind: "options-list", Name: "Options volume on Ethereum by venue"},
	},
	// DefiLlama has no index of its own parts. These are the sections of
	// its site no kind of place reads yet, as its menu names them.
	unread: []string{"Yields", "Lending and borrowing", "Perps", "Bridges", "Treasuries", "Raises", "Hacks", "Unlocks", "ETF flows", "Chain assets"},
	index: []index{
		{address: llamaFeesOverview, read: func(doc []byte) (listed, error) { return llamaPlaces(doc, "protocol-fees", true) }},
		{address: llamaDexsOverview, with: llamaTagged, pair: llamaDexPlaces,
			read: func(doc []byte) (listed, error) { return llamaPlaces(doc, "protocol-volume", false) }},
	},
}

// llamaDexPlaces is the places of the overview of DEX volume, doc, and
// DefiLlama's list of every protocol, tagged: the volume of each DEX,
// and the list of each kind of DEX with at least categoryLeast of them,
// like the prop AMMs.
func llamaDexPlaces(doc, tagged []byte) (listed, error) {
	out, err := llamaPlaces(doc, "protocol-volume", false)
	if err != nil {
		return listed{}, err
	}
	boards, err := llamaDexKinds(doc, tagged)
	if err != nil {
		return listed{}, err
	}
	for _, b := range boards {
		if t, ok := strings.CutPrefix(b.Key, "llama-dexs:"); ok {
			out.places = append(out.places, store.Place{Kind: "dexs-kind", Subject: t, Name: b.Name})
		}
	}
	return out, nil
}

// llamaPlaces is the places an overview's protocols make: a chart of
// the kind for each protocol with a slug and a number over the last 30
// days, the largest of them the core, and, with categories, the list of
// each category with at least categoryLeast of them.
func llamaPlaces(doc []byte, kind string, categories bool) (listed, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return listed{}, err
	}
	var out []store.Place
	largest := llamaLargest(rows)
	count := map[string]int{}
	var order []string
	for _, r := range rows {
		if r.Month <= 0 {
			continue
		}
		if slug.MatchString(r.Slug) {
			out = append(out, store.Place{Kind: kind, Subject: r.Slug, Name: r.Name, Core: largest[r.Slug]})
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

// llamaCoreSize is how many protocols of each overview are in the core,
// as the user chose on 22 December 2026.
const llamaCoreSize = 20

// llamaLargest is the slugs of the llamaCoreSize protocols of rows with
// the most on Ethereum over the last 30 days. Ethereum itself, which the
// overview of fees lists beside them as a chain, is none of them.
func llamaLargest(rows []row) map[string]bool {
	rows = slices.DeleteFunc(slices.Clone(rows), func(r row) bool {
		return r.Month <= 0 || r.Group == "Chain" || !slug.MatchString(r.Slug)
	})
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(b.Month, a.Month) })
	out := map[string]bool{}
	for _, r := range rows[:min(llamaCoreSize, len(rows))] {
		out[r.Slug] = true
	}
	return out
}

// llamaChartCut is what the reader keeps of a chart of DefiLlama's: every
// day and its dollars, about half of the answer, which parseLlamaOverview
// reads as it reads the whole. Every day is kept, since a finding names
// the record of them all. A chart it cannot read is not kept.
func llamaChartCut(doc []byte) ([]byte, error) {
	points, err := parseLlamaOverview(doc)
	if err != nil {
		return nil, err
	}
	chart := make([][2]float64, len(points))
	for i, p := range points {
		chart[i] = [2]float64{float64(p.At.Unix()), p.Value}
	}
	return json.Marshal(map[string][][2]float64{"totalDataChart": chart})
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

// llamaCounted is what DefiLlama says it counts as the fees of each protocol
// of its overview, by the protocol's name. Its fees are of many kinds: what
// borrowers pay Aave, the staking rewards of Lido, and the yield that the
// holders of BlackRock's BUIDL receive. Told as fees paid, a draft of 28
// December 2026 had the fund pay them. It is told whole, or its first sentence
// where it is longer than aboutMost, and never cut.
func llamaCounted(doc []byte) map[string]string {
	var v struct {
		Protocols []struct {
			Name        string          `json:"name"`
			Methodology json.RawMessage `json:"methodology"`
		} `json:"protocols"`
	}
	if decode(doc, &v) != nil {
		return nil
	}
	out := map[string]string{}
	for _, p := range v.Protocols {
		var m struct{ Fees string }
		if json.Unmarshal(p.Methodology, &m) != nil {
			continue
		}
		// Whole where that is short enough, since its sentences belong together
		// and the first of BUIDL's has "U.S. Treasuries" in it.
		said := sources.Plain(m.Fees, sources.MaxText)
		if len([]rune(said)) > aboutMost {
			said = firstSentence(said)
		}
		if said = strings.TrimSuffix(said, "."); said != "" {
			out[p.Name] = "What DefiLlama counts as its fees: " + said + "."
		}
	}
	return out
}

// llamaLag is how many days before the one it is read DefiLlama's sums end: its
// last 7 and 30 days are whole days, and today is not among them. Its fees, DEX
// and options volumes held against the days they add up, 30 December 2026.
const llamaLag = 1

// llamaFees is the boards of the fees on Ethereum: every protocol,
// and the protocols of each category with at least categoryLeast of
// them. No board sums a category: the overview DefiLlama's page of fees
// on Ethereum is drawn from gives each protocol's totals and no total of
// a category, so a finding about one stated numbers Tim could not find
// on the page it linked, in the report of 18 December 2026.
func llamaFees(doc []byte) ([]board, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return nil, err
	}
	counted := llamaCounted(doc)
	for i := range rows {
		rows[i].About = counted[rows[i].Name]
	}
	name := "fees on Ethereum"
	out := []board{{Key: "llama-fees", Name: name, Of: "protocols", Page: llamaFeesPage, Unit: USD, Flow: true, Lag: llamaLag, Rows: rows}}
	g := grouped(rows)
	for _, c := range g.order {
		if len(g.of[c]) >= categoryLeast {
			out = append(out, board{Key: "llama-fees:" + c, Name: name + " in " + c, Of: "protocols", Page: llamaFeesPage, Unit: USD, Flow: true, Lag: llamaLag, Rows: g.of[c]})
		}
	}
	return out, nil
}

// groups is rows by their Group: the groups in the order they first
// come, a row of each that sums its rows, and the rows of each. A row of
// no group is in none.
type groups struct {
	order []string
	sums  []row
	of    map[string][]row
}

func grouped(rows []row) groups {
	g := groups{of: map[string][]row{}}
	at := map[string]int{}
	for _, r := range rows {
		c := r.Group
		if c == "" {
			continue
		}
		i, ok := at[c]
		if !ok {
			i = len(g.sums)
			at[c] = i
			g.order = append(g.order, c)
			g.sums = append(g.sums, row{Name: c})
		}
		s := &g.sums[i]
		s.Month += r.Month
		s.MonthBefore += r.MonthBefore
		s.Week += r.Week
		s.WeekBefore += r.WeekBefore
		g.of[c] = append(g.of[c], r)
	}
	return g
}

// llamaKindsNote says a kind of DEX's volume is the app's own sum. The
// list of the kinds stays, as Tim chose on 17 December 2026 to follow
// the prop AMMs by it, and on 19 December 2026 that its findings say so,
// so neither a draft nor Tim looks for the total on the page it links.
const llamaKindsNote = "A kind's volume is the app's own sum of the DEXs DefiLlama tags that way, a total its page does not show."

// llamaKindWords says what each kind of DEX is, by DefiLlama's tag, since a
// share of RFQ that grew to 15 % told nobody anything. A kind of which this
// says nothing is told by its name alone.
var llamaKindWords = map[string]string{
	"AMM":               "An AMM is a DEX that trades against a pool of tokens at a price a formula sets.",
	"CLMM":              "A CLMM is a DEX with pools whose owners choose the range of prices their tokens trade in, like Uniswap V3.",
	"Prop AMM":          "A prop AMM is a DEX of one trading firm, which trades its own tokens at prices it sets itself all the time.",
	"RFQ":               "An RFQ DEX asks trading firms for a price for each trade, and has no pools.",
	"StableSwap":        "A StableSwap DEX is made for tokens worth the same, like two stablecoins.",
	"Order Book":        "An order book DEX matches the orders of buyers and sellers, as a stock exchange does.",
	"Hook-based AMM":    "A hook-based AMM is a DEX whose pools run code of their own at each trade.",
	"Weighted Pool AMM": "A weighted pool AMM is a DEX whose pools hold their tokens in shares set beforehand.",
}

// llamaDexKinds is the boards of the DEXs on Ethereum by their kind, the
// first tag DefiLlama gives each in tagged, its list of every protocol:
// every kind by the volume of its DEXs, and the DEXs of each kind with
// at least categoryLeast of them, like "Prop AMM volume on Ethereum". A
// DEX of no tag is on neither, and neither is what the overview, doc,
// counts beside the DEXs, like a payment card's volume. The overview
// names a DEX as the list does, so a DEX is found in it by its name.
func llamaDexKinds(doc, tagged []byte) ([]board, error) {
	g, err := llamaDexsBy(doc, tagged)
	if err != nil {
		return nil, err
	}
	if len(g.sums) == 0 {
		return nil, errNoSeries
	}
	for i, r := range g.sums {
		g.sums[i].About = llamaKindWords[r.Name]
	}
	out := []board{{Key: "llama-dexs-kinds", Name: "DEX volume on Ethereum", Of: "kinds of DEX", Page: llamaDexsPage, Unit: USD, Flow: true, Lag: llamaLag, Note: llamaKindsNote, Rows: g.sums}}
	for _, t := range g.order {
		if len(g.of[t]) >= categoryLeast {
			out = append(out, board{Key: "llama-dexs:" + t, Name: t + " volume on Ethereum", Of: "DEXs", Page: llamaDexsPage, Unit: USD, Flow: true, Lag: llamaLag, Note: llamaKindWords[t], Rows: g.of[t]})
		}
	}
	return out, nil
}

// llamaDexsBy is the DEXs of the overview doc by their kind, see
// llamaDexKinds.
func llamaDexsBy(doc, tagged []byte) (groups, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return groups{}, err
	}
	tags, err := llamaTags(tagged)
	if err != nil {
		return groups{}, err
	}
	dexs := rows[:0]
	for _, r := range rows {
		if r.Group == llamaDex {
			r.Group = tags[r.Name]
			dexs = append(dexs, r)
		}
	}
	return grouped(dexs), nil
}

// tagged is DefiLlama's list of every protocol, /lite/protocols2, as
// the reader reads it: each protocol's name and tags.
type tagged struct {
	Protocols []taggedProtocol `json:"protocols"`
	// Held is what the cut adds, see heldByCategory.
	Held map[string]held `json:"held,omitempty"`
}

type taggedProtocol struct {
	Name     string   `json:"name"`
	Tags     []string `json:"tags,omitempty"`
	Category string   `json:"category,omitempty"`
	// Chains is what the protocol holds on Ethereum, now, a week and a
	// month before, which llamaTVLs reads.
	Chains struct {
		Ethereum *locked `json:"Ethereum,omitempty"`
	} `json:"chainTvls,omitzero"`
}

// locked is what a protocol holds on one chain, in dollars, now, a week
// and a month before, as DefiLlama's list of every protocol gives it.
type locked struct {
	Now   *float64 `json:"tvl"`
	Week  *float64 `json:"tvlPrevWeek"`
	Month *float64 `json:"tvlPrevMonth"`
}

func readTagged(doc []byte) (tagged, error) {
	var v tagged
	if err := decode(doc, &v); err != nil {
		return tagged{}, err
	}
	if err := listedMost(len(v.Protocols)); err != nil {
		return tagged{}, err
	}
	return v, nil
}

// listedMost refuses a list of more than maxListed protocols.
func listedMost(n int) error {
	if n > maxListed {
		return fmt.Errorf("it lists %d protocols, more than %d", n, maxListed)
	}
	return nil
}

// wholeProtocol is a protocol as DefiLlama lists it, with what it holds
// on every chain in place of Ethereum alone, so the cut reads the 7 MB
// once for the tags, the levels and the shares.
type wholeProtocol struct {
	taggedProtocol
	On map[string]*locked `json:"chainTvls"`
}

// llamaTaggedCut is what the reader keeps of DefiLlama's list of every
// protocol: the protocols with a tag, by their name and tags, and those
// that hold tvlLeast or more on Ethereum, by their name, category and
// what they hold there, which llamaTags and llamaTVLs read as they read
// the whole, and what the protocols of a category hold on each chain,
// which llamaShares reads, about 220 KB of the 7 MB.
func llamaTaggedCut(doc []byte) ([]byte, error) {
	var v struct {
		Protocols []wholeProtocol `json:"protocols"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if err := listedMost(len(v.Protocols)); err != nil {
		return nil, err
	}
	out := tagged{Protocols: []taggedProtocol{}, Held: heldByCategory(v.Protocols)}
	tags := 0
	for _, whole := range v.Protocols {
		p := whole.taggedProtocol
		p.Chains.Ethereum = whole.On["Ethereum"]
		if e := p.Chains.Ethereum; e == nil || e.Now == nil || *e.Now < tvlLeast || p.Category == "CEX" {
			p.Chains.Ethereum, p.Category = nil, ""
		}
		if len(p.Tags) > 0 {
			tags++
		}
		if len(p.Tags) > 0 || p.Chains.Ethereum != nil {
			out.Protocols = append(out.Protocols, p)
		}
	}
	if tags == 0 {
		return nil, errors.New("it tags no protocol")
	}
	return json.Marshal(out)
}

// tvlLeast is the least a protocol holds on Ethereum for the reader to
// keep it for llamaTVLs, the least a level is told at, see least: 388
// protocols of 9,137 on 21 December 2026.
const tvlLeast = 1_000_000

// llamaTVLPage is DefiLlama's page of Ethereum, which lists every
// protocol by what it holds there.
const llamaTVLPage = "https://defillama.com/chain/ethereum"

// llamaTVLs is the board of the protocols by what they hold on Ethereum,
// from DefiLlama's list of every protocol, tagged: now against a week and
// a month before. An exchange's own wallets are no protocol on chain, and
// DefiLlama's page of Ethereum leaves them out too. A protocol's own page
// counts every chain it runs on, so a finding links to Ethereum's.
func llamaTVLs(doc []byte) ([]board, error) {
	v, err := readTagged(doc)
	if err != nil {
		return nil, err
	}
	var rows []row
	for _, p := range v.Protocols {
		e := p.Chains.Ethereum
		if e == nil || e.Now == nil || p.Category == "CEX" {
			continue
		}
		rows = append(rows, row{Name: p.Name, Group: p.Category, Month: *e.Now, MonthBefore: or0(e.Month), Week: *e.Now, WeekBefore: or0(e.Week)})
	}
	rows, err = checkedRows(rows)
	if err != nil {
		return nil, err
	}
	return []board{{Key: "llama-tvl", Name: "value locked on Ethereum", Of: "protocols", Page: llamaTVLPage, Unit: USD, Rows: rows}}, nil
}

// llamaTags reads DefiLlama's list of every protocol, /lite/protocols2,
// for the first tag of each protocol that has one, by its name, both
// cleaned as a board's names are. Every other field of the list is left
// unread.
func llamaTags(doc []byte) (map[string]string, error) {
	v, err := readTagged(doc)
	if err != nil {
		return nil, err
	}
	tags := map[string]string{}
	for _, p := range v.Protocols {
		if len(p.Tags) == 0 {
			continue
		}
		if name, t := cleanName(p.Name), cleanName(p.Tags[0]); name != "" && t != "" {
			tags[name] = t
		}
	}
	if len(tags) == 0 {
		return nil, errors.New("it tags no protocol")
	}
	return tags, nil
}

// llamaDex is the category DefiLlama gives a DEX.
const llamaDex = "Dexs"

// maxListed is the most protocols DefiLlama's list of every protocol may
// hold, about 9,000 in December 2026.
const maxListed = 50000

// llamaDexs is the board of the DEXs on Ethereum by their volume.
func llamaDexs(doc []byte) ([]board, error) {
	rows, err := llamaProtocols(doc)
	if err != nil {
		return nil, err
	}
	return []board{{Key: "llama-dexs", Name: "DEX volume on Ethereum", Of: "DEXs", Page: llamaDexsPage, Unit: USD, Flow: true, Lag: llamaLag, Rows: rows}}, nil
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

// llamaVenuesNote says a venue listed more than once is the app's own
// sum of its listings, see llamaOptions, as Tim chose on 19 December
// 2026 for the kinds of DEX, see llamaKindsNote.
const llamaVenuesNote = "A venue DefiLlama lists more than once is the app's own sum of its listings, a total no page of DefiLlama shows."

// llamaOptionsBar is the bar of the list of options venues, see
// kind.bar: a venue that passes Derive to lead, a venue's week that
// jumps, see llamaOptionsJump, both stand 2, or a share of the top that
// moves by 30 points. Derive holds over 90 % of the volume, so every
// other rule tells of venues of a few million dollars a month: replayed
// over the year to 17 December 2026, the rules alone told 464 things,
// more than one a day, and at the bar four stories, CallPut's week
// jumping three times and Panoptic's once.
const llamaOptionsBar = 2

// llamaOptionsJump is the least week of a venue whose jump is told, see
// RuleJump: $10 million, five times its usual week or more.
const llamaOptionsJump = 10e6

// llamaOptions is the board of the options venues on Ethereum and the
// chains that run on it, by their notional volume, from DefiLlama's
// overview of options, doc, and its index of chains, chains. A venue
// is on it when every chain it runs on is Ethereum or runs on it, so a
// venue on Hyperliquid or its own chain, like Paradex, is not, and
// neither is one that also runs on another, whose volume DefiLlama does
// not split by chain over a week. The listings of one venue, like
// Derive's V1, V2 and V3, are one row, by DefiLlama's parent protocol,
// named for the listing with the most volume, so a venue moving to a new
// listing is not read as one venue falling and another coming up.
func llamaOptions(doc, chains []byte) ([]board, error) {
	on, err := sources.ParseChains(chains)
	if err != nil {
		return nil, err
	}
	var v struct {
		Protocols []struct {
			Name   string   `json:"name"`
			Parent *string  `json:"parentProtocol"`
			Chains []string `json:"chains"`
		} `json:"protocols"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	// venue is the parent of each listing on Ethereum, by its name, or
	// the listing's own name when it has none.
	venue := map[string]string{}
	for _, p := range v.Protocols {
		if len(p.Chains) == 0 || slices.ContainsFunc(p.Chains, func(c string) bool { _, ok := slices.BinarySearch(on, c); return !ok }) {
			continue
		}
		name := cleanName(p.Name)
		venue[name] = name
		if p.Parent != nil && *p.Parent != "" {
			venue[name] = "parent " + cleanName(*p.Parent)
		}
	}
	rows, err := llamaProtocols(doc)
	if err != nil {
		return nil, err
	}
	joined := map[string]*row{}
	// largest is the listing with the most volume over 30 days of each
	// venue, whose name and slug the venue's row takes.
	largest := map[string]float64{}
	var order []string
	for _, r := range rows {
		key, ok := venue[r.Name]
		if !ok {
			continue
		}
		j, ok := joined[key]
		if !ok {
			j = &row{}
			joined[key] = j
			order = append(order, key)
		}
		if r.Month >= largest[key] || j.Name == "" {
			largest[key], j.Name, j.Slug, j.Group = r.Month, r.Name, r.Slug, r.Group
		}
		j.Month += r.Month
		j.MonthBefore += r.MonthBefore
		j.Week += r.Week
		j.WeekBefore += r.WeekBefore
	}
	out := make([]row, 0, len(order))
	for _, key := range order {
		out = append(out, *joined[key])
	}
	if out, err = checkedRows(out); err != nil {
		return nil, fmt.Errorf("it lists no options venue on Ethereum: %w", err)
	}
	return []board{{Key: "llama-options", Name: "options volume on Ethereum and its layer 2s", Of: "options venues",
		Page: llamaOptionsPage, RowPage: llamaProtocolPage, Unit: USD, Flow: true, Lag: llamaLag, Jump: llamaOptionsJump, Note: llamaVenuesNote, Rows: out}}, nil
}

// llamaChainsCut is what the reader keeps of DefiLlama's index of
// everything it lists: each chain that runs on Ethereum, as running on
// it, a few KB of the 9 MB, which sources.ParseChains reads as it reads
// the whole.
func llamaChainsCut(doc []byte) ([]byte, error) {
	on, err := sources.ParseChains(doc)
	if err != nil {
		return nil, err
	}
	type parent struct {
		Chain string `json:"chain"`
	}
	type chain struct {
		Parent parent `json:"parent"`
	}
	out := map[string]chain{}
	for _, c := range on {
		if c != "Ethereum" {
			out[c] = chain{Parent: parent{Chain: "Ethereum"}}
		}
	}
	return json.Marshal(map[string]map[string]chain{"chainCoingeckoIds": out})
}
