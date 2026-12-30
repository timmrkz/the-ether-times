package data

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// venues compares the exchanges' prices of each asset two of them list,
// hour by hour: a gap between them that holds is news of its own, as
// Tim asked on 18 December 2026, "if there are dislocations, that's
// probably a news item in itself". An asset is compared on each
// exchange that lists it and trades gapVolume or more of it a day,
// since a thin pair's last trade can be hours old, see the decision
// record 2026-12-18-prices-read-from-exchanges.md, Later: the gap
// between exchanges. Each hour its cheapest close and its dearest are
// held apart, so one exchange apart from the others is one gap.
// Binance's closes are in USDT, so each is turned into dollars by what
// USDT closed at on Coinbase that hour, and a gap is never Tether's own
// distance from the dollar, see Later: Binance in the gap.
var venues = site{
	Address: "https://www.kraken.com/prices",
	Name:    "Coinbase, Kraken and Binance compared",
	Section: "defi",
	// 1: the assets two of the exchanges list, not those all list. 2: only
	// the layer 2s ETHBEAT lists too, see layerTokens.
	version: 2,
	kinds: map[string]kind{
		// A gap is read from the hourly closes of each exchange it is
		// compared on, through that exchange's own site, see closes. Its
		// address and parse are Coinbase's hours, the first exchange's.
		"gap": {
			address: func(product string) string { return coinbaseHours(product, time.Time{}, time.Time{}) },
			name:    func(name string) string { return name },
			unit:    Price,
			parse:   parseCoinbaseCandles,
		},
	},
	kept: map[string]keep{
		llamaAll:        {most: llamaAllMost, cut: protocolsCut},
		llamaChains:     {most: llamaChainsMost, cut: assetsIndexCut},
		ethbeatProjects: {most: sources.MaxAnswer, cut: runningCut},
		// Kraken's ticker of every pair keys some by older names, so its
		// list of pairs is read with it, about once a day.
		krakenPairs: {most: krakenPairsMost, cut: krakenPairsCut},
	},
	compares: []*site{&coinbase, &kraken, &binance},
}

// usdtProduct is Coinbase's product of Tether's USDT against the dollar,
// whose hourly closes turn Binance's into dollars.
const usdtProduct = "USDT-USD"

// What a gap is: the cheapest and the dearest close of an hour, of the
// exchanges compared, apart by gapLeast of their middle or more, for
// gapHeld hours running or more, on an exchange that traded gapVolume
// dollars or more of the asset in the last 24 hours. gapHours is the
// hours of closes it is held against, the most Kraken gives.
const (
	gapLeast  = 0.01
	gapHeld   = 2
	gapVolume = 1_000_000
	gapHours  = 720
)

// coinbaseHours is the address of a product's hourly candles on Coinbase
// from the hour from to the hour to, its newest 300 for none.
func coinbaseHours(product string, from, to time.Time) string {
	u := "https://api.exchange.coinbase.com/products/" + url.PathEscape(product) + "/candles?granularity=3600"
	if !from.IsZero() {
		u += "&start=" + from.UTC().Format(time.RFC3339) + "&end=" + to.UTC().Format(time.RFC3339)
	}
	return u
}

// krakenHours is the address of a product's newest 720 hourly candles on
// Kraken.
func krakenHours(product string) string {
	return "https://api.kraken.com/0/public/OHLC?pair=" + url.QueryEscape(krakenPair(product)) + "&interval=60"
}

// remapGaps reads the assets again: those two or more of the exchanges
// compared read, each by its own rules, as places of kind gap, each with
// the exchanges whose rules took it in. An exchange whose assets cannot
// be read is left out, and the map says why. It fails only when fewer
// than two can be read.
func (st site) remapGaps(fetch func(address string) ([]byte, error), m *store.Map, briefs int) error {
	common := map[string]store.Place{}
	var left []error
	read := 0
	for _, v := range st.compares {
		// A gap compares no coin held at a dollar and no cross, so the
		// exchange's assets are read without them, and DefiLlama's
		// stablecoins are not asked.
		assets := *v
		assets.kinds = map[string]kind{"price": v.kinds["price"]}
		var vm store.Map
		if err := assets.remapPrices(fetch, &vm, briefs); err != nil {
			left = append(left, err)
			continue
		}
		read++
		for _, p := range vm.Places {
			// A gap is between prices in dollars: a cross is no gap's
			// asset, and a coin held at a dollar is off its peg on one
			// exchange, not apart from the others.
			if p.Kind != "price" {
				continue
			}
			c := common[p.Subject]
			c.Kind, c.Subject, c.Name, c.Page = "gap", p.Subject, p.Name, p.Page
			c.Sites = append(c.Sites, v.Address)
			common[p.Subject] = c
		}
	}
	if read < 2 {
		return errors.Join(left...)
	}
	known := map[string]store.Place{}
	for _, p := range m.Places {
		known[p.Key()] = p
	}
	var places []store.Place
	for _, p := range common {
		if len(p.Sites) < 2 {
			continue
		}
		if old, ok := known[p.Key()]; ok {
			p.Seen, p.Visited, p.Failed = old.Seen, old.Visited, old.Failed
		}
		places = append(places, p)
	}
	if len(places) == 0 {
		return errors.New("no asset is listed on two of the exchanges compared")
	}
	slices.SortFunc(places, func(a, b store.Place) int { return cmp.Compare(a.Name, b.Name) })
	m.Places, m.Unread, m.Mapped, m.Unmapped, m.Version = places, nil, briefs, "", st.version
	if len(left) > 0 {
		m.Unmapped = short(errors.Join(left...).Error())
	}
	return nil
}

// traded is the dollars each product traded in the last 24 hours on
// each exchange compared, from its ticker of every product, and its list
// of pairs where it has one, kept about once a day through get. An
// exchange that cannot be read is left out, with why, so the others are
// still compared. It fails only when fewer than two can be read.
func traded(fetch, get func(address string) ([]byte, error), compares []*site) (map[*site]map[string]float64, map[*site]error, error) {
	out := map[*site]map[string]float64{}
	left := map[*site]error{}
	for _, v := range compares {
		stats, err := fetch(v.venue.stats)
		var pairs []byte
		if err == nil && v.venue.pairs != "" {
			pairs, err = get(v.venue.pairs)
		}
		var quotes map[string]quote
		if err == nil {
			quotes, err = v.venue.quotes(stats, pairs)
		}
		if err != nil {
			left[v] = fmt.Errorf("%s's prices could not be read: %w", v.Name, err)
			continue
		}
		out[v] = map[string]float64{}
		for _, q := range quotes {
			out[v][q.product] = q.volume
		}
	}
	if len(out) < 2 {
		return nil, nil, errors.Join(slices.Collect(maps.Values(left))...)
	}
	return out, left, nil
}

// closesKey is the key on the map of the hourly closes of product kept
// from the exchange v, see keptCloses.
func closesKey(v *site, product string) string { return "hours:" + product + " " + v.Address }

// keptCloses is the hourly closes of product on the exchange v from the
// hour first to before the hour to: those kept, and those after the last
// kept, asked of the exchange, issue 399. All gapHours of them were asked
// at every collection before, about 7 s of each. kept is the closes as
// they are kept again, an hour with no trade as 0.
func keptCloses(fetch func(address string) ([]byte, error), v *site, product string, kept store.Series, first, to time.Time) (map[time.Time]float64, store.Series, error) {
	out := map[time.Time]float64{}
	since := time.Time{}
	if kept.Step == time.Hour && len(kept.Values) > 0 {
		for i, x := range kept.Values {
			if t := kept.Day(i); x > 0 && !t.Before(first) && t.Before(to) {
				out[t] = x
			}
		}
		if end := keptUntil(kept, first); end.After(first) && len(out) > 0 {
			since = end
		}
	}
	from := first
	if !since.IsZero() {
		from = since
	}
	got, err := closes(fetch, v, product, from, to, !since.IsZero())
	if err != nil {
		return nil, store.Series{}, err
	}
	maps.Copy(out, got)
	return out, gapSeries(out, v.kinds["price"].unit), nil
}

// keptUntil is the hour the hourly closes kept go on from, or first when
// none after it are kept. They end at the last close the exchange gave,
// so an hour it had not given yet is asked again.
func keptUntil(kept store.Series, first time.Time) time.Time {
	if n := len(kept.Values); kept.Step == time.Hour && n > 0 && kept.Day(n).After(first) {
		return kept.Day(n)
	}
	return first
}

// callsOf is how many calls keptCloses asks of the exchange v for the
// hours from first to before to that kept lacks.
func callsOf(v *site, kept store.Series, first, to time.Time) int {
	hours := int(to.Sub(keptUntil(kept, first)) / time.Hour)
	if hours <= 0 {
		return 0
	}
	if v.venue.recent {
		return 1
	}
	return (hours + v.venue.most - 1) / v.venue.most
}

// gapSeries is the closes as a series of hours from the first to the
// last, an hour with none 0, since a gap compares only the hours each
// exchange closed.
func gapSeries(closes map[time.Time]float64, unit string) store.Series {
	if len(closes) == 0 {
		return store.Series{}
	}
	hours := slices.SortedFunc(maps.Keys(closes), time.Time.Compare)
	start, last := hours[0], hours[len(hours)-1]
	values := make([]float64, last.Sub(start)/time.Hour+1)
	for t, x := range closes {
		values[t.Sub(start)/time.Hour] = x
	}
	return store.Series{Unit: unit, First: start, Step: time.Hour, Values: values}
}

// closes is the hourly closes of product on the exchange v, in its own
// unit, every hour it closed from the hour first to before the hour to:
// a call of its newest hours on an exchange that gives only those, from
// first when since says first is the hour after those kept, and calls of
// v's most hours back from to on any other.
func closes(fetch func(address string) ([]byte, error), v *site, product string, first, to time.Time, since bool) (map[time.Time]float64, error) {
	k := v.kinds["price"]
	most := time.Duration(v.venue.most) * time.Hour
	out := map[time.Time]float64{}
	for end := to; end.After(first); end = end.Add(-most) {
		from := end.Add(-most)
		if from.Before(first) {
			from = first
		}
		address := v.venue.hours(product, from, end.Add(-time.Second))
		if v.venue.recent {
			address = v.venue.hours(product, time.Time{}, time.Time{})
			if since {
				address = v.venue.hours(product, first, time.Time{})
			}
		}
		doc, err := fetch(address)
		if err != nil {
			return nil, fmt.Errorf("%s's hours could not be read: %w", v.Name, err)
		}
		got, err := k.parse(doc)
		if err != nil && !errors.Is(err, errNoSeries) {
			return nil, fmt.Errorf("%s's hours could not be read: %w", v.Name, err)
		}
		for _, p := range got {
			if !p.At.Before(first) && p.At.Before(to) && p.Value > 0 {
				out[p.At] = p.Value
			}
		}
		if v.venue.recent {
			break
		}
	}
	return out, nil
}

// inUSDT says the exchange v prices in USDT.
func inUSDT(v *site) bool { return v.kinds["price"].unit == PriceUSDT }

// usdtOff is the hours in which the exchanges' own markets put USDT
// gapLeast or more from what it closed at in dollars, rate: at each hour
// the middle, over three or more assets, of an asset's dollar close on
// the other exchanges against its close in USDT. In such an hour every
// asset in USDT would stand apart at once, which is news of Tether or of
// the exchange, not of an asset, so its closes in USDT that hour are not
// compared.
func usdtOff(read []readAsset, rate map[time.Time]float64) map[time.Time]bool {
	implied := map[time.Time][]float64{}
	for _, a := range read {
		for i, v := range a.on {
			if !inUSDT(v) || a.hours[i] == nil {
				continue
			}
			for at, x := range a.hours[i] {
				var usd []float64
				for j, o := range a.on {
					if c := a.hours[j][at]; !inUSDT(o) && c > 0 {
						usd = append(usd, c)
					}
				}
				if len(usd) > 0 {
					implied[at] = append(implied[at], median(slices.Sorted(slices.Values(usd)))/x)
				}
			}
		}
	}
	off := map[time.Time]bool{}
	for at, xs := range implied {
		if r := rate[at]; len(xs) >= 3 && r > 0 && math.Abs(median(slices.Sorted(slices.Values(xs)))/r-1) >= gapLeast {
			off[at] = true
		}
	}
	return off
}

// A readAsset is an asset's hourly closes on each exchange it is compared
// on, in that exchange's own unit, nil where they could not be read.
type readAsset struct {
	on    []*site
	hours []map[time.Time]float64
	errs  []error
}

// spread is, for every hour two or more of the exchanges closed, the
// dearest close and the cheapest in dollars, oldest first, and the
// exchanges they were on. Closes in USDT are turned into dollars by
// rate, and an hour of off or one rate lacks leaves them out.
func (a readAsset) spread(rate map[time.Time]float64, off map[time.Time]bool) (at []time.Time, high, low []float64, dear, cheap map[time.Time]*site) {
	dear, cheap = map[time.Time]*site{}, map[time.Time]*site{}
	type close struct {
		x float64
		v *site
	}
	byHour := map[time.Time][]close{}
	for i, v := range a.on {
		for t, x := range a.hours[i] {
			if inUSDT(v) {
				if off[t] || !(rate[t] > 0) {
					continue
				}
				x *= rate[t]
			}
			byHour[t] = append(byHour[t], close{x, v})
		}
	}
	for _, t := range slices.SortedFunc(maps.Keys(byHour), time.Time.Compare) {
		cs := byHour[t]
		if len(cs) < 2 {
			continue
		}
		hi := slices.MaxFunc(cs, func(p, q close) int { return cmp.Compare(p.x, q.x) })
		lo := slices.MinFunc(cs, func(p, q close) int { return cmp.Compare(p.x, q.x) })
		at, high, low = append(at, t), append(high, hi.x), append(low, lo.x)
		dear[t], cheap[t] = hi.v, lo.v
	}
	return at, high, low, dear, cheap
}

// A gap is hours running in which the exchanges' closes of an asset
// stood gapLeast or more apart: from the hour first to the hour last,
// and its widest hour, peak, with the closes then in dollars, the
// dearest a on the exchange on and the cheapest b on the exchange with.
type gap struct {
	first, last, peak time.Time
	width, a, b       float64
	hours             int
	on, with          *site
}

// gaps is every gap of gapHeld hours or more in the closes a and b at the
// hours at, oldest first. Two closes an hour or more apart in time are
// not hours running.
func gaps(at []time.Time, a, b []float64) []gap {
	var out []gap
	var run *gap
	end := func() {
		if run != nil && run.hours >= gapHeld {
			out = append(out, *run)
		}
		run = nil
	}
	for i := range at {
		width := math.Abs(a[i]-b[i]) / ((a[i] + b[i]) / 2)
		if width < gapLeast {
			end()
			continue
		}
		if run != nil && !at[i].Equal(run.last.Add(time.Hour)) {
			end()
		}
		if run == nil {
			run = &gap{first: at[i]}
		}
		run.last, run.hours = at[i], run.hours+1
		if width > run.width {
			run.width, run.peak, run.a, run.b = width, at[i], a[i], b[i]
		}
	}
	end()
	return out
}

// stands is how strongly gap g stands out among the gaps before it, over
// the hours before it in the closes read: the powers of ten of one in
// how many hours a gap as wide came, counting g, so the first in 720
// hours stands 2.86 and the second 2.56, and the width adds itself, as a
// move does, see Finding.stands.
func (g gap) stands(before []gap, since time.Time) float64 {
	n := 1
	for _, o := range before {
		if o.width >= g.width {
			n++
		}
	}
	hours := g.first.Sub(since).Hours()
	if hours < 1 {
		return 0
	}
	return math.Log10(hours/float64(n)) + min(g.width, 1)
}

// item is the finding of gap g of the asset of place p, the first as
// wide in the hours since since. rate is USDT's closes in dollars: a
// price of an exchange that prices in USDT is said in both, with the
// rate, so it can be read on that exchange's chart and on Coinbase's
// page of USDT, which the finding links too.
func (g gap) item(p store.Place, since time.Time, score float64, rate map[time.Time]float64) store.Item {
	// A gap is named by its asset and its first hour alone, so one told
	// before Binance was compared keeps its name.
	sum := sha256.Sum256([]byte(p.Key() + "\n" + g.first.Format(time.RFC3339)))
	var kept parts
	say := func(v *site, x float64) string {
		close := kept.of(p.Name, p.Name+"'s hourly close on "+v.Name)
		much := close.on(dollars(x), g.peak, 0)
		if r := rate[g.peak]; inUSDT(v) && r > 0 {
			return much + " (" + close.on(amount(x/r, PriceUSDT), g.peak, 0) + " at " + kept.of("USDT", "USDT's hourly close on Coinbase").on(dollars(r), g.peak, 0) + " a USDT on Coinbase)"
		}
		return much
	}
	cheap, dear := g.with, g.on
	low, high := g.b, g.a
	// How far under the dearer price the cheaper stood, as a reader
	// works it out from the two.
	pct := strconv.FormatFloat((high-low)/high*100, 'f', 1, 64)
	title := fmt.Sprintf("%s up to %s %% cheaper on %s than on %s for %d hours", p.Name, pct, cheap.Name, dear.Name, g.hours)
	days := int(math.Round(g.first.Sub(since).Hours() / 24))
	text := fmt.Sprintf("From %s to %s UTC, %s's hourly closes on %s stood up to %s %% under %s's: %s against %s at %s UTC. No gap as wide lasted two hours in the %d days before.",
		g.first.Format("15:00 on 2 January 2006"), g.last.Add(time.Hour).Format("15:00 on 2 January 2006"),
		p.Name, cheap.Name, pct, dear.Name, say(cheap, low), say(dear, high), g.peak.Format("15:00"), days)
	// CoinGecko's page of the asset lists its price on every exchange, so
	// it shows both.
	var links []string
	if inUSDT(cheap) || inUSDT(dear) {
		links = append(links, geckoPage("tether"))
	}
	return store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: p.Name,
		At:     g.last.Add(time.Hour),
		URL:    cmp.Or(p.Page, dear.kinds["price"].page(p.Subject)),
		Links:  links,
		Title:  title,
		Text:   text,
		Kind:   "finding",
		Place:  p.Key(),
		Stands: score,

		Numbers: kept.numbers,
	}
}

// dollars is a price as the text of a finding says it, to five figures,
// its thousands apart, $1,520.2.
func dollars(x float64) string {
	decimals := 0
	if x > 0 {
		decimals = max(0, 4-int(math.Floor(math.Log10(x))))
	}
	s := strconv.FormatFloat(x, 'f', decimals, 64)
	whole, part, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if part != "" {
		whole += "." + part
	}
	return "$" + whole
}

// readGaps reads the gaps between the exchanges st compares: its map
// again every remap briefs, each asset's volume on each from its ticker
// of every product, and for each asset that trades enough on two or
// more the hourly closes of each, telling the gap since from that
// stands out most, if any.
func (r Reader) readGaps(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	now := r.now()
	m.Kept = maps.Clone(m.Kept)
	var mu sync.Mutex
	asked := &calls{}
	get := func(address string) ([]byte, error) { return st.get(ctx, r.Client, asked, &m, &mu, now, address) }
	// A place with no exchanges named was written by a build that did not
	// keep them.
	unnamed := slices.ContainsFunc(m.Places, func(p store.Place) bool { return len(p.Sites) == 0 })
	if m.Mapped < 0 || req.Briefs-m.Mapped >= remap || m.Version < st.version || unnamed || pagesLost(m) {
		if err := st.remapGaps(get, &m, req.Briefs); err != nil {
			if ctx.Err() != nil || len(m.Places) == 0 {
				return sources.Result{}, err
			}
			m.Unmapped = short(err.Error())
		}
	}
	// Each exchange is asked at the pace its own site asks it, the turns
	// shared with it.
	var compared []*venue
	for _, v := range st.compares {
		compared = append(compared, v.venue)
	}
	asked.start(req.Calls)
	fetch := r.pacers().fetch(ctx, r, asked, compared...)
	volumes, out, err := traded(fetch, get, st.compares)
	if err != nil {
		return sources.Result{}, err
	}
	hour := now.UTC().Truncate(time.Hour)
	first := hour.Add(-gapHours * time.Hour)
	from := req.Since.UTC().Truncate(time.Hour)
	type read struct {
		readAsset
		kept  []store.Series
		item  *store.Item
		err   error
		notes []string
		asked bool
	}
	got := make([]read, len(m.Places))
	// The new hours of every asset, a call on each exchange it is
	// compared on, and of USDT are never cut.
	planned := int(asked.made.Load())
	upkeep := planned + 1
	for i, p := range m.Places {
		for _, v := range st.compares {
			if !slices.Contains(p.Sites, v.Address) {
				continue
			}
			if err := out[v]; err != nil {
				got[i].notes = append(got[i].notes, err.Error())
			} else if volumes[v][p.Subject] >= gapVolume {
				got[i].on = append(got[i].on, v)
			}
		}
		if len(got[i].on) >= 2 {
			upkeep += len(got[i].on)
		}
	}
	asked.atLeast(upkeep)
	// left is the assets not read this time, since their calls would go
	// past the read's cut-off, see calls: many hours of many assets at
	// once, after weeks without a Collect. One asset at least is read.
	var left []int
	begun := false
	var wg sources.Group
	// Every asset is asked at once: the exchanges' pacers keep the calls
	// apart, so none waits on another asset's turn at another exchange.
	for _, i := range turns(m.Places) {
		p := m.Places[i]
		if len(got[i].on) < 2 {
			continue
		}
		needs := 0
		for _, v := range got[i].on {
			needs += callsOf(v, m.Series[closesKey(v, p.Subject)], first, hour)
		}
		if begun && !asked.fits(planned, needs) {
			left = append(left, i)
			continue
		}
		begun = true
		planned += needs
		got[i].asked = true
		got[i].hours = make([]map[time.Time]float64, len(got[i].on))
		got[i].kept = make([]store.Series, len(got[i].on))
		got[i].errs = make([]error, len(got[i].on))
		// Each exchange's hours are asked beside the others', each at
		// its own pace, only those after the hours kept.
		for j, v := range got[i].on {
			before := m.Series[closesKey(v, p.Subject)]
			wg.Go(func() {
				got[i].hours[j], got[i].kept[j], got[i].errs[j] = keptCloses(fetch, v, p.Subject, before, first, hour)
			})
		}
	}
	wg.Wait()
	// What is kept is the closes of the assets compared this time, and
	// those kept before of an exchange that could not be read, so a
	// failure asks no more hours next time than it would have.
	series := map[string]store.Series{}
	keep := func(key string, s store.Series, err error) {
		if err != nil {
			s = m.Series[key]
		}
		if len(s.Values) > 0 {
			series[key] = s
		}
	}
	// USDT's closes in dollars are read once, when an asset was read on
	// an exchange that prices in USDT.
	var rate map[time.Time]float64
	var rateErr error
	rateKey := closesKey(&coinbase, usdtProduct)
	var assets []readAsset
	for i, p := range m.Places {
		if !got[i].asked {
			continue
		}
		for j, v := range got[i].on {
			keep(closesKey(v, p.Subject), got[i].kept[j], got[i].errs[j])
			if inUSDT(v) && got[i].errs[j] == nil && rate == nil && rateErr == nil {
				var kept store.Series
				rate, kept, rateErr = keptCloses(fetch, &coinbase, usdtProduct, m.Series[rateKey], first, hour)
				keep(rateKey, kept, rateErr)
				if rateErr != nil {
					rateErr = fmt.Errorf("USDT's hours in dollars could not be read: %w", rateErr)
				}
			}
		}
		assets = append(assets, got[i].readAsset)
	}
	for _, i := range left {
		for _, v := range got[i].on {
			key := closesKey(v, m.Places[i].Subject)
			keep(key, m.Series[key], nil)
		}
	}
	if old, ok := m.Series[rateKey]; ok && rate == nil && rateErr == nil {
		// USDT's closes, not asked this time, are kept for the next.
		series[rateKey] = old
	}
	m.Series = series
	off := usdtOff(assets, rate)
	for i, p := range m.Places {
		g := &got[i]
		if !g.asked {
			continue
		}
		// An exchange whose hours failed is left out, and the asset
		// fails only when fewer than two are left.
		read := 0
		for j, v := range g.on {
			if g.errs[j] == nil && inUSDT(v) && rateErr != nil {
				g.errs[j], g.hours[j] = rateErr, nil
			}
			if g.errs[j] != nil {
				g.hours[j] = nil
				g.notes = append(g.notes, g.errs[j].Error())
				continue
			}
			read++
		}
		if read < 2 {
			g.err = errors.Join(g.errs...)
			continue
		}
		hrs, a, b, dear, cheap := g.spread(rate, off)
		if len(hrs) == 0 {
			continue
		}
		all := gaps(hrs, a, b)
		var best *store.Item
		for n, gp := range all {
			if !gp.last.Add(time.Hour).After(from) {
				continue
			}
			// Only the widest gap of the hours read so far is told: a
			// second as wide in 30 days is no rarity a price's bar,
			// about once a year, would let through.
			if slices.ContainsFunc(all[:n], func(o gap) bool { return o.width >= gp.width }) {
				continue
			}
			score := gp.stands(all[:n], hrs[0])
			if score < priceBar || (best != nil && best.Stands >= score) {
				continue
			}
			gp.on, gp.with = dear[gp.peak], cheap[gp.peak]
			it := gp.item(p, hrs[0], score, rate)
			if req.Seen != nil && req.Seen(it.ID) {
				continue
			}
			it.Section = st.Section
			best = &it
		}
		g.item = best
	}
	if err := ctx.Err(); err != nil {
		return sources.Result{}, err
	}
	res := sources.Result{Map: &m, Walk: []sources.Visit{}, Calls: int(asked.made.Load()), More: len(left) > 0}
	var failed []error
	for i := range m.Places {
		p := &m.Places[i]
		if !got[i].asked {
			// An exchange left out is said on the asset, though it was
			// not compared this time.
			if len(got[i].notes) > 0 {
				p.Failed = short(strings.Join(got[i].notes, ". "))
			}
			continue
		}
		p.Seen, p.Visited, p.Failed = req.Briefs, true, ""
		v := sources.Visit{Place: p.Key(), Name: p.Name}
		if err := got[i].err; err != nil {
			p.Failed = short(err.Error())
			v.Failed = p.Failed
			failed = append(failed, fmt.Errorf("%s: %w", p.Name, err))
			res.Walk = append(res.Walk, v)
			continue
		}
		// An exchange left out of an asset still compared on two is said
		// on its row, and the visit did not fail.
		if len(got[i].notes) > 0 {
			p.Failed = short(strings.Join(got[i].notes, ". "))
		}
		if got[i].item != nil {
			v.Findings = 1
			res.Items = append(res.Items, *got[i].item)
		}
		res.Walk = append(res.Walk, v)
	}
	if len(failed) > 0 && len(failed) == len(res.Walk) {
		return res, errors.Join(failed...)
	}
	slices.SortStableFunc(res.Items, func(a, b store.Item) int { return cmp.Compare(b.Stands, a.Stands) })
	return res, nil
}
