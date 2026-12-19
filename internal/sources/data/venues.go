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
// or more a day on each is compared, since a thin pair's last trade can
// be hours old, see the decision record
// 2026-12-18-prices-read-from-exchanges.md, Later: the gap between
// exchanges.
var venues = site{
	Address: "https://www.kraken.com/prices",
	Name:    "Coinbase and Kraken compared",
	Section: "defi",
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
	},
	compares: []*site{&coinbase, &kraken},
}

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

// remapGaps reads the assets again: those every exchange compared reads,
// by the same rules, as places of kind gap.
func (st site) remapGaps(fetch func(address string) ([]byte, error), m *store.Map, briefs int) error {
	var common map[string]store.Place
	for _, v := range st.compares {
		var vm store.Map
		if err := v.remapPrices(fetch, &vm, briefs); err != nil {
			return err
		}
		listed := map[string]store.Place{}
		for _, p := range vm.Places {
			if common == nil || common[p.Subject].Subject != "" {
				listed[p.Subject] = store.Place{Kind: "gap", Subject: p.Subject, Name: p.Name}
			}
		}
		common = listed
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
		return errors.New("no asset is listed on every exchange compared")
	}
	slices.SortFunc(places, func(a, b store.Place) int { return cmp.Compare(a.Name, b.Name) })
	m.Places, m.Unread, m.Mapped, m.Unmapped, m.Version = places, nil, briefs, "", st.version
	return nil
}

// errStale is Kraken refusing its ticker of the pairs asked, as it does
// whole for one pair it no longer knows: the map is read again at the
// next collection, which leaves the pair out, see site.opened.
var errStale = errors.New("Kraken refused its ticker of the pairs")

// volumes is the dollars each asset of places traded in the last 24
// hours on Coinbase and on Kraken, by product, the least of the two, from
// one call to each.
func volumes(fetch func(address string) ([]byte, error), places []store.Place) (map[string]float64, error) {
	if len(places) == 0 {
		return nil, nil
	}
	doc, err := fetch(coinbase.venue.stats)
	if err != nil {
		return nil, fmt.Errorf("Coinbase's prices could not be read: %w", err)
	}
	quotes, err := coinbaseQuotes(doc)
	if err != nil {
		return nil, fmt.Errorf("Coinbase's prices could not be read: %w", err)
	}
	products := make([]string, len(places))
	for i, p := range places {
		products[i] = p.Subject
	}
	doc, err = fetch(krakenOpensAddress(products))
	if err != nil {
		return nil, fmt.Errorf("Kraken's prices could not be read: %w", err)
	}
	ticks, err := krakenTicks(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStale, err)
	}
	out := map[string]float64{}
	for _, q := range quotes {
		if t, ok := ticks[q.product]; ok {
			out[q.product] = min(q.volume, t.volume)
		}
	}
	return out, nil
}

// hours is the closes of product on Coinbase and Kraken at the same
// hours, every hour both closed in the gapHours before now, the hour
// still open left out, oldest first.
func hours(fetch func(address string) ([]byte, error), product string, now time.Time) (at []time.Time, a, b []float64, err error) {
	hour := now.UTC().Truncate(time.Hour)
	first := hour.Add(-gapHours * time.Hour)
	// Kraken is asked beside Coinbase, each at its own pace.
	type answer struct {
		doc []byte
		err error
	}
	kr := make(chan answer, 1)
	go func() {
		doc, err := fetch(krakenHours(product))
		kr <- answer{doc, err}
	}()
	theirs := map[time.Time]float64{}
	for to := hour; to.After(first); to = to.Add(-300 * time.Hour) {
		from := to.Add(-300 * time.Hour)
		if from.Before(first) {
			from = first
		}
		doc, err := fetch(coinbaseHours(product, from, to.Add(-time.Second)))
		if err != nil {
			<-kr
			return nil, nil, nil, fmt.Errorf("Coinbase's hours could not be read: %w", err)
		}
		got, err := parseCoinbaseCandles(doc)
		if err != nil && !errors.Is(err, errNoSeries) {
			<-kr
			return nil, nil, nil, fmt.Errorf("Coinbase's hours could not be read: %w", err)
		}
		for _, p := range got {
			theirs[p.At] = p.Value
		}
	}
	k := <-kr
	if k.err != nil {
		return nil, nil, nil, fmt.Errorf("Kraken's hours could not be read: %w", k.err)
	}
	got, err := parseKrakenCandles(k.doc)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("Kraken's hours could not be read: %w", err)
	}
	slices.SortFunc(got, func(x, y point) int { return x.At.Compare(y.At) })
	for _, p := range got {
		c, ok := theirs[p.At]
		if !ok || p.At.Before(first) || !p.At.Before(hour) || !(c > 0) || !(p.Value > 0) {
			continue
		}
		at, a, b = append(at, p.At), append(a, c), append(b, p.Value)
	}
	return at, a, b, nil
}

// A gap is hours running in which two exchanges' closes of an asset
// stood gapLeast or more apart: from the hour first to the hour last,
// and its widest hour, peak, with the closes then, a on Coinbase and b
// on Kraken.
type gap struct {
	first, last, peak time.Time
	width, a, b       float64
	hours             int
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
// wide in the hours since since.
func (g gap) item(p store.Place, since time.Time, score float64) store.Item {
	sum := sha256.Sum256([]byte(p.Key() + "\n" + g.first.Format(time.RFC3339)))
	cheap, dear := "Kraken", "Coinbase"
	low, high := g.b, g.a
	if g.a < g.b {
		cheap, dear, low, high = dear, cheap, high, low
	}
	// How far under the dearer price the cheaper stood, as a reader
	// works it out from the two.
	pct := strconv.FormatFloat((high-low)/high*100, 'f', 1, 64)
	title := fmt.Sprintf("%s up to %s %% cheaper on %s than on %s for %d hours", p.Name, pct, cheap, dear, g.hours)
	days := int(math.Round(g.first.Sub(since).Hours() / 24))
	text := fmt.Sprintf("From %s to %s UTC, %s's hourly closes on %s stood up to %s %% under %s's: %s against %s at %s UTC. No gap as wide lasted two hours in the %d days before.",
		g.first.Format("15:00 on 2 January 2006"), g.last.Add(time.Hour).Format("15:00 on 2 January 2006"),
		p.Name, cheap, pct, dear, dollars(low), dollars(high), g.peak.Format("15:00"), days)
	return store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: p.Name,
		At:     g.last.Add(time.Hour),
		URL:    coinbasePage(p.Subject),
		Links:  []string{krakenPage(p.Subject)},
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
// again every remap briefs, each asset's volume on each from one call to
// each, and for each asset that trades enough on both the hourly closes
// of both, telling the gap since from that stands out most, if any.
func (r Reader) readGaps(ctx context.Context, req sources.Request, st site, m store.Map) (sources.Result, error) {
	now := r.now()
	m.Kept = maps.Clone(m.Kept)
	if m.Mapped < 0 || req.Briefs-m.Mapped >= remap || m.Version < st.version {
		var mu sync.Mutex
		fetch := func(address string) ([]byte, error) { return st.get(ctx, r.Client, &m, &mu, now, address) }
		if err := st.remapGaps(fetch, &m, req.Briefs); err != nil {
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
	traded, err := volumes(fetch, m.Places)
	if errors.Is(err, errStale) {
		m.Mapped = -1
		return sources.Result{Map: &m, Walk: []sources.Visit{}}, err
	}
	if err != nil {
		return sources.Result{}, err
	}
	from := req.Since.UTC().Truncate(time.Hour)
	type read struct {
		item  *store.Item
		err   error
		asked bool
	}
	got := make([]read, len(m.Places))
	var wg sync.WaitGroup
	// Every asset is asked at once: the exchanges' pacers keep the calls
	// apart, so none waits on another asset's turn at the other exchange.
	for i, p := range m.Places {
		if traded[p.Subject] < gapVolume {
			continue
		}
		got[i].asked = true
		wg.Go(func() {
			hrs, a, b, err := hours(fetch, p.Subject, now)
			if err != nil {
				got[i].err = err
				return
			}
			if len(hrs) == 0 {
				return
			}
			all := gaps(hrs, a, b)
			var best *store.Item
			for j, g := range all {
				if !g.last.Add(time.Hour).After(from) {
					continue
				}
				// Only the widest gap of the hours read so far is told:
				// a second as wide in 30 days is no rarity a price's bar,
				// about once a year, would let through.
				if slices.ContainsFunc(all[:j], func(o gap) bool { return o.width >= g.width }) {
					continue
				}
				score := g.stands(all[:j], hrs[0])
				if score < priceBar || (best != nil && best.Stands >= score) {
					continue
				}
				it := g.item(p, hrs[0], score)
				if req.Seen != nil && req.Seen(it.ID) {
					continue
				}
				it.Section = st.Section
				best = &it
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
