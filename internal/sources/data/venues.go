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
// probably a news item in itself". Only an asset that trades gapVolume
// or more a day on both is compared, since a thin pair's last trade can
// be hours old, see the decision record
// 2026-12-18-prices-read-from-exchanges.md, Later: the gap between
// exchanges. Binance's closes are in USDT, so each is turned into
// dollars by what USDT closed at on Coinbase that hour, and a gap is
// never Tether's own distance from the dollar, see Later: Binance in
// the gap.
var venues = site{
	Address: "https://www.kraken.com/prices",
	Name:    "Coinbase, Kraken and Binance compared",
	Section: "defi",
	// 1: the assets two of the exchanges list, not those all list.
	version: 1,
	kinds: map[string]kind{
		// A gap is read from the hourly closes of both exchanges, its
		// address Coinbase's and with Kraken's.
		"gap": {
			address: func(product string) string { return coinbaseHours(product, time.Time{}, time.Time{}) },
			with:    func(product string) string { return krakenHours(product) },
			page:    coinbasePage,
			name:    func(name string) string { return name },
			unit:    Price,
			parse:   parseCoinbaseCandles,
		},
	},
	kept: map[string]keep{
		llamaAll:    {most: llamaAllMost, cut: protocolsCut},
		llamaChains: {most: llamaChainsMost, cut: assetsIndexCut},
		// Kraken's ticker of every pair keys some by older names, so its
		// list of pairs is read with it, about once a day.
		krakenPairs: {most: krakenPairsMost, cut: krakenPairsCut},
	},
	compares: []*site{&coinbase, &kraken, &binance},
}

// usdtProduct is Coinbase's product of Tether's USDT against the dollar,
// whose hourly closes turn Binance's into dollars.
const usdtProduct = "USDT-USD"

// What a gap is: the two exchanges' closes of an hour apart by gapLeast
// of their middle or more, for gapHeld hours running or more, on an
// asset that traded gapVolume dollars or more in the last 24 hours on
// each. gapHours is the hours of closes it is held against, the most
// Kraken gives.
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
// compared read, each by its own rules, as places of kind gap.
func (st site) remapGaps(fetch func(address string) ([]byte, error), m *store.Map, briefs int) error {
	listed := map[string]int{}
	common := map[string]store.Place{}
	for _, v := range st.compares {
		var vm store.Map
		if err := v.remapPrices(fetch, &vm, briefs); err != nil {
			return err
		}
		for _, p := range vm.Places {
			if listed[p.Subject]++; listed[p.Subject] == 2 {
				common[p.Subject] = store.Place{Kind: "gap", Subject: p.Subject, Name: p.Name}
			}
		}
	}
	known := map[string]store.Place{}
	for _, p := range m.Places {
		known[p.Key()] = p
	}
	var places []store.Place
	for _, p := range common {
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
	return nil
}

// traded is the dollars each product traded in the last 24 hours on
// each exchange compared, from its ticker of every product, and its list
// of pairs where it has one, kept about once a day through get. An
// exchange that cannot be read is left out, and its own row on Sources
// says why, so the others are still compared. It fails only when fewer
// than two can be read.
func traded(fetch, get func(address string) ([]byte, error), compares []*site) (map[*site]map[string]float64, error) {
	out := map[*site]map[string]float64{}
	var failed []error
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
			failed = append(failed, fmt.Errorf("%s's prices could not be read: %w", v.Name, err))
			continue
		}
		out[v] = map[string]float64{}
		for _, q := range quotes {
			out[v][q.product] = q.volume
		}
	}
	if len(out) < 2 {
		return nil, errors.Join(failed...)
	}
	return out, nil
}

// closes is the hourly closes of product on the exchange v, in dollars,
// every hour it closed from the hour first to before the hour to: a
// call of its newest hours on an exchange that gives only those, and
// calls of v's most hours back from to on any other. An exchange that
// prices in USDT has each close turned into dollars by usdt, USDT's
// close in dollars that hour, and an hour usdt lacks left out.
func closes(fetch func(address string) ([]byte, error), v *site, product string, first, to time.Time, usdt func() (map[time.Time]float64, error)) (map[time.Time]float64, error) {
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
	if k.unit != PriceUSDT {
		return out, nil
	}
	rate, err := usdt()
	if err != nil {
		return nil, fmt.Errorf("USDT's hours in dollars could not be read: %w", err)
	}
	for at, x := range out {
		if r := rate[at]; r > 0 {
			out[at] = x * r
		} else {
			delete(out, at)
		}
	}
	return out, nil
}

// paired is the hours both a and b closed, oldest first, with the closes
// then.
func paired(a, b map[time.Time]float64) (at []time.Time, x, y []float64) {
	for _, t := range slices.SortedFunc(maps.Keys(a), time.Time.Compare) {
		if c, ok := b[t]; ok {
			at, x, y = append(at, t), append(x, a[t]), append(y, c)
		}
	}
	return at, x, y
}

// A gap is hours running in which two exchanges' closes of an asset
// stood gapLeast or more apart: from the hour first to the hour last,
// and its widest hour, peak, with the closes then in dollars, a on the
// exchange on and b on the exchange with.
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
// wide in the hours since since. usdt is USDT's closes in dollars, for a
// price of an exchange that prices in USDT, said in both, so it can be
// read on that exchange's chart too.
func (g gap) item(p store.Place, since time.Time, score float64, usdt map[time.Time]float64) store.Item {
	// A gap is named by its asset and its first hour alone, whichever two
	// exchanges it was read between: one exchange apart from the other
	// two is one gap, told once, and one told before Binance was
	// compared keeps its name.
	sum := sha256.Sum256([]byte(p.Key() + "\n" + g.first.Format(time.RFC3339)))
	say := func(v *site, x float64) string {
		if r := usdt[g.peak]; v.kinds["price"].unit == PriceUSDT && r > 0 {
			return dollars(x) + " (" + amount(x/r, PriceUSDT) + ")"
		}
		return dollars(x)
	}
	cheap, dear := g.with, g.on
	low, high := g.b, g.a
	if g.a < g.b {
		cheap, dear, low, high = dear, cheap, high, low
	}
	// How far under the dearer price the cheaper stood, as a reader
	// works it out from the two.
	pct := strconv.FormatFloat((high-low)/high*100, 'f', 1, 64)
	title := fmt.Sprintf("%s up to %s %% cheaper on %s than on %s for %d hours", p.Name, pct, cheap.Name, dear.Name, g.hours)
	days := int(math.Round(g.first.Sub(since).Hours() / 24))
	text := fmt.Sprintf("From %s to %s UTC, %s's hourly closes on %s stood up to %s %% under %s's: %s against %s at %s UTC. No gap as wide lasted two hours in the %d days before.",
		g.first.Format("15:00 on 2 January 2006"), g.last.Add(time.Hour).Format("15:00 on 2 January 2006"),
		p.Name, cheap.Name, pct, dear.Name, say(cheap, low), say(dear, high), g.peak.Format("15:00"), days)
	return store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: p.Name,
		At:     g.last.Add(time.Hour),
		URL:    g.on.kinds["price"].page(p.Subject),
		Links:  []string{g.with.kinds["price"].page(p.Subject)},
		Title:  title,
		Text:   text,
		Kind:   "finding",
		Place:  p.Key(),
		Stands: score,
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
// stands out most between any two of them, if any.
func (r Reader) readGaps(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	now := r.now()
	m.Kept = maps.Clone(m.Kept)
	var mu sync.Mutex
	get := func(address string) ([]byte, error) { return st.get(ctx, r.Client, &m, &mu, now, address) }
	if m.Mapped < 0 || req.Briefs-m.Mapped >= remap || m.Version < st.version {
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
	fetch := r.pacers().fetch(ctx, r, compared...)
	volumes, err := traded(fetch, get, st.compares)
	if err != nil {
		return sources.Result{}, err
	}
	hour := now.UTC().Truncate(time.Hour)
	first := hour.Add(-gapHours * time.Hour)
	// USDT's closes are read once, by the first asset that needs them.
	usdt := sync.OnceValues(func() (map[time.Time]float64, error) {
		return closes(fetch, &coinbase, usdtProduct, first, hour, nil)
	})
	from := req.Since.UTC().Truncate(time.Hour)
	type read struct {
		item  *store.Item
		err   error
		asked bool
	}
	got := make([]read, len(m.Places))
	var wg sync.WaitGroup
	// Every asset is asked at once: the exchanges' pacers keep the calls
	// apart, so none waits on another asset's turn at another exchange.
	for i, p := range m.Places {
		var on []*site
		for _, v := range st.compares {
			if volumes[v][p.Subject] >= gapVolume {
				on = append(on, v)
			}
		}
		if len(on) < 2 {
			continue
		}
		got[i].asked = true
		wg.Go(func() {
			// Each exchange's hours are asked beside the others', each
			// at its own pace.
			hours := make([]map[time.Time]float64, len(on))
			errs := make([]error, len(on))
			var each sync.WaitGroup
			for j, v := range on {
				each.Go(func() { hours[j], errs[j] = closes(fetch, v, p.Subject, first, hour, usdt) })
			}
			each.Wait()
			var read []int
			for j := range on {
				if errs[j] == nil {
					read = append(read, j)
				}
			}
			// An exchange whose hours failed is left out, and the asset
			// fails only when fewer than two are left.
			if len(read) < 2 {
				got[i].err = errors.Join(errs...)
				return
			}
			rate, _ := usdt()
			var best *store.Item
			for x, j := range read {
				for _, k := range read[x+1:] {
					hrs, a, b := paired(hours[j], hours[k])
					if len(hrs) == 0 {
						continue
					}
					all := gaps(hrs, a, b)
					for n, g := range all {
						if !g.last.Add(time.Hour).After(from) {
							continue
						}
						// Only the widest gap of the hours read so far is
						// told: a second as wide in 30 days is no rarity a
						// price's bar, about once a year, would let through.
						if slices.ContainsFunc(all[:n], func(o gap) bool { return o.width >= g.width }) {
							continue
						}
						score := g.stands(all[:n], hrs[0])
						if score < priceBar || (best != nil && best.Stands >= score) {
							continue
						}
						g.on, g.with = on[j], on[k]
						it := g.item(p, hrs[0], score, rate)
						if req.Seen != nil && req.Seen(it.ID) {
							continue
						}
						it.Section = st.Section
						best = &it
					}
				}
			}
			got[i].item = best
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return sources.Result{}, err
	}
	res := sources.Result{Map: &m, Walk: []sources.Visit{}}
	var failed []error
	for i := range m.Places {
		if !got[i].asked {
			continue
		}
		p := &m.Places[i]
		p.Seen, p.Visited, p.Failed = req.Briefs, true, ""
		v := sources.Visit{Place: p.Key(), Name: p.Name}
		if err := got[i].err; err != nil {
			p.Failed = short(err.Error())
			v.Failed = p.Failed
			failed = append(failed, fmt.Errorf("%s: %w", p.Name, err))
		} else if got[i].item != nil {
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
