package forum

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A forum's latest topics and two of its topics, in the shapes Discourse
// answers with, written by hand, since the forums are not reachable from
// where the tests are written.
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

// The start of the brief's window the tests read for.
var since = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// forum serves the list with an ETag, answers 304 when it comes back,
// and serves the topics, counting what it was asked.
type forum struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
}

func serve(t testing.TB) *forum {
	t.Helper()
	f := &forum{}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.URL.Path)
		f.mu.Unlock()
		switch r.URL.Path {
		case "/latest.json", "/c/sharding/7.json":
			if r.Header.Get("If-None-Match") == `"l1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"l1"`)
			_, _ = w.Write(fixture(t, "latest.json"))
		case "/t/24117.json":
			_, _ = w.Write(fixture(t, "topic-24117.json"))
		case "/t/24120.json":
			_, _ = w.Write(fixture(t, "topic-24120.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *forum) client() *http.Client {
	c := sources.Client()
	c.Transport = f.Client().Transport
	return c
}

func (f *forum) source(path string) store.Source {
	return store.Source{ID: 3, Kind: store.KindForum, Address: f.URL + path, State: store.Active}
}

func TestTheFirstReadGivesTheTopicsStartedInTheWindow(t *testing.T) {
	f := serve(t)
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: f.source(""), Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("%d items, want the two topics started in December, not the pinned one or the old one with a reply", len(res.Items))
	}
	a, b := res.Items[0], res.Items[1]
	if a.Title != "PeerDAS: lowering the custody requirement & what it costs" || a.Author != "Dankrad Feist" || a.Kind != "topic" || a.Source != 3 {
		t.Errorf("first item %+v", a)
	}
	if a.URL != f.URL+"/t/peerdas-lowering-the-custody-requirement/24117" {
		t.Errorf("link %q", a.URL)
	}
	if a.Text != "We propose lowering the custody requirement to 4 columns.\ncustody = 4\nDetails below." {
		t.Errorf("text %q: want the first post's words, not a reply", a.Text)
	}
	if b.Author != "potuz" || !b.At.Equal(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("second item %+v: want the username when there is no name", b)
	}
	if a.ID == b.ID || !strings.HasPrefix(a.ID, "forum:") {
		t.Errorf("IDs %q and %q", a.ID, b.ID)
	}
}

// The spec's done-when: a 304 costs nothing, and a second collection
// finds nothing new, even when the list changed because of a reply.
func TestASecondReadFindsNothingNew(t *testing.T) {
	f := serve(t)
	r := Reader{Client: f.client()}
	src := f.source("")
	first, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	src.Cursor = first.Cursor
	second, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil || !second.Unchanged || len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("second read %+v, %v: want a 304 and the same cursor", second, err)
	}
	// The list changed, by a reply to an old topic: read, and nothing new.
	src.Cursor = strings.Replace(first.Cursor, `\"l1\"`, `\"l0\"`, 1)
	third, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil || third.Unchanged || len(third.Items) != 0 {
		t.Errorf("third read %+v, %v: want the list read and no topic new", third, err)
	}
	topics := 0
	for _, p := range f.asked {
		if strings.HasPrefix(p, "/t/") {
			topics++
		}
	}
	if topics != 2 {
		t.Errorf("the topics were fetched %d times, want once each", topics)
	}
}

func TestACategoryIsReadByItsOwnList(t *testing.T) {
	f := serve(t)
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: f.source("/c/sharding/7"), Since: since})
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("%+v, %v", res, err)
	}
	if f.asked[0] != "/c/sharding/7.json" {
		t.Errorf("asked %v first, want the category's list", f.asked[0])
	}
}

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"https://ethresear.ch":                         "https://ethresear.ch/latest.json",
		"https://ethresear.ch/":                        "https://ethresear.ch/latest.json",
		"https://ethresear.ch/latest":                  "https://ethresear.ch/latest.json",
		"https://ethereum-magicians.org/c/eips/5":      "https://ethereum-magicians.org/c/eips/5.json",
		"https://ethereum-magicians.org/c/eips/5.json": "https://ethereum-magicians.org/c/eips/5.json",
	} {
		_, got, err := Addresses(in)
		if err != nil || got != want {
			t.Errorf("%s gave %s, %v: want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"http://ethresear.ch", "ethresear.ch", "https://user@ethresear.ch", "javascript:alert(1)"} {
		if _, _, err := Addresses(bad); err == nil {
			t.Errorf("%q was taken as a forum", bad)
		}
	}
}

func TestATopicWhosePostCannotBeReadKeepsItsTitle(t *testing.T) {
	f := &forum{}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest.json" {
			_, _ = w.Write(fixture(t, "latest.json"))
			return
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	t.Cleanup(f.Close)
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: f.source(""), Since: since})
	if err != nil || len(res.Items) != 2 || res.Items[0].Text != "" || res.Items[0].Title == "" {
		t.Errorf("%+v, %v", res, err)
	}
}

func TestParseLatestRefusesWhatIsNoForum(t *testing.T) {
	base, _ := url.Parse("https://ethresear.ch")
	for _, doc := range []string{"<html></html>", "{}", `{"topic_list":7}`, "null"} {
		if _, err := ParseLatest([]byte(doc), base, since); err == nil {
			t.Errorf("%q was read as a forum", doc)
		}
	}
}

// Untrusted bytes: whatever a forum says, the topics are pages of the
// forum itself with plain text of a bounded length, from after the
// cursor, at most MaxTopics of them.
func FuzzParseLatest(f *testing.F) {
	f.Add(fixture(f, "latest.json"))
	f.Add([]byte(`{"topic_list":{"topics":[{"id":1,"title":"a","slug":"../../x","created_at":"2026-12-09T00:00:00Z"}]}}`))
	base, _ := url.Parse("https://ethresear.ch")
	f.Fuzz(func(t *testing.T, doc []byte) {
		topics, err := ParseLatest(doc, base, since)
		if err != nil {
			return
		}
		if len(topics) > MaxTopics {
			t.Fatalf("%d topics", len(topics))
		}
		for _, tp := range topics {
			it := tp.Item
			u, err := url.Parse(it.URL)
			// A topic's page is /t/slug/id: a slug of dots would climb
			// out of /t/ or drop a part.
			if err != nil || u.Host != "ethresear.ch" || !strings.HasPrefix(u.Path, "/t/") || strings.Count(u.Path, "/") != 3 || len(it.URL) > sources.MaxLink {
				t.Fatalf("link %q is no topic of the forum", it.URL)
			}
			if !it.At.After(since) || it.Title == "" || !utf8.ValidString(it.Title+it.Author+it.Text) {
				t.Fatalf("item %+v", it)
			}
			if utf8.RuneCountInString(it.Title) > sources.MaxTitle || utf8.RuneCountInString(it.Text) > sources.MaxText {
				t.Fatalf("title of %d runes", utf8.RuneCountInString(it.Title))
			}
		}
	})
}

func FuzzParseTopic(f *testing.F) {
	f.Add(fixture(f, "topic-24117.json"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		first, err := ParseTopic(doc)
		if err != nil {
			return
		}
		if !utf8.ValidString(first.Text+first.Author) || utf8.RuneCountInString(first.Text) > sources.MaxUncut || strings.ContainsAny(first.Text, "\r\t") || strings.ContainsAny(first.Author, "\n\r\t") {
			t.Fatalf("first post %+v", first)
		}
	})
}

// A forum is known by the address of one of its own feeds, as the forum
// or the category it is of, and nothing else is taken for one.
func TestRecognise(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://research.lido.fi/posts.rss":      "https://research.lido.fi",
		"https://gov.uniswap.org/latest.rss":      "https://gov.uniswap.org",
		"https://Forum.Morpho.org/c/morpho/5.rss": "https://forum.morpho.org/c/morpho/5",
		"https://blog.lido.fi/rss/":               "",
		"https://example.org/feed.rss":            "",
		"https://example.org/c/.rss":              "",
		"http://research.lido.fi/posts.rss":       "",
		"https://user@research.lido.fi/posts.rss": "",
		"research.lido.fi/posts.rss":              "",
	} {
		if got, err := Recognise(in); err != nil || got != want {
			t.Errorf("Recognise(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

// pages serves a forum's list by creation, a page from each fixture in
// turn, and counts what it was asked, the topics of the list too.
func pages(t *testing.T, fixtures ...string) (*forum, *[]string) {
	t.Helper()
	f := &forum{}
	var lists []string
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.asked = append(f.asked, r.URL.Path)
		if r.URL.Path != "/latest.json" {
			http.NotFound(w, r)
			return
		}
		lists = append(lists, r.URL.RawQuery)
		if r.URL.Query().Get("order") != "created" {
			http.Error(w, "not by creation", http.StatusBadRequest)
			return
		}
		page := 0
		if p := r.URL.Query().Get("page"); p != "" {
			page = int(p[0] - '0')
		}
		if page >= len(fixtures) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"p1"`)
		_, _ = w.Write(fixture(t, fixtures[page]))
	}))
	t.Cleanup(f.Close)
	return f, &lists
}

// A busy forum with more new topics than one page holds loses none of
// them: the list is asked by when each topic started, and page after
// page until one reaches back to the cursor, issue 217. Asked by
// activity, replies to old topics pushed a new one off the only page.
func TestABusyForumIsReadBackToTheCursor(t *testing.T) {
	f, lists := pages(t, "created-0.json", "created-1.json")
	src := f.source("")
	src.Cursor = sources.Cursor{After: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}.String()
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range res.Items {
		titles = append(titles, it.Title)
	}
	want := []string{"Topic 102", "Topic 103", "Topic 104", "Topic 105"}
	if strings.Join(titles, ",") != strings.Join(want, ",") {
		t.Errorf("topics %q, want %q: each new one once, oldest first, none from before the cursor", titles, want)
	}
	if got := strings.Join(*lists, " "); got != "order=created order=created&page=1" {
		t.Errorf("asked the list %q, want two pages by creation and no further than the cursor", got)
	}
	if c := sources.ParseCursor(res.Cursor); !c.After.Equal(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("cursor after %v, want the newest topic read", c.After)
	}
}

// An urgent topic pinned the day it is posted comes in like any other, and
// once, and one pinned for years does not. Left out while it was pinned, it
// was too old to be read by the day it was unpinned, issue 568.
func TestANewPinnedTopicComesIn(t *testing.T) {
	f, _ := pages(t, "created-pinned.json")
	src := f.source("")
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || res.Items[0].Title != "Topic 105" || res.Items[1].Title != "Emergency: withdrawals are paused" {
		t.Fatalf("got %+v, want the topic of the day and the one pinned that day, not the one of 2025", res.Items)
	}
	src.Cursor = res.Cursor
	if again, err := (Reader{Client: f.client()}).Read(context.Background(), sources.Request{Source: src, Since: since}); err != nil || len(again.Items) != 0 {
		t.Errorf("a second read gave %+v, %v, want nothing new", again.Items, err)
	}
}

// More new topics than one read fetches the first posts of leave the
// rest for the next collection, which then reads the list again rather
// than hear it is unchanged and wait for the forum to change.
func TestTopicsLeftForTheNextReadAreNotHiddenByThe304(t *testing.T) {
	f, _ := pages(t, "created-many.json")
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: f.source(""), Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != MaxTopics || !res.Left {
		t.Fatalf("%d items, left %v, want %d and one left", len(res.Items), res.Left, MaxTopics)
	}
	if c := sources.ParseCursor(res.Cursor); c.Validators != (sources.Validators{}) {
		t.Errorf("cursor %q keeps the list's ETag, so the topic left over would wait on a 304", res.Cursor)
	}
}

// A forum that answers every page with the first ends the read at its
// second page, rather than keep Collect reading for ever.
func TestAForumThatIgnoresThePageEndsTheRead(t *testing.T) {
	f, lists := pages(t, "created-0.json", "created-0.json", "created-0.json")
	src := f.source("")
	src.Cursor = sources.Cursor{After: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}.String()
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 || len(*lists) != 2 {
		t.Errorf("%d items from %d pages, want the 3 topics once, from 2 pages", len(res.Items), len(*lists))
	}
}

// A read of a forum whose new topics fit on one page, the usual day,
// which asks the list once and each new topic's first post.
func BenchmarkReadForum(b *testing.B) {
	f := serve(b)
	r := Reader{Client: f.client()}
	for b.Loop() {
		if _, err := r.Read(context.Background(), sources.Request{Source: f.source(""), Since: since}); err != nil {
			b.Fatal(err)
		}
	}
}

// A forum that gives far more than usual is read only as far as its
// cut-off: the newest topics are kept, the cursor moves to the newest,
// no further page is asked, and the list's ETag stays, since the rest is
// skipped for good and nothing waits for the next read.
func TestABurstOnAForumKeepsTheNewest(t *testing.T) {
	f, lists := pages(t, "created-0.json", "created-1.json")
	src := f.source("")
	src.Cursor = sources.Cursor{After: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}.String()
	res, err := Reader{Client: f.client()}.Read(context.Background(), sources.Request{Source: src, Since: since, Most: 2})
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range res.Items {
		titles = append(titles, it.Title)
	}
	if got := strings.Join(titles, ","); got != "Topic 104,Topic 105" || !res.More {
		t.Errorf("topics %q, more %v: want the two newest and more", got, res.More)
	}
	if got := strings.Join(*lists, " "); got != "order=created" {
		t.Errorf("asked the list %q, want only its first page", got)
	}
	c := sources.ParseCursor(res.Cursor)
	if !c.After.Equal(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)) || c.Validators == (sources.Validators{}) {
		t.Errorf("cursor %q, want after the newest topic, with the list's ETag", res.Cursor)
	}
}
