package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/sources/site"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
)

// clock says one moment until a test moves it.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *clock) move(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// reader answers as its function says.
type reader func(ctx context.Context, req sources.Request) (sources.Result, error)

func (r reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	return r(ctx, req)
}

// keyring has the keys it was given.
type keyring map[keys.Kind]string

func (k keyring) Get(kind keys.Kind) (string, error) {
	if v, ok := k[kind]; ok {
		return v, nil
	}
	return "", keys.ErrNoKey
}

var start = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func open(t *testing.T) (*store.Store, *clock) {
	t.Helper()
	c := &clock{at: start}
	st, err := store.Open(afero.NewMemMapFs(), "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	return st, c
}

// add puts sources of kind into the store, added two days before start.
func add(t *testing.T, st *store.Store, kind store.SourceKind, addresses ...string) []int64 {
	t.Helper()
	var ids []int64
	err := st.Update(func(d *store.Data) error {
		for _, a := range addresses {
			s := &store.Source{ID: d.NewID(), Kind: kind, Address: a, State: store.Active, Added: start.Add(-48 * time.Hour)}
			d.Sources = append(d.Sources, s)
			ids = append(ids, s.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func source(st *store.Store, id int64) store.Source {
	var out store.Source
	st.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.ID == id {
				out = *s
			}
		}
	})
	return out
}

func items(t *testing.T, st *store.Store, brief string) []store.Item {
	t.Helper()
	b, err := st.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	return b.Items
}

func item(id string, at time.Time) store.Item {
	return store.Item{ID: id, At: at, URL: "https://example.org/" + id, Title: id, Kind: "article"}
}

// twoPosts is a feed that has two posts, answers 304 once its ETag comes back, and
// counts how often it was read whole.
type twoPosts struct {
	mu   sync.Mutex
	sent int
}

func (f *twoPosts) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	if req.Source.Cursor == "v1" {
		return sources.Result{Cursor: "v1", Unchanged: true}, nil
	}
	f.mu.Lock()
	f.sent++
	f.mu.Unlock()
	return sources.Result{Cursor: "v1", Items: []store.Item{
		item(req.Source.Address+"-a", start.Add(-time.Hour)),
		item(req.Source.Address+"-b", start.Add(-2*time.Hour)),
	}}, nil
}

// The spec's done-when: a second collection finds nothing new, and a 304
// costs nothing.
func TestASecondCollectionFindsNothingNew(t *testing.T) {
	st, c := open(t)
	ids := add(t, st, store.KindFeed, "blog", "news")
	f := &twoPosts{}
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: f}}}

	var told []Progress
	res, err := col.Collect(context.Background(), func(p Progress) { told = append(told, p) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 4 || res.Sources != 2 || res.Failed != 0 || res.Stopped {
		t.Fatalf("first collection %+v: want 4 found in 2 sources", res)
	}
	// The first is told before any source is read, and names the brief
	// the collection opened, so the window shows it at once.
	if len(told) != 3 || told[0].Done != 0 || told[0].Total != 0 || told[0].Opened != res.Brief || told[0].Last.Source != 0 {
		t.Fatalf("told %+v: want a start naming the brief %q opened, then one step a source", told, res.Brief)
	}
	if told[2].Done != 2 || told[2].Total != 2 || told[2].Found != 4 || told[2].Opened != "" {
		t.Errorf("told %+v: want one step a source, ending at 2 of 2", told)
	}
	// Each step names the source it read and what it found, for the log.
	var named []int64
	for _, p := range told[1:] {
		if p.Last.Kind != store.KindFeed || p.Last.Found != 2 || p.Last.Error != "" || p.Last.At.IsZero() {
			t.Errorf("a step says %+v of its source", p.Last)
		}
		named = append(named, p.Last.Source)
		// And the items it brought, as written, so the embedding model is
		// asked about them while the other source is read, issue 191.
		if len(p.New) != 2 || p.New[0].Source != p.Last.Source || p.New[1].Source != p.Last.Source {
			t.Errorf("a step tells the new items %+v of source %d", p.New, p.Last.Source)
		}
	}
	if slices.Sort(named); !slices.Equal(named, ids) {
		t.Errorf("the steps named the sources %v, want %v", named, ids)
	}
	got := items(t, st, res.Brief)
	if len(got) != 4 {
		t.Fatalf("the brief has %d items, want 4", len(got))
	}
	for _, it := range got {
		if it.Source != ids[0] && it.Source != ids[1] {
			t.Errorf("item %s names source %d", it.ID, it.Source)
		}
	}
	s := source(st, ids[0])
	if s.Cursor != "v1" || len(s.Health) != 1 || s.Health[0].Found != 2 || !s.Found.Equal(start) {
		t.Errorf("source after the first collection %+v", s)
	}

	c.move(time.Hour)
	res, err = col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 0 || len(items(t, st, res.Brief)) != 4 {
		t.Errorf("second collection %+v: want nothing new", res)
	}
	if f.sent != 2 {
		t.Errorf("the feeds were read whole %d times, want once each", f.sent)
	}
	if s := source(st, ids[0]); len(s.Health) != 2 || s.Health[1].Found != 0 || s.Health[1].Error != "" {
		t.Errorf("health after the second %+v", s.Health)
	}
}

// A source that gives again what an earlier one gave, or the same post
// twice in one answer, adds it once.
func TestAnItemSeenBeforeIsDropped(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindFeed, "a", "b")
	same := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{item("x", start), item("x", start), item("y", start)}}, nil
	})
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: same}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 2 || len(items(t, st, res.Brief)) != 2 {
		t.Errorf("%+v: want x and y once", res)
	}
}

// A collection more than Kept after a brief went out takes the words
// out of the items that brief did not run, as part of the collection,
// see store.Forget, and says how many.
func TestACollectionForgetsTheWordsOfOldItems(t *testing.T) {
	st, c := open(t)
	add(t, st, store.KindFeed, "a")
	two := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{item("x", c.now()), item("y", c.now())}}, nil
	})
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: two}}}
	first, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Forgot != 0 {
		t.Errorf("the first collection forgot %d items", first.Forgot)
	}
	if err := st.UpdateBrief(first.Brief, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	c.move(Kept + 24*time.Hour)
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Forgot != 2 {
		t.Errorf("the collection forgot %d items, want x and y", res.Forgot)
	}
	for _, it := range items(t, st, first.Brief) {
		if !it.Forgotten() || it.Title != "" || it.URL != "" {
			t.Errorf("%s kept its words: %+v", it.ID, it)
		}
	}
}

func TestAPostDatedInTheFutureIsDatedWhenItWasRead(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindFeed, "a")
	ahead := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{item("x", start.Add(72*time.Hour))}}, nil
	})
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: ahead}}}
	res, _ := col.Collect(context.Background(), nil)
	if got := items(t, st, res.Brief); len(got) != 1 || !got[0].At.Equal(start) {
		t.Errorf("items %+v: want dated %v", got, start)
	}
}

// A reader is asked from the start of the brief's window, a source added
// inside the window too, so it brings the window's news.
func TestAReaderIsAskedFromTheWindow(t *testing.T) {
	st, _ := open(t)
	old := add(t, st, store.KindFeed, "old")[0]
	var newer int64
	_ = st.Update(func(d *store.Data) error {
		s := &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "new", State: store.Probation, Added: start.Add(-time.Hour)}
		d.Sources = append(d.Sources, s, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "paused", State: store.Paused})
		newer = s.ID
		return nil
	})
	var mu sync.Mutex
	asked := map[int64]time.Time{}
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		mu.Lock()
		asked[req.Source.ID] = req.Since
		mu.Unlock()
		return sources.Result{}, nil
	})}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 {
		t.Fatalf("asked %v: want the active and the probation source, not the paused one", asked)
	}
	if !asked[old].Equal(start.Add(-store.FirstWindow)) || !asked[newer].Equal(start.Add(-store.FirstWindow)) {
		t.Errorf("asked %v", asked)
	}
}

// What a source published while a Collect could not read it comes with
// the next that can, in the brief after too, though another source ended
// that Collect's brief. It was lost for good, issue 492: every source was
// asked from where the brief before ended. The source is asked from its
// own last whole read, whatever kept it from being read, back as far as
// news stays news. Nothing is wanted from the time it was paused.
func TestWhatASourcePublishedWhileItWasNotReadComesLater(t *testing.T) {
	day := 24 * time.Hour
	for _, c := range []struct {
		name string
		// missed keeps the source from being read in the Collects missed.
		missed func(st *store.Store, id int64, k keyring)
		err    error
		// days is how many days it is missed on.
		days int
		// want is when the source is asked from once it can be read.
		want time.Time
	}{
		{"it failed", nil, sources.ErrMissing, 1, start},
		{"its key was gone", func(_ *store.Store, _ int64, k keyring) {
			delete(k, keys.Exa)
		}, nil, 1, start},
		{"it failed for a week", nil, sources.ErrMissing, 7, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)},
		{"it was paused", func(st *store.Store, id int64, _ keyring) {
			_ = st.Update(func(d *store.Data) error { d.Source(id).State = store.Paused; return nil })
		}, nil, 1, start.Add(day)},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, clk := open(t)
			id := add(t, st, store.KindExa, "search")[0]
			add(t, st, store.KindFeed, "feed")
			k := keyring{keys.Exa: "key"}
			var fail error
			var since time.Time
			col := &Collector{Store: st, Keys: k, Kinds: map[store.SourceKind]Kind{
				store.KindExa: {Key: keys.Exa, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
					since = req.Since
					return sources.Result{Cursor: "v1"}, fail
				})},
				// It has news in every Collect, so each ends its brief's window.
				store.KindFeed: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
					return sources.Result{Items: []store.Item{item(clk.now().String(), clk.now())}}, nil
				})},
			}}
			collect := func() {
				t.Helper()
				if _, err := col.Collect(context.Background(), nil); err != nil {
					t.Fatal(err)
				}
			}
			collect()
			if c.missed != nil {
				c.missed(st, id, k)
			}
			fail = c.err
			for range c.days {
				clk.move(day)
				collect()
			}
			fail, k[keys.Exa] = nil, "key"
			_ = st.Update(func(d *store.Data) error { d.Source(id).State = store.Active; return nil })
			clk.move(day)
			since = time.Time{}
			collect()
			if !since.Equal(c.want) {
				t.Errorf("asked from %v, want %v", since, c.want)
			}
		})
	}
}

// A second Collect of a day asks for the whole of the brief's window
// again, not only from the first: a source that dates its news before it
// lists it is still heard.
func TestASecondCollectOfTheDayAsksForTheWholeWindow(t *testing.T) {
	st, clk := open(t)
	add(t, st, store.KindForum, "forum")
	var since []time.Time
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindForum: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		since = append(since, req.Since)
		return sources.Result{Items: []store.Item{item(clk.now().String(), clk.now())}}, nil
	})}}}
	for range 2 {
		if _, err := col.Collect(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		clk.move(2 * time.Hour)
	}
	if len(since) != 2 || !since[1].Equal(since[0]) || !since[0].Before(start) {
		t.Errorf("asked from %v, want the start of the window both times", since)
	}
}

// What a source left to its next read comes the next day, through the
// site reader the app has: articles past the most one read takes, and
// those of a site that stopped answering in the day's last Collect.
func TestWhatAReadLeftComesTheNextDay(t *testing.T) {
	for _, c := range []struct {
		name       string
		fresh      int
		slow       bool
		last, next int
	}{
		{"more than one read takes", site.MaxRead + 2, false, site.MaxRead, 2},
		{"the site stopped answering", 1, true, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, clk := open(t)
			list := `<a href="/insights/old">An article the site had before</a>`
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/insights" {
					_, _ = fmt.Fprint(w, list)
					return
				}
				_, _ = fmt.Fprintf(w, `<html><head><title>%s</title><meta property="article:published_time" content="%s"></head><body><article><p>Words of it.</p></article></body></html>`,
					r.URL.Path, start.Add(2*time.Hour).Format(time.RFC3339))
			}))
			defer srv.Close()
			add(t, st, store.KindSite, srv.URL+"/insights")
			add(t, st, store.KindFeed, "feed")
			client := sources.Client()
			slow := &slowArticles{RoundTripper: srv.Client().Transport}
			client.Transport = slow
			col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{
				store.KindSite: {Reader: site.Reader{Client: client}},
				// It has news in every Collect, so each ends its brief's window.
				store.KindFeed: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
					return sources.Result{Items: []store.Item{item(clk.now().String(), clk.now())}}, nil
				})},
			}}
			collect := func() (articles int) {
				t.Helper()
				if _, err := col.Collect(context.Background(), func(p Progress) {
					if p.Last.Kind == store.KindSite {
						articles = len(p.New)
					}
				}); err != nil {
					t.Fatal(err)
				}
				return articles
			}
			collect()
			clk.move(3 * time.Hour)
			for i := range c.fresh {
				list += fmt.Sprintf(`<a href="/insights/new-%d">New article number %d of the day</a>`, i, i)
			}
			slow.on.Store(c.slow)
			last := collect()
			slow.on.Store(false)
			clk.move(24 * time.Hour)
			if next := collect(); last != c.last || next != c.next {
				t.Errorf("the day's last Collect gave %d articles and the next day's %d, want %d and %d", last, next, c.last, c.next)
			}
		})
	}
}

// slowArticles is a way to a site whose list answers and whose articles
// do not in time while on is set.
type slowArticles struct {
	http.RoundTripper
	on atomic.Bool
}

func (s *slowArticles) RoundTrip(r *http.Request) (*http.Response, error) {
	if s.on.Load() && r.URL.Path != "/insights" {
		return nil, fmt.Errorf("asking %s: %w", r.URL.Path, context.DeadlineExceeded)
	}
	return s.RoundTripper.RoundTrip(r)
}

// The Ethereum Foundation's blog gave nothing in 36 reads, issue 491. A
// post that says only its day, and comes after the day's last Collect,
// is in the next day's brief, once, through the reader the app has.
func TestAPostDatedByItsDayAloneComesTheNextDay(t *testing.T) {
	st, clk := open(t)
	posts := `<item><title>Morning</title><link>https://blog.example/morning</link><pubDate>Thu, 10 Dec 2026 07:00:00 +0000</pubDate></item>`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `<rss version="2.0"><channel><title>Blog</title>%s</channel></rss>`, posts)
	}))
	defer srv.Close()
	add(t, st, store.KindFeed, srv.URL+"/feed.xml")
	client := sources.Client()
	client.Transport = srv.Client().Transport
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: feed.Reader{Client: client}}}}
	var got [][]string
	collect := func() {
		t.Helper()
		var given []string
		if _, err := col.Collect(context.Background(), func(p Progress) {
			for _, it := range p.New {
				given = append(given, it.Title)
			}
		}); err != nil {
			t.Fatal(err)
		}
		got = append(got, given)
	}
	collect()
	posts += `<item><title>Evening</title><link>https://blog.example/evening</link><pubDate>Thu, 10 Dec 2026 00:00:00 +0000</pubDate></item>`
	clk.move(24 * time.Hour)
	collect()
	clk.move(24 * time.Hour)
	collect()
	if want := [][]string{{"Morning"}, {"Evening"}, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("the Collects of three days gave %q, want %q", got, want)
	}
}

// A source that fails says so in its health, and the others are kept.
// Three failures in a row make it failing.
func TestAFailingSourceFailsAlone(t *testing.T) {
	st, c := open(t)
	ids := add(t, st, store.KindFeed, "good", "bad")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.Address == "bad" {
			return sources.Result{}, errors.New("bad.example: the source answered with an error, 500")
		}
		return sources.Result{Items: []store.Item{item(fmt.Sprint(c.now().Unix()), start)}}, nil
	})}}}
	for range 3 {
		res, err := col.Collect(context.Background(), nil)
		if err != nil || res.Failed != 1 || res.Found != 1 {
			t.Fatalf("collection %+v, %v: want one failed and one found", res, err)
		}
		c.move(time.Hour)
	}
	bad := source(st, ids[1])
	if state, words, _ := bad.HealthAt(c.now()); state != store.HealthFailed || words != "Failed" {
		t.Errorf("health %s, %q", state, words)
	}
	if bad.Health[0].Error == "" || bad.Cursor != "" {
		t.Errorf("bad source %+v: want its error kept and no cursor", bad)
	}
	if state, _, _ := source(st, ids[0]).HealthAt(c.now()); state != store.HealthGood {
		t.Errorf("the good source is %s", state)
	}
}

func TestAReaderThatPanicsFailsItsSourceAlone(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindFeed, "fine", "broken")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.Address == "broken" {
			var m map[string]int
			m["x"]++
		}
		return sources.Result{Items: []store.Item{item("x", start)}}, nil
	})}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Failed != 1 || res.Found != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	if h := source(st, ids[1]).Health; len(h) != 1 || h[0].Error != errPanicPlain {
		t.Errorf("health %+v", h)
	}
}

// A kind that needs a key is not read without one, and that is no
// failure of the source, see NoKey. The key it has goes to the reader.
func TestAKeyIsHandedOverOrItsSourceWaits(t *testing.T) {
	st, c := open(t)
	ids := add(t, st, store.KindX, "https://x.com/a")
	var got string
	ring := keyring{}
	col := &Collector{Store: st, Keys: ring, Kinds: map[store.SourceKind]Kind{store.KindX: {Key: keys.X, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		got = req.Key
		return sources.Result{}, nil
	})}}}
	if res, _ := col.Collect(context.Background(), nil); res.Failed != 0 {
		t.Errorf("%+v: a missing key is no failure", res)
	}
	s := source(st, ids[0])
	if state, _, why := s.HealthAt(c.now()); state != store.HealthWaiting || why != NoKey || s.Errors != 0 {
		t.Errorf("health %s, %q, errors %d", state, why, s.Errors)
	}
	ring[keys.X] = "token"
	if _, err := col.Collect(context.Background(), nil); err != nil || got != "token" {
		t.Errorf("the reader got %q, %v", got, err)
	}
}

// xLike reads like X: a post costs half a cent, a page is at most 15 posts,
// and it asks for no more posts than were held for.
var xLike = reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
	const post, page = 5_000, 15
	held := req.Budget.Hold(post * page)
	n := held / post
	if n == 0 {
		req.Budget.Spend(held, 0)
		return sources.Result{}, store.ErrOverBudget
	}
	req.Budget.Spend(held, n*post)
	return sources.Result{Items: []store.Item{item(req.Source.Address, start)}}, nil
})

// paid is a collector of n X accounts on a budget of one dollar, on
// the last day of the month, whose share of the month is all of it left,
// so what is tested is the month, see TestACollectionKeepsToTheDaysShare.
func paid(t *testing.T, n, parallel int) (*Collector, *store.Store, *clock, []int64) {
	t.Helper()
	st, c := open(t)
	c.move(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC).Sub(start))
	_ = st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("1"), c.now()) })
	var handles []string
	for i := range n {
		handles = append(handles, fmt.Sprintf("https://x.com/a%d", i))
	}
	ids := add(t, st, store.KindX, handles...)
	col := &Collector{Store: st, Keys: keyring{keys.X: "t"}, Parallel: parallel, PerHost: parallel,
		Kinds: map[store.SourceKind]Kind{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: xLike}}}
	return col, st, c, ids
}

// One account after another: 13 full pages of 7.5 cents, one of what is
// left, and the rest wait for next month, which is no failure.
func TestAPaidAPIStopsWhenItsBudgetIsSpent(t *testing.T) {
	col, st, c, ids := paid(t, 30, 1)
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 14 || res.Failed != 0 {
		t.Errorf("%+v: want 14 accounts read", res)
	}
	var spent int64
	st.Read(func(d *store.Data) { spent = d.SpentIn(store.PaidX, c.now()) })
	if spent != store.Micros {
		t.Errorf("spent %d, want the whole dollar", spent)
	}
	if s := source(st, ids[0]); s.SpentIn(c.now()) != 75_000 {
		t.Errorf("the first account cost %d, want 75000", s.SpentIn(c.now()))
	}
	last := source(st, ids[len(ids)-1])
	if state, _, why := last.HealthAt(c.now()); state != store.HealthWaiting || why != BudgetSpent || last.Errors != 0 {
		t.Errorf("the last account is %s, %q, %d errors", state, why, last.Errors)
	}
}

// What the readers of a paid API hold and spend, from several at once,
// never goes past the month's budget, and each source keeps what it cost.
// Eight readers each hold 20 cents of a dollar, and none spends until all
// eight have held, so they all hold at the same time: without what is
// held set aside, they would spend $1.60.
func TestAPaidAPIReadFromSeveralAtOnceKeepsItsBudget(t *testing.T) {
	const readers, each = 8, 200_000
	var held atomic.Int64
	all := make(chan struct{})
	together := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		got := req.Budget.Hold(each)
		if held.Add(1) == readers {
			close(all)
		}
		<-all
		if got == 0 {
			req.Budget.Spend(0, 0)
			return sources.Result{}, store.ErrOverBudget
		}
		req.Budget.Spend(got, got)
		return sources.Result{Items: []store.Item{item(req.Source.Address, start)}}, nil
	})
	col, st, c, ids := paid(t, readers, readers)
	col.Kinds = Kinds{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: together}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var spent int64
	st.Read(func(d *store.Data) { spent = d.SpentIn(store.PaidX, c.now()) })
	if spent != store.Micros {
		t.Fatalf("spent %d, want the budget of %d and no more", spent, store.Micros)
	}
	var cost int64
	skipped := 0
	for _, id := range ids {
		s := source(st, id)
		cost += s.SpentIn(c.now())
		if _, _, why := s.HealthAt(c.now()); why == BudgetSpent {
			skipped++
		}
	}
	if cost != spent {
		t.Errorf("the sources cost %d together, the month spent %d", cost, spent)
	}
	if res.Found != 5 || skipped != 3 || res.Failed != 0 {
		t.Errorf("%+v with %d skipped: want five read and three waiting", res, skipped)
	}
}

// What a source paid once, an account looked up, is kept apart in the
// month and in the source, so Sources does not reckon the month's end
// from it.
func TestWhatASourcePaidOnceIsKeptApart(t *testing.T) {
	col, st, c, ids := paid(t, 1, 1)
	col.Kinds = Kinds{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		req.Budget.Once(req.Budget.Hold(10_000), 10_000)
		req.Budget.Spend(req.Budget.Hold(5_000), 5_000)
		return sources.Result{}, nil
	})}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	var spent, once int64
	st.Read(func(d *store.Data) { spent, once = d.SpentIn(store.PaidX, c.now()), d.OnceIn(store.PaidX, c.now()) })
	if spent != 15_000 || once != 10_000 {
		t.Errorf("the month spent %d, %d once, want 15000 and 10000", spent, once)
	}
	if s := source(st, ids[0]); s.Spent.Micros != 15_000 || s.Spent.Once != 10_000 {
		t.Errorf("the source spent %+v, want 15000 and 10000 once", s.Spent)
	}
}

// Stopping keeps what was read, and asks a source the stop cut short
// again next time from the same cursor.
func TestAStoppedCollectionKeepsWhatItRead(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindFeed, "first", "cut", "never")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(ctx context.Context, req sources.Request) (sources.Result, error) {
		switch req.Source.Address {
		case "cut":
			stop()
			return sources.Result{}, ctx.Err()
		case "never":
			t.Error("a source was read after the stop")
		}
		return sources.Result{Cursor: "c1", Items: []store.Item{item(req.Source.Address, start)}}, nil
	})}}}
	res, err := col.Collect(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stopped || res.Found != 1 || res.Failed != 0 {
		t.Errorf("%+v: want stopped with the first source's item", res)
	}
	if cut := source(st, ids[1]); len(cut.Health) != 0 || cut.Errors != 0 || cut.Cursor != "" {
		t.Errorf("the source cut short %+v: want nothing kept of it", cut)
	}
	// What the first source gave is in the brief, and its cursor goes
	// on from it, though the brief is written once the reading ends.
	if got := items(t, st, res.Brief); len(got) != 1 || got[0].ID != "first" {
		t.Errorf("the brief holds %+v, want the first source's item", got)
	}
	if first := source(st, ids[0]); first.Cursor != "c1" {
		t.Errorf("the first source kept cursor %q, want c1", first.Cursor)
	}
}

// Everything a collection does, from several goroutines at once: two
// collections, sources added and paused while they read, and the brief
// read. Run under the race detector. Each post lands once.
func TestCollectionsAtTheSameTime(t *testing.T) {
	st, _ := open(t)
	var names []string
	for i := range 20 {
		names = append(names, fmt.Sprintf("s%d", i))
	}
	add(t, st, store.KindFeed, names...)
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: &twoPosts{}}}}
	var wg sync.WaitGroup
	results := make(chan Result, 2)
	for range 2 {
		wg.Go(func() {
			res, err := col.Collect(context.Background(), nil)
			if err != nil {
				t.Error(err)
			}
			results <- res
		})
	}
	wg.Go(func() {
		for i := range 10 {
			_ = st.Update(func(d *store.Data) error {
				d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: fmt.Sprintf("late%d", i), State: store.Paused})
				d.Sources[i].Why = "written while collecting"
				return nil
			})
			if ids, err := st.Briefs(); err == nil && len(ids) > 0 {
				_, _ = st.Brief(ids[0])
			}
		}
	})
	wg.Wait()
	close(results)
	var brief string
	for r := range results {
		brief = r.Brief
	}
	seen := map[string]bool{}
	for _, it := range items(t, st, brief) {
		if seen[it.ID] {
			t.Errorf("%s landed twice", it.ID)
		}
		seen[it.ID] = true
	}
	if len(seen) != 40 {
		t.Errorf("%d items, want 2 from each of 20 sources", len(seen))
	}
}

// twenty is a source with twenty new posts each time it is read.
type twenty struct{ n atomic.Int64 }

func (f *twenty) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	round := f.n.Add(1)
	out := make([]store.Item, 0, 20)
	for i := range 20 {
		out = append(out, item(fmt.Sprintf("%s-%d-%d", req.Source.Address, round, i), start.Add(-time.Duration(i)*time.Minute)))
	}
	return sources.Result{Cursor: "c", Items: out}, nil
}

// What one collection of 40 sources costs the app itself, the sources
// answering at once with twenty new posts each: the writing, the
// deduplication and the brief written whole, in memory. The network is
// not in it.
func BenchmarkACollectionOf40Sources(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		c := &clock{at: start}
		st, err := store.Open(afero.NewMemMapFs(), "/app", c.now)
		if err != nil {
			b.Fatal(err)
		}
		err = st.Update(func(d *store.Data) error {
			for i := range 40 {
				d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: fmt.Sprint("s", i), State: store.Active, Added: start.Add(-48 * time.Hour)})
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
		col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: &twenty{}}}}
		b.StartTimer()
		if res, err := col.Collect(context.Background(), nil); err != nil || res.Found != 800 {
			b.Fatalf("found %d, %v", res.Found, err)
		}
	}
}

// The spec's done-when: no token in the log. An X that answers every call
// with the token it was given, in its words and its headers, leaves the
// token nowhere in the app's folder: not in the source's health, not in
// the brief, not in the decision log.
func TestNoTokenIsWrittenAnywhere(t *testing.T) {
	const token = "x-token-that-must-not-be-written"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Www-Authenticate", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"title":"Unauthorized","detail":"%s is not valid"}`, r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	files := afero.NewMemMapFs()
	c := &clock{at: start}
	st, err := store.Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	add(t, st, store.KindX, "https://x.com/alice", "https://x.com/bob")
	col := &Collector{Store: st, Keys: keyring{keys.X: token}, Kinds: map[store.SourceKind]Kind{
		store.KindX: {Reader: x.Reader{Client: srv.Client(), API: srv.URL}, Key: keys.X, Paid: store.PaidX},
	}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Failed != 2 {
		t.Fatalf("the collection gave %+v, %v, want two failed", res, err)
	}
	if got := source(st, 1).Health; len(got) != 1 || got[0].Error == "" {
		t.Fatalf("the failure was not kept in the health: %+v", got)
	}
	err = afero.Walk(files, "/", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := afero.ReadFile(files, path)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), token) {
			t.Errorf("%s holds the token: %s", path, b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// How the last collection ended is kept, for Collect to say after the
// app starts again.
func TestTheLastCollectionIsKept(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindFeed, "blog")
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: &twoPosts{}}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	var last *store.CollectionEnd
	st.Read(func(d *store.Data) { last = d.Collected })
	if last == nil || !last.At.Equal(start) || last.Sources != 1 || last.Found != 2 || last.Stopped {
		t.Fatalf("the last collection is kept as %+v", last)
	}
}

// Find sources and a collection running at once hold one month of a
// paid API between them, Budgets, so the two never both spend its last.
// The search for where a story started holds 60 cents of a dollar, and
// while it holds them a collection's reader asks for 60 more: it is
// told the month is spent, and the dollar is never passed.
func TestFindingAndACollectionHoldOneMonth(t *testing.T) {
	col, st, c, ids := paid(t, 1, 1)
	col.Budgets = &Budgets{Store: st}
	const each = 600_000
	col.Kinds = Kinds{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		got := req.Budget.Hold(each)
		if got < each {
			req.Budget.Spend(got, 0)
			return sources.Result{}, store.ErrOverBudget
		}
		req.Budget.Spend(got, got)
		return sources.Result{}, nil
	})}}
	origins := Kinds{store.KindExa: {Key: keys.X, Paid: store.PaidX,
		Origins: func(ctx context.Context, _ string, b sources.Budget, _ string, _, _ time.Time, _ []string) ([]sources.Origin, error) {
			held := b.Hold(each)
			if _, err := col.Collect(ctx, nil); err != nil {
				t.Error(err)
			}
			b.Spend(held, held)
			return []sources.Origin{{Link: "https://example.org/a"}}, nil
		}}}
	got, cost, err := origins.Origins(context.Background(), keyring{keys.X: "t"}, col.Budgets, false, "words", start, start, nil)
	if err != nil || len(got) != 1 || cost != each {
		t.Fatalf("origins %v, cost %d, error %v", got, cost, err)
	}
	var spent int64
	st.Read(func(d *store.Data) { spent = d.SpentIn(store.PaidX, c.now()) })
	if spent != each {
		t.Errorf("spent %d, want the search's %d and nothing of the collection", spent, each)
	}
	if _, _, why := source(st, ids[0]).HealthAt(c.now()); why != BudgetSpent {
		t.Errorf("the source says %q, want the month spent", why)
	}
}

// No kind with its key saved can tell where a story started: Find
// sources leaves that way out and asks the others.
func TestOriginsWithoutTheirKeyAskNobody(t *testing.T) {
	st, _ := open(t)
	asked := false
	k := Kinds{store.KindExa: {Key: keys.Exa, Paid: store.PaidExa,
		Origins: func(context.Context, string, sources.Budget, string, time.Time, time.Time, []string) ([]sources.Origin, error) {
			asked = true
			return nil, nil
		}}}
	if _, _, err := k.Origins(context.Background(), keyring{}, &Budgets{Store: st}, false, "words", start, start, nil); !errors.Is(err, ErrNoOrigins) || asked {
		t.Errorf("error %v, asked %v: want ErrNoOrigins and nobody asked", err, asked)
	}
}

// A reader that panics between holding and spending fails its source,
// and what it held goes back to the month, since the app's one holder
// lives as long as the app: the next collection has the whole dollar.
func TestWhatAPanickingReaderHeldGoesBack(t *testing.T) {
	col, st, _, _ := paid(t, 1, 1)
	col.Budgets = &Budgets{Store: st}
	col.Kinds = Kinds{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		req.Budget.Hold(600_000)
		panic("a reader's fault")
	})}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := col.Budgets.of(store.PaidX).hold(store.Micros, false); got != store.Micros {
		t.Errorf("the month holds %d, want the whole dollar back", got)
	}
}

// A source that was read and had nothing new for weeks is well, whatever
// its kind, and never listed under Failing for it, as Tim asked on 24
// December 2026 of three X accounts that had posted nothing.
func TestASourceWithNothingNewIsWell(t *testing.T) {
	st, c := open(t)
	nothing := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Cursor: "seen"}, nil
	})
	series, feed := add(t, st, store.KindData, "series")[0], add(t, st, store.KindFeed, "feed")[0]
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{
		store.KindData: {Reader: nothing, Quiet: true},
		store.KindFeed: {Reader: nothing},
	}}
	c.move(30 * 24 * time.Hour)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{series, feed} {
		src := source(st, id)
		if state, words, why := src.HealthAt(c.now()); state != store.HealthGood || words != "OK" || why != "Nothing new for 32 days" || src.NeedsLook(c.now()) {
			t.Errorf("the %s is %s, %q, %q, a look %v, want OK with nothing to look at", src.Kind, state, words, why, src.NeedsLook(c.now()))
		}
	}
}

// A site that is walked is read with its map and the briefs gone out,
// and its map as the walk left it is kept, after a walk that failed too,
// so the next walk goes elsewhere. A read of it keeps at most Most items,
// the reader's first.
func TestAWalkKeepsItsMapAndItsStrongestFindings(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindData, "site")
	var got []*store.Map
	fail := false
	walker := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		got = append(got, req.Map)
		if want := store.FreshFrom(start); !req.Fresh.Equal(want) {
			t.Errorf("the walk was told news is fresh from %s, want %s", req.Fresh, want)
		}
		m := store.Map{Mapped: req.Briefs, Places: []store.Place{{Kind: "tvl", Name: "Value locked", Visited: true}}}
		if fail {
			m.Places[0].Failed = "down"
			return sources.Result{Map: &m}, errors.New("down")
		}
		var items []store.Item
		for _, id := range []string{"a", "b", "c", "d"} {
			items = append(items, store.Item{ID: "data:" + id, Kind: "finding", Title: id, At: start})
		}
		return sources.Result{Items: items, Map: &m}, nil
	})
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: walker, Quiet: true, Walks: true, Most: 3}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] == nil || got[0].Mapped != -1 {
		t.Fatalf("the reader was given %v", got)
	}
	if res.Found != 3 {
		t.Errorf("%d items kept, want 3", res.Found)
	}
	m, err := st.Map(ids[0])
	if err != nil || m.Mapped != 0 || len(m.Places) != 1 || !m.Places[0].Visited {
		t.Errorf("the map kept is %+v, %v", m, err)
	}
	fail = true
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Mapped != 0 {
		t.Fatalf("the second walk was given %+v", got[1])
	}
	if m, _ := st.Map(ids[0]); m.Places[0].Failed != "down" {
		t.Errorf("the map after a failed walk is %+v", m)
	}
}

// Ethereum's shares a dashboard gave stand on the brief for the judge,
// on a Collect that found no item too, and stay there when the next one
// read none.
func TestTheSharesADashboardGaveStandOnTheBrief(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	add(t, st, store.KindData, "site")
	lending := store.Share{Subject: store.ShareLending, Ethereum: 55, By: "DefiLlama", At: start}
	stable := store.Share{Subject: store.ShareStablecoins, Ethereum: 47, By: "DefiLlama", At: start}
	grown := lending
	grown.Ethereum = 60
	var gives []store.Share
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Quiet: true, Walks: true, Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Shares: gives, Map: &store.Map{}}, nil
	})}}}
	// The second Collect did not get the answer on stablecoins, the third
	// got none.
	for _, c := range []struct{ gives, want []store.Share }{
		{[]store.Share{lending, stable}, []store.Share{lending, stable}},
		{[]store.Share{grown}, []store.Share{grown, stable}},
		{nil, []store.Share{grown, stable}},
	} {
		gives = c.gives
		if _, err := col.Collect(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		briefs, err := st.Briefs()
		if err != nil || len(briefs) != 1 {
			t.Fatalf("%d briefs, %v", len(briefs), err)
		}
		if b, err := st.Brief(briefs[0]); err != nil || !slices.Equal(b.Shares, c.want) {
			t.Errorf("given %+v the brief holds %+v, %v, want %+v", gives, b.Shares, err, c.want)
		}
	}
}

// A site whose walk could not read some of its places says so in its
// row on Sources, with how many, the first three by the names Sources
// gives them and why. One the site says is not there any more is no
// place that failed. Tim asked for it on 21 December 2026.
func TestASiteSaysHowManyOfItsPlacesFailed(t *testing.T) {
	st, c := open(t)
	id := add(t, st, store.KindData, "site")[0]
	var m store.Map
	var walk []sources.Visit
	for _, name := range []string{"Base", "Ink", "Zora", "Mode", "Linea", "Scroll"} {
		p := store.Place{Kind: "fees", Subject: name, Name: name, Visited: true}
		v := sources.Visit{Place: p.Key(), Name: name}
		switch name {
		case "Linea":
		case "Scroll":
			v.Gone = true
		default:
			v.Failed = name + " answered 503."
		}
		m.Places, walk = append(m.Places, p), append(walk, v)
	}
	walker := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Map: &m, Walk: walk}, nil
	})
	col := &Collector{Store: st, Kinds: Kinds{store.KindData: {Reader: walker, Quiet: true, Walks: true, Most: 3,
		PlaceName: func(_ string, p store.Place) string { return "Fees of " + p.Name }}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := source(st, id)
	state, words, why := s.HealthAt(c.now())
	want := "4 of 5 places failed. Fees of Base: Base answered 503. Fees of Ink: Ink answered 503. Fees of Zora: Zora answered 503. And 1 more"
	if state != store.HealthSome || words != "4 failed" || why != want || !s.NeedsLook(c.now()) || res.Failed != 0 {
		t.Errorf("%s, %q, %q, a look %v, %d sources failed: want %q", state, words, why, s.NeedsLook(c.now()), res.Failed, want)
	}
}

// A finding an earlier build linked to the site's front page links to
// the page of what it is about once a walk gives it again, and the
// finding is not written twice.
func TestAFindingReadAgainTakesItsNewPage(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindData, "site")
	page := "https://ethbeat.org"
	walker := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{{ID: "data:a", Kind: "finding", Title: "Starknet", URL: page, At: start}}}, nil
	})
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: walker, Quiet: true, Walks: true, Most: 3}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Found != 1 {
		t.Fatalf("first walk found %d, %v", res.Found, err)
	}
	page = "https://ethbeat.org/scaling/projects/starknet"
	var told Outcome
	if res, err = col.Collect(context.Background(), func(p Progress) { told = p.Last }); err != nil || res.Found != 0 {
		t.Fatalf("second walk found %d, %v", res.Found, err)
	}
	// What the log says of it: one item given, seen before, none new.
	if told.Given != 1 || told.Seen != 1 || told.Found != 0 {
		t.Errorf("the source's outcome is given %d, seen %d, found %d", told.Given, told.Seen, told.Found)
	}
	b, err := st.Brief(res.Brief)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 1 || b.Items[0].URL != page {
		t.Errorf("the brief's items are %+v, want one, linking to %s", b.Items, page)
	}
}

// A link Tim fixed by hand stays as he gave it when a walk gives its
// finding again with a page of its own, issue #119.
func TestAFixedLinkOutlivesTheNextWalk(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindData, "site")
	page := "https://ethbeat.org"
	walker := reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{{ID: "data:a", Kind: "finding", Title: "Starknet", URL: page, At: start}}}, nil
	})
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindData: {Reader: walker, Quiet: true, Walks: true, Most: 3}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Found != 1 {
		t.Fatalf("first walk found %d, %v", res.Found, err)
	}
	mine := "https://ethbeat.org/scaling/projects/starknet?view=fees"
	if err := st.UpdateBrief(res.Brief, func(b *store.Brief) error {
		b.Items[0].URL, b.Items[0].Fixed = mine, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page = "https://ethbeat.org/scaling/projects/starknet"
	if res, err = col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(res.Brief)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 1 || b.Items[0].URL != mine || !b.Items[0].Fixed {
		t.Errorf("the brief's items are %+v, want one, linking to %s as fixed", b.Items, mine)
	}
}

// A Collect pressed before midnight in Berlin that reads past it keeps
// the brief on the day it was pressed, so the brief is not moved to the
// next day, report of 18 December 2026.
func TestACollectOverMidnightKeepsTheBriefOnItsDay(t *testing.T) {
	st, c := open(t)
	// 22:59:30 UTC is 23:59:30 in Berlin, 10 December.
	c.move(time.Date(2026, 12, 10, 22, 59, 30, 0, time.UTC).Sub(start))
	add(t, st, store.KindFeed, "https://example.org/feed")
	late := reader(func(_ context.Context, _ sources.Request) (sources.Result, error) {
		c.move(time.Minute)
		return sources.Result{Items: []store.Item{item("a", c.now())}}, nil
	})
	col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: late}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 1 {
		t.Fatalf("found %d, want the one item read after midnight", res.Found)
	}
	b, err := st.Brief(res.Brief)
	if err != nil {
		t.Fatal(err)
	}
	if day := b.Day().Format(time.DateOnly); day != "2026-12-10" {
		t.Errorf("the brief is on %s, want 2026-12-10, the day Collect was pressed", day)
	}
}

// The sources that took longest in the collections their health keeps
// are read first, so a collection does not end waiting for a slow one
// started last, issue 190. One never read keeps its place.
func TestTheSlowestSourcesAreReadFirst(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindFeed, "https://a.example/feed", "https://b.example/feed", "https://c.example/feed", "https://d.example/feed")
	took := map[int64][]time.Duration{ids[1]: {time.Second, 16 * time.Second}, ids[2]: {2 * time.Second}, ids[3]: {500 * time.Millisecond}}
	if err := st.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			for _, t := range took[s.ID] {
				s.Health = append(s.Health, store.Collection{At: start.Add(-24 * time.Hour), Took: t})
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order []string
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		mu.Lock()
		order = append(order, req.Source.Address)
		mu.Unlock()
		return sources.Result{}, nil
	})}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"https://b.example/feed", "https://c.example/feed", "https://d.example/feed", "https://a.example/feed"}
	if !slices.Equal(order, want) {
		t.Errorf("read %q, want %q", order, want)
	}
}

// A host is asked by at most its share of the readers at once, and the
// readers go on to the sources of other hosts meanwhile, the next in
// order first.
func TestAHostIsAskedByAtMostItsShareAtOnce(t *testing.T) {
	var round []store.Source
	for i := range 6 {
		round = append(round, store.Source{ID: int64(i + 1), Address: fmt.Sprintf("https://x.com/a%d", i)})
	}
	round = append(round, store.Source{ID: 7, Address: "https://github.com/ethereum/EIPs"}, store.Source{ID: 8, Address: "https://www.X.com/b"})
	l := newLine(round, PerHost(8))
	var taken []int64
	for {
		l.mu.Lock()
		s, ok := l.next()
		l.mu.Unlock()
		if !ok {
			break
		}
		taken = append(taken, s.ID)
	}
	if want := []int64{1, 2, 3, 4, 7}; !slices.Equal(taken, want) {
		t.Errorf("took %v at once, want %v: four of x.com and the one of GitHub", taken, want)
	}
	l.done(round[0])
	l.mu.Lock()
	s, ok := l.next()
	l.mu.Unlock()
	if !ok || s.ID != 5 {
		t.Errorf("once one of x.com is read, the next taken is %d, %v, want 5", s.ID, ok)
	}
}

// A Collect holds a host to the sources it may read at once: with one
// for each host, the second source of a host waits for the first to end,
// and a reader goes on to another host meanwhile. Here the first source
// of the host ends only once the other host's source is read, which
// with no room kept for each host would be read after the second.
func TestACollectionWaitsForRoomOnAHost(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindFeed, "https://same.example/one", "https://www.same.example/two", "https://other.example/feed")
	otherRead := make(chan struct{})
	var mu sync.Mutex
	var order []string
	col := &Collector{Store: st, Parallel: 2, PerHost: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.Address == "https://same.example/one" {
			<-otherRead
		}
		mu.Lock()
		order = append(order, req.Source.Address)
		mu.Unlock()
		// Said read only once it is in the order, or the source it lets
		// go may be put there first.
		if req.Source.Address == "https://other.example/feed" {
			close(otherRead)
		}
		return sources.Result{}, nil
	})}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://other.example/feed", "https://same.example/one", "https://www.same.example/two"}; !slices.Equal(order, want) {
		t.Errorf("read %q, want %q", order, want)
	}
}

// How many sources are read at once comes from the machine: one for each
// core the program is given, and half of them at most from one site.
func TestReadersComeFromTheMachine(t *testing.T) {
	if got, want := Parallel(), runtime.GOMAXPROCS(0); got != want {
		t.Errorf("reads %d at once on a machine that gives %d cores", got, want)
	}
	for _, c := range []struct{ parallel, want int }{{12, 6}, {8, 4}, {3, 1}, {1, 1}} {
		if got := PerHost(c.parallel); got != c.want {
			t.Errorf("%d readers: %d a site, want %d", c.parallel, got, c.want)
		}
	}
}

// Issue 563: Collect pressed while Publish sends the brief waits for the
// answer. When the send fails, what it reads goes into the same brief,
// which can still be sent, where a next one was begun over it. Stop ends
// the wait.
func TestACollectionWaitsForTheBriefBeingSent(t *testing.T) {
	for _, stopped := range []bool{false, true} {
		t.Run(fmt.Sprintf("stopped %v", stopped), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st, _ := open(t)
				add(t, st, store.KindFeed, "https://a.example/feed")
				b, err := st.OpenBrief(st.Now())
				if err != nil {
					t.Fatal(err)
				}
				step := func(to string) {
					t.Helper()
					if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = to; return nil }); err != nil {
						t.Fatal(err)
					}
				}
				release, err := st.Hold(b.ID)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
				step(store.StepSending)
				feed := &twoPosts{}
				col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: feed}}}
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				var res Result
				done := make(chan struct{})
				go func() {
					defer close(done)
					res, err = col.Collect(ctx, nil)
				}()
				synctest.Wait()
				if stopped {
					stop()
				} else {
					step(store.StepDraft)
					release()
				}
				<-done
				if err != nil || res.Stopped != stopped {
					t.Fatalf("the collection ended with %v, stopped %v, want no error and stopped %v", err, res.Stopped, stopped)
				}
				ids, err := st.Briefs()
				if err != nil || len(ids) != 1 {
					t.Fatalf("there are the briefs %v, %v, want the one that was not sent alone", ids, err)
				}
				want := 2
				if stopped {
					want = 0
				}
				if got := len(items(t, st, b.ID)); got != want {
					t.Errorf("the brief has %d items, want %d", got, want)
				}
			})
		})
	}
}

// Issue 565: a source that moved keeps its new address with the cursor of
// it. When another source is listed there already the two become one,
// the one that is read.
func TestASourceThatMovedTakesItsNewAddress(t *testing.T) {
	const from, to = "https://github.com/old/client", "https://github.com/new/client"
	for _, c := range []struct {
		name      string
		other     store.SourceState
		wantMoved store.SourceState
		wantOther store.SourceState
	}{
		{"alone", "", store.Active, ""},
		{"onto one that is read", store.Active, store.Removed, store.Active},
		{"onto one suggested", store.Suggested, store.Active, store.Removed},
		{"onto one removed before", store.Removed, store.Active, store.Removed},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, _ := open(t)
			id := add(t, st, store.KindGitHub, from)[0]
			var other int64
			if c.other != "" {
				other = add(t, st, store.KindGitHub, "https://github.com/New/client")[0]
				if err := st.Update(func(d *store.Data) error {
					d.Sources[1].State = c.other
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			mover := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
				if req.Source.Address != from {
					return sources.Result{Cursor: "other"}, nil
				}
				return sources.Result{Cursor: "new", Address: to, Items: []store.Item{item("v2", start.Add(-time.Hour))}}, nil
			})
			var told []string
			col := &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindGitHub: {Reader: mover}}}
			res, err := col.Collect(context.Background(), func(p Progress) {
				if p.Last.Source == id {
					told = append(told, p.Last.Moved)
				}
			})
			if err != nil || res.Found != 1 {
				t.Fatalf("%+v, %v: want its item", res, err)
			}
			if !slices.Contains(told, to) {
				t.Errorf("the log was told %q, want the new address", told)
			}
			got := source(st, id)
			if got.State != c.wantMoved {
				t.Errorf("the source that moved is %q, want %q", got.State, c.wantMoved)
			}
			if got.State == store.Active && (got.Address != to || got.Cursor != "new") {
				t.Errorf("it is at %q with the cursor %q", got.Address, got.Cursor)
			}
			if other != 0 {
				if got := source(st, other).State; got != c.wantOther {
					t.Errorf("the other source is %q, want %q", got, c.wantOther)
				}
			}
		})
	}
}

// Issue 563: Publish pressed while the sources are read. When the send
// fails, what was read goes into the brief with its cursor, and a Stop
// meanwhile does not lose it, since it was paid for. A brief that went
// out takes nothing, and the next collection reads it again.
func TestWhatWasReadWaitsForTheBriefBeingSent(t *testing.T) {
	for _, c := range []struct {
		name    string
		ends    string
		stopped bool
		items   int
		cursor  string
	}{
		{"the send fails", store.StepDraft, false, 2, "v1"},
		{"stopped, and the send fails", store.StepDraft, true, 2, "v1"},
		{"the brief goes out", store.StepSent, false, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st, _ := open(t)
				id := add(t, st, store.KindFeed, "https://a.example/feed")[0]
				b, err := st.OpenBrief(st.Now())
				if err != nil {
					t.Fatal(err)
				}
				step := func(to string) {
					t.Helper()
					if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = to; return nil }); err != nil {
						t.Fatal(err)
					}
				}
				var release func()
				feed := &twoPosts{}
				during := reader(func(ctx context.Context, req sources.Request) (sources.Result, error) {
					var err error
					if release, err = st.Hold(b.ID); err != nil {
						t.Error(err)
					}
					step(store.StepSending)
					return feed.Read(ctx, req)
				})
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				done := make(chan error, 1)
				go func() {
					_, err := (&Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: during}}}).Collect(ctx, nil)
					done <- err
				}()
				synctest.Wait()
				if c.stopped {
					stop()
					synctest.Wait()
				}
				step(c.ends)
				release()
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				if got := len(items(t, st, b.ID)); got != c.items {
					t.Errorf("the brief has %d items, want %d", got, c.items)
				}
				if got := source(st, id).Cursor; got != c.cursor {
					t.Errorf("the source is read to %q, want %q", got, c.cursor)
				}
			})
		})
	}
}

// A fault in what is made of a source after it was read fails that source
// alone, issue 564: the next on its host is read and the app carries on.
// What the read cost and took stays on it, and the app's log hears where
// the fault was.
func TestAFaultAfterASourceWasReadFailsItAlone(t *testing.T) {
	col, st, c, ids := paid(t, 3, 1)
	kind := col.Kinds[store.KindX]
	kind.PlaceName = func(address string, _ store.Place) string {
		if strings.HasSuffix(address, "a0") {
			panic("a site's fault")
		}
		return "a place"
	}
	kind.Reader = reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		held := req.Budget.Hold(40_000)
		req.Budget.Spend(held, 40_000)
		c.move(time.Second)
		at := store.Place{Kind: "page", Subject: "one"}
		return sources.Result{Items: []store.Item{{ID: req.Source.Address, At: c.now()}}, Map: &store.Map{Places: []store.Place{at}}, Walk: []sources.Visit{{Place: at.Key(), Failed: "gone"}}}, nil
	})
	col.Kinds[store.KindX] = kind
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 {
		t.Errorf("%d failed, want one", res.Failed)
	}
	for i, want := range []string{errPanicPlain, "", ""} {
		if h := source(st, ids[i]).Health; len(h) != 1 || h[0].Error != want || h[0].Cost != 40_000 || h[0].Took < time.Second {
			t.Errorf("source %d has %+v, want the error %q, what it cost and what it took", i, h, want)
		}
	}
	if len(res.Faults) != 1 || res.Faults[0].Source != ids[0] || res.Faults[0].Fault.String() != "a site's fault" || !strings.Contains(res.Faults[0].Fault.Stack, "missed") {
		t.Errorf("the log hears of %+v, want the fault, its source and where it was", res.Faults)
	}
}
