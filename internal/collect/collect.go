// Package collect is the collection: it asks every due source for what
// is new, drops what was seen before, and writes the items into the open
// brief and each source's cursor and health into ethertimes.json. It is
// the one writer of items, cursors and health, see the decision record
// 2026-12-09-sources-read-through-one-interface.md. The readers it asks
// write nothing.
//
// A collection reads a few sources at a time, each on a goroutine of its
// own behind a recover, and writes what each gave as soon as it is read,
// so a collection that is stopped, or a source that panics, loses none of
// what the others gave.
//
// The findings of the last briefs that no brief ran are offered again,
// see docs/decisions/2026-12-12-stories-told-by-numbers.md, and what the
// items' links lead to is read through the kinds that follow them, each
// link once a brief, see docs/decisions/2026-12-11-what-a-link-leads-to.md.
// How a collection ended is kept, and Collect says it again after a
// restart. The maps of the sites the kind data walks are each read for
// its reader and kept as it gave them back.
//
// Budgets holds a paid API's month for its readers. It is the app's one
// holder, made once in main and shared with Find sources, so two runs
// never both spend its last. Looker reads a link the user gives in a
// note through the kind that knows it, Kind.Given before Kind.Follow,
// and any other page through internal/sources/page, and writes nothing.
// AddStarting adds the starting sources each kind's table line names and
// removes a source whose kind's reader no longer knows its address,
// Kind.Starting and Kind.Knows.
package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Kept is how long an item is known again: a source that gives a post
// again within it is not news twice. Item texts are kept as long, and
// each collection takes out those of older briefs, see store.Forget.
const Kept = 60 * 24 * time.Hour

// Parallel is how many sources are read at once when the collector does
// not say.
const Parallel = 4

// Kind is one kind of source: how the collection reads it, and how what
// Tim types becomes one. Everything about the kind itself comes from its
// package under internal/sources, see Readers.
type Kind struct {
	// Name is the kind as Sources names it.
	Name   string
	Reader sources.Reader
	// Key is the API key the kind needs, empty for none.
	Key keys.Kind
	// Paid is the paid API whose budget it spends, empty for a free one.
	Paid string
	// Recognise reads what Tim typed as a source of this kind and gives
	// its address, "" for text that is not one, or why it is one written
	// wrong. Nil for a kind only Probe can tell.
	Recognise func(text string) (string, error)
	// Older gives the link an address an older build kept in a site's
	// own way stands for, "" for any other, see AddStarting. Nil for a
	// kind whose addresses were always links.
	Older func(address string) string
	// Probe asks a link whether it is a source of this kind and gives its
	// address, or "". Nil for a kind Recognise tells.
	Probe func(ctx context.Context, client *http.Client, link string) (string, error)
	// ProbeLast says Probe asks a link whether it is of this kind only
	// once every other kind said it is not: a site's list of articles,
	// which a blog with a feed has too, and its feed is read instead.
	ProbeLast bool
	// Title names a source of this kind in Sources, its address when nil.
	Title func(address string) string
	// Page is where a person looks at a source of this kind on the web,
	// which its name in Sources opens, see Kinds.Page.
	Page func(address string) string
	// Follow reads what a link on a site the kind knows leads to, with
	// the kind's Key, nil for a kind that follows none.
	Follow sources.Follower
	// Given reads what a link on a site the kind knows leads to when Tim
	// gives the link in a note, where Follow reads none or the collection
	// must not, a post on X, see Looker. Nil reads it with Follow.
	Given sources.Follower
	// Suggest is how much a source of this kind must be pointed at
	// before the app suggests it, see internal/discover: a link from a
	// story in a brief counts 1, 2 for a story pulled in from Left out,
	// and a post of its own in a story in a brief all of it. 0 for a kind
	// the app never suggests: a search, and Farcaster. A cast's link on
	// Neynar's explorer names no account, so only a link to an account or
	// a channel could point at one. A kind that costs money is suggested
	// only as far as its budget has room, see internal/discover.
	Suggest int
	// Post reads a link to one post of a source of this kind, for a kind
	// whose posts are where news can start though its site mostly
	// retells it, X: the post's ID, the same however the link is
	// written, the link written one way, and whether it names the
	// source. Find sources takes such a post for where a story started,
	// and a source of the kind for one the app reads first-hand, see
	// internal/discover. Nil for every other kind.
	Post func(link string) (id, page string, named bool)
	// Origins gives the pages published about some words between two
	// times, outside the sites leave names, earliest first, with the
	// kind's Key and spending from its Paid month: where a story started.
	// Nil for a kind that cannot tell, see Kinds.Origins.
	Origins func(ctx context.Context, key string, budget sources.Budget, words string, from, to time.Time, leave []string) ([]sources.Origin, error)
	// Quiet says a source of this kind gives nothing most days and is
	// well all the same: a series of numbers gives an item only when
	// something stands out in it. A read that worked counts as found for
	// its health, so it is never Empty for being quiet.
	Quiet bool
	// Walks says a source of this kind is a site the reader walks, a few
	// of its places at a time, by a map of them it keeps between
	// collections, see store.Map and internal/sources/data.
	Walks bool
	// Starting are the sources of this kind the app adds once by itself,
	// see AddStarting, and Knows says whether its reader can read a
	// source at an address, nil for a kind whose reader reads any it was
	// given. A source of the kind it no longer knows is removed.
	Starting []store.Source
	Knows    func(address string) bool
	// PlaceName is how Sources names a place of a site of this kind, nil
	// for a kind that walks none.
	PlaceName func(address string, p store.Place) string
	// Most is the most new items one read of a source of this kind keeps,
	// the reader's first, 0 for no limit: a site walked gives the few
	// that stand out most, not a page of numbers.
	Most int
	// Candidate is the source of this kind a link points into, the one
	// the app suggests for it, "" for none. Nil for a kind whose
	// Recognise says it.
	Candidate func(link string) string
}

// Keys gives an API key, keys.Keys in the app.
type Keys interface {
	Get(kind keys.Kind) (string, error)
}

// Collector collects into a store.
type Collector struct {
	Store *store.Store
	Keys  Keys
	// Kinds are the readers by kind of source. A source of a kind with
	// no reader is left alone.
	Kinds Kinds
	// Budgets holds the months of the paid APIs, the app's one holder,
	// see Budgets. A collection with none holds them alone.
	Budgets *Budgets
	// Parallel is how many sources are read at once, Parallel when 0.
	Parallel int
	// one keeps one collection at a time: a second waits for the first,
	// and then finds what the first wrote as seen.
	one sync.Mutex
}

// Progress is how far a collection has come. The first is told before
// any source is read, with nothing done, no Total and no Last.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
	// Found is how many new items it wrote so far.
	Found int `json:"found"`
	// Opened is the brief the collection opened, after the one before
	// went out, see store.OpenBrief, told in the first so the window
	// shows it at once. Empty when it adds to a brief there was.
	Opened string `json:"opened"`
	// Last is the source read in this step and how its reading went,
	// for the app's log. Its Source is 0 in the first, before any read.
	Last Outcome `json:"-"`
}

// Outcome is how one source's reading went: the line it adds to the
// source's health, and which source it was. It holds no item and no key.
type Outcome struct {
	Source  int64
	Kind    store.SourceKind
	Address string
	store.Collection
	// Given is how many items the source gave, and Seen how many of them
	// the collection had already, so the log says why a read found
	// nothing new. Walk is the places a walk visited, see sources.Visit.
	Given int
	Seen  int
	Walk  []sources.Visit
}

// Result is what a collection did.
type Result struct {
	Brief   string `json:"brief"`
	Sources int    `json:"sources"`
	Found   int    `json:"found"`
	// Failed is how many sources failed, each said in its health.
	Failed int `json:"failed"`
	// Carried is how many findings of the last briefs no brief ran were
	// offered again, see carry.
	Carried int `json:"carried"`
	// Followed is what became of the links of the new items, see
	// follow.go.
	Followed Following `json:"followed"`
	// Stopped says the collection was stopped before it read every
	// source. What it read is kept.
	Stopped bool `json:"stopped"`
	// Forgot is how many items of briefs older than Kept had their
	// words taken out, see store.Forget, and ForgetFailed why that
	// stopped, for the app's log. The collection stands either way.
	Forgot       int    `json:"forgot"`
	ForgetFailed string `json:"forget_failed,omitempty"`
}

// The reasons a source was not read, which are not its failure: the
// collection could not ask it. They show in its health until it is read.
const (
	NoKey         = "No key in Settings"
	BudgetSpent   = "This month's budget is spent"
	errPanicPlain = "the reader stopped on a fault of its own"
)

// Collect reads every due source once, and tells told how far it came
// before the first and after each, from the goroutine that read it, one
// at a time.
func (c *Collector) Collect(ctx context.Context, told func(Progress)) (Result, error) {
	c.one.Lock()
	defer c.one.Unlock()
	now := c.Store.Now()
	brief, opened, err := c.Store.BriefToCollect(now)
	if err != nil {
		return Result{}, err
	}
	// Told before the briefs before it are read, which takes a while
	// with many kept, so a brief opened shows at once.
	if told != nil {
		first := Progress{}
		if opened {
			first.Opened = brief.ID
		}
		told(first)
	}
	carried, err := c.carry(brief)
	if err != nil {
		return Result{}, err
	}
	if carried > 0 {
		if brief, err = c.Store.Brief(brief.ID); err != nil {
			return Result{}, err
		}
	}
	// What a walk learns from: how the findings of each kind of place
	// fared in the briefs a source's probation counts.
	sent, err := c.Store.Sent()
	if err != nil {
		return Result{}, err
	}
	ran, err := c.Store.PlaceCounts(store.Proven(sent))
	if err != nil {
		return Result{}, err
	}
	seen, err := c.Store.ItemIDs(now.Add(-Kept))
	if err != nil {
		return Result{}, err
	}
	var due []store.Source
	c.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if _, ok := c.Kinds[s.Kind]; ok && s.Due() {
				due = append(due, *s)
			}
		}
	})
	w := &writer{c: c, brief: brief.ID, seen: seen, linked: linked(brief), told: told, total: len(due)}
	fl := newFollower(c, brief)
	w.result.Brief, w.result.Sources, w.result.Carried = brief.ID, len(due), carried
	budgets := c.Budgets
	if budgets == nil {
		budgets = &Budgets{Store: c.Store}
	}

	parallel := c.Parallel
	if parallel <= 0 {
		parallel = Parallel
	}
	work := make(chan store.Source)
	var wg sync.WaitGroup
	for range min(parallel, max(len(due), 1)) {
		wg.Go(func() {
			for src := range work {
				r := c.read(ctx, src, brief.Window.From, budgets, len(sent), ran[src.ID], w.isSeen)
				// A wire's items retell, and link many pages, so what
				// their links lead to is never read here, and leaves the
				// links a collection reads to the sources that tell
				// first. Find sources follows them, see store.Wire.
				if r.err == nil && r.skipped == "" && src.State != store.Wire {
					fl.follow(ctx, r.res.Items, w.isSeen)
				}
				w.write(ctx, src, r)
			}
		})
	}
feed:
	for _, src := range due {
		if ctx.Err() != nil {
			break
		}
		select {
		case work <- src:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	w.result.Stopped = ctx.Err() != nil && w.done < len(due)
	// Items are kept Kept, then only what a brief ran keeps its words,
	// as part of a collection, so nothing runs on a timer. Once what was
	// read is written: a brief that cannot be written now keeps its
	// words until the next collection, and the day's items are not lost
	// for it.
	if w.result.Forgot, err = c.Store.Forget(now.Add(-Kept)); err != nil {
		w.result.ForgetFailed = err.Error()
	}
	w.result.Followed = fl.following()
	if w.err == nil {
		end := &store.CollectionEnd{At: c.Store.Now(), Sources: w.result.Sources, Found: w.result.Found,
			Failed: w.result.Failed, Stopped: w.result.Stopped, Queue: true}
		w.err = c.Store.Update(func(d *store.Data) error {
			d.Collected = end
			return nil
		})
	}
	return w.result, w.err
}

// read is what one source gave, or why it gave nothing.
type read struct {
	res     sources.Result
	err     error
	skipped string
	took    time.Duration
	cost    int64
	once    int64
	at      time.Time
}

// read asks one source, behind a recover, so a reader's fault fails its
// source and not the collection.
func (c *Collector) read(ctx context.Context, src store.Source, from time.Time, budgets *Budgets, briefs int, ran map[string]store.PlaceCount, seen func(string) bool) (r read) {
	kind := c.Kinds[src.Kind]
	start := c.Store.Now()
	defer func() {
		if p := recover(); p != nil {
			r = read{err: errors.New(errPanicPlain)}
		}
		r.at = c.Store.Now()
		r.took = r.at.Sub(start)
	}()
	// Every source is asked from the start of the brief's window, one
	// added an hour ago too: the brief covers its window, and an account
	// added today brings today's news to it.
	req := sources.Request{Source: src, Since: from}
	if kind.Walks {
		m, err := c.Store.Map(src.ID)
		if err != nil {
			return read{err: err}
		}
		req.Map, req.Briefs, req.Ran, req.Seen = &m, briefs, ran, seen
	}
	if kind.Key != "" {
		key, err := c.Keys.Get(kind.Key)
		if errors.Is(err, keys.ErrNoKey) {
			return read{skipped: NoKey}
		}
		if err != nil {
			return read{err: err}
		}
		req.Key = key
	}
	var spent *spending
	if kind.Paid != "" {
		spent = &spending{budget: budgets.of(kind.Paid)}
		req.Budget = spent
		defer spent.release()
	}
	res, err := kind.Reader.Read(ctx, req)
	if spent != nil {
		r.cost, r.once = spent.total()
	}
	r.res = res
	if errors.Is(err, store.ErrOverBudget) {
		r.skipped = BudgetSpent
		return r
	}
	r.err = err
	return r
}

// writer writes what each source gave, one source at a time.
type writer struct {
	c     *Collector
	brief string
	told  func(Progress)
	total int
	mu    sync.Mutex
	seen  map[string]bool
	// linked is where each finding of the open brief links to, by ID.
	linked map[string]string
	done   int
	result Result
	err    error
}

// write keeps what src gave: its new items in the brief, and its cursor
// and health in ethertimes.json. A read the collection's stop cut short
// is not the source's failure and is not kept at all, so the next
// collection asks it again from the same cursor.
func (w *writer) write(ctx context.Context, src store.Source, r read) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if r.err != nil && ctx.Err() != nil {
		return
	}
	var fresh []store.Item
	var moved map[string]string
	seen := 0
	if r.err == nil && r.skipped == "" {
		fresh = w.fresh(src, r)
		moved = w.moved(src, r)
		for _, it := range r.res.Items {
			if w.seen[it.ID] {
				seen++
			}
		}
	}
	// A walk's map keeps the places it visited, the ones that failed
	// too, so the next walk goes elsewhere and Sources says why.
	if r.res.Map != nil && w.c.Kinds[src.Kind].Walks {
		if err := w.c.Store.WriteMap(src.ID, *r.res.Map); err != nil {
			w.failed(err)
			return
		}
	}
	if len(fresh) > 0 || len(moved) > 0 {
		err := w.c.Store.UpdateBrief(w.brief, func(b *store.Brief) error {
			for i, it := range b.Items {
				// A link Tim fixed by hand stays as he gave it, one
				// fixed while this collection ran too, see linked.
				if url, ok := moved[it.ID]; ok && it.Source == src.ID && !it.Fixed {
					b.Items[i].URL = url
					w.linked[it.ID] = url
				}
			}
			b.Items = append(b.Items, fresh...)
			if r.at.After(b.Window.To) {
				b.Window.To = r.at
			}
			return nil
		})
		if err != nil {
			w.failed(err)
			return
		}
		for _, it := range fresh {
			w.seen[it.ID] = true
		}
	}
	health := store.Collection{At: r.at, Found: len(fresh), Took: r.took, Cost: r.cost, Once: r.once, Skipped: r.skipped}
	if r.err != nil {
		health.Error = r.err.Error()
	}
	err := w.c.Store.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			if s.ID != src.ID {
				continue
			}
			if (r.err == nil && r.skipped == "") || r.res.Cursor != "" {
				s.Cursor = r.res.Cursor
			}
			s.Collected(health)
			if w.c.Kinds[src.Kind].Quiet && r.err == nil && r.skipped == "" {
				s.Found = r.at
			}
		}
		return nil
	})
	if err != nil {
		w.failed(err)
		return
	}
	w.done++
	w.result.Found += len(fresh)
	if r.err != nil {
		w.result.Failed++
	}
	if w.told != nil {
		w.told(Progress{Done: w.done, Total: w.total, Found: w.result.Found,
			Last: Outcome{Source: src.ID, Kind: src.Kind, Address: src.Address, Collection: health,
				Given: len(r.res.Items), Seen: seen, Walk: r.res.Walk}})
	}
}

// fresh is what of r was not seen before, each once, from src, dated
// never after the moment it was read, so a post dated in the future does
// not stay at the top.
func (w *writer) fresh(src store.Source, r read) []store.Item {
	var out []store.Item
	once := map[string]bool{}
	most := w.c.Kinds[src.Kind].Most
	for _, it := range r.res.Items {
		if most > 0 && len(out) == most {
			break
		}
		if it.ID == "" || w.seen[it.ID] || once[it.ID] {
			continue
		}
		once[it.ID] = true
		it.Source = src.ID
		if it.At.After(r.at) {
			it.At = r.at
		}
		it.Links = slices.Clone(it.Links)
		it.Linked = slices.Clone(it.Linked)
		out = append(out, it)
	}
	return out
}

// moved is the findings of the open brief whose page the reader now
// gives another, by ID, so a finding an earlier build linked to a site's
// front page links to the page of what it is about once it is read
// again. Only a finding: what any other item links to is where it was
// posted.
func (w *writer) moved(src store.Source, r read) map[string]string {
	var out map[string]string
	for _, it := range r.res.Items {
		if was, ok := w.linked[it.ID]; it.Kind != "finding" || it.URL == "" || !ok || was == it.URL {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[it.ID] = it.URL
	}
	return out
}

// linked is where each finding of b links to, by ID, but for one whose
// link Tim fixed by hand: that one never moves, so no walk rewrites the
// brief for it.
func linked(b store.Brief) map[string]string {
	out := map[string]string{}
	for _, it := range b.Items {
		if it.Kind == "finding" && !it.Fixed {
			out[it.ID] = it.URL
		}
	}
	return out
}

// isSeen says whether the item id was written before, in this
// collection or an earlier one.
func (w *writer) isSeen(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.seen[id]
}

func (w *writer) failed(err error) {
	if w.err == nil {
		w.err = fmt.Errorf("what was collected could not be written: %w", err)
	}
}
