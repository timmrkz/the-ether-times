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

func serve(t *testing.T) *forum {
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
	if a.Text != "We propose lowering the custody requirement to 4 columns. custody = 4 Details below." {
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
		if !utf8.ValidString(first.Text+first.Author) || utf8.RuneCountInString(first.Text) > sources.MaxText || strings.ContainsAny(first.Text+first.Author, "\n\r\t") {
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
