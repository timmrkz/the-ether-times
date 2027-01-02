package collect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// theWeb is the pages there are, by their links, and how often each was asked for.
type theWeb struct {
	mu    sync.Mutex
	pages map[string]string
	fails map[string]error
	asked []string
	// on, when set, is called for each page before it answers.
	on func(ctx context.Context, link string) error
}

func (w *theWeb) look(ctx context.Context, link string) (store.Linked, error) {
	w.mu.Lock()
	w.asked = append(w.asked, link)
	text, err, on := w.pages[link], w.fails[link], w.on
	w.mu.Unlock()
	if on != nil {
		if err := on(ctx, link); err != nil {
			return store.Linked{}, err
		}
	}
	return store.Linked{URL: link, Uncut: text}, err
}

// take gives what was asked for since it was called last, in order of the links.
func (w *theWeb) take() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := slices.Sorted(slices.Values(w.asked))
	w.asked = nil
	return out
}

var (
	wholeText = article()
	startText = sources.Cut(wholeText, sources.MaxText)
)

// article is a long one that never says the same twice.
func article() string {
	var b strings.Builder
	for i := range 800 {
		fmt.Fprintf(&b, "Its word number %d. ", i)
	}
	return b.String() + "Its last words."
}

// cutBrief is a brief of the day at, with an article cut at each of links.
func cutBrief(t *testing.T, st *store.Store, at time.Time, links ...string) string {
	t.Helper()
	b, err := st.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, l := range links {
			b.Items = append(b.Items, store.Item{ID: "id of " + l, Kind: "article", URL: l, Text: startText})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b.ID
}

func keptWhole(t *testing.T, st *store.Store, brief string) []string {
	t.Helper()
	texts, err := st.Texts(brief)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range texts {
		if x.Text == wholeText {
			out = append(out, x.Link)
		}
	}
	slices.Sort(out)
	return out
}

func rereadTo(st *store.Store) (at store.Reread) {
	st.Read(func(d *store.Data) { at = d.Reread })
	return at
}

// The user chose on 2 January 2027 to have what was cut fetched again, whole. An
// article, a page a link led to and one research read are, each once. A short text
// and one whose whole stands there already are not asked for.
func TestWhatWasCutIsReadAgainWhole(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	const a, linked, read, had, short, plainHTTP = "https://a.example/1", "https://b.example/2", "https://c.example/3", "https://d.example/4", "https://e.example/5", "http://f.example/6"
	id := cutBrief(t, st, start, a, had, plainHTTP)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "s", URL: short, Text: "A summary…", Linked: []store.Linked{{URL: linked, Followed: true, Text: sources.Cut(wholeText, sources.MaxLinked)}}})
		b.Stories = append(b.Stories, store.Story{ID: "story", Items: []string{"s"}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPages(id, "story", []store.ResearchPage{{Link: read, Text: sources.Cut(wholeText, 3000)}, {Link: a, Text: sources.Cut(wholeText, 3000)}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddTexts(id, []store.Text{{Of: "id of " + had, Kind: "article", Link: had, Text: wholeText}}); err != nil {
		t.Fatal(err)
	}
	web := &theWeb{pages: map[string]string{a: wholeText, linked: wholeText, read: wholeText}}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 3)
	if got.Read != 3 || got.Unread != 0 || got.Failed != "" {
		t.Errorf("it read %+v, want 3 pages", got)
	}
	if asked, want := web.take(), []string{a, linked, read}; !slices.Equal(asked, want) {
		t.Errorf("it asked for %v, want %v", asked, want)
	}
	if kept, want := keptWhole(t, st, id), []string{a, linked, read, had}; !slices.Equal(kept, want) {
		t.Errorf("the brief has %v whole, want %v", kept, want)
	}
}

// days makes n collections a day each of one page, and gives what each day asked for.
func (w *theWeb) days(col *Collector, c *clock, n, aDay int) (out [][]string) {
	for range n {
		var day []string
		for range aDay {
			col.reread(context.Background(), sources.NewRoom(0, c.now), 1)
			day = append(day, w.take()...)
		}
		out = append(out, day)
		c.move(rereadEvery)
	}
	return out
}

// The newest brief comes first and each collection carries on where the last
// stopped. What did not come back is asked for once a day, and after three days
// that brought nothing never again.
func TestReadingAgainCarriesOnAndEnds(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	const old, gone, teaser, newest = "https://a.example/old", "https://b.example/gone", "https://c.example/teaser", "https://d.example/new"
	cutBrief(t, st, start.Add(-24*time.Hour), old, gone)
	cutBrief(t, st, start, teaser, newest)
	web := &theWeb{pages: map[string]string{old: wholeText, newest: wholeText, teaser: "Subscribe to read on."}, fails: map[string]error{gone: sources.ErrMissing}}
	col := &Collector{Store: st, Look: web.look}
	left := []string{teaser, gone}
	got := web.days(col, c, 6, 5)
	if want := [][]string{{teaser, newest, old, gone}, left, left, left, nil, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("it asked for\n%v, want\n%v", got, want)
	}
}

// A site that takes only so many requests a collection still gives all it has, over
// more days: a pass that brought something is never the last.
func TestABusySiteGivesAllItHasInTheEnd(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	var links []string
	pages := map[string]string{}
	for i := range 12 {
		l := fmt.Sprintf("https://busy.example/%02d", i)
		links, pages[l] = append(links, l), wholeText
	}
	id := cutBrief(t, st, start, links...)
	answered := 0
	web := &theWeb{pages: pages, on: func(context.Context, string) error {
		if answered++; answered > 2 {
			return plain{"the site takes no more requests for now", sources.ErrLimited}
		}
		return nil
	}}
	col := &Collector{Store: st, Look: web.look}
	for range 6 + RereadsIdle {
		answered = 0
		col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 1)
		if n := len(web.take()); n > 2+refusedMost {
			t.Errorf("it asked %d times, want no more once the site refused %d", n, refusedMost)
		}
		c.move(rereadEvery)
	}
	if kept := keptWhole(t, st, id); !slices.Equal(kept, links) {
		t.Errorf("%d are whole, want %d", len(kept), len(links))
	}
}

// A longer page is no article by its length: a front page, or the start of it among
// other stories, is not kept, and is asked for again.
func TestAnotherPageIsNotKeptForTheArticle(t *testing.T) {
	t.Parallel()
	st, c := open(t)
	const front, teaser, moved = "https://a.example/1", "https://b.example/2", "https://c.example/3"
	id := cutBrief(t, st, start, front, teaser, moved)
	others := strings.Repeat("Read our other stories of today about many other things. ", 200)
	web := &theWeb{pages: map[string]string{front: others, teaser: sources.Cut(wholeText, 300) + others, moved: others + "# " + wholeText}}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 2)
	texts, err := st.Texts(id)
	if err != nil || got.Read != 1 || got.Unread != 2 || len(texts) != 1 || texts[0].Link != moved {
		t.Errorf("it gives %+v and keeps %d texts, %v, want %s alone", got, len(texts), err, moved)
	}
	web.take()
	c.move(rereadEvery)
	col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 2)
	if asked := web.take(); !slices.Equal(asked, []string{front, teaser}) {
		t.Errorf("the next day it asked for %v", asked)
	}
}

// badDisk cannot read the file unread, nor write the file unwritten.
type badDisk struct {
	afero.Fs
	unread, unwritten string
}

var errDisk = errors.New("the disk has a bad day")

func (d *badDisk) Open(name string) (afero.File, error) {
	if name == d.unread {
		return nil, errDisk
	}
	return d.Fs.Open(name)
}

func (d *badDisk) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if name == d.unwritten {
		return nil, errDisk
	}
	return d.Fs.OpenFile(name, flag, perm)
}

// A brief that is damaged, or whose texts cannot be read or written, holds up none
// of the others, and one collection looks through no more than briefsReread.
func TestABriefThatCannotBeReadHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	files := &badDisk{Fs: afero.NewMemMapFs()}
	c := &clock{at: start}
	st, err := store.Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	var ids, links []string
	for i := range briefsReread + 1 {
		l := fmt.Sprintf("https://a.example/%d", i)
		links = append(links, l)
		ids = append(ids, cutBrief(t, st, start.Add(time.Duration(i)*24*time.Hour), l))
	}
	n := len(ids)
	if err := afero.WriteFile(files, "/app/briefs/"+ids[n-1]+"/brief.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	files.unread = "/app/briefs/" + ids[n-2] + "/" + store.TextsFile
	files.unwritten = "/app/briefs/" + ids[n-3] + "/" + store.TextsFile
	web := &theWeb{pages: map[string]string{}}
	for _, l := range links {
		web.pages[l] = wholeText
	}
	col := &Collector{Store: st, Look: web.look}
	first := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 1)
	if asked, want := web.take(), links[1:n-2]; !slices.Equal(asked, want) || first.Read != 2 || first.Unread != 1 || first.Failed == "" {
		t.Errorf("it asked for %v and says %+v, want %v, two of them kept, and why not the third", asked, first, want)
	}
	col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 1)
	if asked := web.take(); !slices.Equal(asked, links[:1]) {
		t.Errorf("the next asked for %v, want the oldest brief's", asked)
	}
}

// One collection reads no more than MostReread, and two of one site at once.
func TestReadingAgainHoldsToItsMost(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	var links []string
	pages := map[string]string{}
	for i := range MostReread + 20 {
		l := fmt.Sprintf("https://one.example/%03d", i)
		links, pages[l] = append(links, l), wholeText
	}
	id := cutBrief(t, st, start, links...)
	var mu sync.Mutex
	now, most := 0, 0
	both := make(chan struct{})
	web := &theWeb{pages: pages, on: func(context.Context, string) error {
		mu.Lock()
		now++
		if now > most {
			most = now
			if most == rereadPerHost {
				close(both)
			}
		}
		mu.Unlock()
		<-both
		mu.Lock()
		now--
		mu.Unlock()
		return nil
	}}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 8)
	if got.Read != MostReread || most != rereadPerHost {
		t.Errorf("it read %d, %d at once of one site, want %d and %d", got.Read, most, MostReread, rereadPerHost)
	}
	if got = col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 8); got.Read != 20 {
		t.Errorf("the next read %d, want the 20 left", got.Read)
	}
	if kept := keptWhole(t, st, id); !slices.Equal(kept, links) {
		t.Errorf("%d are whole, want %d", len(kept), len(links))
	}
}

// A site that refused twice is asked for none of the rest in that collection, and
// the pages of others are.
func TestASiteThatRefusesIsLeftAlone(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	links := []string{"https://no.example/1", "https://no.example/2", "https://no.example/3", "https://no.example/4", "https://yes.example/1"}
	cutBrief(t, st, start, links...)
	web := &theWeb{pages: map[string]string{links[4]: wholeText}, fails: map[string]error{}}
	for _, l := range links[:4] {
		web.fails[l] = plain{"the site answered 403 Forbidden", sources.ErrRefused}
	}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 1)
	if asked, want := web.take(), []string{links[0], links[1], links[4]}; !slices.Equal(asked, want) || got.Read != 1 || got.Unread != 4 {
		t.Errorf("it asked for %v and %+v, want %v, 1 read and 4 not", asked, got, want)
	}
}

// A collection ends with its sources and waits for no page that was cut. The one
// that hung does not stand in the way of the next collection's.
func TestACollectionWaitsForNoPageReadAgain(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	const hangs, next = "https://a.example/hangs", "https://a.example/next"
	id := cutBrief(t, st, start, hangs, next)
	add(t, st, store.KindFeed, "https://blog.example/feed")
	began := make(chan struct{}, 2)
	web := &theWeb{pages: map[string]string{next: wholeText}, on: func(ctx context.Context, link string) error {
		defer func() { began <- struct{}{} }()
		if link != hangs {
			return nil
		}
		began <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}}
	col := &Collector{Store: st, Look: web.look, PerHost: 1, Kinds: Kinds{store.KindFeed: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
		<-began
		return sources.Result{}, nil
	})}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Brief != id || res.Reread.Read != 0 || res.Reread.Unread != 1 {
		t.Fatalf("%+v, %v: want the page that hung not read", res, err)
	}
	<-began
	if res, err = col.Collect(context.Background(), nil); err != nil || res.Reread.Read != 1 {
		t.Errorf("the next collection gives %+v, %v, want the page after it", res.Reread, err)
	}
}

// Stop leaves the page being read for the next collection.
func TestAStopLeavesWhatWasCutForTheNext(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	cutBrief(t, st, start, "https://a.example/1")
	ctx, stop := context.WithCancel(context.Background())
	web := &theWeb{on: func(ctx context.Context, _ string) error { stop(); return ctx.Err() }}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(ctx, sources.NewRoom(time.Minute, st.Now), 1)
	if at := rereadTo(st); got.Unread != 0 || at.Brief == "" || at.After != "" {
		t.Errorf("a stop gave %+v and stands at %+v, want the page left", got, at)
	}
}

// A page that brings out a fault of the app's own is one that cannot be read, and
// the fault is told.
func TestAFaultInAPageReadAgainIsTold(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	cutBrief(t, st, start, "https://a.example/1", "https://b.example/2")
	web := &theWeb{pages: map[string]string{"https://b.example/2": wholeText}, on: func(_ context.Context, link string) error {
		if strings.HasSuffix(link, "1") {
			panic("a page nobody thought of")
		}
		return nil
	}}
	col := &Collector{Store: st, Look: web.look}
	got := col.reread(context.Background(), sources.NewRoom(time.Minute, st.Now), 1)
	if got.Read != 1 || got.Unread != 1 || len(got.faults) != 1 {
		t.Errorf("it gives %+v, want one read, one not and the fault", got)
	}
}
