// Package data reads the dashboards that measure Ethereum, DefiLlama,
// growthepie, ETHBEAT, Ethproofs, validatorqueue.com, Blobscan,
// ultrasound.money and Coin Metrics, Derive's
// options through DefiLlama, the prices of Ethereum's assets on Coinbase,
// Kraken and Binance, and the gaps between them, Chainlink's prices of
// staked ETH, and the order of the largest tokens on CoinGecko, each through what it serves anyone with no key, and gives
// what stands out in them as items, findings. A site is a source of its
// own, store.KindData, and a forest of places: one chart or one list on
// one of its pages. The reader keeps a map of a site's places, read from
// the site's own index, and each collection walks into a few of them,
// partly by chance, so every day looks at another part of the site. The
// places that matter most, a site's core, are read at every collection
// beside them, see core. See the decision record
// 2026-12-12-stories-told-by-numbers.md.
//
// The reader asks only the hosts it knows, at addresses it builds from
// what it knows of each kind of place, so a source or an answer can never
// point it at a host of somebody else's choosing. The rules, Notable and
// Leaders, are plain arithmetic, and the model never writes a number.
package data

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A series is a chart the reader reads: the address it is read from, the
// name a finding gives it, the page of the chart, its unit, and the
// parser of its API's answer.
type series struct {
	Address string
	Name    string
	Page    string
	Unit    string
	// About is the name of what the chart is about, see store.Item.About.
	About string
	// Flow is how a number counted anew each day becomes a series, Sum or
	// Mean of the week, see Week, empty for a level like a TVL.
	Flow string
	// Least is the smallest number a finding may be about, or 0 for the
	// floor of its unit and flow, see least.
	Least float64
	// Either says less of the number is no worse news than more, see
	// kind.either.
	Either bool
	parse  func(doc []byte) ([]point, error)
}

// floor is the smallest number a finding in the series may be about.
func (s series) floor() float64 {
	if s.Least > 0 {
		return s.Least
	}
	return least(s.Unit, s.Flow)
}

// The units of a series.
const (
	USD   = "usd"
	Count = "count"
	// Price is a price in dollars, of one unit of an asset.
	Price = "price"
	// GB is an amount of data in gigabytes.
	GB = "gb"
	// MGas is the gas a chain processes a second, in millions.
	MGas = "mgas"
	// PriceUSDT is a price in Tether's USDT, a coin held at a dollar, of
	// one unit of an asset, as Binance trades it, so a text says the
	// price as the exchange's chart shows it.
	PriceUSDT = "price-usdt"
	// PriceBTC is a price in bitcoin, of one unit of an asset, as ETH
	// against BTC is traded.
	PriceBTC = "price-btc"
	// PricePeg is a price in dollars of a coin held at a dollar, said to
	// the hundredth of a cent, $1.0078, so a close a fraction of a cent
	// off never reads $1.01 or $1.00.
	PricePeg = "price-peg"
	// PegETH is what one ETH staked as a token trades at, in ETH, said
	// to the thousandth, 0.986 ETH, so 0.4 % off never reads 1 ETH.
	PegETH = "peg-eth"
	// ETH is an amount of ether, said to three figures, 0.43 ETH, since
	// a week of blob fees can be a fraction of one.
	ETH = "eth"
	// Percent is a share in percent, 36 for 36 %.
	Percent = "percent"
	// ETHWhole is an amount of ether to the whole ETH, 122,322,390 ETH,
	// for ETH's supply, which a month moves by a few hundredths of a
	// percent, so three figures would read the same before and after.
	ETHWhole = "eth-whole"
	// Gwei is a price of gas in billionths of an ETH, said to two
	// figures, 0.12 gwei, since a quiet day's base fee is a fraction of
	// one.
	Gwei = "gwei"
)

// A kind of place is how a place of it is read: the address of its
// numbers and its page for what the place is about, its subject, and
// either a chart, read by its parser into a series, or a list, read into
// boards, of which it takes the one its board key names. A chart with
// with is read from two answers, each by its parser, and is their sum
// day by day, see added.
type kind struct {
	address func(subject string) string
	page    func(subject string) string
	// name is how a finding names a place of this kind about name.
	name func(name string) string
	// A chart.
	unit  string
	flow  string
	parse func(doc []byte) ([]point, error)
	// least is the smallest number a finding in a chart of this kind may
	// be about, or 0 for the floor of its unit and flow, see least.
	least float64
	// empties says a chart of this kind stands near nothing at times and
	// its filling is the news, a queue, so a move may start from under
	// its floor.
	empties bool
	// either says less of what this kind counts is no worse news than more,
	// like the ETH waiting to leave staking, so its falls are not quiet, see
	// store.Item.Quiet.
	either bool
	// A list, read by boards from one answer, or by pair from two, the
	// one at address and the one at with. A chart may have with too.
	boards func(doc []byte) ([]board, error)
	with   func(subject string) string
	pair   func(doc, with []byte) ([]board, error)
	board  func(subject string) string
	// bar is how strongly a finding in a chart or a list of this kind
	// must stand out to be told, see Finding.stands and the Stands of a
	// list's finding. A kind with a bar has no move a walk brings, whose
	// week would be told again on every day of a surge. 0 leaves it to
	// the rules and moveLeast.
	bar float64
	// split is where a chart's number is given by chain, for a chart that
	// counts every chain, nil for every other, see tellWhole.
	split func(subject string) string
	// rules is how the rules read a chart of this kind, dashboard when
	// nil.
	rules *rules
}

// chartRules is how the rules read a chart of the kind.
func (k kind) chartRules() rules {
	if k.rules != nil {
		return *k.rules
	}
	return dashboard
}

// chart says the kind is a chart.
func (k kind) chart() bool { return k.parse != nil }

// An index is a call that lists places of a site, and the parser that
// reads them from its answer, by read, or from two, by pair, the one at
// address and the one at with. An index with both reads its first
// answer alone by read when the one at with cannot be read, so a second
// answer that adds to a map never keeps the rest of it from being read.
type index struct {
	address string
	read    func(doc []byte) (listed, error)
	with    string
	pair    func(doc, with []byte) (listed, error)
	// extra says the index only names what no reader reads, so a map is
	// made without it when it cannot be read.
	extra bool
}

// listed is what an index names: the places the reader can visit, and
// the parts of the site no kind of place reads, by their names, for the
// user to see what the reader cannot.
type listed struct {
	places []store.Place
	unread []string
}

// unreadMost is the most parts of a site a map names as unread.
const unreadMost = 40

// A site is a dashboard: its own address and name, which Sources shows,
// its kinds of place, the places every map of it holds, and the calls of
// its index, read again every remap briefs. unread are parts of the site
// no reader reads that its index does not name.
type site struct {
	Address string
	Name    string
	// Section is the section of the brief its findings belong in, a key
	// of stories.Sections.
	Section string
	kinds   map[string]kind
	fixed   []store.Place
	index   []index
	unread  []string
	// version is the version of its kinds of place, raised when a kind
	// is added whose places come from the index, so a map made before is
	// read again at once, see store.Map.Version.
	version int
	// followed is the places the user follows, by their key: each walk
	// visits them, beside the places it draws.
	followed []string
	// core is how the places that matter most are told from at every
	// collection, nil for a site that has none.
	core *core
	// kept is the answers of the site that change little in a day and
	// are large, by their address, read about once a day and kept on the
	// map between, see site.get.
	kept map[string]keep
	// shares works out how much of each part of the industry runs on
	// Ethereum from the site's answers, for a site that counts it, nil
	// for every other, see shares.go. What it cannot read it leaves out,
	// and says why.
	shares func(get func(address string) ([]byte, error)) ([]store.Share, error)
	// venue is how an exchange is asked, for a site of prices, whose
	// places are all read at every collection rather than walked, see
	// prices.go. nil for a dashboard.
	venue *venue
	// compares is the exchanges whose prices of the same asset a site of
	// gaps compares, see venues.go. nil for every other site.
	compares []*site
	// stakes is the tokens that stand for staked ETH a site reads from
	// Ethereum itself, by the subject of their place, see staked.go. nil
	// for every other site.
	stakes map[string]stake
	// ranks says the site is the order of the largest tokens, read from
	// three sites together, see ranks.go.
	ranks bool
	// bars is how far a share or a week must have moved to be told, from
	// the request the site is read for, see sources.Request.Bars.
	bars store.Bars
}

// The walk: how many places a collection visits on a site, and how many
// briefs a place visited waits before it is drawn by more than chance.
// The map is read again from the site's index every remap briefs.
const (
	walkSize = 4
	rest     = 20
	remap    = 20
)

// further is how many times a walk whose places told nothing visits
// walkSize places more, and moveLeast how strongly the largest move of a
// week must stand out for a walk to bring it, a score of 2, see
// stories.standsFor.
const (
	further   = 2
	moveLeast = 0.5
)

// sites is every site the reader knows, by its address.
var sites = []site{llama, growthepie, ethbeat, ethproofs, validatorqueue, blobscan, ultrasound, coinmetrics, derive, coinbase, kraken, binance, venues, staked, tokens}

// Starting is every site the reader knows, as sources, which the app
// adds once, see collect.AddStarting.
func Starting() []store.Source {
	out := make([]store.Source, 0, len(sites))
	for _, s := range sites {
		out = append(out, store.Source{Kind: store.KindData, Address: s.Address})
	}
	return out
}

// Known says the reader knows the site at address.
func Known(address string) bool {
	_, ok := find(address)
	return ok
}

func find(address string) (site, bool) {
	i := slices.IndexFunc(sites, func(s site) bool { return s.Address == address })
	if i < 0 {
		return site{}, false
	}
	return sites[i], true
}

// Recognise gives the site the reader knows whose front page link is,
// so a site typed in Sources is the one the app reads already, "" for
// any other link. Its other pages are no source of their own.
func Recognise(link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Path != "" && u.Path != "/" {
		return "", nil
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	for _, s := range sites {
		if a, err := url.Parse(s.Address); err == nil && strings.TrimPrefix(a.Host, "www.") == host {
			return s.Address, nil
		}
	}
	return "", nil
}

// Title is how Sources names a site, its address for one it does not
// know.
func Title(address string) string {
	if s, ok := find(address); ok {
		return s.Name
	}
	return address
}

// PlaceName is how a finding names the place p of the site at address,
// the place's own name for a list.
func PlaceName(address string, p store.Place) string {
	st, ok := find(address)
	if !ok {
		return p.Name
	}
	if k, ok := st.kinds[p.Kind]; ok && k.name != nil {
		return k.name(p.Name)
	}
	return p.Name
}

// Page is the site's front page, "" for one it does not know.
func Page(address string) string {
	if s, ok := find(address); ok {
		return s.Address
	}
	return ""
}

// lag is the days a dashboard's series runs behind: its newest day is
// still revised and left out, and some publish a day only the day after.
// A finding about a day the brief before already had is one item, and the
// collection drops it as seen.
const lag = 3

// ahead is how far past the moment it is read a series may be dated: a
// dashboard dates a day at its start in its own time, which may already
// be the next day in UTC.
const ahead = 24 * time.Hour

// Reader walks a site and gives what stands out in the places it visits.
type Reader struct {
	Client *http.Client
	// Now is the time the site is read at, time.Now when nil. A value
	// dated after its day is a broken answer, see ahead.
	Now func() time.Time
	// Rand draws the places of a walk, a new random one each read when
	// nil.
	Rand *rand.Rand
	// Wait holds the reader for d before it asks an exchange again, so
	// the exchange's limit of requests is kept, see pacer. A timer when
	// nil.
	Wait func(ctx context.Context, d time.Duration) error
	// paced is the pacers of the exchanges' hosts this reader shares
	// with others. Nil shares the package's own, live, when Wait is nil,
	// and keeps a read's pacers to itself when a test gives Wait.
	paced *pacers
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r Reader) rand() *rand.Rand {
	if r.Rand != nil {
		return r.Rand
	}
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}

// Read walks req's site: it reads the site's map again from its index
// when it is new or remap briefs old, visits a few of its places, and
// gives what stands out in them, the strongest first, with the map, each
// place visited marked. A place that cannot be read says why on the map,
// one the site says is not there leaves the map, and the source fails
// only when no place could be read. An index that cannot be read leaves
// the map as it was, and says why on it, and fails the source only when
// there is no map to walk.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	st, ok := find(req.Source.Address)
	if !ok {
		return sources.Result{}, fmt.Errorf("%q is no site the app knows", req.Source.Address)
	}
	st.bars = req.Bars
	// After days without a Collect the window begins before what is still
	// news.
	if req.Since.Before(req.Fresh) {
		req.Since = req.Fresh
	}
	m := store.Map{Mapped: -1}
	if req.Map != nil {
		m = *req.Map
	}
	// A place of a kind this build does not know, from a map another
	// build wrote, is left out, and the next remap reads it again.
	m.Places = slices.DeleteFunc(slices.Clone(m.Places), func(p store.Place) bool {
		_, ok := st.kinds[p.Kind]
		return !ok
	})
	if st.venue != nil {
		res, err := r.readPrices(ctx, req, st, m)
		return r.ownPages(ctx, res), err
	}
	if st.compares != nil {
		res, err := r.readGaps(ctx, req, st, m)
		return r.ownPages(ctx, res), err
	}
	if st.stakes != nil {
		return r.readStaked(ctx, req, st, m)
	}
	if st.ranks {
		return r.readRanks(ctx, req, st, m)
	}
	m.Kept, m.Series = maps.Clone(m.Kept), maps.Clone(m.Series)
	now := r.now()
	// A walk asks each address once, though two places read the same
	// answer, like DefiLlama's fees and its lists of them, and an answer
	// the site keeps no more than about once a day, see site.kept.
	// Two answers a place reads together are asked at once, see both,
	// so mu holds answers and what the map keeps.
	answers := map[string][]byte{}
	var mu sync.Mutex
	asked := &calls{}
	fetch := func(address string) ([]byte, error) {
		mu.Lock()
		body, ok := answers[address]
		mu.Unlock()
		if ok {
			return body, nil
		}
		body, err := st.get(ctx, r.Client, asked, &m, &mu, now, address)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		answers[address] = body
		mu.Unlock()
		return body, nil
	}
	if due := req.Briefs-m.Mapped >= remap; m.Mapped < 0 || due || m.Version < st.version || st.coreLost(m) || pagesLost(m) {
		if err := st.remap(fetch, &m, req.Briefs); err != nil {
			if ctx.Err() != nil || len(m.Places) == 0 {
				return sources.Result{}, err
			}
			m.Unmapped = short(err.Error())
		} else if due {
			// The history kept of a core is read once more too, a little
			// at a time, see core.missing: a site corrects days long past.
			for key, s := range m.Series {
				s.Whole = false
				m.Series[key] = s
			}
		}
	}
	st = st.keeping(&m)
	from := req.Since.UTC().Truncate(24*time.Hour).AddDate(0, 0, -lag)
	var all []found
	var failed []error
	gone := map[int]bool{}
	rnd := r.rand()
	visited := map[int]bool{}
	visits := []sources.Visit{}
	// The move of the last week of each place visited, of which the one
	// that stands out most and was not brought before is brought when
	// nothing new stands out.
	var moves []placed
	// What stands out and was brought before is dropped by the
	// collection, so a walk whose findings are all known brings a move,
	// the one that stands out most, and only one that stands out at
	// least moveLeast, as Tim chose on 16 December 2026: a move a series
	// makes every other week is no news.
	// What is too old for the brief counts as known, see Request.Fresh: a
	// round number is dated the day before the one that shows it held,
	// and a chart can stop days ago.
	old := func(f found) bool { return f.item.At.Before(req.Fresh) }
	known := func(f found) bool { return old(f) || req.Seen != nil && req.Seen(f.item.ID) }
	// moveTold is what tellWhole made of a move, by its finding's ID, since
	// a move can be asked for more than once.
	type wholly struct {
		text, untold string
		quiet        bool
	}
	moveTold := map[string]wholly{}
	// visitAll visits the places picks, atOnce at a time, and takes the
	// findings in them that stand out by least or more.
	visitAll := func(picks []int, atOnce int, least float64) error {
		type seen struct {
			got []found
			mv  *mover
			err error
		}
		saw := make([]seen, len(picks))
		together(len(picks), atOnce, func(k int) {
			got, mv, err := st.visit(fetch, m.Places[picks[k]], from, now)
			got = slices.DeleteFunc(got, func(f found) bool { return f.item.Stands < least })
			saw[k] = seen{got: got, mv: mv, err: err}
		})
		// What is new is told whole, see tellWhole, as many at once as the
		// calls of a core's charts, so a Collect waits for few of them.
		var fresh []*found
		var about []store.Place
		for k, i := range picks {
			for j := range saw[k].got {
				if f := &saw[k].got[j]; !known(*f) {
					fresh, about = append(fresh, f), append(about, m.Places[i])
				}
			}
		}
		if len(fresh) > 1 {
			// Each asks for the chains on Ethereum, a large answer, so the
			// first is told alone and the rest read what it left.
			fresh[0].untold = st.tellWhole(fetch, about[0], fresh[0])
			fresh, about = fresh[1:], about[1:]
		}
		together(len(fresh), coreAtOnce, func(n int) { fresh[n].untold = st.tellWhole(fetch, about[n], fresh[n]) })
		for k, i := range picks {
			visited[i] = true
			p := &m.Places[i]
			got, mv, err := saw[k].got, saw[k].mv, saw[k].err
			p.Seen, p.Visited, p.Failed = req.Briefs, true, ""
			v := sources.Visit{Place: p.Key(), Name: p.Name}
			switch {
			case err == nil:
			case ctx.Err() != nil:
				return ctx.Err()
			case errors.Is(err, sources.ErrMissing):
				// The site says the place is not there, like a project
				// ETHBEAT lists but serves no activity of: no place to
				// read, and no failure to show.
				gone[i] = true
				v.Gone = true
				visits = append(visits, v)
				continue
			default:
				p.Failed = short(err.Error())
				failed = append(failed, err)
				v.Failed = p.Failed
				visits = append(visits, v)
				continue
			}
			got = slices.DeleteFunc(got, func(f found) bool {
				v.Unproved = cmp.Or(f.untold, v.Unproved)
				return f.untold != ""
			})
			v.Findings = len(got)
			visits = append(visits, v)
			if mv != nil {
				moves = append(moves, placed{mover: *mv, on: *p, visit: len(visits) - 1})
			}
			for _, f := range got {
				f.item.Place, f.item.Section = p.Key(), st.Section
				if f.about != "" {
					f.item.Place += "/" + f.about
				}
				all = append(all, f)
			}
		}
		return nil
	}
	news := func() bool { return slices.ContainsFunc(all, func(f found) bool { return !known(f) }) }
	brought := func() (found, placed, bool) {
		return bringing(moves, func(mv placed, f *found) bool {
			if known(*f) {
				return false
			}
			w, ok := moveTold[f.item.ID]
			if !ok {
				w.untold = st.tellWhole(fetch, mv.on, f)
				w.text, w.quiet = f.item.Text, f.item.Quiet
				moveTold[f.item.ID] = w
			}
			f.item.Text, f.item.Quiet = w.text, w.quiet
			visits[mv.visit].Unproved = cmp.Or(w.untold, visits[mv.visit].Unproved)
			return w.untold == ""
		})
	}
	// The places the user follows are visited every walk, before the
	// walk draws its own.
	var follow []int
	for i, p := range m.Places {
		if slices.Contains(st.followed, p.Key()) {
			follow = append(follow, i)
		}
	}
	// The walk is its own cut-off: the charts of the core, the places
	// followed and at most further+1 rounds of walkSize, a call or two
	// each. Its calls are counted for the log.
	asked.start(0)
	// The core comes first, so the walk draws from the rest. The history
	// of it is work that can wait, whose calls count for no read.
	fromCore, read, shown := st.readCore(fetch, func(address string) ([]byte, error) {
		ans, err := (&calls{}).fetch(ctx, r.Client, sources.Call{Address: address, Most: st.core.most})
		return ans.Body, err
	}, &m, req.Room, req.Briefs, from, now)
	if ctx.Err() != nil {
		return sources.Result{}, ctx.Err()
	}
	visits = append(visits, shown...)
	for _, i := range read {
		visited[i] = true
	}
	if charts := st.coreCharts(m); len(charts) > 0 {
		if err := visitAll(charts, coreAtOnce, coreLeast); err != nil {
			return sources.Result{}, err
		}
		// What the core tells is taken by turns with the walk's, see
		// taken, and only the walk brings a move.
		fromCore, all, moves = byStands(all), nil, nil
	}
	if err := visitAll(follow, 1, 0); err != nil {
		return sources.Result{}, err
	}
	if err := visitAll(walkOn(m.Places, visited, req.Briefs, req.Ran, rnd), 1, 0); err != nil {
		return sources.Result{}, err
	}
	// Where the places visited told nothing, the walk goes on into the
	// rest of the site, as Tim asked on 16 December 2026, a few places
	// more at a time, so a quiet corner of the forest is no quiet day.
	for range further {
		if news() {
			break
		}
		if _, _, ok := brought(); ok {
			break
		}
		more := walkOn(m.Places, visited, req.Briefs, req.Ran, rnd)
		if len(more) == 0 {
			break
		}
		if err := visitAll(more, 1, 0); err != nil {
			return sources.Result{}, err
		}
	}
	if len(gone) > 0 {
		kept := m.Places[:0:0]
		for i, p := range m.Places {
			if !gone[i] {
				kept = append(kept, p)
			}
		}
		m.Places = kept
	}
	if len(failed) > 0 && len(failed) == len(visited)-len(gone) {
		return sources.Result{Map: &m, Walk: visits, Calls: int(asked.made.Load())}, errors.Join(failed...)
	}
	// Beside a core with something new, a move is held to the core's bar,
	// so a small one never takes the place of a finding.
	if !news() {
		coreNews := slices.ContainsFunc(fromCore, func(f found) bool { return !known(f) })
		if f, mv, ok := brought(); ok && (!coreNews || mv.stands >= coreLeast) {
			f.item.Place, f.item.Section = mv.on.Key(), st.Section
			if f.about != "" {
				f.item.Place += "/" + f.about
			}
			all = append(all, f)
			visits[mv.visit].Findings++
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return cmp.Compare(b.weight, a.weight) })
	res := sources.Result{Map: &m, Walk: visits, Calls: int(asked.made.Load())}
	for _, f := range taken(fromCore, all, known) {
		if !old(f) {
			res.Items = append(res.Items, f.item)
		}
	}
	if st.shares != nil {
		var err error
		if res.Shares, err = st.shares(fetch); err != nil {
			if ctx.Err() != nil {
				return sources.Result{}, ctx.Err()
			}
			// The walk stands without them, and the brief keeps those it
			// has of a subject, see store.Brief.TakeShares. The log says why.
			res.Walk = append(res.Walk, sources.Visit{Place: "shares/", Name: "Ethereum's share of the industry", Failed: short(err.Error())})
		}
		res.Shares = dated(res.Shares, m.Kept, now)
		res.Calls = int(asked.made.Load())
	}
	return res, nil
}

// failedMost is the most letters of why a place or an index could not
// be read: an answer's own words can be in it, and an answer can be
// megabytes.
const failedMost = 200

// short is why something could not be read, as one line of at most
// failedMost letters.
func short(why string) string {
	why = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, why)), " ")
	if r := []rune(why); len(r) > failedMost {
		return string(r[:failedMost-1]) + "…"
	}
	return why
}

// remap reads the site's map again from its index: its fixed places and
// those the index names, each place already on the map keeping when it
// was visited, and what the index names that no reader reads. An index
// that cannot be read, but for an extra one, leaves the map as it was
// and says why. An extra one that cannot be read leaves what it named
// as it was.
// It asks for answers through fetch.
func (st site) remap(fetch func(address string) ([]byte, error), m *store.Map, briefs int) error {
	if st.venue != nil {
		return st.remapPrices(fetch, m, briefs)
	}
	if st.compares != nil {
		return st.remapGaps(fetch, m, briefs)
	}
	known := map[string]store.Place{}
	for _, p := range m.Places {
		known[p.Key()] = p
	}
	var places []store.Place
	seen := map[string]bool{}
	keep := func(p store.Place) {
		if _, ok := st.kinds[p.Kind]; !ok || seen[p.Key()] {
			return
		}
		seen[p.Key()] = true
		if old, ok := known[p.Key()]; ok {
			p.Seen, p.Visited, p.Failed = old.Seen, old.Visited, old.Failed
		}
		places = append(places, p)
	}
	for _, p := range st.fixed {
		keep(p)
	}
	unread := slices.Clone(st.unread)
	extraFailed := false
	for _, ix := range st.index {
		got, err := ix.fetch(fetch)
		if err != nil {
			if ix.extra {
				extraFailed = true
				continue
			}
			return fmt.Errorf("the map of %s could not be read: %w", st.Name, err)
		}
		for _, p := range got.places {
			p.Name = cleanName(p.Name)
			if p.Name != "" {
				keep(p)
			}
		}
		unread = append(unread, got.unread...)
	}
	if extraFailed {
		unread = m.Unread
	}
	var named []string
	for _, u := range unread {
		if u = cleanName(u); u != "" && !slices.Contains(named, u) && len(named) < unreadMost {
			named = append(named, u)
		}
	}
	m.Places, m.Unread, m.Mapped, m.Unmapped, m.Version = places, named, briefs, "", st.version
	if st.core != nil && !slices.ContainsFunc(m.Places, inCore) {
		// Which places are the core could not be read: those marked
		// before stay, and with none the map is read again at the next
		// walk, see coreLost.
		for i, p := range m.Places {
			m.Places[i].Core = known[p.Key()].Core
		}
	}
	return nil
}

// fetch asks the index and reads what it names, through fetch.
func (ix index) fetch(fetch func(address string) ([]byte, error)) (listed, error) {
	doc, err := fetch(ix.address)
	if err != nil {
		return listed{}, err
	}
	if ix.pair == nil {
		return ix.read(doc)
	}
	with, err := fetch(ix.with)
	if err != nil {
		if ix.read != nil {
			return ix.read(doc)
		}
		return listed{}, err
	}
	return ix.pair(doc, with)
}

// get is st's answer at address, read at now. An answer st keeps, see
// site.kept, is read past sources.MaxAnswer and cut to what the reader
// reads, kept on m, and read again only once it is keptFor old. One
// that cannot be read again is the one kept, while there is one and it
// is not older than it serves, see keep. mu holds what m keeps, since two answers can be asked at once.
// asked counts it when it asks the site.
func (st site) get(ctx context.Context, client *http.Client, asked *calls, m *store.Map, mu *sync.Mutex, now time.Time, address string) ([]byte, error) {
	k, ok := st.kept[address]
	if !ok {
		ans, err := asked.fetch(ctx, client, sources.Call{Address: address})
		return ans.Body, err
	}
	mu.Lock()
	old, have := m.Kept[address]
	mu.Unlock()
	// An answer cut by another version of the site's kinds may lack what
	// this one reads, after an update or a switch back to main.
	if have && old.Version == st.version && !old.At.After(now) && now.Sub(old.At) < keptFor {
		return old.Body, nil
	}
	ans, err := asked.fetch(ctx, client, sources.Call{Address: address, Most: k.most})
	if err == nil {
		var body []byte
		if body, err = k.cut(ans.Body); err == nil {
			mu.Lock()
			if m.Kept == nil {
				m.Kept = map[string]store.Kept{}
			}
			m.Kept[address] = store.Kept{At: now, Body: body, Version: st.version}
			mu.Unlock()
			return body, nil
		}
	}
	if have && ctx.Err() == nil && (k.serves == 0 || now.Sub(old.At) <= k.serves) {
		return old.Body, nil
	}
	return nil, err
}

// both asks fetch for the answers at a and b at once, so a place read
// from two answers waits for the slower one, not for the two one after
// the other: Ethproofs' two took 16 s, issue 190. It fails with a's
// error when a failed, else with b's. A panic in the cut of a kept answer
// fails this source alone rather than the app, see atOnce.
func both(fetch func(address string) ([]byte, error), a, b string) (x, y []byte, err error) {
	var errB error
	atOnce(func() { x, err = fetch(a) }, func() { y, errB = fetch(b) })
	if err == nil {
		err = errB
	}
	return x, y, err
}

// atOnce runs a and b at once, and returns when both are done. A panic in
// either is raised again here, see together.
func atOnce(a, b func()) {
	together(2, 2, func(i int) { []func(){a, b}[i]() })
}

// together does work for each of n, by its index, atOnce of them at a
// time, and returns once all are done. A panic in one, in the parser of
// an answer or the cut of a kept one, is raised again here, see
// sources.Group.
func together(n, atOnce int, work func(i int)) {
	var wg sources.Group
	at := make(chan struct{}, atOnce)
	for i := range n {
		at <- struct{}{}
		wg.Go(func() {
			defer func() { <-at }()
			work(i)
		})
	}
	wg.Wait()
}

// keptFor is how long an answer kept on a map is read from there: a
// little less than a day, so a Collect at the same hour each day reads
// it again.
const keptFor = 20 * time.Hour

// A keep is how a site keeps an answer it asks for seldom: the most of
// it read, and cut, what the reader keeps of it, a smaller document the
// same parser reads. serves is how long one kept is read while the site
// cannot be, 0 for however long: past it the failure is said instead.
type keep struct {
	most   int64
	cut    func(doc []byte) ([]byte, error)
	serves time.Duration
}

// visit reads the place p and gives what stands out in it: in a chart
// the newest finding from the day from on, among a list's leaders what
// stands out on the day of now. It asks for answers through fetch.
func (st site) visit(fetch func(address string) ([]byte, error), p store.Place, from, now time.Time) ([]found, *mover, error) {
	k := st.kinds[p.Kind]
	var body, with []byte
	var err error
	if k.with != nil {
		body, with, err = both(fetch, k.address(p.Subject), k.with(p.Subject))
	} else {
		body, err = fetch(k.address(p.Subject))
	}
	if err != nil {
		return nil, nil, err
	}
	if !k.chart() {
		var boards []board
		if k.pair != nil {
			boards, err = k.pair(body, with)
		} else {
			boards, err = k.boards(body)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s answered with no list the app can read: %w", p.Name, err)
		}
		key := k.board(p.Subject)
		for _, b := range boards {
			if b.Key == key {
				b.Bars = st.bars
				day := now.UTC().Truncate(24 * time.Hour)
				if k.bar == 0 {
					return b.Leaders(st.Address, day), b.Mover(st.Address, day), nil
				}
				told := slices.DeleteFunc(b.Leaders(st.Address, day), func(f found) bool { return f.item.Stands < k.bar })
				return told, nil, nil
			}
		}
		return nil, nil, fmt.Errorf("%s is no longer on %s", p.Name, st.Name)
	}
	s := st.series(p)
	points, err := s.parse(body)
	if err != nil {
		return nil, nil, fmt.Errorf("%s answered with no series the app can read: %w", s.Name, err)
	}
	if k.with != nil {
		more, err := s.parse(with)
		if err != nil {
			return nil, nil, fmt.Errorf("%s answered with no series the app can read: %w", s.Name, err)
		}
		if points, err = added(points, more); err != nil {
			return nil, nil, fmt.Errorf("%s added up to no series the app can read: %w", s.Name, err)
		}
	}
	return st.chart(p, points, from, now)
}

// series is the chart of the place p.
func (st site) series(p store.Place) series {
	k := st.kinds[p.Kind]
	return series{Address: k.address(p.Subject), Name: k.name(p.Name), About: p.Name, Page: cmp.Or(p.Page, k.page(p.Subject)), Unit: k.unit, Flow: k.flow, Least: k.least, Either: k.either, parse: k.parse}
}

// chart gives what stands out in points, the values of the chart of the
// place p, as visit does.
func (st site) chart(p store.Place, points []point, from, now time.Time) ([]found, *mover, error) {
	k, s := st.kinds[p.Kind], st.series(p)
	if err := notAhead(points, now); err != nil {
		return nil, nil, fmt.Errorf("%s answered with %w", s.Name, err)
	}
	whole := s.series(points)
	r := k.chartRules()
	floor := s.floor()
	if k.rules == nil && !k.empties {
		// Rules of a kind's own say for themselves where a move starts.
		r.start = floor
	}
	// The move of its last week, which the walk brings when nothing it
	// visited stands out, see RuleWeek.
	var mv *mover
	if f, ok := weekMove(whole); ok && f.Series.Values[f.At] >= floor && math.Abs(f.Change) >= st.bars[store.MeasureWeek] && k.bar == 0 && !r.rises && r.moves(f.Series.Values, f.At, f.Days) {
		mv = &mover{move: math.Abs(f.Change), stands: f.stands(floor), bring: func() found {
			return found{item: f.Item(s), weight: ruleWeight[RuleWeek], of: &f}
		}}
	}
	f, ok := notable(whole, from, r)
	if !ok || f.Series.Values[f.At] < floor || f.stands(floor) < k.bar {
		return nil, mv, nil
	}
	return []found{{item: f.Item(s), weight: ruleWeight[f.Rule], of: &f}}, mv, nil
}

// notAhead refuses points with one dated after today. One would stretch
// the series to its day, copies of the last value up to it, and nothing
// would ever stand out again. The place says so instead.
func notAhead(points []point, now time.Time) error {
	for _, p := range points {
		if p.At.After(now.Add(ahead)) {
			return fmt.Errorf("a value dated %s, after today", p.At.Format("2 January 2006"))
		}
	}
	return nil
}

// A mover is the largest move of a place's last week, a share, and how
// to make it a finding, which is only done for the one a walk brings.
type mover struct {
	move float64
	// stands is how strongly the move stands out, see Finding.stands.
	stands float64
	bring  func() found
}

// placed is a mover, the place it was seen at, and its visit's index.
type placed struct {
	mover
	on    store.Place
	visit int
}

// least is the smallest number a finding in a chart may be about, by its
// unit and flow: a week's fees of $300 at a record is no news on a
// network the size of Ethereum.
func least(unit, flow string) float64 {
	switch {
	case unit == USD && flow != "":
		return 100_000
	case unit == USD:
		return 1_000_000
	}
	return 1_000
}

// ruleWeight is how strongly a finding in a chart stands out, beside the
// leaders' rules, see board.rule.
var ruleWeight = map[string]float64{RuleMilestone: 3, RuleRecord: 3.5, RuleMove: 2.5, RuleMonth: 2.5, RuleQuarter: 2.5, RuleYear: 2, RuleWeek: 1, RuleTurn: 3}

// walk draws the places a collection visits, by their index in places,
// briefs having gone out: one by pure chance, then the rest from the
// places not visited in the last rest briefs, those never visited three
// times as likely and the others the likelier the longer ago, never two
// about the same subject, and each the likelier the more of the findings
// of its kind of place ran, by its lot from ran. Where every place left
// was visited within rest briefs, the one visited longest ago goes. A map
// of walkSize places or fewer is walked whole.
func walk(places []store.Place, briefs int, ran map[string]store.PlaceCount, rnd *rand.Rand) []int {
	if len(places) <= walkSize {
		out := make([]int, len(places))
		for i := range out {
			out[i] = i
		}
		return out
	}
	picked := []int{rnd.IntN(len(places))}
	about := func(i int) string { return places[i].Subject }
	taken := func(i int) bool {
		for _, j := range picked {
			if i == j || about(i) != "" && about(i) == about(j) {
				return true
			}
		}
		return false
	}
	for len(picked) < walkSize {
		// Each kind of place draws its lot once a draw.
		lots := map[string]float64{}
		weights := make([]float64, len(places))
		sum := 0.0
		for i, p := range places {
			switch {
			case taken(i):
			case !p.Visited:
				weights[i] = 3
			case briefs-p.Seen >= rest:
				weights[i] = float64(min(briefs-p.Seen, 3*rest)) / rest
			}
			if weights[i] > 0 {
				l, ok := lots[p.Kind]
				if !ok {
					l = lot(ran[p.Kind], rnd)
					lots[p.Kind] = l
				}
				weights[i] *= l
			}
			sum += weights[i]
		}
		if sum == 0 {
			// Every place left was visited within rest briefs, on a map
			// smaller than the walks of rest briefs: the one visited
			// longest ago goes.
			oldest := -1
			for i, p := range places {
				if !taken(i) && (oldest < 0 || p.Seen < places[oldest].Seen) {
					oldest = i
				}
			}
			if oldest < 0 {
				break
			}
			picked = append(picked, oldest)
			continue
		}
		x, pick := rnd.Float64()*sum, -1
		for i, w := range weights {
			if w > 0 {
				pick = i
				if x -= w; x < 0 {
					break
				}
			}
		}
		picked = append(picked, pick)
	}
	return picked
}

// bringing is the move of moves that stands out most, at least
// moveLeast, and is news, as a finding, and whether there is one.
func bringing(moves []placed, news func(placed, *found) bool) (found, placed, bool) {
	moves = slices.Clone(moves)
	slices.SortStableFunc(moves, func(a, b placed) int { return cmp.Compare(b.stands, a.stands) })
	for _, mv := range moves {
		if mv.stands < moveLeast {
			break
		}
		if f := mv.bring(); news(mv, &f) {
			return f, mv, true
		}
	}
	return found{}, placed{}, false
}

// walkOn draws the next places of a walk, as walk does, from the places
// not visited yet, and gives their index in places.
func walkOn(places []store.Place, visited map[int]bool, briefs int, ran map[string]store.PlaceCount, rnd *rand.Rand) []int {
	var left []int
	var others []store.Place
	for i, p := range places {
		if !visited[i] {
			left = append(left, i)
			others = append(others, p)
		}
	}
	picks := walk(others, briefs, ran, rnd)
	for k, j := range picks {
		picks[k] = left[j]
	}
	return picks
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

// lot is how strongly a kind of place is drawn, by how its findings
// fared, t: a draw from what the share of them that ran may be, given how
// many ran of how many were offered, Beta(ran+1, offered-ran+1), times
// two, so a kind with no findings yet draws 1 on the average. A kind
// whose findings ran is drawn more, one whose findings never ran less,
// and both are still drawn by chance, so the walk keeps learning.
func lot(t store.PlaceCount, rnd *rand.Rand) float64 {
	ran := min(max(t.Ran, 0), mostTallied)
	missed := min(max(t.Offered-t.Ran, 0), mostTallied)
	x, y := gamma(ran+1, rnd), gamma(missed+1, rnd)
	return 2 * x / (x + y)
}

// mostTallied is the most findings of a kind a lot counts, ran or missed.
const mostTallied = 200

// gamma is a draw of Gamma(k, 1) for a whole k: the sum of k exponential
// draws.
func gamma(k int, rnd *rand.Rand) float64 {
	sum := 0.0
	for range k {
		sum += rnd.ExpFloat64()
	}
	return sum
}
