package feed

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ethertimes/internal/sources"
)

// A page names its feed in its head, an https link on the web.
func TestNamed(t *testing.T) {
	base, _ := url.Parse("https://example.org/blog/")
	for page, want := range map[string]string{
		`<html><head><link rel="alternate" type="application/atom+xml" href="atom.xml"></head></html>`:                                           "https://example.org/blog/atom.xml",
		`<html><head><link rel="stylesheet" href="a.css"></head><body><link rel="alternate" type="application/rss+xml" href="/f"></body></html>`: "",
		`<html><head><link rel="alternate" type="application/rss+xml" href="javascript:alert(1)"></head></html>`:                                 "",
		`<html><head><link rel="alternate" type="application/rss+xml" href="http://example.org/feed"></head></html>`:                             "",
	} {
		if got := Named([]byte(page), base); got != want {
			t.Errorf("%s gave %q, want %q", page, got, want)
		}
	}
}

// A page that names no feed in its head may link to it for its readers:
// the site's own, never another site's, a section's before the site's or
// its comments'.
func TestLinked(t *testing.T) {
	base, _ := url.Parse("https://example.org/")
	for page, want := range map[string]string{
		// As blockchainreporter.net's head does, its RSS mark a picture.
		`<body><a href="https://example.org/feed/" target="_blank" aria-label="Subscribe to our RSS feed"><img src="rss.svg"></a></body>`: "https://example.org/feed/",
		`<body><a href="/news/feed/">News</a><a href="/feed">RSS</a><a href="/defi/rss.xml">DeFi</a></body>`:                              "https://example.org/feed",
		`<body><a href="/comments/feed/">Comments</a></body>`:                                                                             "",
		`<body><a href="https://other.org/feed/">A friend</a></body>`:                                                                     "",
		`<body><a href="http://example.org/feed/">RSS</a></body>`:                                                                         "",
		`<body><a href="/how-we-feed/">Food</a><a href="/feedback">Feedback</a><a href="/rss/about">About</a></body>`:                     "",
	} {
		if got := Linked([]byte(page), base); got != want {
			t.Errorf("%s gave %q, want %q", page, got, want)
		}
	}
	// A page under the root takes the feed under it, never the site's.
	research, _ := url.Parse("https://example.org/research/")
	if got := Linked([]byte(`<body><a href="/feed/">All</a><a href="/research/feed/">Research</a></body>`), research); got != "https://example.org/research/feed/" {
		t.Errorf("the page of research links to %q", got)
	}
	if got := Linked([]byte(`<body><a href="/feed/">All</a></body>`), research); got != "" {
		t.Errorf("the page of research took the site's feed, %q", got)
	}
}

// Untrusted bytes: a page a link leads to names at most one feed, and
// links to at most one, an https page on the web.
func FuzzNamed(f *testing.F) {
	f.Add([]byte(`<html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`))
	f.Add([]byte(`<html><body><a href="/feed/">RSS</a></body></html>`))
	base, _ := url.Parse("https://example.org/")
	f.Fuzz(func(t *testing.T, page []byte) {
		if got := Linked(page, base); got != "" && (!strings.HasPrefix(got, "https://example.org") || len(got) > sources.MaxLink) {
			t.Fatalf("linked feed %q", got)
		}
		if got := Named(page, base); got != "" && (!strings.HasPrefix(got, "https://") || len(got) > sources.MaxLink) {
			t.Fatalf("feed %q", got)
		}
	})
}

// A link is asked whether it is a feed: one written in Windows-1252 is
// one, as www.occ.gov's likely was when Sources refused it, issue 114,
// a feed the app cannot read says why, itself or named by a page, a page
// that only links to its feed gives it, as blockchainreporter.net does,
// and a page that names no feed is none, with no error.
func TestProbe(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/occ_news.xml":
			_, _ = w.Write(fixture(t, "windows1252.rss"))
		case "/broken.xml":
			_, _ = w.Write([]byte("<rss><channel><item><title>\xff</title></item></channel></rss>"))
		case "/koi8.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="KOI8-R"?><rss><channel></channel></rss>`))
		case "/links":
			_, _ = w.Write([]byte(`<html><head><title>News</title></head><body><a href="/links/feed/"><img src="rss.svg"></a></body></html>`))
		case "/links/feed/":
			_, _ = w.Write(fixture(t, "ef-blog.rss"))
		case "/names":
			_, _ = w.Write([]byte(`<html><head><link rel="alternate" type="application/rss+xml" href="/koi8.xml"></head></html>`))
		default:
			_, _ = w.Write([]byte("<!doctype html><html><head><title>Home</title></head><body>Hello</body></html>"))
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	if got, err := Probe(ctx, srv.Client(), srv.URL+"/occ_news.xml"); err != nil || got != srv.URL+"/occ_news.xml" {
		t.Errorf("the feed in Windows-1252 gave %q, %v, want it", got, err)
	}
	if got, err := Probe(ctx, srv.Client(), srv.URL+"/links"); err != nil || got != srv.URL+"/links/feed/" {
		t.Errorf("a page that links to its feed gave %q, %v, want the feed", got, err)
	}
	if got, err := Probe(ctx, srv.Client(), srv.URL+"/broken.xml"); err == nil || !strings.Contains(err.Error(), "the feed cannot be read") {
		t.Errorf("a feed that cannot be read gave %q, %v, want why", got, err)
	}
	for _, path := range []string{"/koi8.xml", "/names"} {
		if got, err := Probe(ctx, srv.Client(), srv.URL+path); !errors.Is(err, ErrEncoding) || !strings.Contains(err.Error(), "KOI8-R") {
			t.Errorf("%s, a feed in KOI8-R, gave %q, %v, want why", path, got, err)
		}
	}
	if got, err := Probe(ctx, srv.Client(), srv.URL+"/"); err != nil || got != "" {
		t.Errorf("a page with no feed gave %q, %v, want none and no error", got, err)
	}
}
