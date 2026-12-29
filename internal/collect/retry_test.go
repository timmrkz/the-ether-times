package collect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"ethertimes/engine/trace/tracetest"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// down is what Fetch says of a source down for a moment, a 503, which
// may pass.
var down = func() error {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	_, err := sources.Fetch(context.Background(), srv.Client(), sources.Call{Address: srv.URL + "/feed"})
	return err
}()

// asked counts how often each source was read, and answers as its
// function says on each ask, counted from 1.
type asked struct {
	mu     sync.Mutex
	asks   map[string]int
	order  []string
	answer func(address string, ask int) (sources.Result, error)
}

func (a *asked) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	a.mu.Lock()
	if a.asks == nil {
		a.asks = map[string]int{}
	}
	a.asks[req.Source.Address]++
	n := a.asks[req.Source.Address]
	a.order = append(a.order, req.Source.Address)
	a.mu.Unlock()
	return a.answer(req.Source.Address, n)
}

// waited keeps what the collection waited, and waits for none of it.
type waited struct {
	mu sync.Mutex
	d  []time.Duration
}

func (w *waited) wait(_ context.Context, d time.Duration) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.d = append(w.d, d)
	return nil
}

// Tim, 17 December 2026: a source that fails is queued to be asked
// again later in the same collection, with a little time in between. A
// site busy for a moment answers on a later ask, one that has no such
// page is not asked again, since it says the same a second later, and a
// source down for good is asked once per wait more and then fails.
func TestASourceThatFailsForAMomentIsAskedAgainLater(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindFeed, "busy", "gone", "fine", "down")
	r := &asked{answer: func(address string, ask int) (sources.Result, error) {
		switch {
		case address == "busy" && ask == 1, address == "down":
			return sources.Result{}, down
		case address == "gone":
			return sources.Result{}, fmt.Errorf("etherworld.co: %w, 404 Not Found", sources.ErrMissing)
		}
		return sources.Result{Cursor: "v1", Items: []store.Item{item(address+"-a", start)}}, nil
	}}
	w := &waited{}
	col := &Collector{Store: st, Parallel: 1, Wait: w.wait, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: r}}}
	var told []Progress
	ctx, spans := tracetest.On(context.Background(), st.Now)
	res, err := col.Collect(ctx, func(p Progress) { told = append(told, p) })
	if err != nil {
		t.Fatal(err)
	}
	// Each ask and each wait is timed, with which source it was.
	if got, want := spans.Tree(), `read the briefs before
read a source failed source=1 kind=feed try=1 found=0
read a source failed source=2 kind=feed try=1 found=0
read a source source=3 kind=feed try=1 found=1
read a source failed source=4 kind=feed try=1 found=0
save what was read
wait to ask again sources=2
read a source source=1 kind=feed try=2 found=1
read a source failed source=4 kind=feed try=2 found=0
save what was read
wait to ask again sources=1
read a source failed source=4 kind=feed try=3 found=0
save what was read
save what was read
forget old items
`; got != want {
		t.Errorf("the spans are\n%s\nwant\n%s", got, want)
	}
	if want := map[string]int{"busy": 2, "gone": 1, "fine": 1, "down": 3}; !sameCounts(r.asks, want) {
		t.Errorf("asked %v, want %v", r.asks, want)
	}
	// Every source is read once before any is asked again.
	if !slices.Equal(r.order[:4], []string{"busy", "gone", "fine", "down"}) {
		t.Errorf("asked in the order %v, want each once first", r.order)
	}
	if !slices.Equal(w.d, Waits) {
		t.Errorf("waited %v, want %v", w.d, Waits)
	}
	if res.Found != 2 || res.Failed != 2 || res.Sources != 4 || res.Stopped {
		t.Errorf("%+v: want busy and fine found, gone and down failed", res)
	}
	// One line of health a collection, however often it was asked: the
	// busy source is well, and the one down for good failed once.
	if s := source(st, ids[0]); len(s.Health) != 1 || s.Health[0].Error != "" || s.Health[0].Found != 1 || s.Cursor != "v1" || s.Errors != 0 {
		t.Errorf("busy after the collection %+v", s)
	}
	if s := source(st, ids[3]); len(s.Health) != 1 || s.Health[0].Error == "" || s.Errors != 1 {
		t.Errorf("down after the collection %+v", s)
	}
	tries := map[int64]int{}
	for _, p := range told[1:] {
		tries[p.Last.Source] = p.Last.Tries
	}
	if want := map[int64]int{ids[0]: 2, ids[1]: 1, ids[2]: 1, ids[3]: 3}; !sameCounts(tries, want) {
		t.Errorf("told tries %v, want %v", tries, want)
	}
	if last := told[len(told)-1]; last.Done != 4 || last.Total != 4 {
		t.Errorf("the last step %+v, want 4 of 4", last)
	}
}

// A collection where nothing fails waits for nothing.
func TestACollectionWhereNothingFailsWaitsForNothing(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindFeed, "a", "b")
	w := &waited{}
	col := &Collector{Store: st, Wait: w.wait, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: &twoPosts{}}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(w.d) != 0 {
		t.Errorf("waited %v", w.d)
	}
}

// More sources failing at once than MostRetried is the Mac's connection,
// so only MostRetried of them are asked again, the first that failed.
func TestNoMoreThanMostRetriedSourcesAreAskedAgain(t *testing.T) {
	st, _ := open(t)
	var addresses []string
	for i := range MostRetried + 2 {
		addresses = append(addresses, fmt.Sprintf("s%02d", i))
	}
	add(t, st, store.KindFeed, addresses...)
	r := &asked{answer: func(string, int) (sources.Result, error) { return sources.Result{}, down }}
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: r}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range addresses {
		want := 1 + len(Waits)
		if i >= MostRetried {
			want = 1
		}
		if r.asks[a] != want {
			t.Errorf("%s asked %d times, want %d", a, r.asks[a], want)
		}
	}
	if res.Failed != len(addresses) {
		t.Errorf("%+v: want every source failed", res)
	}
}

// A stop while the collection waits ends it there: what was read is
// kept, and a source waiting to be asked again keeps no failure, so the
// next collection asks it from the same cursor.
func TestAStopWhileWaitingKeepsWhatWasRead(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindFeed, "busy", "fine")
	r := &asked{answer: func(address string, _ int) (sources.Result, error) {
		if address == "busy" {
			return sources.Result{}, down
		}
		return sources.Result{Items: []store.Item{item("f", start)}}, nil
	}}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: r}},
		Wait: func(ctx context.Context, _ time.Duration) error { stop(); return ctx.Err() }}
	res, err := col.Collect(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stopped || res.Found != 1 || r.asks["busy"] != 1 {
		t.Errorf("%+v, busy asked %d times: want stopped with fine's item", res, r.asks["busy"])
	}
	if s := source(st, ids[0]); len(s.Health) != 0 || s.Errors != 0 {
		t.Errorf("busy after the stop %+v, want nothing kept", s)
	}
}

// A source of a paid kind, whose read may have spent, or of a kind that
// walks, whose failed places its map keeps, is never asked again, and
// one that failed in a way that will not pass is not either, nor one that
// fails in every read its health keeps, since that is no moment.
func TestOnlyAFreeReadThatMayPassIsAskedAgain(t *testing.T) {
	col := &Collector{Kinds: Kinds{
		store.KindFeed: {}, store.KindX: {Paid: "x"}, store.KindData: {Walks: true},
	}}
	feed := store.Source{ID: 1, Kind: store.KindFeed}
	for _, c := range []struct {
		name string
		src  store.Source
		r    read
		try  int
		want bool
	}{
		{"a feed that could not be reached", feed, read{err: down}, 0, true},
		{"a feed asked as often as there are waits", feed, read{err: down}, len(Waits), false},
		{"a feed with no such page", feed, read{err: sources.ErrMissing}, 0, false},
		{"a feed none of whose reads was whole", store.Source{ID: 4, Kind: store.KindFeed, Health: slices.Repeat([]store.Collection{{Error: "503"}}, store.KeptCollections)}, read{err: down}, 0, false},
		{"a feed that answered", feed, read{}, 0, false},
		{"a paid source", store.Source{ID: 2, Kind: store.KindX}, read{err: down}, 0, false},
		{"a source that walks", store.Source{ID: 3, Kind: store.KindData}, read{err: down}, 0, false},
	} {
		p := &pass{left: MostRetried}
		if got := col.again(context.Background(), p, c.src, c.r, c.try); got != c.want {
			t.Errorf("%s: asked again %v, want %v", c.name, got, c.want)
		}
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if col.again(stopped, &pass{left: MostRetried}, feed, read{err: down}, 0) {
		t.Error("a stopped collection asks again")
	}
}

func sameCounts[K comparable](got, want map[K]int) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

// Sources read side by side fail and are asked again side by side, each
// kept once, as the window's steps say.
func TestSourcesReadSideBySideAreAskedAgainSideBySide(t *testing.T) {
	st, _ := open(t)
	var addresses []string
	for i := range 12 {
		addresses = append(addresses, fmt.Sprintf("s%02d", i))
	}
	ids := add(t, st, store.KindFeed, addresses...)
	r := &asked{answer: func(address string, ask int) (sources.Result, error) {
		// Every other source fails on its first ask, and one fails on
		// its second too.
		n := int(address[2] - '0')
		if ask == 1 && n%2 == 0 || address == "s04" && ask == 2 {
			return sources.Result{}, down
		}
		return sources.Result{Items: []store.Item{item(address, start)}}, nil
	}}
	w := &waited{}
	var mu sync.Mutex
	steps := map[int64]int{}
	col := &Collector{Store: st, Parallel: 4, Wait: w.wait, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: r}}}
	res, err := col.Collect(context.Background(), func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		if p.Last.Source != 0 {
			steps[p.Last.Source] = p.Last.Tries
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 12 || res.Failed != 0 || len(items(t, st, res.Brief)) != 12 {
		t.Errorf("%+v: want every source found", res)
	}
	if !slices.Equal(w.d, Waits) {
		t.Errorf("waited %v, want %v", w.d, Waits)
	}
	for i, id := range ids {
		want := 1
		switch {
		case addresses[i] == "s04":
			want = 3
		case i%2 == 0:
			want = 2
		}
		if steps[id] != want || r.asks[addresses[i]] != want {
			t.Errorf("%s: told %d tries, asked %d times, want %d", addresses[i], steps[id], r.asks[addresses[i]], want)
		}
		if s := source(st, id); len(s.Health) != 1 || s.Health[0].Error != "" {
			t.Errorf("%s health %+v, want one line, well", addresses[i], s.Health)
		}
	}
}
