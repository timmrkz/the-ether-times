package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

func TestWhatIsTypedToAddASource(t *testing.T) {
	for in, want := range map[string]store.Source{
		"@example_client":                          {Kind: store.KindX, Address: "@example_client"},
		"https://x.com/example_client":             {Kind: store.KindX, Address: "@example_client"},
		"https://twitter.com/example_client/":      {Kind: store.KindX, Address: "@example_client"},
		"/ethereum":                                {Kind: store.KindFarcaster, Address: "/ethereum"},
		"https://farcaster.xyz/~/channel/ethereum": {Kind: store.KindFarcaster, Address: "/ethereum"},
		"https://farcaster.xyz/vitalik.eth":        {Kind: store.KindFarcaster, Address: "@vitalik.eth"},
		"https://github.com/ethereum/go-ethereum":  {Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"},
		"github.com/ethereum/pm/issues":            {Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"},
		"https://github.com/ethereum/EIPs/pulls":   {Kind: store.KindGitHub, Address: "https://github.com/ethereum/EIPs/pulls"},
		"Ethereum protocol upgrades":               {Kind: store.KindExa, Address: "Ethereum protocol upgrades"},
		"tweets: Ethereum client releases":         {Kind: store.KindExa, Address: "tweets: Ethereum client releases"},
		"https://blog.ethereum.org/en/feed.xml":    {Address: "https://blog.ethereum.org/en/feed.xml"},
		"http://ethresear.ch":                      {Address: "https://ethresear.ch"},
	} {
		got, err := Recognise(in)
		if err != nil || got.Kind != want.Kind || got.Address != want.Address {
			t.Errorf("%q gave %+v, %v: want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "@not-a-handle!", "ftp://example.org/feed", "https://user@example.org/feed", "https://github.com/ethereum"} {
		if got, err := Recognise(bad); err == nil {
			t.Errorf("%q was taken as %+v", bad, got)
		}
	}
}

// A site to add by its link: a feed, a page that names its feed, and a
// forum, each told apart by asking it.
func site(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Blog</title></channel></rss>`))
		case "/blog":
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Blog</title><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head><body>Hi</body></html>`))
		case "/latest.json":
			_, _ = w.Write([]byte(`{"users":[],"topic_list":{"topics":[]}}`))
		case "/":
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Forum</title></head><body></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestALinkIsToldApartByAskingIt(t *testing.T) {
	s := site(t)
	c := sources.Client()
	c.Transport = s.Client().Transport
	for path, want := range map[string]store.Source{
		"/feed.xml": {Kind: store.KindFeed, Address: s.URL + "/feed.xml"},
		"/blog":     {Kind: store.KindFeed, Address: s.URL + "/feed.xml"},
		"/":         {Kind: store.KindForum, Address: s.URL},
	} {
		got, err := Probe(context.Background(), c, s.URL+path)
		if err != nil || got.Kind != want.Kind || got.Address != want.Address {
			t.Errorf("%s gave %+v, %v: want %+v", path, got, err, want)
		}
	}
	none := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><html><head></head><body>Nothing</body></html>`))
	}))
	defer none.Close()
	c.Transport = none.Client().Transport
	if got, err := Probe(context.Background(), c, none.URL+"/about"); err == nil || !strings.Contains(err.Error(), "no feed") {
		t.Errorf("a page with no feed gave %+v, %v", got, err)
	}
}

func TestFeedOf(t *testing.T) {
	base, _ := url.Parse("https://example.org/blog/")
	for page, want := range map[string]string{
		`<html><head><link rel="alternate" type="application/atom+xml" href="atom.xml"></head></html>`:                                           "https://example.org/blog/atom.xml",
		`<html><head><link rel="stylesheet" href="a.css"></head><body><link rel="alternate" type="application/rss+xml" href="/f"></body></html>`: "",
		`<html><head><link rel="alternate" type="application/rss+xml" href="javascript:alert(1)"></head></html>`:                                 "",
		`<html><head><link rel="alternate" type="application/rss+xml" href="http://example.org/feed"></head></html>`:                             "",
	} {
		if got := FeedOf([]byte(page), base); got != want {
			t.Errorf("%s gave %q, want %q", page, got, want)
		}
	}
}

func TestTitle(t *testing.T) {
	for _, c := range []struct {
		src  store.Source
		want string
	}{
		{store.Source{Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"}, "ethereum/pm issues"},
		{store.Source{Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"}, "ethereum/go-ethereum"},
		{store.Source{Kind: store.KindFeed, Address: "https://blog.ethereum.org/en/feed.xml"}, "blog.ethereum.org/en"},
		{store.Source{Kind: store.KindForum, Address: "https://ethresear.ch"}, "ethresear.ch"},
		{store.Source{Kind: store.KindFarcaster, Address: "/ethereum"}, "Farcaster /ethereum"},
		{store.Source{Kind: store.KindX, Address: "@example_client"}, "@example_client"},
		{store.Source{Kind: store.KindFeed, Address: "https://a.org/f", Name: "EF blog"}, "EF blog"},
	} {
		if got := Title(c.src); got != c.want {
			t.Errorf("%+v is %q, want %q", c.src, got, c.want)
		}
	}
}

// Untrusted bytes: a page a link leads to names at most one feed, an
// https page on the web.
func FuzzFeedOf(f *testing.F) {
	f.Add([]byte(`<html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`))
	base, _ := url.Parse("https://example.org/")
	f.Fuzz(func(t *testing.T, page []byte) {
		if got := FeedOf(page, base); got != "" && (!strings.HasPrefix(got, "https://") || len(got) > sources.MaxLink) {
			t.Fatalf("feed %q", got)
		}
	})
}

// The starting sources are added once, each as Sources would add it when
// typed, and one removed does not come back.
func TestTheStartingSourcesAreAddedOnce(t *testing.T) {
	for _, src := range Starting {
		if src.Kind == store.KindForum || src.Kind == store.KindFeed {
			continue
		}
		if got, err := Recognise(src.Address); err != nil || got.Kind != src.Kind || got.Address != src.Address {
			t.Errorf("%s is recognised as %+v, %v", src.Address, got, err)
		}
	}
	st, err := store.Open(afero.NewMemMapFs(), "/app", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := AddStarting(st, at); err != nil {
		t.Fatal(err)
	}
	err = st.Update(func(d *store.Data) error {
		d.Sources = d.Sources[1:]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddStarting(st, at); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != len(Starting)-1 || d.Sources[0].Address != Starting[1].Address || !d.Sources[0].Added.Equal(at) || d.Sources[0].State != store.Active {
			t.Fatalf("after adding twice the sources are %+v", d.Sources)
		}
	})
}
