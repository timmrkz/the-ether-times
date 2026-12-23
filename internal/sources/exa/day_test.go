package exa

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// web is Exa as its reference says it answers: the pages it lists, the
// best first, published after startPublishedDate, without those whose
// site and path start with one of excludeDomains, at most numResults.
type web struct {
	pages []page
	asked []request
}

type page struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	At    string `json:"publishedDate"`
}

func (w *web) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	var q request
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}
	w.asked = append(w.asked, q)
	from, err := time.Parse(time.RFC3339, q.StartPublishedDate)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}
	found := []page{}
	for _, p := range w.pages {
		at, _ := time.Parse(time.RFC3339, p.At)
		site := strings.TrimPrefix(strings.TrimPrefix(p.URL, "https://"), "www.")
		out := slices.ContainsFunc(q.ExcludeDomains, func(d string) bool { return strings.HasPrefix(site, d) })
		if at.After(from) && !out && len(found) < q.NumResults {
			found = append(found, p)
		}
	}
	_ = json.NewEncoder(rw).Encode(map[string]any{"results": found})
}

// searcher is one source searched again and again, as Collects do, each
// from the cursor the last one left.
type searcher struct {
	t   *testing.T
	web *web
	src store.Source
	url string
	c   *http.Client
}

func newSearcher(t *testing.T, address string) *searcher {
	t.Helper()
	s := &searcher{t: t, web: &web{}, src: store.Source{ID: 6, Kind: store.KindExa, Address: address, State: store.Active}}
	srv := httptest.NewTLSServer(s.web)
	t.Cleanup(srv.Close)
	s.url, s.c = srv.URL, sources.Client()
	s.c.Transport = srv.Client().Transport
	return s
}

// at searches at now, asked from since, and gives the titles found.
func (s *searcher) at(now, since time.Time) []string {
	s.t.Helper()
	res, err := Reader{Client: s.c, API: s.url, Now: func() time.Time { return now }}.Read(context.Background(),
		sources.Request{Source: s.src, Key: "k", Since: since, Budget: &budget{room: store.Micros}})
	if err != nil {
		s.t.Fatal(err)
	}
	s.src.Cursor, s.src.ReadTo = res.Cursor, now
	titles := []string{}
	for _, it := range res.Items {
		titles = append(titles, it.Title)
	}
	return titles
}

func clock(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }

// A page Exa knows only the day of is dated at its first moment, so one
// published after a search comes with the next, though the search found
// newer pages before, issue 507: on the same day, and the day after when
// the brief starts later than the page is dated.
func TestAPageDatedByItsDayAloneComesWithTheNextSearch(t *testing.T) {
	t.Parallel()
	s := newSearcher(t, "Ethereum upgrades")
	s.web.pages = []page{{"https://a.example/fork-date-is-set", "Fork date", "2026-12-08T14:00:00.000Z"}}
	if got := s.at(clock(8, 15), clock(7, 13)); !slices.Equal(got, []string{"Fork date"}) {
		t.Fatalf("the first search found %q", got)
	}
	s.web.pages = append(s.web.pages, page{"https://b.example/audit-of-the-fork", "Audit", "2026-12-08T00:00:00.000Z"})
	if got := s.at(clock(8, 18), clock(7, 13)); !slices.Equal(got, []string{"Audit"}) {
		t.Errorf("the search after the page came found %q, want it alone", got)
	}
	s.web.pages = append(s.web.pages, page{"https://c.example/client-team-ships-it", "Client", "2026-12-08T00:00:00.000Z"})
	if got := s.at(clock(9, 13), clock(8, 18)); !slices.Equal(got, []string{"Client"}) {
		t.Errorf("the search a day later found %q, want the page of the day before alone", got)
	}
	if got := s.at(clock(9, 14), clock(8, 18)); len(got) != 0 {
		t.Errorf("a search with nothing new found %q", got)
	}
}

// The pages a search gave take no place of a new one: Exa answers with
// ten at most, and is asked to leave them out.
func TestPagesFoundBeforeTakeNoPlaceOfANewOne(t *testing.T) {
	t.Parallel()
	s := newSearcher(t, "Ethereum upgrades")
	for n := range Results {
		s.web.pages = append(s.web.pages, page{fmt.Sprintf("https://www.a.example/post/38000%d", n), fmt.Sprintf("Known %d", n), "2026-12-08T10:00:00.000Z"})
	}
	if got := s.at(clock(8, 15), clock(7, 13)); len(got) != Results {
		t.Fatalf("the first search found %d, want %d", len(got), Results)
	}
	s.web.pages = append(s.web.pages, page{"https://b.example/audit-of-the-fork", "Audit", "2026-12-08T00:00:00.000Z"})
	if got := s.at(clock(8, 18), clock(7, 13)); !slices.Equal(got, []string{"Audit"}) {
		t.Errorf("the next search found %q, want the new page alone", got)
	}
}

// More pages of a day than one search takes all come, the best first,
// ten with each search, a new one that Exa puts last among them.
func TestABusyDayComesInParts(t *testing.T) {
	t.Parallel()
	s := newSearcher(t, "Ethereum upgrades")
	for n := range 2*Results + 5 {
		s.web.pages = append(s.web.pages, page{fmt.Sprintf("https://a.example/post/3800%02d", n), fmt.Sprintf("Page %d", n), "2026-12-08T10:00:00.000Z"})
	}
	if got := s.at(clock(8, 15), clock(7, 13)); len(got) != Results || got[0] != "Page 0" {
		t.Fatalf("the first search found %q, want the ten best", got)
	}
	s.web.pages = append(s.web.pages, page{"https://b.example/audit-of-the-fork", "Audit", "2026-12-08T16:00:00.000Z"})
	if got := s.at(clock(8, 17), clock(7, 13)); len(got) != Results || got[0] != "Page 10" {
		t.Errorf("the second search found %q, want the ten after them", got)
	}
	if got := s.at(clock(8, 19), clock(7, 13)); !slices.Equal(got, []string{"Page 20", "Page 21", "Page 22", "Page 23", "Page 24", "Audit"}) {
		t.Errorf("the third search found %q, want the rest, the new page too", got)
	}
}

// Exa leaves out all under a path, so a site's news page, a year, a day
// or a topic a search gave is not left out, and what the site publishes there
// is still found. It is not given twice either. They are nine, since each
// takes one of the ten places again.
func TestASearchNeverLeavesOutAWholeSite(t *testing.T) {
	t.Parallel()
	hubs := []string{"https://a.example", "https://a.example/news", "https://a.example/news/", "https://a.example/news/2026", "https://a.example/news/layer-2",
		"https://a.example/news/real-world-assets", "https://a.example/news/2026-12-08", "https://a.example/?p=1234567", "https://a.example/all-the-news-we-have?page=2"}
	s := newSearcher(t, "Ethereum upgrades")
	for _, u := range hubs {
		s.web.pages = append(s.web.pages, page{u, u, "2026-12-08T10:00:00.000Z"})
	}
	if got := s.at(clock(8, 15), clock(7, 13)); len(got) != len(hubs) {
		t.Fatalf("the first search found %q, want all %d", got, len(hubs))
	}
	s.web.pages = append(s.web.pages, page{"https://a.example/news/layer-2/a-new-rollup-is-live", "Rollup", "2026-12-08T11:00:00.000Z"})
	if got := s.at(clock(8, 18), clock(7, 13)); !slices.Equal(got, []string{"Rollup"}) {
		t.Errorf("the next search found %q, want the new page alone", got)
	}
	if left := s.web.asked[1].ExcludeDomains; len(left) != 0 {
		t.Errorf("Exa was asked to leave out %q, want nothing", left)
	}
}

// What a search is asked for otherwise: its first read brings the news
// of the brief's window alone, and a search of posts on X, each with a
// time of its own, asks from the newest post it gave.
func TestWhereASearchAsksFrom(t *testing.T) {
	t.Parallel()
	news := newSearcher(t, "Ethereum upgrades")
	news.at(clock(8, 15), clock(7, 13))
	if got := news.web.asked[0].StartPublishedDate; got != "2026-12-07T13:00:00.000Z" {
		t.Errorf("the first search asked from %s, want the start of the window", got)
	}
	posts := newSearcher(t, "tweets: Ethereum clients")
	posts.web.pages = []page{{"https://x.com/geth/status/1998000000000000001", "Geth 1.17", "2026-12-08T10:00:00.000Z"}}
	posts.at(clock(8, 15), clock(7, 13))
	posts.at(clock(8, 18), clock(7, 13))
	if q := posts.web.asked[1]; q.StartPublishedDate != "2026-12-08T10:00:00.000Z" || len(q.ExcludeDomains) != 0 {
		t.Errorf("the next search of posts asked from %s and left out %q, want from the post and nothing", q.StartPublishedDate, q.ExcludeDomains)
	}
}

// What a search remembers stays small, whatever it finds, and is
// forgotten with its day.
func TestASearchRemembersOnlyTheDayItAsksFrom(t *testing.T) {
	t.Parallel()
	var c cursor
	var day []store.Item
	for n := range MaxListed + 50 {
		day = append(day, store.Item{URL: fmt.Sprintf("https://a.example/%d", n), At: clock(8, 0).Add(time.Duration(n) * time.Minute)})
	}
	c.Past(clock(8, 10))
	c.add(day)
	if len(c.Listed) != MaxListed || c.has("https://a.example/0") || !c.has(day[len(day)-1].URL) {
		t.Errorf("%d pages kept, want the newest %d", len(c.Listed), MaxListed)
	}
	c.Past(clock(9, 9))
	c.add([]store.Item{{URL: "https://a.example/next", At: clock(9, 9)}})
	if len(readCursor(c.String()).Listed) != 1 {
		t.Errorf("%d pages kept a day later, want the one of that day", len(c.Listed))
	}
}
