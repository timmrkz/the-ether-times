package feed

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Feeds written in the shapes their sites use: the Ethereum Foundation's
// blog, a Substack, GitHub's releases in Atom, and an old feed in
// Latin-1. Written by hand, since the sites are not reachable from where
// the tests are written, and read here from the test binary, not the
// disk.
//
//go:embed testdata
var testdata embed.FS

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The window of the brief the fixtures are read for.
var since = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// server serves doc with an ETag and answers 304 to a request that sends
// it back, and counts the documents it sent whole.
type server struct {
	*httptest.Server
	sent int
}

func serve(t *testing.T, doc []byte, etag string) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if etag != "" && r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		s.sent++
		_, _ = w.Write(doc)
	}))
	t.Cleanup(s.Close)
	return s
}

// client is the client the app gives a reader, trusting the test server.
func (s *server) client() *http.Client {
	c := sources.Client()
	c.Transport = s.Client().Transport
	return c
}

func source(s *server) store.Source {
	return store.Source{ID: 7, Kind: store.KindFeed, Address: s.URL + "/en/feed.xml", State: store.Active}
}

func titles(items []store.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

func TestTheFirstReadGivesThePostsOfTheWindow(t *testing.T) {
	s := serve(t, fixture(t, "ef-blog.rss"), `"v1"`)
	res, err := Reader{Client: s.client()}.Read(context.Background(), sources.Request{Source: source(s), Since: since})
	if err != nil {
		t.Fatal(err)
	}
	got := titles(res.Items)
	want := []string{"Fusaka Mainnet Announcement", "Allocation Update: Q3 2026"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("titles %q, want %q: the post from October is before the window and the javascript: link is no page", got, want)
	}
	first := res.Items[0]
	if first.Source != 7 || first.Kind != "article" || first.Author != "EF Protocol Support" {
		t.Errorf("item %+v: want source 7, kind article, author EF Protocol Support", first)
	}
	if !first.At.Equal(time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)) {
		t.Errorf("at %v, want 8 December 14:00 UTC", first.At)
	}
	if first.Text != "The Fusaka network upgrade activates on mainnet at epoch 411392." {
		t.Errorf("text %q: want the words without the tags and without the script", first.Text)
	}
	if res.Items[1].URL != s.URL+"/2026/12/02/allocation-update-q3-2026" {
		t.Errorf("a link written from the site's root is %q, want it made whole against the feed's address", res.Items[1].URL)
	}
	if res.Items[1].Text != "Grants of the third quarter & what they fund." {
		t.Errorf("text %q: want the entity read", res.Items[1].Text)
	}
	if res.Cursor != `{"etag":"\"v1\""}` || res.Unchanged {
		t.Errorf("cursor %q, unchanged %v: want the ETag kept to send next time", res.Cursor, res.Unchanged)
	}
}

// The spec's done-when: a 304 costs nothing, and a second collection
// finds nothing new.
func TestASecondReadOfAnUnchangedFeedReadsNothing(t *testing.T) {
	s := serve(t, fixture(t, "ef-blog.rss"), `"v1"`)
	r := Reader{Client: s.client()}
	src := source(s)
	first, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	src.Cursor = first.Cursor
	second, err := r.Read(context.Background(), sources.Request{Source: src, Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if !second.Unchanged || len(second.Items) != 0 || second.Cursor != first.Cursor {
		t.Errorf("second read %+v: want unchanged, no items and the same cursor", second)
	}
	if s.sent != 1 {
		t.Errorf("the feed was sent whole %d times, want once", s.sent)
	}
}

func TestAFeedWithoutAnETagIsReadWholeEachTime(t *testing.T) {
	s := serve(t, fixture(t, "substack.rss"), "")
	res, err := Reader{Client: s.client()}.Read(context.Background(), sources.Request{Source: source(s), Since: since})
	if err != nil {
		t.Fatal(err)
	}
	if res.Cursor != "" || len(res.Items) != 1 {
		t.Fatalf("got %+v: want one item and no cursor", res)
	}
	it := res.Items[0]
	if it.Author != "Anthony Sassano" || it.Text != "The gas limit went to 60M this week. Blob fees stayed low." {
		t.Errorf("item %+v: want the author from dc:creator and the text of content:encoded, plain", it)
	}
}

func TestParse(t *testing.T) {
	base, _ := url.Parse("https://example.org/feed.xml")
	t.Run("Atom", func(t *testing.T) {
		items, err := Parse(fixture(t, "releases.atom"), base, since)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 {
			t.Fatalf("%d items, want 1", len(items))
		}
		it := items[0]
		if it.URL != "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.2" || it.Title != "Bucharest Rotor (v1.17.2)" ||
			it.Text != "Geth v1.17.2 is a maintenance release." || it.Author != "fjl" {
			t.Errorf("item %+v", it)
		}
	})
	t.Run("Latin-1", func(t *testing.T) {
		items, err := Parse(fixture(t, "latin1.rss"), base, since)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].Title != "Café des développeurs" {
			t.Errorf("items %+v: want the title read from Latin-1", items)
		}
	})
	t.Run("the same post has the same ID every time", func(t *testing.T) {
		a, _ := Parse(fixture(t, "ef-blog.rss"), base, since)
		b, _ := Parse(fixture(t, "ef-blog.rss"), base, since)
		if a[0].ID != b[0].ID || a[0].ID == a[1].ID || !strings.HasPrefix(a[0].ID, "feed:") {
			t.Errorf("IDs %q, %q and %q", a[0].ID, b[0].ID, a[1].ID)
		}
	})
	t.Run("a page that is no feed", func(t *testing.T) {
		if _, err := Parse([]byte("<!doctype html><html><body>Hello</body></html>"), base, since); err == nil {
			t.Error("an HTML page was read as a feed")
		}
	})
	t.Run("an encoding the app does not read", func(t *testing.T) {
		doc := `<?xml version="1.0" encoding="KOI8-R"?><rss><channel><item><title>x</title><link>https://a.b/c</link></item></channel></rss>`
		if _, err := Parse([]byte(doc), base, since); err == nil {
			t.Error("a feed in KOI8-R was read")
		}
	})
}

// The address a source names is checked before anything is sent.
func TestOnlyAnHTTPSAddressIsRead(t *testing.T) {
	for _, address := range []string{"http://example.org/feed.xml", "file:///etc/passwd", "feed.xml", "https://"} {
		src := store.Source{Kind: store.KindFeed, Address: address}
		if _, err := (Reader{Client: http.DefaultClient}).Read(context.Background(), sources.Request{Source: src}); err == nil {
			t.Errorf("%q was read", address)
		}
	}
}

// Untrusted bytes: whatever a feed says, the items are pages on the web
// with plain text of a bounded length.
func FuzzParse(f *testing.F) {
	for _, name := range []string{"ef-blog.rss", "substack.rss", "releases.atom", "latin1.rss"} {
		b, err := testdata.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	base, _ := url.Parse("https://example.org/feed.xml")
	f.Fuzz(func(t *testing.T, doc []byte) {
		items, err := Parse(doc, base, since)
		if err != nil {
			return
		}
		if len(items) > MaxEntries {
			t.Fatalf("%d items, more than %d", len(items), MaxEntries)
		}
		for _, it := range items {
			u, err := url.Parse(it.URL)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				t.Fatalf("link %q is no page on the web", it.URL)
			}
			for _, s := range []string{it.Title, it.Text, it.Author} {
				if !utf8.ValidString(s) || strings.ContainsAny(s, "\n\r\t") {
					t.Fatalf("%q is not one line of text", s)
				}
			}
			if utf8.RuneCountInString(it.Text) > sources.MaxText || utf8.RuneCountInString(it.Title) > sources.MaxTitle {
				t.Fatalf("text of %d runes or title of %d", utf8.RuneCountInString(it.Text), utf8.RuneCountInString(it.Title))
			}
			if it.At.Before(since) {
				t.Fatalf("an item from %v, before the window", it.At)
			}
		}
	})
}
