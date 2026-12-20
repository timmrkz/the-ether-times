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

// Untrusted bytes: a page a link leads to names at most one feed, an
// https page on the web.
func FuzzNamed(f *testing.F) {
	f.Add([]byte(`<html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`))
	base, _ := url.Parse("https://example.org/")
	f.Fuzz(func(t *testing.T, page []byte) {
		if got := Named(page, base); got != "" && (!strings.HasPrefix(got, "https://") || len(got) > sources.MaxLink) {
			t.Fatalf("feed %q", got)
		}
	})
}

// A link is asked whether it is a feed: one written in Windows-1252 is
// one, as www.occ.gov's likely was when Sources refused it, issue 114,
// a feed the app cannot read says why, itself or named by a page, and a
// page that names no feed is none, with no error.
func TestProbe(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/occ_news.xml":
			_, _ = w.Write(fixture(t, "windows1252.rss"))
		case "/broken.xml":
			_, _ = w.Write([]byte("<rss><channel><item><title>\xff</title></item></channel></rss>"))
		case "/koi8.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="KOI8-R"?><rss><channel></channel></rss>`))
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
