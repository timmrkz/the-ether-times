// Package discover finds new sources when the user presses Find sources,
// and a quarter as many after each collection, see Finder.AfterCollect,
// adds the homes of the biggest makers on Ethereum it reads nothing of
// after each collection, see Field in field.go and
// docs/decisions/2026-12-21-the-field-mapped.md, and moves the sources
// on by their yield after each collection, see the
// spec's Finding new sources, docs/decisions/2026-12-11-finding-new-sources.md,
// docs/decisions/2026-12-12-finding-sources-on-demand.md and
// docs/decisions/2026-12-12-an-engine-for-primary-sources.md.
//
// What the user accepted points at what to read next, in three ways,
// each named on the source it finds, store.Source.By: where the stories
// the user kept started, first by the page most of their posts are or
// link to, see cited.go, then for the stories left the earliest page
// Exa knows about each, see origins.go, and the links in
// those stories and the posts in them of sources nobody follows yet.
// How many of the stories started at a source the app read is kept
// with how the run ended. The links of the user's note on such a
// story, a story of their own too, are pointed at on their word alone,
// ByNote, found in your notes, and the note itself is never said, see
// noted in cited.go. Each is read
// through the table of kinds,
// collect.Kinds, so this package names no kind of source: a kind's
// Recognise or Candidate says what a link is, and its Probe asks a site
// the kinds cannot tell from the link alone. What is pointed at enough,
// by the kind's Suggest, is read once, and written as a suggested source
// with why and its newest item only when it gave one, for the user to
// add on Sources or remove for good. A post on X is where news can
// start, so an account on X the kept stories link to, or posted, or
// started at, or the user bookmarked two posts of, is suggested, unread,
// since it costs money to read, and only as far as X's budget has room,
// see room in paid.go and
// docs/decisions/2026-12-16-posts-on-x-where-news-starts.md. What it
// gives once added is judged by its life, store.Data.Age.
//
// With the local model, Finder.Model, a story's search asks Exa with the
// opening of the page that would have told it first, the pages Exa
// gives are read earliest first until one is where the story started,
// and a site is read before it is suggested, see judged.go and
// docs/decisions/2026-12-13-the-model-in-find-sources.md. Who the model
// says made each story is kept with its search, and a maker of two
// stories or more has its own site searched for, see homes.go and
// docs/decisions/2026-12-14-the-homes-of-those-who-make-the-news.md.
//
// A run looks at the stories of the last month's briefs, those a brief
// ran and those still in the brief or Queued of one that did not go
// out, by Today's groups, review.Group. How many of the stories the user
// chose started at a source the app read itself is FindEnd.Yours. The room
// left goes to the makers of such news as those stories, one search
// written from each, asked of the kinds that can tell,
// collect.Kinds.Origins, Exa today, with the app's one collect.Budgets.
// One that brought them stories first hand is asked again and one that
// brought none is dropped once its finds had their trial, see wider.go
// and docs/decisions/2026-12-23-searches-that-learn-from-the-brief.md.
// The other repositories of a team the app reads are not asked: they
// were test suites and libraries, not news, as the user chose on 16 December 2026.
//
// A source that writes in another language than English is neither
// suggested nor added, see english.go.
//
// The sites among them are asked through sources.PublicClient once a
// month, Data.Looked. How the run ended is Data.Found.
//
// Every search it asks Exa is kept with what it gave, store.Search, a
// story's without the story's words, which its brief keeps. A search
// paused on Searches is left out. The user's own searches are asked
// first, then the ones the app comes with, BuiltIn, then the stories.
// The questions research could not answer are asked by research itself,
// one a story and one for its note, see Finder.Seek.
//
// The Searches page, every search in the order the next press takes
// them, the batch after a collection the first AfterSearches of them,
// with what each found and the sites left out, is Finder.Searches,
// worked out by the plan a run uses.
//
// After each collection every source is moved on by its yield,
// store.Data.Age.
//
// The user's acts on a source are the bindings', through
// store.Data.Live, and the rules of which act each state takes are the
// store's.
package discover

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Accepted is how far back the stories of briefs that went out point at
// new sources.
const Accepted = 30 * 24 * time.Hour

// WireItems is how many wire items have to link to a source that
// nothing else points at, so one wire's aside is not a trail.
const WireItems = 2

// MaxProbes is how many sites one run asks at most, the most pointed at
// first, so a run takes seconds, and MaxNew how many
// sources one run suggests at most, so Sources never fills at once.
const (
	MaxProbes = 8
	MaxNew    = 10
)

// probeTime bounds how long one site is asked.
const probeTime = 10 * time.Second

// Finder finds new sources in a store.
type Finder struct {
	Store *store.Store
	Kinds collect.Kinds
	// Client asks the sites, and reaches only the internet, since the
	// links come from other people's posts, sources.PublicClient.
	Client *http.Client
	// Reading is the table of kinds whose readers read a source found
	// once before it is suggested, collect.Readers(Client) when nil: an
	// address found in other people's posts is read before the user
	// adds it, so only through Client, never through the app's own.
	Reading collect.Kinds
	// Keys and Budgets are the app's, for the searches of where a story
	// started, see Kinds.Origins. Without them a run asks no search.
	Keys    collect.Keys
	Budgets *collect.Budgets
	// BuiltIn is the searches the app comes with, BuiltIn in the app,
	// none when nil, so a test asks only what it sets up.
	BuiltIn []store.Search
	// Model gives the local language model as a run starts, the one the
	// Editor asks, nil when there is none. With it a story is searched
	// with the opening of the page that would have told it first, every
	// page Exa gives is judged, and a site is judged before it is
	// suggested. Without it a run asks as it did before, with the
	// story's headline, and takes the earliest page. See
	// docs/decisions/2026-12-13-the-model-in-find-sources.md.
	Model func() stories.Model
	// Behind is the line the app's own work waits in for the model: the
	// batch after a collection takes it before each question and hands
	// it on after the answer, so the research of the stories taken in
	// waits at most one question for it. Nil asks at once.
	Behind func(ctx context.Context) (func(), error)
	// FieldList is where the field is read, FieldList when "", so a
	// test serves its own, see Field.
	FieldList string
	// fieldMu holds field, the field as the list said it when it was
	// last read, at fieldRead, see Finder.theField, and listed, the page of
	// everything it lists, see Finder.numbersOf.
	fieldMu   sync.Mutex
	field     []Actor
	listed    []listed
	fieldRead time.Time
	// seekMu holds seeking, how many searches of Seek are at Exa now, see
	// Finder.mayAsk.
	seekMu  sync.Mutex
	seeking int
	// month is the briefs as briefsFrom gives them, each kept until it is
	// written again.
	month store.PerBrief[store.Brief]
}

// model is the language model for a run, nil when there is none.
func (f *Finder) model() stories.Model {
	if f.Model == nil {
		return nil
	}
	return f.Model()
}

// behind is m asked only once take gives the turn, which is handed on
// as the answer comes.
func behind(m stories.Model, take func(context.Context) (func(), error)) stories.Model {
	return func(ctx context.Context, a stories.Ask) (string, error) {
		give, err := take(ctx)
		if err != nil {
			return "", err
		}
		defer give()
		return m(ctx, a)
	}
}

// Progress is how far a run has come: the step it is at, Done of Total
// done in it.
type Progress struct {
	Step        Step
	Done, Total int
}

// Step is what a run is doing, as Find sources says it.
type Step string

// The ways a run finds a source, as Sources names them, store.Source.By.
const (
	// ByBriefs is what the stories of briefs that went out link to and
	// were posted by.
	ByBriefs = "Briefs"
	// ByExa is where a story of a brief that went out started, the
	// earliest page Exa knows about it.
	ByExa = "Exa"
	// ByNote is a link in the user's note on a story they kept.
	ByNote = "Note"
	// ByWires is where a story a wire told started, found by following
	// the links of its item page after page, see trails.
	ByWires = "Wires"
	// ByResearch is a page research on a kept story found a fact on,
	// close to where news starts, see researched.
	ByResearch = "Research"
	// ByField is a home of a maker on the field, see Field.
	ByField = "Field"
	// ByPicks is a source as many of whose posts the user picked
	// himself as its kind needs, the ones he bookmarked on X, see
	// collect.Kind.Picks.
	ByPicks = "Picks"
	// ByModel is the local language model, named when asking it failed.
	ByModel = "the language model"
)

// The steps of a run: StepExa asks Exa where the stories of the briefs
// started, and StepSites asks the sites found whether they are a source.
const (
	StepTrail Step = "trail"
	StepExa   Step = "exa"
	StepSites Step = "sites"
)

// atStart says a source or site was found as where a story started, by
// Exa, which was paid for, or on a wire's trail, whose pages the model
// read: it is asked and read in the run that found it, outside
// MaxProbes, MaxRead and MaxNew, which Exa's MaxOrigins and
// MaxTrailPages hold instead.
func atStart(by string) bool { return by == ByExa || by == ByWires }

// LeftOut is a source found that a run did not suggest, and the tests it
// failed: Quiet, NotEnglish, Copy, NoPosts, NotRead, or the model's tests it did not pass,
// firsthand, ethereum, news or crypto, or NoAnswer.
type LeftOut struct {
	Source store.Source
	Failed []string
}

// Why a source read was left out, besides the model's tests by name.
const (
	// Quiet is a source that gave nothing dated in the last Read up to
	// a day ahead.
	Quiet = "quiet"
	// NotEnglish is a source that writes in another language, see
	// english.go.
	NotEnglish = "not english"
	// NoAnswer is a site the model gave no answer for that fits.
	NoAnswer = "no answer"
	// Copy is a source whose posts are mostly pages a source the app
	// reads gave already, see copied, or one that moved to the address
	// of a source the app has, see newest.
	Copy = "copy"
	// NoPosts is a site on a wire's trail that no kind reads, so nothing
	// shows that it publishes news. One page that told news, a notice in
	// a project's documentation, is no source, as the user said on 23
	// December 2026.
	NoPosts = "no posts"
	// NotRead is a site on a wire's trail that did not answer.
	NotRead = "not read"
)

// Result is what a run did.
type Result struct {
	// Suggested are the sources it suggested, Asked how many sites it
	// asked, and Unread how many of those could not be read. Searched is
	// how many stories it asked where they started, and Spent what that
	// cost, in millionths of a dollar, by the app's count against the
	// price list.
	Suggested []store.Source
	Asked     int
	Unread    int
	Searched  int
	Spent     int64
	// Unasked is why stories that wanted asking where they started were
	// not, see store.FindEnd.
	Unasked string
	// Traced is how many of the stories the user kept their own links
	// tell where they started, and Yours how many of those started at a
	// source the app reads, see trace.
	Traced, Yours int
	// Left is how many links of those stories each site the user leaves
	// out took, see trace.
	Left map[string]int
	// Read is how many sources found it read, and TrailPages how many
	// pages on the trails of wires' items, see trails.
	Read       int
	TrailPages int
	// Trail is each page a trail read, in order, for the log, so a
	// report shows where the trails went.
	Trail []TrailPage
	// LeftOut is each source found that the run read and did not
	// suggest, with why, for the log, so a report shows whether the
	// tests leave out a good source, as the user asked on 16 December
	// 2026.
	LeftOut []LeftOut
	// Failed are the ways in whose asking failed, ByExa or ByModel, in
	// the order they failed, and Errors the first error of each, for the
	// app's log and the title beside the button. What failed is asked
	// again by the next run.
	Failed []string
	Errors []error
	// End is how the run ended as it was kept, Data.Found, nil when it
	// could not be kept. The app says the end from it, so it has one
	// home.
	End *store.FindEnd
	// searches are the searches it asked Exa, with what each gave, which
	// it keeps for Searches, see store.Data.Asked.
	searches []store.Search
	// written is the notes of Data.Looked written to the store as each
	// search was answered, see Finder.answered.
	written []string
}

// fail notes that asking by the way in by failed with err, once for each
// way.
func (r *Result) fail(by string, err error) {
	if !slices.Contains(r.Failed, by) {
		r.Failed = append(r.Failed, by)
		r.Errors = append(r.Errors, err)
	}
}

// Age moves every source on by its yield, see store.Data.Age, and gives
// the sources it moved. It reads only the briefs and asks nobody, so the
// app runs it after each collection.
func (f *Finder) Age() ([]store.Moved, error) {
	now := f.Store.Now()
	sent, err := f.Store.Sent()
	if err != nil {
		return nil, err
	}
	counts, err := f.Store.SourceCounts(store.Quiet(sent))
	if err != nil {
		return nil, err
	}
	judged, err := f.Store.Judged(store.Quiet(sent))
	if err != nil {
		return nil, err
	}
	for id, j := range judged {
		c := counts[id]
		c.Judged = j
		counts[id] = c
	}
	var moved []store.Moved
	// A home the app added by itself, see Field, is retired when its
	// stories are weak rather than read as a wire: it is a maker's own
	// site, which Tim never took in, not a wire whose links lead on.
	err = f.Store.Update(func(d *store.Data) error {
		moved = d.Age(now, counts, sent, func(k store.SourceKind) bool { return f.Kinds[k].Quiet }, func(s store.Source) bool { return f.Kinds[s.Kind].Paid == "" && s.By != ByField })
		return nil
	})
	return moved, err
}

// Find finds the sources the briefs point at, asks the sites among them
// what they are, and writes what it found as suggested. told hears how
// far it came. It is the run the user starts with Find sources, which
// asks Exa up to MaxOrigins searches.
func (f *Finder) Find(ctx context.Context, tell func(Progress)) (Result, error) {
	return f.find(ctx, false, tell)
}

// AfterCollect is Find as it runs by itself after each collection, a
// batch of the same run: it asks Exa at most AfterSearches searches, so
// the app finds sources a bit at every Collect, as the user asked on 21 December 2026, see
// docs/decisions/2026-12-21-the-field-mapped.md.
func (f *Finder) AfterCollect(ctx context.Context, tell func(Progress)) (Result, error) {
	return f.find(ctx, true, tell)
}

// AfterSearches is how many Exa searches Find asks after a collection,
// about 2 cents, so three Collects a day cost about $2 a month.
const AfterSearches = 3

// room is how much one run does at most: the Exa searches it asks, the
// pages it reads on the trails, the sites it asks what they are, and the
// sources found it reads, past those Exa named, which were paid for. A
// press does a whole run, pressed, and the batch after a collection a
// quarter of one, batch, so it holds the model for seconds rather than
// minutes, and the next Collect does the next quarter.
type room struct {
	searches, trail, probes, read int
}

var (
	pressed = room{searches: MaxOrigins, trail: MaxTrailPages, probes: MaxProbes, read: MaxRead}
	batch   = room{searches: AfterSearches, trail: MaxTrailPages / 4, probes: MaxProbes / 4, read: MaxRead / 4}
)

func (f *Finder) find(ctx context.Context, after bool, tell func(Progress)) (Result, error) {
	var res Result
	now := f.Store.Now()
	// Each step is timed as it is told, and kept with how the run ended.
	var laps store.Laps
	told := func(p Progress) {
		laps.At(string(p.Step), f.Store.Now())
		if tell != nil {
			tell(p)
		}
	}
	briefs, err := f.briefs(now)
	if err != nil {
		return res, err
	}
	sent, err := f.Store.Sent()
	if err != nil {
		return res, err
	}
	in := f.read(sent)
	have, looked := in.have, in.looked
	probed := map[string]time.Time{}
	// Every site is read by the model before it is suggested, so with no
	// model the run asks nothing, pays for nothing and suggests nothing:
	// sites suggested unread were how the news wires came in, see
	// docs/decisions/2026-12-13-the-model-in-find-sources.md.
	m := f.model()
	if after && m != nil && f.Behind != nil {
		m = behind(m, f.Behind)
	}
	if m == nil {
		return res, f.Store.Update(func(d *store.Data) error {
			d.Found = &store.FindEnd{At: now, Unjudged: true, After: after, Took: laps.End(f.Store.Now())}
			end := *d.Found
			res.End = &end
			return nil
		})
	}
	room := pressed
	if after {
		room = batch
	}
	if told != nil {
		told(Progress{Step: StepTrail, Total: room.trail})
	}
	at, step := trace.Start(ctx, "follow the trails")
	trailed := f.trails(at, &m, briefs, have, in.leave, looked, probed, now, room.trail, &res, told)
	step.End(nil)
	found := Candidates(f.Kinds, have, briefs, in.leave, now)
	traced, ask := f.plan(briefs, in, now, room.searches)
	res.Traced, res.Yours, res.Left = traced.Stories, traced.Yours, traced.Left
	at, step = trace.Start(ctx, "search where stories started")
	started := f.origins(at, &m, ask, have, in.leave, probed, after, &res, told)
	step.End(nil)
	found.Sources = append(found.Sources, traced.Sources...)
	found.Sources = append(found.Sources, started.Sources...)
	found.Sources = append(found.Sources, trailed.Sources...)
	found.Sites = traced.merge(found.Sites)
	// Where a wire's story started, as the model read it on the trail,
	// is asked after Exa's starts, which were paid for.
	for _, s := range trailed.Sites {
		if !slices.ContainsFunc(started.Sites, func(o Site) bool { return o.Site == s.Site }) {
			started.Sites = append(started.Sites, s)
		}
	}
	// Where a story started is asked first: it is the site the news
	// started at, and a link in a story mostly a page that retold it.
	for _, s := range found.Sites {
		if !slices.ContainsFunc(started.Sites, func(o Site) bool { return o.Site == s.Site }) {
			started.Sites = append(started.Sites, s)
		}
	}
	sites := kinds{f.Kinds}.due(started.Sites, looked, in.sent, room.probes)
	askedSite := map[string]bool{}
	at, step = trace.Start(ctx, "ask the sites", trace.Int("sites", len(sites)))
	for i, site := range sites {
		if ctx.Err() != nil {
			break
		}
		if told != nil {
			told(Progress{Step: StepSites, Done: i, Total: len(sites)})
		}
		one, asking := trace.Start(at, "ask a site")
		src, kinds, err := f.ask(one, site)
		asking.End(err)
		if ctx.Err() != nil {
			// Stopped while it asked: the site counts as not asked, so
			// the next run asks it again rather than 20 briefs later.
			break
		}
		res.Asked++
		askedSite[site.Site] = true
		if err != nil {
			res.Unread++
		}
		noted := slices.Clone(site.noted)
		for _, k := range kinds {
			probed[lookedKey(k, site.Site)] = now
			noted = append(noted, lookedKey(k, site.Site))
		}
		switch {
		case src != nil:
			found.Sources = append(found.Sources, Candidate{Source: *src, Weight: site.Weight, noted: noted})
		case site.By == ByWires:
			why := NoPosts
			if err != nil {
				why = NotRead
			}
			res.LeftOut = append(res.LeftOut, LeftOut{Source: store.Source{Kind: store.KindSite, Address: site.Link, Why: site.why(), By: ByWires}, Failed: []string{why}})
		}
	}
	step.End(nil)
	if told != nil && len(sites) > 0 {
		told(Progress{Step: StepSites, Done: res.Asked, Total: len(sites)})
	}
	// A site Exa named that was due and not asked, cut by a stop, takes
	// back the story it was found for, so the next run asks it again
	// rather than losing what Exa was paid for. No cap cuts one, see due.
	for _, s := range started.Sites {
		if !askedSite[s.Site] && (kinds{f.Kinds}).dueSite(s, looked, in.sent) {
			for _, n := range s.noted {
				delete(probed, n)
			}
		}
	}
	gave := yieldOf(kept(briefs, now))
	at, step = trace.Start(ctx, "read what was found")
	keep, read := f.readFound(at, &m, kinds{f.Kinds}.unlessNotEnglish(found.Sources, looked, in.sent), readPosts(briefs, have), probed, room.read, &res, told)
	step.End(nil)
	res.Read = read
	stopped := ctx.Err() != nil
	err = f.Store.Update(func(d *store.Data) error {
		if len(probed) > 0 && d.Looked == nil {
			d.Looked = map[string]time.Time{}
		}
		// A search written as it was answered whose note the run took
		// back has the note it had before the run, or none.
		for _, k := range res.written {
			if _, ok := probed[k]; ok {
				continue
			}
			if at, ok := looked[k]; ok {
				d.Looked[k] = at
			} else {
				delete(d.Looked, k)
			}
		}
		for k, at := range probed {
			d.Looked[k] = at
		}
		forget(d.Looked, now)
		for _, s := range res.searches {
			d.Asked(s, now)
		}
		var all []store.Source
		for _, s := range d.Sources {
			all = append(all, *s)
		}
		// A wider search that had its briefs and brought no story goes. When
		// it was asked stays while its story is read, so it is not written
		// again, and goes with the last trace of it.
		score := worths(all, gave)
		d.ForgetSearches(now.Add(-Accepted), func(s store.Search) bool { return weak(s.Key, d.Looked, sent, score) })
		for k, at := range d.Looked {
			if key, ok := strings.CutPrefix(k, "origin "); ok && strings.HasPrefix(key, "like ") && d.Search(key) == nil && (bySource(key) || now.Sub(at) > Accepted) {
				delete(d.Looked, k)
			}
		}
		known := kinds{f.Kinds}.known(all)
		for _, src := range keep {
			key := keyOf(src.Kind, src.Address)
			if known[key] {
				continue
			}
			known[key] = true
			src.ID, src.State, src.Added, src.Since = d.NewID(), store.Suggested, now, now
			d.Sources = append(d.Sources, &src)
			res.Suggested = append(res.Suggested, src)
		}
		d.Found = &store.FindEnd{At: now, Suggested: len(res.Suggested), Spent: res.Spent, Searched: res.Searched, Stopped: stopped, Unasked: res.Unasked, Failed: res.Failed, After: after, Took: laps.End(f.Store.Now()),
			Traced: res.Traced, Yours: res.Yours, Left: res.Left,
			Nothing: !stopped && res.Searched+res.Asked+res.Read+res.TrailPages == 0 && res.Unasked == "" && len(res.Failed) == 0}
		if len(res.Errors) > 0 {
			d.Found.Why = res.Errors[0].Error()
		}
		end := *d.Found
		res.End = &end
		return nil
	})
	return res, err
}

// held is what a run reads of the store before it asks anything: the
// sources, when each thing was last asked, the searches kept and the
// sites the user leaves out.
type held struct {
	have     []store.Source
	looked   map[string]time.Time
	sent     []time.Time
	searches []store.Search
	leave    []string
}

// read is what the store holds for a run, see held, with the briefs
// that went out, sent, see store.Store.Sent.
func (f *Finder) read(sent []time.Time) held {
	in := held{sent: sent}
	f.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			in.have = append(in.have, *s)
		}
		in.looked = maps.Clone(d.Looked)
		for _, s := range d.Searches {
			in.searches = append(in.searches, *s)
		}
		in.leave = d.Excluded.Leave(sources.Retellers)
	})
	return in
}

// plan is what a run asks Exa, in the order it asks it: the user's own
// searches that are due first,
// since they asked for them and they are few, then the app's own, then
// where the kept stories started, first by their own links, which is
// free, then by Exa for those whose links do not tell it, and the room
// left of the run's MaxOrigins to the wider searches, those that brought
// the user stories first, see strongAsk, then new ones written from the
// stories they took in, see likeAsk. A search paused on Searches is left
// out, and a wider one that brought no story is not asked again, see
// weak. It gives the trace with the searches. It asks the makers' homes too, one before the
// stories, so a month of many stories still asks one, and the rest
// after them, see homeAsk.
//
// room is how many searches the run asks, MaxOrigins when the user
// pressed Find sources, AfterSearches after a collection, which asks
// the first of the same order. What research could not answer is no part
// of it: research asks for that itself, see Finder.Seek.
func (f *Finder) plan(briefs []store.Brief, in held, now time.Time, room int) (Traced, []asking) {
	paused := map[string]bool{}
	for _, s := range in.searches {
		if s.Paused {
			paused[s.Key] = true
		}
	}
	stories := kept(briefs, now)
	score := worths(in.have, yieldOf(stories))
	traced := kinds{f.Kinds}.trace(stories, in.have, in.leave)
	ask := yoursAsk(in.searches, in.looked, in.sent, now, room)
	ask = append(ask, builtAsk(f.BuiltIn, in.searches, in.looked, in.sent, now, room-len(ask))...)
	homes := homeAsk(append(slices.Clone(in.searches), researchedMakers(stories, in.searches)...), in.have, in.looked, paused, room-len(ask))
	if len(homes) > 0 && len(ask) < room {
		ask, homes = append(ask, homes[0]), homes[1:]
	}
	ask = append(ask, toAsk(stories, in.looked, traced.ids, paused, room-len(ask))...)
	ask = append(ask, homes[:min(len(homes), max(room-len(ask), 0))]...)
	ask = append(ask, strongAsk(in.searches, likesSaid(stories), in.looked, in.sent, score, now, room-len(ask))...)
	ask = append(ask, likeAsk(stories, in.have, in.searches, in.looked, paused, now, room-len(ask))...)
	return traced, ask
}

// MaxRead is how many sources found one run reads at most, the most
// pointed at first. No source is read to make up for one left out: a
// run does its share and stops, and the next run reads the rest, as
// the user asked on 16 December 2026.
const MaxRead = MaxNew

// readFound reads the sources found that the app does not have, the
// most pointed at first, and gives those worth suggesting, at most
// MaxNew, each with its newest item, see newest, and each read by the
// model, see fits. A source whose posts lead mostly to pages a source
// the app reads gave already, seen, is a copy and left out, see copied. One
// that writes in another language than English is left out too, and noted
// in probed, see unlessNotEnglish. What it leaves
// unread, or the model went before it could read, is taken out of
// probed, so the next run finds it again.
func (f *Finder) readFound(ctx context.Context, m *stories.Model, found []Candidate, seen map[string]bool, probed map[string]time.Time, most int, res *Result, told func(Progress)) ([]store.Source, int) {
	var all []store.Source
	var room map[string]int
	now := f.Store.Now()
	f.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			all = append(all, *s)
		}
		room = kinds{f.Kinds}.room(d, now)
	})
	known := kinds{f.Kinds}.known(all)
	var todo []Candidate
	at := map[string]int{}
	for _, c := range ranked(found) {
		key := keyOf(c.Source.Kind, c.Source.Address)
		// A source found in two ways is read once, with the posts of both.
		if i, ok := at[key]; ok {
			for _, link := range c.posts {
				todo[i].posts = kinds{f.Kinds}.free(todo[i].posts, c.Source.Kind, link)
			}
		}
		if known[key] {
			continue
		}
		// A source that costs money is suggested only as far as its
		// budget has room, the most pointed at first, see room.
		if paid := f.Kinds[c.Source.Kind].Paid; paid != "" {
			if room[paid] == 0 {
				continue
			}
			room[paid]--
		}
		known[key] = true
		at[key] = len(todo)
		todo = append(todo, c)
	}
	// What Exa found was paid for, so it is always read, and suggested
	// when it gave an item, outside MaxRead and MaxNew: Exa's searches
	// are held to MaxOrigins a run, which holds it. The rest are read
	// up to most, MaxRead on a press, after Exa's.
	paid := 0
	for i, c := range todo {
		if atStart(c.Source.By) {
			copy(todo[paid+1:i+1], todo[paid:i])
			todo[paid] = c
			paid++
		}
	}
	total := min(len(todo), paid+most)
	var keep []store.Source
	reached := 0
	for i, c := range todo[:total] {
		if ctx.Err() != nil || *m == nil || (!atStart(c.Source.By) && i-paid >= most) {
			break
		}
		if told != nil {
			told(Progress{Step: StepRead, Done: i, Total: total})
		}
		src := c.Source
		newest, titles, recent, why := f.newest(ctx, &src)
		sure := true
		if why == "" {
			if other, posts := f.postsInOther(ctx, c); other {
				why, sure = NotEnglish, posts > 1
			}
		}
		if ctx.Err() != nil {
			break
		}
		failed := []string{why}
		if why == NotEnglish && sure {
			probed[languageKey(c.Source)] = now
		}
		again := false
		if key := keyOf(src.Kind, src.Address); src.Address != c.Source.Address {
			again, known[key] = known[key], true
		}
		if again || copied(recent, seen) {
			// A copy of a source the app reads is left out before the
			// model is asked anything of it.
			failed = []string{Copy}
		} else if why == "" {
			// The model reads what the site published before it is
			// suggested, and a site that is not first-hand, not about
			// Ethereum or not news is left out, see FitAsk. With the
			// model gone, the site is left for the next run, unsuggested.
			failed = f.fits(ctx, m, src, titles, res)
			if ctx.Err() != nil || *m == nil {
				break
			}
		}
		reached = i + 1
		if len(failed) > 0 {
			res.LeftOut = append(res.LeftOut, LeftOut{Source: src, Failed: failed})
			continue
		}
		if src.By == "" {
			src.By = ByBriefs
		}
		src.Newest = newest
		keep = append(keep, src)
	}
	// What was not read, cut by a stop or MaxRead, is found
	// again by the next run: what was noted of it is taken back. Of
	// Exa's, only a stop leaves one unread.
	for _, c := range todo[reached:] {
		for _, n := range c.noted {
			delete(probed, n)
		}
	}
	if ctx.Err() == nil && told != nil && total > 0 {
		told(Progress{Step: StepRead, Done: total, Total: total})
	}
	return keep, reached
}

// briefs are the briefs a run reads: those of the last Accepted, by
// their day in Berlin.
func (f *Finder) briefs(now time.Time) ([]store.Brief, error) {
	out, err := f.briefsFrom(now.Add(-Accepted))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out))
	for _, b := range out {
		ids = append(ids, b.ID)
	}
	f.month.Keep(ids)
	return out, nil
}

// briefsFrom is the briefs of the days from since on, as searched keeps
// them. A run after a Collect and the Searches page read whole only the
// briefs written since the last of either, issue 479. They are shared,
// so nothing here changes one.
func (f *Finder) briefsFrom(since time.Time) ([]store.Brief, error) {
	ids, err := f.Store.Briefs()
	if err != nil {
		return nil, err
	}
	from := since.In(store.Berlin).Format("2006-01-02")
	var out []store.Brief
	for _, id := range ids {
		if id[:10] < from {
			continue
		}
		b, err := f.month.Of(f.Store, id, searched)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// searched is b without what finding sources never reads, which is most
// of what a brief takes in memory: the email that went out, and the words
// and numbers of every item but those of a story it may work from, see
// keepable. Of the others it reads the links, titles and authors.
func searched(b store.Brief) store.Brief {
	stories := keepable(b)
	read := map[string]bool{}
	for _, st := range b.Stories {
		if slices.Contains(stories, st.ID) {
			for _, id := range st.Items {
				read[id] = true
			}
		}
	}
	for i := range b.Items {
		if it := &b.Items[i]; !read[it.ID] {
			it.Text, it.Linked, it.Series = "", nil, nil
		}
	}
	b.Sent, b.Copied, b.Threads = nil, nil, nil
	return b
}

// ask asks a site what it is, through each kind that probes and that is
// pointed at enough there, the one needing least first, and gives the
// source it is, nil when it is none or one the app has, and the kinds
// asked. A site on a wire's trail that the page the trail found names no
// source of is asked for a feed at its front page too, since an article
// seldom names its site's feed. A forum is asked at its root already. An
// error is a site that could not be read.
func (f *Finder) ask(ctx context.Context, site Site) (*store.Source, []store.SourceKind, error) {
	var asked []store.SourceKind
	var failed error
	probe := func(kind store.SourceKind, link string) *store.Source {
		pctx, cancel := context.WithTimeout(ctx, probeTime)
		defer cancel()
		address, err := f.Kinds[kind].Probe(pctx, f.Client, link)
		if err != nil && failed == nil && !errors.Is(err, context.Canceled) {
			failed = err
		}
		if address == "" {
			return nil
		}
		return &store.Source{Kind: kind, Address: address, Why: site.why(), By: site.By, Search: site.search}
	}
	for _, kind := range (kinds{f.Kinds}).probing() {
		if f.Kinds[kind].Suggest > site.Weight {
			continue
		}
		asked = append(asked, kind)
		if src := probe(kind, site.Link); src != nil {
			return src, asked, nil
		}
	}
	if front := frontPage(site.Link); site.By == ByWires && front != site.Link && slices.Contains(asked, store.KindFeed) {
		if src := probe(store.KindFeed, front); src != nil {
			return src, asked, nil
		}
	}
	return nil, asked, failed
}

// frontPage is the address of the front page of link's site, or link
// itself when it cannot be told.
func frontPage(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return link
	}
	return u.Scheme + "://" + u.Host + "/"
}

// Found is what the briefs point at: sources pointed at enough by links,
// posts and mentions, and the sites only a probe can tell.
type Found struct {
	Sources []Candidate
	Sites   []Site
}

// Candidate is a source the briefs point at enough to suggest, and how
// much they point at it.
type Candidate struct {
	Source store.Source
	Weight int
	// noted is what Data.Looked notes of how it was found, taken back
	// when a run stops before it is read.
	noted []string
	// posts are the links to posts of it that pointed at it, at most
	// MaxPosts, for a kind whose posts are read free of charge, see
	// kinds.free.
	posts []string
}

// Site is a site the stories of briefs link to, that no kind can tell
// from the link alone: its one name, the link to ask it with, the newest,
// how much it is pointed at, and from how many stories.
type Site struct {
	Site    string
	Link    string
	Weight  int
	Stories int
	// Wires is how many wire items link to it, see store.Wire.
	Wires int
	// By is how it was found, "" for the briefs' links, and Why why it
	// is suggested when that is not the stories that link to it.
	By    string
	Why   string
	at    time.Time
	noted []string
	// search is the key of the search that found it, see
	// store.Source.Search.
	search string
}

func (s Site) why() string {
	if s.Why != "" {
		return s.Why
	}
	return linkedFrom(s.Stories, s.Wires)
}

// tally is how much one source is pointed at, and how.
type tally struct {
	kind    store.SourceKind
	address string
	weight  int
	stories int
	wires   int
	posted  string
	// picked is how many of its posts the user picked himself.
	picked int
	// posts are links to its posts, see Candidate.
	posts []string
}

// Candidates is what the briefs point at by now, worked out without the
// network. have is every source the app has, in any state: a source it
// has, removed by hand too, is never suggested again. A story of a brief
// that went out in the last Accepted points at the sources its items
// link to, 2 for a story pulled in from Left out, and at the author of
// each item, as much as its kind needs. An item of a wire, a news wire,
// in a brief of the last Accepted, sent or not, points at what it links
// to by 1, unless a story of a brief that went out counts it, and what
// only wires point at needs WireItems of them, see store.Wire. A wire's link to a site of leave, a reteller, see
// sources.Retold, points at nothing: it is a wire linking another wire.
//
// A post the user picked himself, bookmarked on X, points at its author
// only once he picked as many of its posts as its kind needs, two, in a
// brief or not, as he asked on 22 December 2026, see collect.Kind.Picks.
// It then stands before every other source found, see ranked.
func Candidates(table collect.Kinds, have []store.Source, briefs []store.Brief, leave []string, now time.Time) Found {
	k := kinds{table}
	known := k.known(have)
	// A wire is told by its source as it is now, not by a mark on each
	// item, so a wire's items from before it became one lead too, and a
	// build that does not know the mark cannot lose it.
	wire := map[int64]bool{}
	for _, s := range have {
		if s.State == store.Wire {
			wire[s.ID] = true
		}
	}
	followed := k.followed(have)
	tallies := map[string]*tally{}
	sites := map[string]*Site{}
	point := func(kind store.SourceKind, address string, weight int) *tally {
		key := keyOf(kind, address)
		if known[key] {
			return nil
		}
		t := tallies[key]
		if t == nil {
			t = &tally{kind: kind, address: address}
			tallies[key] = t
		}
		t.weight += weight
		return t
	}
	picks := map[int64]bool{}
	for _, s := range have {
		kd := table[s.Kind]
		if kd.Picks == nil {
			continue
		}
		picks[s.ID] = true
		if !s.Due() {
			continue
		}
		for link, n := range kd.Picks(s) {
			kind, address, _ := k.candidate(link)
			if need := table[kind].Suggest; kind != "" && n >= need {
				if t := point(kind, address, n); t != nil {
					t.picked = n
				}
			}
		}
	}
	for _, b := range briefs {
		items := make(map[string]store.Item, len(b.Items))
		for _, it := range b.Items {
			items[it.ID] = it
		}
		// A wire's item in a story of a brief that went out is counted
		// with that story below, so it is not counted twice.
		told := map[string]bool{}
		if b.Out() {
			inBrief := map[string]bool{}
			for _, id := range b.Order {
				inBrief[id] = true
			}
			for _, st := range b.Stories {
				if inBrief[st.ID] {
					for _, id := range st.Told() {
						told[id] = true
					}
				}
			}
		}
		if !b.Window.To.Before(now.Add(-Accepted)) {
			for _, it := range b.Items {
				if !wire[it.Source] || told[it.ID] {
					continue
				}
				once := map[string]bool{}
				for _, link := range it.Links {
					if _, retold := sources.Retold(link, leave); retold {
						continue
					}
					kind, address, mine := k.candidate(link)
					switch {
					case kind != "":
						if key := keyOf(kind, address); !once[key] {
							once[key] = true
							if t := point(kind, address, 1); t != nil {
								t.wires++
								t.posts = k.free(t.posts, kind, link)
							}
						}
					case !mine:
						if site := siteOf(link); site != "" && !followed[site] {
							pointSite(sites, site, link, it.At, 1, once, true)
						}
					}
				}
			}
		}
		if b.Out() && !b.Window.To.Before(now.Add(-Accepted)) {
			inBrief := map[string]bool{}
			for _, id := range b.Order {
				inBrief[id] = true
			}
			for _, st := range b.Stories {
				if !inBrief[st.ID] {
					continue
				}
				w := 1
				if !stories.Proposed(st) {
					w = 2
				}
				once := map[string]bool{}
				order := firstFirst(st.Told(), items)
				for _, id := range order {
					it, ok := items[id]
					if !ok {
						continue
					}
					// In a story of several items, the first, the one
					// that told it first, is nearest to where it started,
					// so what it links to counts double.
					w := w
					if len(order) > 1 && id == order[0] {
						w *= 2
					}
					// The item's own page names who posted it, which
					// points at its source as much as its kind needs. One
					// the user picked is counted with his picks above, and
					// a link of it to its own author, to its picture, says
					// no more.
					kind, address, mine := k.candidate(it.URL)
					switch {
					case kind != "" && picks[it.Source]:
						once[keyOf(kind, address)] = true
					case kind != "":
						if t := point(kind, address, table[kind].Suggest); t != nil {
							t.posted = cmp.Or(t.posted, b.ID)
							t.posts = k.free(t.posts, kind, it.URL)
						}
					case !mine:
						if site := siteOf(it.URL); site != "" && !followed[site] {
							pointSite(sites, site, it.URL, it.At, w, once, false)
						}
					}
					for _, link := range it.Links {
						kind, address, mine := k.candidate(link)
						switch {
						case kind != "":
							if key := keyOf(kind, address); !once[key] {
								once[key] = true
								if t := point(kind, address, w); t != nil {
									t.stories++
									t.posts = k.free(t.posts, kind, link)
								}
							}
						case !mine:
							if site := siteOf(link); site != "" && !followed[site] {
								pointSite(sites, site, link, it.At, w, once, false)
							}
						}
					}
				}
			}
		}
	}
	var out Found
	for _, t := range tallies {
		need := table[t.kind].Suggest
		if need == 0 || t.weight < need || t.picked == 0 && t.stories == 0 && t.posted == "" && t.wires < WireItems {
			continue
		}
		by := ""
		if t.picked > 0 {
			by = ByPicks
		}
		out.Sources = append(out.Sources, Candidate{Source: store.Source{Kind: t.kind, Address: t.address, Why: t.why(), By: by}, Weight: t.weight, posts: t.posts})
	}
	least := 0
	if p := k.probing(); len(p) > 0 {
		least = table[p[0]].Suggest
	}
	for _, s := range sites {
		if least > 0 && s.Weight >= least && (s.Stories > 0 || s.Wires >= WireItems) {
			out.Sites = append(out.Sites, *s)
		}
	}
	slices.SortFunc(out.Sites, func(a, b Site) int {
		if a.Weight != b.Weight {
			return b.Weight - a.Weight
		}
		return strings.Compare(a.Site, b.Site)
	})
	return out
}

// firstFirst is the items of a story with the first, the earliest of
// those in the brief, before the rest.
func firstFirst(ids []string, items map[string]store.Item) []string {
	first := -1
	for i, id := range ids {
		it, ok := items[id]
		if ok && (first < 0 || it.At.Before(items[ids[first]].At)) {
			first = i
		}
	}
	if first <= 0 {
		return ids
	}
	out := append([]string{ids[first]}, ids[:first]...)
	return append(out, ids[first+1:]...)
}

// Ranked is the sources found, those the user picked first, then the
// most pointed at, those found
// where a story started before those as much pointed at, then by kind
// and address, so a run always suggests the same ones first.
func Ranked(found []Candidate) []store.Source {
	c := ranked(found)
	out := make([]store.Source, len(c))
	for i := range c {
		out[i] = c[i].Source
	}
	return out
}

// ranked is Ranked as the candidates, a new list. What the user picked
// himself comes before all of it, so neither the few sources a run reads
// nor the room in X's budget goes to another first.
func ranked(found []Candidate) []Candidate {
	c := slices.Clone(found)
	slices.SortStableFunc(c, func(a, b Candidate) int {
		if ap, bp := a.Source.By == ByPicks, b.Source.By == ByPicks; ap != bp {
			if ap {
				return -1
			}
			return 1
		}
		if a.Weight != b.Weight {
			return b.Weight - a.Weight
		}
		if ae, be := atStart(a.Source.By), atStart(b.Source.By); ae != be {
			if ae {
				return -1
			}
			return 1
		}
		if d := strings.Compare(string(a.Source.Kind), string(b.Source.Kind)); d != 0 {
			return d
		}
		return strings.Compare(a.Source.Address, b.Source.Address)
	})
	return c
}

// due is the sites a run asks, at most most, MaxProbes on a press, the most pointed at
// first: those that a kind they are pointed at enough for has not asked
// since before the last store.ProbationBriefs briefs of sent went out,
// see Data.Looked and waited.
func (k kinds) due(sites []Site, looked map[string]time.Time, sent []time.Time, most int) []Site {
	var out []Site
	cut := 0
	for _, s := range sites {
		// A site Exa named was paid for, so it is always asked: Exa's
		// searches are held to MaxOrigins a run, which holds them.
		if !atStart(s.By) && cut >= most {
			continue
		}
		if k.dueSite(s, looked, sent) {
			out = append(out, s)
			if !atStart(s.By) {
				cut++
			}
		}
	}
	return out
}

// dueSite says whether a kind s is pointed at enough for has waited the
// briefs of sent since it last asked s, or never asked it, see waited.
func (k kinds) dueSite(s Site, looked map[string]time.Time, sent []time.Time) bool {
	for _, kind := range k.probing() {
		if k.Kinds[kind].Suggest > s.Weight {
			continue
		}
		if waited(looked, sent, lookedKey(kind, s.Site)) {
			return true
		}
	}
	return false
}

func pointSite(sites map[string]*Site, site, link string, at time.Time, w int, once map[string]bool, wire bool) {
	key := "site\x00" + site
	if once[key] {
		return
	}
	once[key] = true
	s := sites[site]
	if s == nil {
		s = &Site{Site: site}
		sites[site] = s
	}
	s.Weight += w
	if wire {
		s.Wires++
	} else {
		s.Stories++
	}
	if s.Link == "" || at.After(s.at) {
		s.Link, s.at = link, at
	}
}

func (t *tally) why() string {
	var parts []string
	if t.picked > 0 {
		parts = append(parts, fmt.Sprintf("You bookmarked %d of its posts", t.picked))
	}
	if t.posted != "" {
		parts = append(parts, "Posted in a story of the brief of "+dayOf(t.posted))
	}
	if t.stories > 0 || t.wires > 0 {
		parts = append(parts, linkedFrom(t.stories, t.wires))
	}
	return strings.Join(parts, ". ")
}

// linkedFrom says what links to a source: n stories in briefs, and
// wires wire items.
func linkedFrom(n, wires int) string {
	items := fmt.Sprintf("%d wire items", wires)
	if wires == 1 {
		items = "a wire item"
	}
	switch {
	case wires == 0:
		return linkedFromStories(n)
	case n == 0:
		return "Linked from " + items
	}
	return linkedFromStories(n) + " and " + items
}

func linkedFromStories(n int) string {
	if n == 1 {
		return "Linked from a story in a brief"
	}
	return fmt.Sprintf("Linked from %d stories in briefs", n)
}

// dayOf is a brief's day as a person says it, 9 December, from its ID.
func dayOf(brief string) string {
	at, err := time.Parse("2006-01-02", brief[:min(10, len(brief))])
	if err != nil {
		return brief
	}
	return at.Format("2 January")
}
