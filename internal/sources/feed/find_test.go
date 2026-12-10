package feed

import (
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
