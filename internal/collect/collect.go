// Package collect is the collection: it asks every due source for what
// is new, drops what was seen before, and writes the items into the open
// brief and each source's cursor and health into ethertimes.json. It is
// the one writer of items, cursors and health, see the decision record
// 2026-12-09-sources-read-through-one-interface.md. The readers it asks
// write nothing.
//
// A collection reads a few sources at a time, each on a goroutine of its
// own behind a recover, keeps each source's health as soon as it is
// read, and writes what all of them gave into the brief in one write
// once a round of them is read, then the maps of the sites walked and
// the cursors, see writer.flush. A collection that is stopped, or a
// source that panics, loses none of what the others gave: the stop
// writes what was read before the collection ends, and Quit waits for
// it. Only a Mac that stops in the middle of a round loses that
// round's items, with their cursors and maps, so the next collection
// reads them again, and a paid source, X or Exa, is paid for them
// twice. A source that failed in a way that may pass, a
// site down for a moment or a connection that broke, see sources.Passing,
// is asked again once the others are read, after 3 seconds and then 10,
// see Waits,
// and only what its last ask gave is kept: one line of health a
// collection. A page a source does not have is not asked for again.
//
// What the items' links lead to is read through the kinds that follow them, each
// link once a brief, see docs/decisions/2026-12-11-what-a-link-leads-to.md.
// The links left over are read first by the next collection, and work
// that can wait only fills the time the sources take, see
// docs/decisions/2026-12-22-one-room-for-work-that-can-wait.md. So is what
// was cut before 2 January 2027 read again, see reread.go. How a
// collection ended is kept, and Collect says it again after a
// restart. The maps of the sites the kind data walks are each read for
// its reader and kept as it gave them back.
//
// Budgets holds a paid API's month for its readers. It is the app's one
// holder, made once in main and shared with Find, so two runs
// never both spend its last. Looker reads a link the user gives in a
// note through the kind that knows it, Kind.Follow,
// and any other page through internal/sources/page, and writes nothing.
// AddStarting adds the starting sources each kind's table line names and
// removes a source whose kind's reader no longer knows its address,
// Kind.Starting and Kind.Knows.
package collect

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Kept is how long an item is known again: a source that gives a post
// again within it is not news twice. Item texts are kept as long, and
// each collection takes out those of older briefs, see store.Forget.
const Kept = 60 * 24 * time.Hour

// errBefore is how the span of the briefs before a collection ends when one
// of them could not be read. Why is in the error Collect gives.
var errBefore = errors.New("the briefs before could not be read")

// Parallel is how many sources are read at once when the collector does
// not say: one for each core the machine gives the program, so a Mac
// with more cores reads more at once, 12 on Tim's M2 Max. Reading is
// waiting on the network mostly, and parsing what came back takes a
// core. With 4 at a time a Collect of 124 sources took 28 s in Tim's
// logs of 17 December 2026, issue 190.
func Parallel() int { return max(runtime.GOMAXPROCS(0), 1) }

// PerHost is how many of parallel reads at most go to one site at once:
// half of them, so the X accounts, most of Tim's sources, never take
// every reader, and the other sites are read beside them.
func PerHost(parallel int) int { return max(parallel/2, 1) }

// Kind is one kind of source: how the collection reads it, and how what
// Tim types becomes one. Everything about the kind itself comes from its
// package under internal/sources, see Readers.
type Kind struct {
	// Name is the kind as Sources names it.
	Name string
	// Reader reads its sources, nil for a kind whose links alone are
	// read, by Follow, like GitHub.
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
	// Account is the account on X or Farcaster a source of this kind
	// reads, with its own name when the kind keeps it, and whether it is
	// one, see Kinds.Accounts. Nil for a kind that reads no account.
	Account func(s store.Source) (store.Account, bool)
	// Title names a source of this kind in Sources by a name that is no
	// link, like a dashboard's. Nil names it by the
	// link its name opens, see Kinds.Title.
	Title func(address string) string
	// Page is where a person looks at a source of this kind on the web,
	// which its name in Sources opens, see Kinds.Page.
	Page func(address string) string
	// Follow reads what a link on a site the kind knows leads to, with
	// the kind's Key, nil for a kind that follows none. The collection reads
	// the links of its items with it, and Looker those Tim gives in a note.
	Follow sources.Follower
	// FollowsFree says Follow costs nothing and is asked with no key, though
	// the kind has one for what it reads: a post on X, which X gives to
	// anybody who shows it in a page.
	FollowsFree bool
	// Suggest is how much a source of this kind must be pointed at
	// before the app suggests it, see internal/discover: a link from a
	// story in a brief counts 1, 2 for a story pulled in from Left out,
	// and a post of its own in a story in a brief all of it. A post of it
	// Tim picked himself counts apart, 1, see Picks. 0 for a kind
	// the app never suggests: a search, and Farcaster. A cast's link on
	// Neynar's explorer names no account, so only a link to an account or
	// a channel could point at one. A kind that costs money is suggested
	// only as far as its budget has room, see internal/discover.
	Suggest int
	// Post reads a link to one post of a source of this kind, for a kind
	// whose posts are where news can start though its site mostly
	// retells it, X: the post's ID, the same however the link is
	// written, the link written one way, and whether it names the
	// source. Find takes such a post for where a story started,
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
	// something stands out in it. Its yield never moves it on, see
	// store.Data.Age.
	Quiet bool
	// Picked says Tim picked every item of this kind himself, a post he
	// bookmarked, so neither the cut-off nor the day's share of the
	// month holds one back. Its reader keeps a limit of its own.
	Picked bool
	// Picks is the sources the items Tim picked are from, by their
	// links, and how many of each he picked, as the cursor of a source
	// of this kind keeps them: the authors of the posts he bookmarked.
	// One he picked as many of as its kind's Suggest is suggested, see
	// internal/discover. Nil for every other kind.
	Picks func(s store.Source) map[string]int
	// Unset is why a source of this kind is not read before Tim sets it
	// up, so nobody expects an item of it, see Kinds.UnreadPicks. Empty
	// for a kind that needs no more than its key.
	Unset sources.NotAsked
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
	// Fewest is the fewest items one read of a source of this kind may
	// keep, what its API sells at the least, so the cut-off never stops
	// a read short of what was paid for anyway: X's smallest page, and a
	// search's results. 0 for a kind that pays for none, see cutoff.
	Fewest int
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
	// Page reads the page of a regulator's item that does not name crypto,
	// see follower.lede, page.Reader on sources.PublicClient in the app.
	// With none, such an item keeps what its feed said.
	Page sources.Follower
	// Look reads any link whole, Looker.Look in the app: what was cut before 2
	// January 2027 is read again with it, see reread. With none it stays cut.
	Look func(ctx context.Context, link string) (store.Linked, error)
	// Parallel is how many sources are read at once, Parallel() when 0,
	// and PerHost how many of them from one site, PerHost of it when 0.
	Parallel, PerHost int
	// Wait waits d before a source that failed is asked again, or until
	// ctx is done, and then says ctx's error. The app hands in Sleep. Nil
	// asks again at once.
	Wait func(ctx context.Context, d time.Duration) error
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
	// New is the items the source read in this step brought that the
	// brief did not have, as they will be written into it, so the
	// embedding model is asked about them while the other sources are
	// read, see stories.Ahead.
	New []store.Item `json:"-"`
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
	// Tries is how many times the collection asked the source, more
	// than 1 when it failed in a way that may pass, see Waits.
	Tries int
	// By is a way other than the usual one the source was read in, see
	// sources.Result.By.
	By string
}

// Result is what a collection did.
type Result struct {
	Brief   string `json:"brief"`
	Sources int    `json:"sources"`
	Found   int    `json:"found"`
	// Failed is how many sources failed, each said in its health.
	Failed int `json:"failed"`
	// Carried is how many posts Tim bookmarked came from the briefs before,
	// see carry.
	Carried int `json:"carried"`
	// Followed is what became of the links of the new items, see
	// follow.go.
	Followed Following `json:"followed"`
	// Reread is what became of the pages read again since they were cut, see
	// reread.go.
	Reread Rereading `json:"reread"`
	// Stopped says the collection was stopped before it read every
	// source. What it read is kept.
	Stopped bool `json:"stopped"`
	// Forgot is how many items of briefs older than Kept had their
	// words taken out, see store.Forget, and ForgetFailed why that
	// stopped, for the app's log. The collection stands either way.
	Forgot       int    `json:"forgot"`
	ForgetFailed string `json:"forget_failed,omitempty"`
	// Faults are the faults of the app's own that failed a source or a link
	// alone, for the app's log: Sources says only that there was one.
	Faults []Faulted `json:"-"`
}

// Faulted is a fault met while Source was read, 0 for one met while links
// were followed.
type Faulted struct {
	Source int64
	Fault  sources.Fault
}

// The reasons a source was not read, which are not its failure: the
// collection could not ask it. They show in its health until it is read.
const (
	NoKey         = "No key in Settings"
	BudgetSpent   = "This month's budget is spent"
	PaceSpent     = "Today's share of this month's budget is spent"
	errPanicPlain = "the reader stopped on a fault of its own"
)

// Collect reads every due source, one that failed in a way that may pass
// up to len(Waits) more times, see again, and tells told how far it came
// before the first and after each source is kept, from the goroutine
// that read it, one at a time.
func (c *Collector) Collect(ctx context.Context, told func(Progress)) (Result, error) {
	c.one.Lock()
	defer c.one.Unlock()
	now := c.Store.Now()
	var brief store.Brief
	var opened bool
	// Collect pressed while Publish sends waits for the answer, which says
	// whether the brief goes on or the next one starts.
	err := store.AfterSend(ctx, func() (err error) {
		brief, opened, err = c.Store.BriefToCollect(now)
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return Result{Stopped: true}, nil
		}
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
	_, before := trace.Start(ctx, "read the briefs before")
	defer before.End(errBefore)
	// What the dashboards are read by: how far the moves Tim took in went,
	// and how the findings of each kind of place fared, in the briefs a
	// source's probation counts.
	sent, err := c.Store.Sent()
	if err != nil {
		return Result{}, err
	}
	bars, err := c.Store.Bars(store.Proven(sent))
	if err != nil {
		return Result{}, err
	}
	ran, err := c.Store.PlaceCounts(store.Proven(sent))
	if err != nil {
		return Result{}, err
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
	seen, err := c.Store.ItemIDs(now.Add(-Kept))
	if err != nil {
		return Result{}, err
	}
	before.End(nil)
	var due []store.Source
	var usual map[store.SourceKind]history
	c.Store.Read(func(d *store.Data) {
		usual = usuals(d.Sources)
		for _, s := range d.Sources {
			if c.Kinds[s.Kind].Reader != nil && s.Due() {
				due = append(due, *s)
			}
		}
	})
	// The slowest first, so the collection does not end waiting for one
	// slow source started last, as it waited 16 s for Ethproofs, added
	// last, issue 190. A source never read keeps its place.
	slices.SortStableFunc(due, func(a, b store.Source) int { return cmp.Compare(slowest(b), slowest(a)) })
	w := &writer{c: c, brief: brief.ID, at: now, seen: seen, linked: linked(brief), told: told, total: len(due)}
	fl := newFollower(c, brief)
	w.read = fl.takeRead
	w.result.Brief, w.result.Sources, w.result.Carried = brief.ID, len(due), carried
	budgets := c.Budgets
	if budgets == nil {
		budgets = &Budgets{Store: c.Store}
	}

	parallel, perHost := c.Parallel, c.PerHost
	if parallel <= 0 {
		parallel = Parallel()
	}
	if perHost <= 0 {
		perHost = PerHost(parallel)
	}
	// Every due source is read once. One that failed in a way that may
	// pass is asked again once the others are read, after a wait that
	// grows each time, see Waits and MostRetried.
	p := &pass{from: brief.Window.From, budgets: budgets, briefs: len(sent), ran: ran, bars: bars, w: w, fl: fl, left: MostRetried, usual: usual}
	round := due
	// The links the collection before left over are read beside the
	// sources, in the time the slowest of them usually has to take.
	var late sync.WaitGroup
	var longest time.Duration
	for _, s := range due {
		longest = max(longest, usualTook(s))
	}
	late.Go(func() {
		// A fault here leaves the links where they wait, for the next
		// collection, and costs this one nothing it read.
		defer func() {
			if raised := recover(); raised != nil {
				fl.faulted(raised)
			}
		}()
		fl.followLate(ctx, brief.Items, sources.NewRoom(longest, c.Store.Now), perHost)
	})
	// So is some of what was cut before, which ends with the sources.
	rest, sourcesRead := context.WithCancelCause(ctx)
	defer sourcesRead(nil)
	late.Go(func() {
		defer func() {
			if raised := recover(); raised != nil {
				w.result.Reread.faults = append(w.result.Reread.faults, Faulted{Fault: sources.Caught(raised)})
			}
		}()
		w.result.Reread = c.reread(rest, sources.NewRoom(longest, c.Store.Now), perHost)
	})
	for try := 0; len(round) > 0 && ctx.Err() == nil; try++ {
		if try > 0 && c.Wait != nil {
			_, waiting := trace.Start(ctx, "wait to ask again", trace.Int("sources", len(round)))
			err := c.Wait(ctx, Waits[try-1])
			waiting.End(err)
			if err != nil {
				break
			}
		}
		round = c.readAll(ctx, p, round, try, parallel, perHost)
		w.save(ctx)
	}
	sourcesRead(errSourcesRead)
	late.Wait()
	w.keepLate(fl.late)
	w.save(ctx)
	w.result.Stopped = ctx.Err() != nil && w.done < len(due)
	// Items are kept Kept, then only what a brief ran keeps its words,
	// as part of a collection, so nothing runs on a timer. Once what was
	// read is written: a brief that cannot be written now keeps its
	// words until the next collection, and the day's items are not lost
	// for it.
	_, forgetting := trace.Start(ctx, "forget old items")
	w.result.Forgot, err = c.Store.Forget(now.Add(-Kept))
	forgetting.End(err)
	if err != nil {
		w.result.ForgetFailed = err.Error()
	}
	w.result.Followed = fl.following()
	w.result.Faults = slices.Concat(w.result.Faults, fl.faults, w.result.Reread.faults)
	if w.err == nil {
		end := &store.CollectionEnd{At: c.Store.Now(), Sources: w.result.Sources, Found: w.result.Found,
			Failed: w.result.Failed, Stopped: w.result.Stopped, Queue: true}
		w.err = c.Store.Update(func(d *store.Data) error {
			d.Collected = end
			// What a source publishes while no collection asks it, paused
			// or removed, is not wanted later either.
			for _, s := range d.Sources {
				if !s.Due() {
					s.ReadTo = time.Time{}
				}
			}
			return nil
		})
	}
	return w.result, w.err
}

// fresh is the first day whose news is still news at now in what a source of
// the kind gives. A dashboard's days run behind, see store.DatedBehind.
func (k Kind) fresh(now time.Time) time.Time {
	if k.Walks {
		return store.NumbersFrom(now)
	}
	return store.FreshFrom(now)
}

// askedFrom is the moment a read of src asks from: the start of
// the brief's window, window, or the source's own last whole read where
// that is earlier. One that failed, was not reached, or was read only
// in part in the last Collect of the brief before is asked for what it published since it
// was last read, issue 492, as far back as news stays news, see
// fresh. One added an hour ago brings the window's news too:
// the brief covers its window.
func askedFrom(src store.Source, window, fresh time.Time) time.Time {
	from := src.ReadTo
	if from.IsZero() {
		return window
	}
	if from.Before(fresh) {
		from = fresh
	}
	if from.After(window) {
		return window
	}
	return from
}

// Waits are how long a collection waits before it asks the sources that
// failed in a way that may pass, see sources.Passing, again: a source is
// asked at most once more than there are waits. A site that is busy for
// a moment, or a connection that broke, mostly answers a few seconds
// later, and the sources that did answer are read in the meantime, so a
// collection where nothing failed waits for none of them.
var Waits = []time.Duration{3 * time.Second, 10 * time.Second}

// MostRetried is how many sources one collection asks again. More
// failing at once is the Mac's connection, not the sources, and asking
// all of them again would hold the collection for nothing.
const MostRetried = 10

// pass is what every read of one collection shares.
type pass struct {
	// from is the start of the brief's window, see askedFrom.
	from    time.Time
	budgets *Budgets
	briefs  int
	ran     map[int64]map[string]store.PlaceCount
	bars    store.Bars
	// usual is what each kind of source gives, see cutoff.
	usual map[store.SourceKind]history
	w     *writer
	fl    *follower
	// mu holds left, how many more sources may be asked again, and
	// retried, the ones that were.
	mu      sync.Mutex
	left    int
	retried map[int64]bool
}

// readAll reads round, parallel sources at a time, and keeps what each
// gave for the round's flush, try being how many times each was asked
// before. It gives the sources to ask again: those that failed in a way
// that may pass, while waits are left and MostRetried allows, see again.
func (c *Collector) readAll(ctx context.Context, p *pass, round []store.Source, try, parallel, perHost int) []store.Source {
	var later []store.Source
	l := newLine(round, perHost, addressOf)
	rooms, start := rooms(round), c.Store.Now()
	// The waits for a source that hangs end with the round.
	ctx, over := context.WithCancel(ctx)
	defer over()
	hang := newPatience(c, round, try)
	var wg sources.Group
	turn := func(src store.Source) {
		at, one := trace.Start(ctx, "read a source", trace.Int("source", src.ID), trace.Word("kind", string(src.Kind)), trace.Int("try", try+1))
		// The next source on its host waits for this, so a fault says it too.
		free := sync.OnceFunc(func() { l.done(src) })
		defer hang.done(ctx)
		// What is made of what a reader gave is read from outside too, so a
		// fault in it fails the source, as one in the reader does. What the
		// read cost and took stays.
		var r read
		defer func() {
			if raised := recover(); raised != nil {
				fault := sources.Caught(raised)
				free()
				r = read{err: errors.New(errPanicPlain), fault: &fault, at: c.Store.Now(), took: r.took, filled: r.filled, cost: r.cost, once: r.once}
				one.End(r.err)
				p.w.write(ctx, src, r, try+1)
			}
		}()
		// A kind that keeps its few strongest items, Most, has its
		// cut-off in them, and the newest are not its strongest.
		kind := c.Kinds[src.Kind]
		most, from := 0, askedFrom(src, p.from, kind.fresh(c.Store.Now()))
		if kind.Most == 0 && !kind.Picked {
			most = cutoff(src, p.usual[src.Kind], from, c.Store.Now(), kind.Fewest, p.w.total)
		}
		// The room counts from the round's start, so a source read
		// late in it has what is left.
		room := sources.NewRoom(max(0, rooms[src.ID]-c.Store.Now().Sub(start)), c.Store.Now)
		reading, stop := hang.begin(at, src, c.Kinds[src.Kind])
		r = c.read(reading, src, from, p.budgets, p.briefs, p.ran[src.ID], p.bars, p.w.isSeen, limits{most, callsCutoff(src, p.w.total), room})
		stop()
		free()
		one.Know(trace.Int("found", len(r.res.Items)))
		if r.skipped != "" {
			one.Know(trace.Yes("skipped", true))
		}
		// How much of it went into work that could wait, see
		// sources.Room.
		if r.filled > 0 {
			one.Know(trace.Int("filled_ms", r.filled.Milliseconds()))
		}
		// What goes past the cut-off is left out before its links
		// are followed, so a burst of spam costs nothing more.
		r.cut, r.kept = trim(&r.res, most, cutBelow(src, from), p.w.isSeen)
		if c.again(ctx, p, src, r, try) {
			p.mu.Lock()
			later = append(later, src)
			p.mu.Unlock()
			one.End(r.err)
			return
		}
		// A wire's items retell, and link many pages, so what
		// their links lead to is never read here, and leaves the
		// links a collection reads to the sources that tell
		// first. Find follows them, see store.Wire.
		if r.err == nil && r.skipped == "" && src.State != store.Wire {
			p.fl.follow(at, r.res.Items, p.w.isSeen)
		}
		one.End(r.err)
		p.w.write(ctx, src, r, try+1)
	}
	for range min(parallel, len(round)) {
		wg.Go(func() {
			for {
				src, ok := l.take(ctx)
				if !ok {
					return
				}
				turn(src)
			}
		})
	}
	wg.Wait()
	// In the order the collection read them, so the next round reads
	// them in it too.
	order := map[int64]int{}
	for i, s := range round {
		order[s.ID] = i
	}
	slices.SortFunc(later, func(a, b store.Source) int { return order[a.ID] - order[b.ID] })
	return later
}

// slowest is the longest the source took to read in the collections its
// health keeps, the time it is read in again most likely.
func slowest(s store.Source) time.Duration {
	var most time.Duration
	for _, c := range s.Health {
		most = max(most, c.Took)
	}
	return most
}

// leastTimes is how many reads of a source its health has to keep to say
// how long the source takes.
const leastTimes = 3

// usualTook is how long the source usually has to take, the lower median
// of the times its health keeps, less what it filled its room with, see
// sources.Room. A failed read says how long nobody answered, not how long
// there was to read, so it is no time. A source with fewer than leastTimes
// kept says nothing yet: its first read may be a long one, a history read
// the first time, and would widen every other source's room to its length.
func usualTook(s store.Source) time.Duration {
	var all []time.Duration
	for _, c := range s.Health {
		if c.Skipped == "" && c.Error == "" {
			all = append(all, max(0, c.Took-c.Filled))
		}
	}
	if len(all) < leastTimes {
		return 0
	}
	slices.Sort(all)
	return all[(len(all)-1)/2]
}

// rooms is, for each source of round, how long its room lasts, see
// sources.Request.Room, so the round waits no longer for it: how long
// the slowest source on another host usually has to take, less what the
// other sources on its own host do, since a host's calls are paced
// together.
func rooms(round []store.Source) map[int64]time.Duration {
	took := make([]time.Duration, len(round))
	hosts := make([]string, len(round))
	busy, slowest := map[string]time.Duration{}, map[string]time.Duration{}
	for i, s := range round {
		took[i] = usualTook(s)
		hosts[i] = hostOf(s.Address)
		busy[hosts[i]] += took[i]
		slowest[hosts[i]] = max(slowest[hosts[i]], took[i])
	}
	out := make(map[int64]time.Duration, len(round))
	for i, s := range round {
		var most time.Duration
		for h, t := range slowest {
			if h != hosts[i] {
				most = max(most, t)
			}
		}
		out[s.ID] = max(0, most-(busy[hosts[i]]-took[i]))
	}
	return out
}

// line is the work still to do, the sources of a round or the pages read again,
// in order, and how many are being read from each host, so a host is asked by at most perHost
// at once and the readers go on to other hosts meanwhile.
type line[T any] struct {
	mu      sync.Mutex
	free    *sync.Cond
	left    []T
	busy    map[string]int
	perHost int
	// address is where a piece is read.
	address func(T) string
}

func addressOf(s store.Source) string { return s.Address }

func newLine[T any](round []T, perHost int, address func(T) string) *line[T] {
	l := &line[T]{left: slices.Clone(round), busy: map[string]int{}, perHost: perHost, address: address}
	l.free = sync.NewCond(&l.mu)
	return l
}

// take gives the next piece to read, the first whose host is asked by
// fewer than perHost, and waits while every one left is on a host that
// many read. It gives none once the round is read or ctx is done.
func (l *line[T]) take(ctx context.Context) (none T, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		if ctx.Err() != nil || len(l.left) == 0 {
			return none, false
		}
		if s, ok := l.next(); ok {
			return s, true
		}
		// A piece being read ends, with ctx done too, and says so.
		l.free.Wait()
	}
}

// next takes the first piece left whose host has room, l.mu held.
func (l *line[T]) next() (none T, ok bool) {
	for i, s := range l.left {
		if h := hostOf(l.address(s)); l.busy[h] < l.perHost {
			l.left = slices.Delete(l.left, i, i+1)
			l.busy[h]++
			return s, true
		}
	}
	return none, false
}

// done says s is read, so its host has room again.
func (l *line[T]) done(s T) {
	l.mu.Lock()
	l.busy[hostOf(l.address(s))]--
	l.mu.Unlock()
	l.free.Broadcast()
}

// hostOf is the site a source's address names, by its one domain, see
// sources.Site, so twitter.com is x.com. It is the address itself when
// it names none.
func hostOf(address string) string {
	if u, err := url.Parse(address); err == nil && u.Hostname() != "" {
		return sources.Site(u.Hostname())
	}
	return address
}

// again says src, which r read on its try+1th ask, is to be asked again
// later in the collection: it failed in a way that may pass, a wait is
// left, and MostRetried allows one more source asked again. Never a
// source of a paid kind, whose read may have spent, nor one that walks,
// whose failed places are kept for the next walk to go elsewhere, nor one
// that is dead, since a moment is not what it lacks.
func (c *Collector) again(ctx context.Context, p *pass, src store.Source, r read, try int) bool {
	kind := c.Kinds[src.Kind]
	if ctx.Err() != nil || r.err == nil || try >= len(Waits) || kind.Paid != "" || kind.Walks || dead(src) || !sources.Passing(r.err) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.retried[src.ID] {
		return true
	}
	if p.left == 0 {
		return false
	}
	p.left--
	if p.retried == nil {
		p.retried = map[int64]bool{}
	}
	p.retried[src.ID] = true
	return true
}

// Sleep waits d on the system's clock, or until ctx is done, and says
// ctx's error, the Collector's Wait in the app.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// read is what one source gave, or why it gave nothing.
type read struct {
	res     sources.Result
	err     error
	skipped string
	// fault is the fault of the app's own that err says there was, nil for
	// none.
	fault *sources.Fault
	// took is how long the read took, and filled how much of it went
	// into work that could wait, see sources.Room.
	took, filled time.Duration
	cost         int64
	once         int64
	at           time.Time
	// cut is how many new items it gave past its cut-off, left out, and
	// kept the time of the oldest item kept when it left any out.
	cut  int
	kept time.Time
}

// limits is what one read is held to, see sources.Request: the most new
// items, the most calls of a walk, and the room for work that can wait.
type limits struct {
	most, calls int
	room        *sources.Room
}

// read asks one source, behind a recover, so a reader's fault fails its
// source and not the collection.
func (c *Collector) read(ctx context.Context, src store.Source, from time.Time, budgets *Budgets, briefs int, ran map[string]store.PlaceCount, bars store.Bars, seen func(string) bool, held limits) (r read) {
	kind := c.Kinds[src.Kind]
	start := c.Store.Now()
	defer func() {
		if raised := recover(); raised != nil {
			fault := sources.Caught(raised)
			r = read{err: errors.New(errPanicPlain), fault: &fault}
		}
		r.at = c.Store.Now()
		r.took, r.filled = r.at.Sub(start), held.room.Filled()
		// Whatever a read given up on brought may be part of what there
		// is, and the next Collect reads it whole.
		if errors.Is(context.Cause(ctx), errHung) {
			said := errHung
			if how := sources.Slow(r.err); how != "" {
				said = fmt.Errorf("%w: %s", errHung, how)
			}
			r.res, r.err, r.skipped = sources.Result{By: r.res.By}, said, ""
		}
	}()
	req := sources.Request{Source: src, Since: from, Fresh: kind.fresh(start), Most: held.most, Room: held.room}
	if kind.Walks {
		m, err := c.Store.Map(src.ID)
		if err != nil {
			return read{err: err}
		}
		req.Map, req.Briefs, req.Ran, req.Bars, req.Seen, req.Calls = &m, briefs, ran, bars, seen, held.calls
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
		spent = &spending{budget: budgets.of(kind.Paid), paced: !kind.Picked}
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
		if spent != nil && spent.paceSpent() {
			r.skipped = PaceSpent
		}
		return r
	}
	var not sources.NotAsked
	if errors.As(err, &not) {
		r.skipped = string(not)
		return r
	}
	r.err = err
	return r
}

// writer keeps what each source gave, one source at a time, and writes
// it into the brief once a round is read, see flush.
type writer struct {
	c     *Collector
	brief string
	told  func(Progress)
	total int
	mu    sync.Mutex
	seen  map[string]bool
	// linked is where each finding of the open brief links to, by ID.
	linked map[string]string
	// at is when the collection started, what the brief's window ends
	// at, so a Collect that runs over midnight leaves the brief on the
	// day it was pressed, see store.Brief.Over.
	at     time.Time
	done   int
	result Result
	err    error
	// picks is the posts Tim bookmarked that an earlier read gave
	// already, see pick.
	picks []store.Item
	// pending is the new items of the sources read since the last
	// flush, moves the findings whose page moved, by ID, maps the maps
	// of the sites walked and reached how far each source was read, both
	// by the source's ID, all written by flush.
	// late is what the links left over before lead to, by their item.
	pending []store.Item
	moves   map[string]movedTo
	late    map[string]lateLinks
	maps    map[int64]store.Map
	// shares is Ethereum's shares a dashboard gave, see store.Share.
	shares  []store.Share
	reached map[int64]reach
	// texts is what the items and the pages read since say, whole, and read
	// gives the pages, see follower.takeRead.
	texts []store.Text
	read  func() []store.Linked
}

// reach is how far a read of a source came: the cursor the next one
// carries on from, and whether it was read whole, so its ReadTo moves.
type reach struct {
	cursor string
	whole  bool
}

// movedTo is the page a source now gives for one of its findings.
type movedTo struct {
	source int64
	url    string
}

// flush writes what the sources read since the last flush gave into
// the brief, in one write, then the maps of the sites walked, then the
// cursors, issue 230: the brief, 2.4 MB on 18 December 2026, was read
// and written whole for every source with something new, work that grew
// with the square of the brief, and a key on Today waited behind each
// write. The collection flushes after each round, before it waits to
// ask the sources that failed again, and at its end, a stop too. A map
// or a cursor is kept only once the items before it are in the brief,
// so a place walked is not taken for visited, and a source does not
// carry on past items that were not kept. A brief that cannot be
// written keeps everything for the next flush, and the next collection
// reads it all again from the same cursors when none could. The whole texts
// go before the brief for the same reason: an item in the brief is not
// read again, so its text would be lost.
func (w *writer) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, l := range w.read() {
		w.texts = append(w.texts, store.TextOfPage(l, w.at))
	}
	if err := w.c.Store.AddTexts(w.brief, w.texts); err != nil {
		w.failed(err)
		return
	}
	w.texts = nil
	if len(w.pending) > 0 || len(w.moves) > 0 || len(w.late) > 0 || len(w.picks) > 0 || len(w.shares) > 0 {
		ran, err := w.ran()
		if err != nil {
			w.failed(err)
			return
		}
		read := func(b *store.Brief) error {
			for i, it := range b.Items {
				// A link Tim fixed by hand stays as he gave it, one
				// fixed while this collection ran too, see linked.
				if to, ok := w.moves[it.ID]; ok && it.Source == to.source && !it.Fixed {
					b.Items[i].URL = to.url
					w.linked[it.ID] = to.url
				}
				if l, ok := w.late[it.ID]; ok {
					b.Items[i].Linked, b.Items[i].Later = withLinks(it.Linked, l.got), l.left
				}
			}
			b.Items = append(b.Items, w.pending...)
			for _, it := range w.picks {
				pick(b, it, ran)
			}
			b.TakeShares(w.shares)
			if w.at.After(b.Window.To) {
				b.Window.To = w.at
			}
			return nil
		}
		// A brief Publish is sending is waited for, on a stop too, since what
		// was read was paid for: when the send fails the brief is open and
		// takes it, see store.AfterSend.
		err = store.AfterSend(context.Background(), func() error { return w.c.Store.UpdateOpen(w.brief, read) })
		if errors.Is(err, store.ErrOut) {
			// The brief went out while the sources were read, Publish
			// pressed during a Collect, and nothing groups a brief that
			// went out. What was read is not kept, cursors and maps
			// neither, so the next collection reads it again into the
			// next brief.
			w.pending, w.moves, w.late, w.picks, w.shares, w.maps, w.reached = nil, nil, nil, nil, nil, nil, nil
			return
		}
		if err != nil {
			w.failed(err)
			return
		}
		w.pending, w.moves, w.late, w.picks, w.shares = nil, nil, nil, nil, nil
	}
	// A walk's map keeps the places it visited, the ones that failed
	// too, so the next walk goes elsewhere and Sources says why. One that
	// cannot be written keeps its source where it was.
	for id, m := range w.maps {
		if err := w.c.Store.WriteMap(id, m); err != nil {
			w.failed(err)
			delete(w.reached, id)
		}
	}
	w.maps = nil
	if len(w.reached) == 0 {
		return
	}
	reached := w.reached
	w.reached = nil
	err := w.c.Store.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			to, ok := reached[s.ID]
			if !ok {
				continue
			}
			s.Cursor = to.cursor
			if to.whole {
				s.ReadTo = w.at
			}
		}
		return nil
	})
	if err != nil {
		w.failed(err)
	}
}

// save is flush, timed.
func (w *writer) save(ctx context.Context) {
	_, saving := trace.Start(ctx, "save what was read")
	w.flush()
	saving.End(nil)
}

// ran is the items of the stories that were in the briefs before the
// open one, read only while Tim bookmarked a post the app has.
func (w *writer) ran() (map[string]bool, error) {
	if len(w.picks) == 0 {
		return nil, nil
	}
	return w.c.Store.RanItems(w.brief, w.at.Add(-Kept))
}

// pick marks it, a post Tim bookmarked or one such a post answers, in b,
// where another source gave it before. One an earlier brief has comes into
// b, but for one whose story was in that brief, ran, which is no news twice.
// A post answered comes all the same, since the reply says little without it.
func pick(b *store.Brief, it store.Item, ran map[string]bool) {
	if at := slices.IndexFunc(b.Items, func(in store.Item) bool { return in.ID == it.ID }); at >= 0 {
		in := &b.Items[at]
		in.Bookmarked, in.Answered = in.Bookmarked || it.Bookmarked, in.Answered || it.Answered
		in.Continues = cmp.Or(in.Continues, it.Continues)
		return
	}
	if !ran[it.ID] || it.Answered {
		b.Items = append(b.Items, it)
	}
}

// keepLate keeps what the links left over before lead to for the next
// flush.
func (w *writer) keepLate(late map[string]lateLinks) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.late = late
}

// write keeps what src gave on its tries-th ask: its health in
// ethertimes.json at once, so Sources says how it went, and its new
// items and its cursor for flush. A read the
// collection's stop cut short with an error is not the source's
// failure and is not kept at all, so the next collection asks it again
// from the same cursor. A reader that gives what it read before the
// stop, with no error, as X gives the pages it paid for and its cursor
// the posts it did not reach, is kept like any read.
func (w *writer) write(ctx context.Context, src store.Source, r read, tries int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if r.fault != nil {
		w.result.Faults = append(w.result.Faults, Faulted{Source: src.ID, Fault: *r.fault})
	}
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
				if it.Bookmarked || it.Answered {
					it.Source = src.ID
					w.picks = append(w.picks, w.keepText(it))
				}
			}
		}
	}
	if r.res.Map != nil && w.c.Kinds[src.Kind].Walks {
		if w.maps == nil {
			w.maps = map[int64]store.Map{}
		}
		w.maps[src.ID] = *r.res.Map
	}
	w.shares = append(w.shares, r.res.Shares...)
	// What src gave waits for the end of the reading, see flush, and
	// counts as seen at once, so no later source gives it again.
	for i := range fresh {
		fresh[i] = w.keepText(fresh[i])
	}
	w.pending = append(w.pending, fresh...)
	for id, url := range moved {
		if w.moves == nil {
			w.moves = map[string]movedTo{}
		}
		w.moves[id] = movedTo{source: src.ID, url: url}
	}
	for _, it := range fresh {
		w.seen[it.ID] = true
	}
	health := store.Collection{At: r.at, Found: len(fresh), Took: r.took, Filled: r.filled, Cost: r.cost, Once: r.once, Skipped: r.skipped}
	if r.err == nil && r.skipped == "" {
		health.Cut, health.More, health.Kept = r.cut, r.res.More, r.kept
	}
	health.Calls = r.res.Calls
	health.Visited, health.Missed, health.Misses = w.c.Kinds[src.Kind].missed(src, r.res)
	if r.err != nil {
		health.Error, health.Hung = r.err.Error(), errors.Is(r.err, errHung)
	}
	// The cursor is kept only once what came before it is in the brief,
	// see flush, so a Mac that stops in between reads it again rather
	// than lose it.
	if (r.err == nil && r.skipped == "") || r.res.Cursor != "" {
		if w.reached == nil {
			w.reached = map[int64]reach{}
		}
		w.reached[src.ID] = reach{cursor: r.res.Cursor, whole: r.err == nil && r.skipped == "" && !r.res.Left}
	}
	err := w.c.Store.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			if s.ID != src.ID {
				continue
			}
			s.Collected(health)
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
		w.told(Progress{Done: w.done, Total: w.total, Found: w.result.Found, New: fresh,
			Last: Outcome{Source: src.ID, Kind: src.Kind, Address: src.Address, Collection: health,
				Given: len(r.res.Items), Seen: seen, Walk: r.res.Walk, Tries: tries, By: r.res.By}})
	}
}

// keepText keeps what it says, whole, for the next flush, and gives it as its
// brief has it.
func (w *writer) keepText(it store.Item) store.Item {
	w.texts = append(w.texts, store.TextsOf(it, w.at)...)
	it.Uncut, it.Raw = "", ""
	it.Linked = slices.Clone(it.Linked)
	for i := range it.Linked {
		it.Linked[i].Uncut = ""
	}
	return it
}

// missedMost is how many places that failed a source's health names, with
// why. The rest are counted, and Places on Sources names every one.
const missedMost = 3

// missed is how many places the walk in res visited, how many of them
// could not be read, and the first missedMost of those by the name
// Sources gives them, with why. A place the site says is not there any
// more counts as neither.
func (k Kind) missed(src store.Source, res sources.Result) (visited, missed int, why string) {
	var said []string
	for _, v := range res.Walk {
		if v.Gone {
			continue
		}
		visited++
		if v.Failed == "" {
			continue
		}
		if missed++; missed > missedMost {
			continue
		}
		name := v.Name
		if k.PlaceName != nil && res.Map != nil {
			if i := slices.IndexFunc(res.Map.Places, func(p store.Place) bool { return p.Key() == v.Place }); i >= 0 {
				name = k.PlaceName(src.Address, res.Map.Places[i])
			}
		}
		said = append(said, name+": "+strings.TrimRight(v.Failed, "."))
	}
	if missed > missedMost {
		said = append(said, fmt.Sprintf("And %d more", missed-missedMost))
	}
	return visited, missed, strings.Join(said, ". ")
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
