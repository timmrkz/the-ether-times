package site

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The pages in testdata were recorded from ethereuminstitutional.org on
// 14 December 2026, with the bodies of their scripts but its structured
// data, their styles and their pictures left out.
//
//go:embed testdata
var testdata embed.FS

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A site's list of articles gives the links to them, in the order the
// page shows them, each once, with the words it was listed with, and
// none of the links to the rest of the site.
func TestTheListGivesItsArticles(t *testing.T) {
	links := Links(fixture(t, "insights.html"), "https://www.ethereuminstitutional.org/insights")
	if len(links) != 10 {
		t.Fatalf("%d links, want the 10 articles listed: %+v", len(links), links)
	}
	for _, l := range links {
		if !strings.HasPrefix(l.URL, "https://www.ethereuminstitutional.org/insights/") {
			t.Errorf("%s is no article under the list", l.URL)
		}
	}
	i := slices.IndexFunc(links, func(l Link) bool { return strings.HasSuffix(l.URL, "/glamsterdam-keeps-january-target") })
	if i < 0 || links[i].Words != "Glamsterdam keeps 26 January mainnet target" {
		t.Errorf("the January article is not listed with its headline: %+v", links)
	}
}

// Only links on the list's own site under its own path are articles:
// not the list itself, another site, a picture or a PDF, and a link
// with a query or a fragment is the same article as without.
func TestOnlyLinksUnderTheListAreArticles(t *testing.T) {
	doc := `<nav><a href="/">Home</a><a href="/about">About</a><a href="/insights">All</a><a href="/insights/">All</a></nav>
<a href="/insights/one">One</a><a href="/insights/one?ref=x#top">One again</a>
<a href="https://ethereuminstitutional.org/insights/two">Two</a>
<a href="https://elsewhere.org/insights/three">Elsewhere</a>
<a href="http://www.example.org/insights/plain">Plain</a>
<a href="/insights/report.pdf">PDF</a><a href="/insights/cover.png">Picture</a><a href="/insights/four.html">Four</a>
<a href="/insightsextra/five">Not under</a><a href="javascript:alert(1)">Script</a>`
	got := Links([]byte(doc), "https://www.example.org/insights")
	want := []Link{
		{URL: "https://www.example.org/insights/one", Words: "One"},
		{URL: "https://www.example.org/insights/four.html", Words: "Four"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := Links([]byte(doc), "https://www.example.org/"); got != nil {
		t.Errorf("the root of a site gave %+v: every page of it is under it", got)
	}
	withWWW := `<a href="https://www.example.org/insights/one">One</a><a href="https://example.org/insights/two">Two</a>`
	if got := Links([]byte(withWWW), "https://example.org/insights"); len(got) != 2 {
		t.Errorf("www. was taken for another site: %+v", got)
	}
}

// site is a site with a list of articles at /insights and the articles
// it is handed, by path, each other article missing. It counts what it
// was asked for.
type site struct {
	*httptest.Server
	mu       sync.Mutex
	list     string
	articles map[string][]byte
	asked    []string
	// stop, when set, is called as stopAt is asked for, as Stop is
	// pressed while that article is read.
	stopAt string
	stop   func()
}

func newSite(t *testing.T, list string, articles map[string][]byte) *site {
	t.Helper()
	s := &site{list: list, articles: articles}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL.Path)
		list := s.list
		if s.stop != nil && r.URL.Path == s.stopAt {
			s.stop()
		}
		s.mu.Unlock()
		if r.URL.Path == "/insights" {
			// The list says which version it is, as many sites do, and
			// answers 304 when asked for the one the app has.
			tag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(list)))
			if r.Header.Get("If-None-Match") == tag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", tag)
			_, _ = w.Write([]byte(list))
			return
		}
		if b, ok := s.articles[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) articlesAsked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.asked), func(p string) bool { return p == "/insights" })
}

func (s *site) read(t *testing.T, src store.Source, since time.Time) sources.Result {
	t.Helper()
	got, err := Reader{Client: s.Client()}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var since = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// A first read takes the articles published since the window opened,
// and leaves out one that does not say when, which is as likely a year
// old. Every article listed is seen from then on. An article's headline
// is the one it was listed with, where its page's title names the site
// too.
func TestAFirstReadTakesOnlyWhatIsDatedNew(t *testing.T) {
	s := newSite(t, string(fixture(t, "insights.html")), map[string][]byte{
		"/insights/glamsterdam-keeps-january-target": fixture(t, "glamsterdam-keeps-january-target.html"),
		"/insights/briefing-issue-02":                fixture(t, "briefing-issue-02.html"),
	})
	got := s.read(t, store.Source{ID: 7, Kind: store.KindSite, Address: s.URL + "/insights"}, since)
	if len(got.Items) != 1 {
		t.Fatalf("%d items, want the one article dated since the window opened: %+v", len(got.Items), got.Items)
	}
	it := got.Items[0]
	if it.Source != 7 || it.Kind != "article" || it.URL != s.URL+"/insights/glamsterdam-keeps-january-target" ||
		!it.At.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) || it.Title != "Glamsterdam keeps 26 January mainnet target" || !strings.Contains(it.Text, "\nWhere Glamsterdam stands\nMainnet confirmed only after Hoodi succeeds and releases ship.\n") {
		t.Errorf("the article was read as %+v", it)
	}
	if n := len(readCursor(got.Cursor).Seen); n != 10 {
		t.Errorf("%d articles seen, want all 10 listed", n)
	}
	if n := len(s.articlesAsked()); n != MaxRead {
		t.Errorf("%d articles asked for, want the newest %d", n, MaxRead)
	}
}

// A later read asks only for the articles new to the list. One that
// does not say when it was published is news all the same, and one the
// site does not give is its link and its headline.
func TestALaterReadTakesWhatIsNewToTheList(t *testing.T) {
	list := `<a href="/insights/old">Old</a><a href="/insights/older">Older</a><a href="/insights/oldest">Oldest</a>`
	s := newSite(t, list, map[string][]byte{"/insights/undated": []byte(`<html><head><title>No date</title></head><body><article>` + strings.Repeat("Words. ", 40) + `</article></body></html>`)})
	src := store.Source{ID: 7, Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	if len(first.Items) != 0 {
		t.Fatalf("a first read of undated articles gave %+v", first.Items)
	}
	s.mu.Lock()
	s.list = `<a href="/insights/undated">Undated</a><a href="/insights/missing">The missing one</a>` + list
	s.asked = nil
	s.mu.Unlock()
	src.Cursor, src.Checked = first.Cursor, since
	got := s.read(t, src, since)
	if asked := s.articlesAsked(); !slices.Equal(asked, []string{"/insights/undated", "/insights/missing"}) {
		t.Errorf("asked for %v, want only the two new articles", asked)
	}
	if len(got.Items) != 2 || got.Items[0].Title != "No date" || !got.Items[0].At.Equal(since) ||
		got.Items[1].Title != "The missing one" || got.Items[1].Text != "" {
		t.Errorf("got %+v, want the undated article at the window's start and the missing one by its headline", got.Items)
	}
}

// A list that changed a lot is read over collections: each read asks
// for at most MaxRead articles, and the rest wait for the next, also
// when the list itself did not change since.
func TestALongListOfNewArticlesIsReadOverCollections(t *testing.T) {
	var list strings.Builder
	list.WriteString(`<a href="/insights/known">Known</a>`)
	s := newSite(t, list.String(), map[string][]byte{})
	src := store.Source{Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	for i := range MaxRead + 5 {
		fmt.Fprintf(&list, `<a href="/insights/new-%d">New %d</a>`, i, i)
	}
	s.mu.Lock()
	s.list, s.asked = list.String(), nil
	s.mu.Unlock()
	src.Cursor, src.Checked = first.Cursor, since
	second := s.read(t, src, since)
	if !second.Left || len(second.Items) != MaxRead || len(s.articlesAsked()) != MaxRead {
		t.Fatalf("%d items from %d asked, left %v, want %d and some left", len(second.Items), len(s.articlesAsked()), second.Left, MaxRead)
	}
	src.Cursor = second.Cursor
	third := s.read(t, src, since)
	if third.Left || len(third.Items) != 5 || third.Items[0].Title != fmt.Sprintf("New %d", MaxRead) {
		t.Errorf("the next read gave %+v, left %v, want the 5 left over and none left", third.Items, third.Left)
	}
}

// An article dated by its day alone came out at some time of that day.
// On the day the window opens it is news, dated no earlier than the
// window, though its day began before it.
func TestAnArticleDatedByItsDayIsNewsAllThatDay(t *testing.T) {
	s := newSite(t, `<a href="/insights/old">An older article of the site</a>`, map[string][]byte{
		"/insights/glamsterdam-keeps-january-target": fixture(t, "glamsterdam-keeps-january-target.html"),
	})
	src := store.Source{Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	s.mu.Lock()
	s.list = `<a href="/insights/glamsterdam-keeps-january-target">Glamsterdam keeps 26 January mainnet target</a>` + s.list
	s.mu.Unlock()
	noon := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	src.Cursor, src.Checked = first.Cursor, noon
	got := s.read(t, src, noon)
	if len(got.Items) != 1 || !got.Items[0].At.Equal(noon) {
		t.Errorf("got %+v, want the article of 11 December at the window's start", got.Items)
	}
	next := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	if late := s.read(t, store.Source{Kind: store.KindSite, Address: src.Address, Cursor: first.Cursor, Checked: next}, next); len(late.Items) != 0 {
		t.Errorf("a window from the next day took %+v", late.Items)
	}
}

// Stop during a read keeps nothing of it: the read fails as stopped,
// so the collection keeps the cursor it had, and Continue reads the
// new articles again.
func TestAStoppedReadSeesNothing(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	s := newSite(t, `<a href="/insights/old">An older article of the site</a>`, nil)
	src := store.Source{Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	s.mu.Lock()
	s.list = `<a href="/insights/new">A new article of the site</a>` + s.list
	s.stopAt, s.stop = "/insights/new", stop
	s.mu.Unlock()
	src.Cursor, src.Checked = first.Cursor, since
	got, err := Reader{Client: s.Client()}.Read(ctx, sources.Request{Source: src, Since: since})
	if !errors.Is(err, context.Canceled) || got.Cursor != "" || len(got.Items) != 0 {
		t.Errorf("a stopped read gave %+v, %v, want it to fail as stopped", got, err)
	}
}

// timeouts is a client that cannot reach the paths in slow in time, as
// a site that stops answering, and reaches the rest through next.
type timeouts struct {
	next http.RoundTripper
	slow map[string]bool
}

func (t timeouts) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.slow[r.URL.Path] {
		return nil, fmt.Errorf("asking %s: %w", r.URL.Path, context.DeadlineExceeded)
	}
	return t.next.RoundTrip(r)
}

// A site that does not answer an article in time is asked for no more
// articles in that read, and the ones not read wait for the next.
func TestASiteThatStopsAnsweringIsAskedNoMore(t *testing.T) {
	s := newSite(t, `<a href="/insights/old">An older article of the site</a>`, nil)
	src := store.Source{Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	s.mu.Lock()
	s.list = `<a href="/insights/a">The first new article here</a><a href="/insights/b">The second new article here</a>` + s.list
	s.asked = nil
	s.mu.Unlock()
	client := *s.Client()
	client.Transport = timeouts{next: client.Transport, slow: map[string]bool{"/insights/a": true}}
	src.Cursor, src.Checked = first.Cursor, since
	got, err := Reader{Client: &client}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil || !got.Left || len(got.Items) != 0 || len(s.articlesAsked()) != 0 {
		t.Fatalf("got %+v, left %v, %v, asked %v: want nothing asked after the article that timed out, and both left", got.Items, got.Left, err, s.articlesAsked())
	}
	src.Cursor = got.Cursor
	again := s.read(t, src, since)
	if len(again.Items) != 2 {
		t.Errorf("the next read gave %+v, want both new articles", again.Items)
	}
}

// A site that moved its articles lists none seen before. What it lists
// is read as on a first read, so a year of undated articles is not
// taken for news.
func TestASiteThatMovedItsArticlesIsReadAsNew(t *testing.T) {
	s := newSite(t, `<a href="/insights/a">A</a><a href="/insights/b">B</a>`, map[string][]byte{})
	src := store.Source{Kind: store.KindSite, Address: s.URL + "/insights"}
	first := s.read(t, src, since)
	s.mu.Lock()
	s.list = `<a href="/insights/2026/a">A</a><a href="/insights/2026/b">B</a>`
	s.mu.Unlock()
	src.Cursor, src.Checked = first.Cursor, since
	if got := s.read(t, src, since); len(got.Items) != 0 || len(readCursor(got.Cursor).Seen) != 2 {
		t.Errorf("a moved list gave %+v, seen %v", got.Items, readCursor(got.Cursor).Seen)
	}
}

// A list that no longer links to any article fails its read, so its row
// on Sources says so.
func TestAListWithNoArticlesFails(t *testing.T) {
	s := newSite(t, `<a href="/about">About</a>`, nil)
	_, err := Reader{Client: s.Client()}.Read(context.Background(), sources.Request{Source: store.Source{Address: s.URL + "/insights"}, Since: since})
	if !errors.Is(err, ErrNoArticles) {
		t.Errorf("got %v, want ErrNoArticles", err)
	}
}

// A page is a site's list when it links to three articles under it or
// more, and is not the root of its site.
func TestAListIsToldApartByAskingIt(t *testing.T) {
	s := newSite(t, string(fixture(t, "insights.html")), nil)
	ctx := context.Background()
	if got, err := Probe(ctx, s.Client(), s.URL+"/insights/?tab=all#top"); err != nil || got != s.URL+"/insights" {
		t.Errorf("the list gave %q, %v", got, err)
	}
	if got, err := Probe(ctx, s.Client(), s.URL+"/"); err != nil || got != "" {
		t.Errorf("the root of the site gave %q, %v", got, err)
	}
	few := newSite(t, `<a href="/insights/a">The first of two articles</a><a href="/insights/b">The second of two articles</a>`, nil)
	if got, err := Probe(ctx, few.Client(), few.URL+"/insights"); err != nil || got != "" {
		t.Errorf("a page with two articles gave %q, %v", got, err)
	}
	// polymarket.com/crypto links to its sections under it, each in a
	// word or two, and to no article.
	menu := newSite(t, `<a href="/insights/daily">Daily</a><a href="/insights/ethereum">Ethereum</a><a href="/insights/up-down">Up / Down</a><a href="/insights/hit-price">Hit Price</a>`, nil)
	if got, err := Probe(ctx, menu.Client(), menu.URL+"/insights"); err != nil || got != "" {
		t.Errorf("a menu of sections gave %q, %v", got, err)
	}
	if _, err := Probe(ctx, s.Client(), s.URL+"/gone"); err == nil {
		t.Error("a page that is not there gave no error")
	}
}

func TestPage(t *testing.T) {
	a := "https://www.ethereuminstitutional.org/insights"
	if got := Page(a); got != a {
		t.Errorf("page %q", got)
	}
}

func FuzzLinks(f *testing.F) {
	f.Add(string(fixture(f, "insights.html")))
	f.Add(`<a href="/insights/a">x<a href="/insights/b">y</a></a><a href="/insights/../a">z`)
	f.Fuzz(func(t *testing.T, doc string) {
		links := Links([]byte(doc), "https://example.org/insights")
		if len(links) > MaxLinks {
			t.Fatalf("%d links", len(links))
		}
		seen := map[string]bool{}
		for _, l := range links {
			if seen[l.URL] || !strings.HasPrefix(l.URL, "https://example.org/insights/") || strings.ContainsAny(l.URL, "?#") {
				t.Fatalf("link %q", l.URL)
			}
			seen[l.URL] = true
			if len([]rune(l.Words)) > sources.MaxTitle || strings.ContainsAny(l.Words, "\n\r\x00") {
				t.Fatalf("words %q", l.Words)
			}
		}
	})
}

// BenchmarkLinks reads the links of the recorded list, the work a read
// does before it asks for any article.
func BenchmarkLinks(b *testing.B) {
	doc := fixture(b, "insights.html")
	for b.Loop() {
		Links(doc, "https://www.ethereuminstitutional.org/insights")
	}
}
