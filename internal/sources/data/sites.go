package data

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// The addresses of growthepie's answers the reader reads.
const (
	growthepieMaster = "https://api.growthepie.com/v1/master.json"
	growthepiePages  = "https://www.growthepie.com"
)

// growthepieChart is a kind of place of growthepie: one of its
// fundamentals on one chain, the subject, read from
// /v1/metrics/chains/{chain}/{metric}.json, with the page of the metric,
// which shows every chain.
func growthepieChart(metric, path, unit, flow string, name func(chain string) string) kind {
	return kind{
		address: func(chain string) string {
			return "https://api.growthepie.com/v1/metrics/chains/" + url.PathEscape(chain) + "/" + metric + ".json"
		},
		page: fixedAddress(growthepiePages + path),
		name: name, unit: unit, flow: flow, parse: parseGrowthepie,
	}
}

// growthepieKinds is every fundamental of growthepie the reader reads, by
// its key in master.json. A level, like value secured, has no flow, a
// number counted each day is summed over the week, and one that is a
// day's count of something, like active addresses, or a day's median,
// like the cost of a transaction, is its week's mean. Profit, which goes
// below zero where every rule reads a share of the number before, is
// left out, and the map names it as unread.
var growthepieKinds = map[string]kind{
	"tvl": growthepieChart("tvl", "/fundamentals/total-value-secured", USD, "",
		func(c string) string { return "Value secured on " + c }),
	"txcount": growthepieChart("txcount", "/fundamentals/transaction-count", Count, Sum,
		func(c string) string { return "Weekly transactions on " + c }),
	"daa": growthepieChart("daa", "/fundamentals/daily-active-addresses", Count, Mean,
		func(c string) string { return "Daily active addresses on " + c + ", weekly average" }),
	"stables_mcap": growthepieChart("stables_mcap", "/fundamentals/stablecoin-market-cap", USD, "",
		func(c string) string { return "Stablecoins on " + c }),
	"fees": growthepieChart("fees", "/fundamentals/fees-paid-by-users", USD, Sum,
		func(c string) string { return "Weekly fees paid by users of " + c }),
	"rent_paid": growthepieChart("rent_paid", "/fundamentals/rent-paid", USD, Sum,
		func(c string) string { return "Weekly rent " + c + " paid to Ethereum" }),
	"fdv": growthepieChart("fdv", "/fundamentals/fully-diluted-valuation", USD, "",
		func(c string) string { return "Fully diluted value of " + c + "'s token" }),
	"market_cap": growthepieChart("market_cap", "/fundamentals/market-cap", USD, "",
		func(c string) string { return "Market cap of " + c + "'s token" }),
	"app_revenue": growthepieChart("app_revenue", "/fundamentals/app-revenue", USD, Sum,
		func(c string) string { return "Weekly revenue of the apps on " + c }),
	// The median a transaction cost in dollars a day, fractions of a cent
	// on a layer 2, $0.008 to $0.15 on Ethereum in the two weeks to 12
	// December 2026, so its floor is its own.
	"txcosts": growthepieFloored("txcosts", "/fundamentals/transaction-costs", Price, Mean, 0.0001,
		func(c string) string { return "Median transaction cost on " + c + ", weekly average" }),
	// The gas a chain processed a second, in millions, 2.5 on Ethereum in
	// December 2026.
	"throughput": growthepieFloored("throughput", "/fundamentals/throughput", MGas, Mean, 1,
		func(c string) string { return "Throughput of " + c + ", weekly average" }),
}

// growthepieFloored is growthepieChart with a floor of its own, for a
// fundamental whose numbers are far under the floor of their unit.
func growthepieFloored(metric, path, unit, flow string, floor float64, name func(chain string) string) kind {
	k := growthepieChart(metric, path, unit, flow, name)
	k.least = floor
	return k
}

// growthepieDA is a kind of place of growthepie's data availability: one
// of its metrics on one layer the layer 2s post their data to, the
// subject, read from /v1/metrics/data_availability/{layer}/{metric}.json,
// in the same shape as a chain's, with the page of the metric, which
// shows every layer. Its floor is its own: Ethereum's blobs cost $664 to
// $17,177 a week in the six weeks to 20 December 2026, far under a
// chain's fees, and there is news when that changes.
func growthepieDA(metric, path, unit, flow string, floor float64, name func(layer string) string) kind {
	return kind{
		address: func(layer string) string {
			return "https://api.growthepie.com/v1/metrics/data_availability/" + url.PathEscape(layer) + "/" + metric + ".json"
		},
		page: fixedAddress(growthepiePages + "/data-availability/" + path),
		name: name, unit: unit, flow: flow, parse: parseGrowthepie, least: floor,
	}
}

// growthepieDAKinds is every metric of growthepie's data availability the
// reader reads, by its key in master.json's da_metrics with da_ before it,
// so it is never taken for a chain's metric of the same key. The page of
// each is the path growthepie's own site gives it.
var growthepieDAKinds = map[string]kind{
	"da_blob_count": growthepieDA("blob_count", "blob-count", Count, Sum, 1_000,
		func(l string) string { return "Weekly blobs posted to " + l }),
	"da_data_posted": growthepieDA("data_posted", "data-posted", GB, Sum, 1,
		func(l string) string { return "Weekly data posted to " + l }),
	"da_fees_paid": growthepieDA("fees_paid", "fees-paid", USD, Sum, 100,
		func(l string) string { return "Weekly fees paid for data on " + l }),
	"da_fees_per_mbyte": growthepieDA("fees_per_mbyte", "fees-paid-per-megabyte", Price, Mean, 0.0001,
		func(l string) string { return "Fees paid per MB of data on " + l + ", weekly average" }),
	"da_blob_producers": growthepieDA("blob_producers", "da-consumers", Count, Mean, 10,
		func(l string) string { return "Chains posting data to " + l + ", weekly average" }),
}

// growthepieLayers names the layers of data availability whose name on
// growthepie says what they are made of rather than what they are, so a
// finding reads "posted to Ethereum", not "posted to Ethereum Blobs".
var growthepieLayers = map[string]string{
	"da_ethereum_blobs":    "Ethereum",
	"da_ethereum_calldata": "Ethereum's calldata",
}

// growthepie is growthepie: every fundamental it shows of Ethereum and of
// each layer 2 it follows, and of the layers they post their data to,
// mapped from its master.json.
var growthepie = site{
	Address: "https://www.growthepie.com",
	Name:    "growthepie",
	Section: "layer2",
	kinds:   joined(growthepieKinds, growthepieDAKinds, map[string]kind{"da_consumers": growthepieRollups}),
	index:   []index{{address: growthepieMaster, read: growthepieMap, with: growthepieQuarter, pair: growthepieCoreMap}},
	core:    growthepieCore,
	kept: map[string]keep{
		growthepieQuarter:   {most: growthepieMost, cut: growthepieTopCut},
		growthepieConsumers: {most: growthepieMost, cut: growthepieConsumersCut},
	},
	fixed:    []store.Place{{Kind: "da_consumers", Subject: blobscanLayer, Name: "Rollups by data posted to Ethereum in blobs"}},
	followed: []string{"da_consumers/" + blobscanLayer},
	// 1: the layers of data availability. 2: transaction costs and
	// throughput. 3: Ethereum's blobs and their fees left to Blobscan,
	// for a few hours of 21 December 2026. 4: both read again, as the
	// user asked, so two sources confirm one number. 5: the core.
	// 6: the rollups by data posted.
	version: 6,
}

// joined is the kinds of every map in one.
func joined(all ...map[string]kind) map[string]kind {
	out := map[string]kind{}
	for _, m := range all {
		maps.Copy(out, m)
	}
	return out
}

// growthepieSums are chains of growthepie that are sums of others, which
// its API serves no chart of.
var growthepieSums = map[string]bool{"all_l2s": true, "multiple": true}

// growthepieMap reads growthepie's master.json: a place for every
// fundamental the reader reads on every chain that shows it, and for
// every metric of data availability on every layer that shows it, and as
// unread the fundamentals it does not read and the metrics of apps.
func growthepieMap(doc []byte) (listed, error) {
	type entry struct {
		Name      string   `json:"name"`
		Supported []string `json:"supported_chains"`
	}
	var v struct {
		Chains map[string]struct {
			Name       string   `json:"name"`
			Deployment string   `json:"deployment"`
			Excluded   []string `json:"excluded_metrics"`
		} `json:"chains"`
		Metrics map[string]struct {
			Name      string   `json:"name"`
			Supported []string `json:"supported_chains"`
		} `json:"metrics"`
		Layers map[string]struct {
			Name string `json:"name"`
		} `json:"da_layers"`
		DA   map[string]entry `json:"da_metrics"`
		Apps map[string]entry `json:"app_metrics"`
	}
	if err := decode(doc, &v); err != nil {
		return listed{}, err
	}
	var out listed
	for _, key := range slices.Sorted(maps.Keys(v.Metrics)) {
		metric := v.Metrics[key]
		if _, ok := growthepieKinds[key]; !ok {
			out.unread = append(out.unread, metric.Name)
			continue
		}
		for _, id := range metric.Supported {
			chain, ok := v.Chains[id]
			if !ok || chain.Deployment != "PROD" || growthepieSums[id] || !slug.MatchString(id) || slices.Contains(chain.Excluded, key) {
				continue
			}
			out.places = append(out.places, store.Place{Kind: key, Subject: id, Name: chain.Name})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(v.DA)) {
		metric := v.DA[key]
		if _, ok := growthepieDAKinds["da_"+key]; !ok {
			out.unread = append(out.unread, "Data availability: "+metric.Name)
			continue
		}
		for _, id := range metric.Supported {
			layer, ok := v.Layers[id]
			if !ok || !slug.MatchString(id) {
				continue
			}
			name := cmp.Or(growthepieLayers[id], layer.Name)
			out.places = append(out.places, store.Place{Kind: "da_" + key, Subject: id, Name: name})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(v.Apps)) {
		out.unread = append(out.unread, "Apps: "+v.Apps[key].Name)
	}
	if len(out.places) == 0 {
		return listed{}, errNoSeries
	}
	return out, nil
}

// The addresses of growthepie's answers its core is read from. The
// fundamentals of the last 90 days, which its top layer 2s are worked out
// from, are 3.5 MB and grow with every chain, so they are kept like
// llamaTagged, cut to what growthepieTop reads.
const (
	growthepieDays     = "https://api.growthepie.com/v1/fundamentals_7d.json"
	growthepieQuarter  = "https://api.growthepie.com/v1/fundamentals.json"
	growthepieMost     = 32 << 20
	growthepieEthereum = "ethereum"
	// growthepieTopSize is how many layer 2s are in the core, as the user
	// chose on 22 December 2026, and growthepieTopDays the days they are
	// ranked over.
	growthepieTopSize = 10
	growthepieTopDays = 30
)

// growthepieCore is the core of growthepie: eight numbers of Ethereum
// and of the ten largest layer 2s, as the user chose on 22 December 2026.
// Users come first, whose moves were missed most.
var growthepieCore = &core{
	kinds: []coreKind{
		{"daa", "active addresses"},
		{"txcount", "transactions"},
		{"fees", "fees"},
		{"app_revenue", "app revenue"},
		{"tvl", "value secured"},
		{"stables_mcap", "stablecoins"},
		{"txcosts", "transaction costs"},
		{"throughput", "throughput"},
	},
	recent:  growthepieDays,
	history: func(kind string) string { return "https://api.growthepie.com/v1/export/" + kind + ".json" },
	most:    growthepieMost,
	read:    readGrowthepieRows,
}

// growthepieMetrics is the name growthepie's rows give the metric of each
// kind of place of the core, in dollars where they give ETH too.
var growthepieMetrics = map[string]string{
	"daa":          "daa",
	"txcount":      "txcount",
	"fees":         "fees_paid_usd",
	"app_revenue":  "app_fees_usd",
	"tvl":          "tvl",
	"stables_mcap": "stables_mcap",
	"txcosts":      "txcosts_median_usd",
	"throughput":   "gas_per_second",
}

// A growthepieRow is one metric of one chain on one day.
type growthepieRow struct {
	Metric string   `json:"metric_key"`
	Chain  string   `json:"origin_key"`
	Date   string   `json:"date"`
	Value  *float64 `json:"value"`
}

// readGrowthepieRows reads the values of places from an answer of
// growthepie's in rows, one a metric, a chain and a day: its
// fundamentals of the last days, and the export of one metric. A row of
// no other place and one with no value are left out.
func readGrowthepieRows(doc []byte, places []store.Place) (map[string][]point, error) {
	var rows []growthepieRow
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	type of struct{ metric, chain string }
	keys := map[of]string{}
	for _, p := range places {
		keys[of{growthepieMetrics[p.Kind], p.Subject}] = p.Key()
	}
	out := map[string][]point{}
	for _, r := range rows {
		key, ok := keys[of{r.Metric, r.Chain}]
		if !ok || r.Value == nil {
			continue
		}
		at, err := time.Parse(time.DateOnly, r.Date)
		if err != nil {
			return nil, err
		}
		out[key] = append(out[key], point{At: at, Value: *r.Value})
	}
	if len(out) == 0 {
		return nil, errNoSeries
	}
	return out, nil
}

// growthepieTopCut is what the reader keeps of growthepie's fundamentals
// of the last 90 days: of each chain what it secured, its transactions
// and its fees, each added up over the newest growthepieTopDays days, one
// row each, which growthepieTop reads as it reads the whole.
func growthepieTopCut(doc []byte) ([]byte, error) {
	var rows []growthepieRow
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	newest := time.Time{}
	days := make([]time.Time, len(rows))
	for i, r := range rows {
		at, err := time.Parse(time.DateOnly, r.Date)
		if err != nil {
			return nil, err
		}
		days[i] = at
		if at.After(newest) {
			newest = at
		}
	}
	type of struct{ metric, chain string }
	sums := map[of]float64{}
	for i, r := range rows {
		if slices.Contains(growthepieRanked, r.Metric) && r.Value != nil && days[i].After(newest.AddDate(0, 0, -growthepieTopDays)) {
			sums[of{r.Metric, r.Chain}] += *r.Value
		}
	}
	out := []growthepieRow{}
	for k, sum := range sums {
		out = append(out, growthepieRow{Metric: k.metric, Chain: k.chain, Date: newest.Format(time.DateOnly), Value: &sum})
	}
	if len(out) == 0 {
		return nil, errNoSeries
	}
	slices.SortFunc(out, func(a, b growthepieRow) int {
		return cmp.Or(cmp.Compare(a.Metric, b.Metric), cmp.Compare(a.Chain, b.Chain))
	})
	return json.Marshal(out)
}

// growthepieRanked is the metrics the largest layer 2s are ranked by:
// what is on them, how much they are used and what is paid for it. One
// alone puts a chain on top that is small in the others.
var growthepieRanked = []string{"tvl", "txcount", "fees_paid_usd"}

// growthepieTop is the largest of chains, the first largest: those with
// the best place on the average over growthepieRanked, in rows as
// growthepieTopCut keeps them. A chain with no number of a metric stands
// last in it.
func growthepieTop(doc []byte, chains []string) ([]string, error) {
	var rows []growthepieRow
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	places := map[string]int{}
	for _, metric := range growthepieRanked {
		sum := map[string]float64{}
		for _, r := range rows {
			if r.Metric == metric && r.Value != nil {
				sum[r.Chain] = *r.Value
			}
		}
		if len(sum) == 0 {
			return nil, errNoSeries
		}
		for _, c := range chains {
			for _, other := range chains {
				if sum[other] > sum[c] || sum[c] <= 0 {
					places[c]++
				}
			}
		}
	}
	top := slices.Clone(chains)
	slices.SortStableFunc(top, func(a, b string) int { return cmp.Compare(places[a], places[b]) })
	return top[:min(growthepieTopSize, len(top))], nil
}

// growthepieCoreMap is growthepieMap with the places of its core marked:
// the eight numbers of Ethereum and of the largest layer 2s, worked out
// from quarter, its fundamentals.
func growthepieCoreMap(master, quarter []byte) (listed, error) {
	out, err := growthepieMap(master)
	if err != nil {
		return listed{}, err
	}
	var chains []string
	for _, p := range out.places {
		if _, ok := growthepieMetrics[p.Kind]; ok && p.Subject != growthepieEthereum && !slices.Contains(chains, p.Subject) {
			chains = append(chains, p.Subject)
		}
	}
	top, err := growthepieTop(quarter, chains)
	if err != nil {
		return listed{}, err
	}
	for i, p := range out.places {
		_, ok := growthepieMetrics[p.Kind]
		out.places[i].Core = ok && (p.Subject == growthepieEthereum || slices.Contains(top, p.Subject))
	}
	return out, nil
}

// The addresses of ETHBEAT's answers the reader reads, and its front
// page, which the places of all layer 2s together link to.
const (
	ethbeatProjects = "https://api.ethbeat.org/v1/projects"
	ethbeatAPI      = "https://api.ethbeat.org/openapi"
	ethbeatPage     = "https://ethbeat.org"
)

// ethbeatProjectPage is ETHBEAT's page of one layer 2 or 3, by its slug,
// where L2BEAT kept it before it was named ETHBEAT.
func ethbeatProjectPage(slug string) string {
	return ethbeatPage + "/scaling/projects/" + url.PathEscape(slug)
}

// ethbeatProject is the address of a project's chart of the kind, tvs
// or activity.
func ethbeatProject(kind string) func(string) string {
	return func(id string) string {
		return "https://api.ethbeat.org/v1/" + kind + "/" + url.PathEscape(id) + "?range=max"
	}
}

// ethbeat is ETHBEAT: what the layer 2s and 3s together secure and do,
// the same of each of them, and the lists of them by value secured,
// mapped from its list of projects.
var ethbeat = site{
	Address: "https://ethbeat.org",
	Name:    "ETHBEAT",
	Section: "layer2",
	kinds: map[string]kind{
		"tvs": {address: fixedAddress("https://api.ethbeat.org/v1/tvs?range=max"), page: fixedAddress(ethbeatPage),
			name: named("Value secured by layer 2s"), unit: USD, parse: parseEthbeatTVS},
		"activity": {address: fixedAddress("https://api.ethbeat.org/v1/activity?range=max"), page: fixedAddress(ethbeatPage),
			name: named("Weekly operations on layer 2s"), unit: Count, flow: Sum, parse: parseEthbeatActivity},
		"project-tvs": {address: ethbeatProject("tvs"), page: ethbeatProjectPage,
			name: func(n string) string { return "Value secured by " + n }, unit: USD, parse: parseEthbeatTVS},
		"project-activity": {address: ethbeatProject("activity"), page: ethbeatProjectPage,
			name: func(n string) string { return "Weekly operations on " + n }, unit: Count, flow: Sum, parse: parseEthbeatActivity},
		"projects": {address: fixedAddress(ethbeatProjects), boards: ethbeatBoards,
			board: func(layer string) string { return "ethbeat:" + layer }},
	},
	fixed: []store.Place{
		{Kind: "tvs", Name: "Value secured by layer 2s"},
		{Kind: "activity", Name: "Operations on layer 2s"},
		{Kind: "projects", Subject: "layer2", Name: "Layer 2s by value secured"},
		{Kind: "projects", Subject: "layer3", Name: "Layer 3s by value secured"},
	},
	index: []index{
		{address: ethbeatProjects, read: ethbeatMap},
		{address: ethbeatAPI, read: ethbeatUnread, extra: true},
	},
}

// ethbeatProjectEntry is a project of ETHBEAT's /v1/projects: a layer 2
// or 3 with what it secures now and how that moved in a week.
type ethbeatProjectEntry struct {
	ID string `json:"id"`
	// Slug is the project's name in the address of its page, which is
	// not always its ID: 7 of the 88 layer 2s and 3s of 23 December 2026
	// had another, OP Mainnet, World Chain and ZKsync Era among them, and
	// their links led to pages that are not there.
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Layer      string `json:"layer"`
	IsArchived bool   `json:"isArchived"`
	// Gas and Associated are the symbols of the tokens its fees are paid
	// in and of its own, see liveTokens.
	Gas        []string `json:"gasTokens,omitempty"`
	Associated []string `json:"associatedTokens,omitempty"`
	TVS        *struct {
		Breakdown struct {
			Total float64 `json:"total"`
		} `json:"breakdown"`
		Change7d float64 `json:"change7d"`
	} `json:"tvs"`
}

// running says p is a layer 2 or 3 that still runs.
func (p ethbeatProjectEntry) running() bool {
	return !p.IsArchived && strings.HasPrefix(p.Layer, "layer")
}

// page is the slug of the page of a project, its ID for one that gives
// none the reader can ask for.
func (p ethbeatProjectEntry) page() string {
	if slug.MatchString(p.Slug) {
		return p.Slug
	}
	return p.ID
}

func readEthbeatProjects(doc []byte) ([]ethbeatProjectEntry, error) {
	var v []ethbeatProjectEntry
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if len(v) > maxRows {
		return nil, fmt.Errorf("%d projects is more than a list has", len(v))
	}
	return v, nil
}

// runningCut is what a site of prices keeps of ETHBEAT's projects: the
// name and the tokens of each layer 2 and 3 that still runs, as
// readEthbeatProjects reads them.
func runningCut(doc []byte) ([]byte, error) {
	v, err := readEthbeatProjects(doc)
	if err != nil {
		return nil, err
	}
	out := []ethbeatProjectEntry{}
	for _, p := range v {
		if p.running() {
			out = append(out, ethbeatProjectEntry{ID: p.ID, Name: p.Name, Layer: p.Layer, Gas: p.Gas, Associated: p.Associated})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no layer 2 that runs")
	}
	return json.Marshal(out)
}

// ethbeatMap reads ETHBEAT's projects: the value secured and the activity
// of every layer 2 and 3 that is not archived and secures something.
func ethbeatMap(doc []byte) (listed, error) {
	v, err := readEthbeatProjects(doc)
	if err != nil {
		return listed{}, err
	}
	var out listed
	for _, p := range v {
		if !p.running() || p.TVS == nil || p.TVS.Breakdown.Total <= 0 || !slug.MatchString(p.ID) {
			continue
		}
		out.places = append(out.places,
			store.Place{Kind: "project-tvs", Subject: p.ID, Name: p.Name, Page: ethbeatProjectPage(p.page())},
			store.Place{Kind: "project-activity", Subject: p.ID, Name: p.Name, Page: ethbeatProjectPage(p.page())})
	}
	if len(out.places) == 0 {
		return listed{}, errNoSeries
	}
	return out, nil
}

// ethbeatBoards is ETHBEAT's layer 2s and layer 3s each by the value they
// secure, now and a week before.
func ethbeatBoards(doc []byte) ([]board, error) {
	v, err := readEthbeatProjects(doc)
	if err != nil {
		return nil, err
	}
	var out []board
	for _, layer := range []struct{ key, name, of string }{{"layer2", "value secured by layer 2s", "layer 2s"}, {"layer3", "value secured by layer 3s", "layer 3s"}} {
		b := board{Key: "ethbeat:" + layer.key, Name: layer.name, Of: layer.of, Page: ethbeatPage, RowPage: ethbeatProjectPage, Unit: USD, Week: true}
		for _, p := range v {
			if p.IsArchived || p.Layer != layer.key || p.TVS == nil || p.TVS.Change7d <= -1 {
				continue
			}
			now := p.TVS.Breakdown.Total
			before := now / (1 + p.TVS.Change7d)
			b.Rows = append(b.Rows, row{Name: p.Name, Slug: p.page(), Month: now, MonthBefore: before, Week: now, WeekBefore: before})
		}
		rows, err := checkedRows(b.Rows)
		if err != nil {
			continue
		}
		b.Rows = rows
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, errNoSeries
	}
	return out, nil
}

// ethbeatUnread reads ETHBEAT's own list of its API, its OpenAPI
// description, and names each part of it no kind of place reads, by its
// summary. A part that looks one thing up by an address or a token is no
// part of the site to walk, and is left out.
func ethbeatUnread(doc []byte) (listed, error) {
	var v struct {
		Paths map[string]map[string]struct {
			Summary string `json:"summary"`
		} `json:"paths"`
	}
	if err := decode(doc, &v); err != nil {
		return listed{}, err
	}
	read := map[string]bool{"/v1/projects": true, "/v1/tvs": true, "/v1/tvs/{projectId}": true, "/v1/activity": true, "/v1/activity/{projectId}": true}
	var out listed
	for _, path := range slices.Sorted(maps.Keys(v.Paths)) {
		if read[path] || strings.Contains(path, "{address}") || strings.Contains(path, "{tokenId}") {
			continue
		}
		if get, ok := v.Paths[path]["get"]; ok && get.Summary != "" {
			out.unread = append(out.unread, get.Summary)
		}
	}
	return out, nil
}
