package collect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/sources/events"
	"ethertimes/internal/store"
)

// kinds is the app's table, for what does not read.
var kinds = Readers(http.DefaultClient)

// What is typed in Sources is recognised by the kind it names, and a
// dashboard the app reads by its front page. Words
// alone name no source: they only search the list, since a search costs
// money each time it runs.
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
		"search: Ethereum protocol upgrades":       {Kind: store.KindExa, Address: "Ethereum protocol upgrades"},
		"tweets: Ethereum client releases":         {Kind: store.KindExa, Address: "tweets: Ethereum client releases"},
		"https://blog.ethereum.org/en/feed.xml":    {Address: "https://blog.ethereum.org/en/feed.xml"},
		"http://ethresear.ch":                      {Address: "https://ethresear.ch"},
		"https://ethproofs.org/":                   {Kind: store.KindData, Address: "https://ethproofs.org"},
		"ethproofs.org":                            {Kind: store.KindData, Address: "https://ethproofs.org"},
		"https://growthepie.com":                   {Kind: store.KindData, Address: "https://www.growthepie.com"},
		"https://ethproofs.org/teams":              {Address: "https://ethproofs.org/teams"},
		"https://www.validatorqueue.com":           {Kind: store.KindData, Address: "https://www.validatorqueue.com"},
		"https://derive.xyz":                       {Kind: store.KindData, Address: "https://www.derive.xyz"},
	} {
		got, err := kinds.Recognise(in)
		if err != nil || got.Kind != want.Kind || got.Address != want.Address {
			t.Errorf("%q gave %+v, %v: want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "@not-a-handle!", "ftp://example.org/feed", "https://user@example.org/feed", "https://github.com/ethereum", "geth", "Ethereum protocol upgrades", "search:"} {
		if got, err := kinds.Recognise(bad); err == nil {
			t.Errorf("%q was taken as %+v", bad, got)
		}
	}
}

// A site to add by its link: a feed, a page that names its feed and
// lists its articles, and a forum, each told apart by asking it.
func aSite(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Blog</title></channel></rss>`))
		case "/blog":
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Blog</title><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head><body><a href="/blog/a">Glamsterdam keeps its date</a><a href="/blog/b">Hoodi forks on 15 December</a><a href="/blog/c">A briefing for institutions</a></body></html>`))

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
	s := aSite(t)
	c := sources.Client()
	c.Transport = s.Client().Transport
	for path, want := range map[string]store.Source{
		"/feed.xml": {Kind: store.KindFeed, Address: s.URL + "/feed.xml"},
		"/blog":     {Kind: store.KindFeed, Address: s.URL + "/feed.xml"},
		"/":         {Kind: store.KindForum, Address: s.URL},
	} {
		got, err := kinds.Probe(context.Background(), c, s.URL+path)
		if err != nil || got.Kind != want.Kind || got.Address != want.Address {
			t.Errorf("%s gave %+v, %v: want %+v", path, got, err, want)
		}
	}
	// A page that lists a site's articles and names no feed is read as
	// the site's list of them. The blog above lists its articles too,
	// and its feed is read instead.
	list := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/insights" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body><a href="/insights/a">Glamsterdam keeps its date</a><a href="/insights/b">Hoodi forks on 15 December</a><a href="/insights/c">A briefing for institutions</a></body></html>`))
	}))
	defer list.Close()
	c.Transport = list.Client().Transport
	if got, err := kinds.Probe(context.Background(), c, list.URL+"/insights"); err != nil || got.Kind != store.KindSite || got.Address != list.URL+"/insights" {
		t.Errorf("a list of articles gave %+v, %v", got, err)
	}
	none := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><html><head></head><body>Nothing</body></html>`))
	}))
	defer none.Close()
	c.Transport = none.Client().Transport
	if got, err := kinds.Probe(context.Background(), c, none.URL+"/about"); err == nil || !strings.Contains(err.Error(), "no feed") {
		t.Errorf("a page with no feed gave %+v, %v", got, err)
	}
}

// A kind that says ProbeLast is asked only once every other kind said
// no, whatever its name, so a blog's feed is read rather than its list.
func TestAKindAskedLastIsAskedAfterTheOthers(t *testing.T) {
	says := func(address string) func(context.Context, *http.Client, string) (string, error) {
		return func(context.Context, *http.Client, string) (string, error) { return address, nil }
	}
	k := Kinds{
		"a-list": {Probe: says("list"), ProbeLast: true},
		"z-feed": {Probe: says("feed")},
	}
	if got, err := k.Probe(context.Background(), http.DefaultClient, "https://example.org/blog"); err != nil || got.Kind != "z-feed" {
		t.Errorf("got %+v, %v, want the kind not asked last", got, err)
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
		{store.Source{Kind: store.KindSite, Address: "https://www.ethereuminstitutional.org/insights"}, "ethereuminstitutional.org/insights"},
		{store.Source{Kind: store.KindFarcaster, Address: "/ethereum"}, "Farcaster /ethereum"},
		{store.Source{Kind: store.KindX, Address: "@example_client"}, "@example_client"},
		{store.Source{Kind: store.KindFeed, Address: "https://a.org/f", Name: "EF blog"}, "EF blog"},
	} {
		if got := kinds.Title(c.src); got != c.want {
			t.Errorf("%+v is %q, want %q", c.src, got, c.want)
		}
	}
}

// Each source's name in Sources opens its page on the web: the account,
// the repository or what is read of it, the channel, the site of a feed,
// the forum, and nothing for a search.
func TestEachSourceHasItsPageOnTheWeb(t *testing.T) {
	for _, c := range []struct {
		src  store.Source
		want string
	}{
		{store.Source{Kind: store.KindX, Address: "@example_client"}, "https://x.com/example_client"},
		{store.Source{Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"}, "https://github.com/ethereum/go-ethereum"},
		{store.Source{Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"}, "https://github.com/ethereum/pm/issues"},
		{store.Source{Kind: store.KindFarcaster, Address: "/ethereum"}, "https://farcaster.xyz/~/channel/ethereum"},
		{store.Source{Kind: store.KindFarcaster, Address: "@vitalik.eth"}, "https://farcaster.xyz/vitalik.eth"},
		{store.Source{Kind: store.KindFeed, Address: "https://blog.ethereum.org/en/feed.xml"}, "https://blog.ethereum.org/en"},
		{store.Source{Kind: store.KindForum, Address: "https://ethresear.ch"}, "https://ethresear.ch"},
		{store.Source{Kind: store.KindSite, Address: "https://www.ethereuminstitutional.org/insights"}, "https://www.ethereuminstitutional.org/insights"},
		{store.Source{Kind: store.KindExa, Address: "search: blob fees"}, ""},
		{store.Source{Kind: store.KindFeed, Address: "javascript:alert(1)"}, ""},
	} {
		if got := kinds.Page(c.src); got != c.want {
			t.Errorf("%+v opens %q, want %q", c.src, got, c.want)
		}
	}
}

// The starting sources are added once, each as Sources would add it when
// typed, and one removed does not come back.
func TestTheStartingSourcesAreAddedOnce(t *testing.T) {
	for _, src := range Starting {
		if kinds[src.Kind].Recognise == nil {
			continue
		}
		if got, err := kinds.Recognise(src.Address); err != nil || got.Kind != src.Kind || got.Address != src.Address {
			t.Errorf("%s is recognised as %+v, %v", src.Address, got, err)
		}
	}
	st, err := store.Open(afero.NewMemMapFs(), "/app", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
		t.Fatal(err)
	}
	err = st.Update(func(d *store.Data) error {
		d.Sources = d.Sources[1:]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != len(Starting)+len(data.Starting())+len(events.Starting())-1 || d.Sources[0].Address != Starting[1].Address || !d.Sources[0].Added.Equal(at) || d.Sources[0].State != store.Active {
			t.Fatalf("after adding twice the sources are %+v", d.Sources)
		}
	})
}

// A folder made before the dashboards and the hacks were among the
// starting sources gets them, once, and not the first starting sources
// again, which Tim may have removed for good. A dashboard he removed
// stays removed, and a series an earlier build read, which the reader no
// longer knows, is removed.
func TestTheDashboardsStartInAFolderMadeBeforeThem(t *testing.T) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	old := "https://api.llama.fi/v2/historicalChainTvl/Ethereum"
	err = st.Update(func(d *store.Data) error {
		d.Started = true
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindData, Address: data.Starting()[0].Address, State: store.Removed},
			&store.Source{ID: d.NewID(), Kind: store.KindData, Address: old, State: store.Active})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
			t.Fatal(err)
		}
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != len(data.Starting())+len(events.Starting())+1 || d.Sources[0].State != store.Removed {
			t.Fatalf("the sources are %+v", d.Sources)
		}
		if d.Sources[1].Address != old || d.Sources[1].State != store.Removed || d.Sources[1].Was != store.Active {
			t.Errorf("the old series is %+v", d.Sources[1])
		}
		hacks := 0
		for _, src := range d.Sources[2:] {
			if src.Kind == store.KindEvents && src.Address == events.Hacks {
				hacks++
			}
			if src.Kind != store.KindData && src.Kind != store.KindEvents || src.State != store.Active || !src.Added.Equal(at) {
				t.Errorf("%+v", src)
			}
		}
		if hacks != 1 {
			t.Errorf("DefiLlama's hacks were added %d times", hacks)
		}
	})
}

// A source is added once: the same kind at the same address again, in
// other letters too, is refused and names the one there.
func TestASourceIsAddedOnce(t *testing.T) {
	st, _ := open(t)
	src, _, err := kinds.Add(context.Background(), nil, st, "@Example_Client", start)
	if err != nil || src.ID == 0 || src.State != store.Active || !src.Added.Equal(start) {
		t.Fatalf("added %+v, %v", src, err)
	}
	if _, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/example_client", start); !errors.Is(err, ErrThere) || !strings.Contains(err.Error(), "@Example_Client") {
		t.Fatalf("added twice: %v", err)
	}
	if _, _, err := kinds.Add(context.Background(), nil, st, "geth", start); !errors.Is(err, ErrNotASource) {
		t.Fatalf("words alone: %v", err)
	}
}

// A source removed and added again comes back as it was, with its
// cursor, rather than a second time.
func TestASourceRemovedAndAddedAgainComesBack(t *testing.T) {
	st, _ := open(t)
	src, _, err := kinds.Add(context.Background(), nil, st, "@a", start)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Update(func(d *store.Data) error {
		d.Source(src.ID).Cursor = `{"user":"1"}`
		_, err := d.RemoveSource(src.ID)
		return err
	})
	back, _, err := kinds.Add(context.Background(), nil, st, "@a", start.Add(time.Hour))
	if err != nil || back.ID != src.ID || back.State != store.Active || back.Cursor != `{"user":"1"}` || !back.Added.Equal(start) {
		t.Fatalf("added again: %+v, %v", back, err)
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != 1 {
			t.Fatalf("the sources are %+v", d.Sources)
		}
	})
}

// A source the app suggested, typed in by hand, is taken in as active,
// and so is one it suggested that was removed since, rather than refused
// or brought back as a suggestion.
func TestASuggestedSourceTypedInIsTakenIn(t *testing.T) {
	st, _ := open(t)
	_ = st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "@Talked", State: store.Suggested, Why: "Named 3 times this week by accounts you follow"},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "@gone", State: store.Removed, Was: store.Suggested, Why: "Posted in a story of the brief of 9 December"})
		return nil
	})
	later := start.Add(time.Hour)
	for _, typed := range []string{"@talked", "@gone"} {
		src, was, err := kinds.Add(context.Background(), nil, st, typed, later)
		if err != nil || src.State != store.Active || !src.Since.Equal(later) || src.Why != "" {
			t.Errorf("%s typed in: %+v, %v", typed, src, err)
		}
		// The decision log hears what the app proposed, and why.
		if was == nil || was.State != store.Suggested || was.Why == "" {
			t.Errorf("%s typed in was %+v, want the suggestion with its reason", typed, was)
		}
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != 2 || d.Sources[0].State != store.Active || d.Sources[1].State != store.Active {
			t.Errorf("the sources are %+v", d.Sources)
		}
	})
}
