package feed

import (
	"context"
	"embed"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
		items, err := Parse(fixture(t, "releases.atom"), base, since, since)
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
		items, err := Parse(fixture(t, "latin1.rss"), base, since, since)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].Title != "Café des développeurs" {
			t.Errorf("items %+v: want the title read from Latin-1", items)
		}
	})
	t.Run("the same post has the same ID every time", func(t *testing.T) {
		a, _ := Parse(fixture(t, "ef-blog.rss"), base, since, since)
		b, _ := Parse(fixture(t, "ef-blog.rss"), base, since, since)
		if a[0].ID != b[0].ID || a[0].ID == a[1].ID || !strings.HasPrefix(a[0].ID, "feed:") {
			t.Errorf("IDs %q, %q and %q", a[0].ID, b[0].ID, a[1].ID)
		}
	})
	t.Run("a page that is no feed", func(t *testing.T) {
		if _, err := Parse([]byte("<!doctype html><html><body>Hello</body></html>"), base, since, since); err == nil {
			t.Error("an HTML page was read as a feed")
		}
	})
	t.Run("an encoding the app does not read", func(t *testing.T) {
		doc := `<?xml version="1.0" encoding="KOI8-R"?><rss><channel><item><title>x</title><link>https://a.b/c</link></item></channel></rss>`
		if _, err := Parse([]byte(doc), base, since, since); err == nil {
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
	f.Add(rssOf(`<title>a</title><link>https://wire.example/a</link><pubDate>Mon, 14 Dec 2026 10:00:00 GMT</pubDate><description><![CDATA[<a href="https://client.example/v2">out</a> <a href="/tag/eth">own</a> <a href="https://client.example/v2">again</a>]]></description>`))
	base, _ := url.Parse("https://example.org/feed.xml")
	f.Fuzz(func(t *testing.T, doc []byte) {
		items, err := Parse(doc, base, since, since)
		if err != nil {
			return
		}
		if len(items) > MaxEntries {
			t.Fatalf("%d items, more than %d", len(items), MaxEntries)
		}
		for _, it := range items {
			u, err := url.Parse(it.URL)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(it.URL) > sources.MaxLink {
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
			if it.Title == "" && it.Text == "" {
				t.Fatal("an item with neither a title nor a text")
			}
			// The links kept lead off the item's own site, each a page on
			// the web, once, and no more than MaxLinks of them.
			if len(it.Links) > MaxLinks {
				t.Fatalf("%d links, more than %d", len(it.Links), MaxLinks)
			}
			own, _ := url.Parse(it.URL)
			for i, link := range it.Links {
				u, err := url.Parse(link)
				if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(link) > sources.MaxLink {
					t.Fatalf("link %q is no page on the web", link)
				}
				if sources.Site(u.Hostname()) == sources.Site(own.Hostname()) {
					t.Fatalf("link %q is on the item's own site, %s", link, it.URL)
				}
				if slices.Contains(it.Links[:i], link) {
					t.Fatalf("link %q kept twice", link)
				}
			}
		}
	})
}

// rss is a feed of the items given, each written as the inside of an
// <item>, and atomFeed the same for Atom's <entry>.
func rssOf(items ...string) []byte {
	return []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>t</title><item>` +
		strings.Join(items, "</item><item>") + `</item></channel></rss>`)
}

func atomOf(entries ...string) []byte {
	return []byte(`<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>t</title><entry>` +
		strings.Join(entries, "</entry><entry>") + `</entry></feed>`)
}

// One rule of Parse a case, each made to fail when the rule is taken out.
func TestEveryRuleOfParse(t *testing.T) {
	base, _ := url.Parse("https://blog.example.org/feed.xml")
	other, _ := url.Parse("https://news.example.com/rss")
	dated := "<pubDate>Tue, 08 Dec 2026 14:00:00 +0000</pubDate>"
	one := func(t *testing.T, doc []byte) store.Item {
		t.Helper()
		items, err := Parse(doc, base, since, since)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 {
			t.Fatalf("%d items, want 1", len(items))
		}
		return items[0]
	}

	t.Run("an article keeps the links of its text that lead off its site, once each", func(t *testing.T) {
		content := `<description><![CDATA[<p>As <a href="https://www.github.com/client/node/releases/tag/v2?utm_source=x">the release</a> says,
<a href="/tag/eth">ETH</a> <a href="https://blog.example.org/older">before</a> <a href="https://github.com/client/node/releases/tag/v2">again</a>
<a href="mailto:a@b.c">mail</a> <a href="https://ethresear.ch/t/1">the post</a></p>]]></description>`
		it := one(t, rssOf("<title>A</title><link>https://blog.example.org/a</link>"+dated+content))
		want := []string{"https://github.com/client/node/releases/tag/v2", "https://ethresear.ch/t/1"}
		if !slices.Equal(it.Links, want) {
			t.Errorf("links %q, want %q", it.Links, want)
		}
	})
	t.Run("a reply in a forum's topic is left out, its first post kept", func(t *testing.T) {
		// A forum's feed of posts, research.lido.fi/posts.rss, gives
		// every reply with its topic's title, so a new reply to Welcome
		// to Lido DAO came as news, and a topic came again each day it
		// was talked about, report of 18 December 2026.
		forum, _ := url.Parse("https://research.lido.fi/posts.rss")
		doc := rssOf(
			"<title>Welcome to Lido DAO</title><link>https://research.lido.fi/t/welcome-to-lido-dao/7?page=2#post_52</link>"+dated,
			"<title>Request for compensation</title><link>https://research.lido.fi/t/request-for-compensation/12323#post_1</link>"+dated,
			"<title>Request for compensation</title><link>https://research.lido.fi/t/request-for-compensation/12323#post_2</link>"+dated,
			"<title>An article</title><link>https://blog.example.org/a#post_2</link>"+dated,
		)
		items, err := Parse(doc, forum, since, since)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range items {
			got = append(got, it.URL)
		}
		want := []string{"https://research.lido.fi/t/request-for-compensation/12323#post_1", "https://blog.example.org/a#post_2"}
		if !slices.Equal(got, want) {
			t.Errorf("items %q, want only the topic's first post and the article", got)
		}
	})
	t.Run("a post whose link changes keeps the ID its guid gives", func(t *testing.T) {
		a := one(t, rssOf("<title>A</title><guid>post-7</guid><link>https://blog.example.org/a</link>"+dated))
		b := one(t, rssOf("<title>A</title><guid>post-7</guid><link>https://blog.example.org/a?utm=x</link>"+dated))
		if a.ID != b.ID {
			t.Errorf("IDs %q and %q: the same guid is the same post", a.ID, b.ID)
		}
	})
	t.Run("the same short guid in two feeds is two posts", func(t *testing.T) {
		doc := rssOf("<title>A</title><guid>42</guid><link>https://x.org/a</link>" + dated)
		a, _ := Parse(doc, base, since, since)
		b, _ := Parse(doc, other, since, since)
		if len(a) != 1 || len(b) != 1 || a[0].ID == b[0].ID {
			t.Errorf("items %+v and %+v: want two IDs", a, b)
		}
	})
	t.Run("a post without a guid is named by its link", func(t *testing.T) {
		a := one(t, rssOf("<title>A</title><link>https://blog.example.org/a</link>"+dated))
		b := one(t, rssOf("<title>B</title><link>https://blog.example.org/b</link>"+dated))
		if a.ID == b.ID {
			t.Errorf("two links gave one ID %q", a.ID)
		}
	})
	t.Run("Atom's alternate link, not its enclosure", func(t *testing.T) {
		it := one(t, atomOf(`<title>A</title><id>x</id><updated>2026-12-08T10:00:00Z</updated>`+
			`<link rel="enclosure" href="https://cdn.example.org/a.mp3"/><link rel="alternate" href="https://blog.example.org/a"/>`))
		if it.URL != "https://blog.example.org/a" {
			t.Errorf("link %q, want the alternate one", it.URL)
		}
	})
	t.Run("Atom's published, not when it was last updated", func(t *testing.T) {
		it := one(t, atomOf(`<title>A</title><id>x</id><link href="https://blog.example.org/a"/>`+
			`<published>2026-12-02T10:00:00Z</published><updated>2026-12-08T10:00:00Z</updated>`))
		if !it.At.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("at %v, want when it was published", it.At)
		}
	})
	t.Run("at most MaxEntries posts", func(t *testing.T) {
		var entries []string
		for i := range MaxEntries + 5 {
			entries = append(entries, fmt.Sprintf("<title>%d</title><link>https://blog.example.org/%d</link>%s", i, i, dated))
		}
		items, err := Parse(rssOf(entries...), base, since, since)
		if err != nil || len(items) != MaxEntries {
			t.Errorf("%d items, %v: want %d", len(items), err, MaxEntries)
		}
	})
	t.Run("an undated post is dated as asked, or left out on a first read", func(t *testing.T) {
		doc := rssOf("<title>A</title><link>https://blog.example.org/a</link>")
		later := since.Add(time.Hour)
		items, _ := Parse(doc, base, since, later)
		if len(items) != 1 || !items[0].At.Equal(later) {
			t.Errorf("items %+v: want one dated %v", items, later)
		}
		if items, _ := Parse(doc, base, since, time.Time{}); len(items) != 0 {
			t.Errorf("items %+v on a first read: an undated post may be a year old", items)
		}
	})
	t.Run("a post with neither a title nor a text is left out", func(t *testing.T) {
		items, _ := Parse(rssOf("<title> </title><link>https://blog.example.org/a</link>"+dated), base, since, since)
		if len(items) != 0 {
			t.Errorf("items %+v", items)
		}
	})
	t.Run("Atom's xhtml title and content", func(t *testing.T) {
		it := one(t, atomOf(`<title type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml">Fusaka <b>ships</b></div></title>`+
			`<id>x</id><link href="https://blog.example.org/a"/><updated>2026-12-08T10:00:00Z</updated>`+
			`<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>It is <em>live</em>.</p></div></content>`))
		if it.Title != "Fusaka ships" || it.Text != "It is live." {
			t.Errorf("title %q, text %q", it.Title, it.Text)
		}
	})
	t.Run("an RSS description written as tags", func(t *testing.T) {
		it := one(t, rssOf("<title>A</title><link>https://blog.example.org/a</link>"+dated+"<description><p>Blob <b>fees</b> fell.</p></description>"))
		if it.Text != "Blob fees fell." {
			t.Errorf("text %q", it.Text)
		}
	})
	t.Run("an author's email address is left out", func(t *testing.T) {
		for author, want := range map[string]string{
			"alice@example.org (Alice)": "Alice",
			"Alice <alice@example.org>": "Alice",
			"alice@example.org":         "",
			"EF Protocol Support":       "EF Protocol Support",
		} {
			it := one(t, rssOf("<title>A</title><link>https://blog.example.org/a</link>"+dated+"<author>"+html.EscapeString(author)+"</author>"))
			if it.Author != want {
				t.Errorf("author %q gave %q, want %q", author, it.Author, want)
			}
		}
	})
	t.Run("a link too long is no page", func(t *testing.T) {
		long := "https://blog.example.org/" + strings.Repeat("a", sources.MaxLink)
		items, _ := Parse(rssOf("<title>A</title><link>"+long+"</link>"+dated), base, since, since)
		if len(items) != 0 {
			t.Errorf("a link of %d bytes was kept", len(long))
		}
	})
}

// Dates as feeds write them, each read as the moment it names whatever
// zone the machine is in.
func TestDates(t *testing.T) {
	at := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	for s, want := range map[string]time.Time{
		"Tue, 08 Dec 2026 14:00:00 +0000": at,
		"Tue, 08 Dec 2026 14:00:00 GMT":   at,
		"Tue, 08 Dec 2026 14:00:00 UT":    at,
		"Tue, 08 Dec 2026 06:00:00 PST":   at,
		"Tue, 08 Dec 2026 09:00:00 EST":   at,
		"Tue, 08 Dec 2026 15:00:00 CET":   at,
		"8 Dec 2026 14:00:00 +0000":       at,
		"Tue, 08 Dec 26 14:00:00 GMT":     at,
		"Tue, 08 Dec 2026 14:00 GMT":      at,
		"2026-12-08T14:00:00Z":            at,
		"2026-12-08T15:00:00+01:00":       at,
		"2026-12-08 14:00:00":             at,
		"2026-12-08":                      time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	} {
		got, ok := date(s)
		if !ok || !got.Equal(want) {
			t.Errorf("%q read as %v, %v: want %v", s, got, ok, want)
		}
	}
	if _, ok := date("next Tuesday"); ok {
		t.Error("words were read as a date")
	}
}
