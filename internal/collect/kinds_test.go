package collect

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/sources/events"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
)

// kinds is the app's table, for what does not read.
var kinds = Readers(http.DefaultClient)

// bookmarks is the one source of Tim's bookmarks on X the app starts with.
const bookmarks = 1

// What is typed in Sources is recognised by the kind it names, and a
// dashboard the app reads by its front page. An account or a channel is
// its link, written one way. An @ or a / means nothing, as Tim asked on
// 17 December 2026, so @name and /channel are words like any other.
// Words alone name no source: they only search the list, since a search
// costs money each time it runs.
func TestWhatIsTypedToAddASource(t *testing.T) {
	for in, want := range map[string]store.Source{
		"https://x.com/example_client":             {Kind: store.KindX, Address: "https://x.com/example_client"},
		"https://twitter.com/example_client/":      {Kind: store.KindX, Address: "https://x.com/example_client"},
		"x.com/example_client":                     {Kind: store.KindX, Address: "https://x.com/example_client"},
		"https://x.com/example_client/status/42":   {Kind: store.KindX, Address: "https://x.com/example_client"},
		"https://farcaster.xyz/~/channel/ethereum": {Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"},
		"https://warpcast.com/~/channel/ethereum":  {Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"},
		"https://farcaster.xyz/vitalik.eth":        {Kind: store.KindFarcaster, Address: "https://farcaster.xyz/vitalik.eth"},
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
		"https://research.lido.fi/posts.rss":       {Kind: store.KindForum, Address: "https://research.lido.fi"},
		"https://gov.uniswap.org/latest.rss":       {Kind: store.KindForum, Address: "https://gov.uniswap.org"},
		"https://Forum.Morpho.org/c/morpho/5.rss":  {Kind: store.KindForum, Address: "https://forum.morpho.org/c/morpho/5"},
		"https://blog.lido.fi/rss/":                {Address: "https://blog.lido.fi/rss/"},
	} {
		got, err := kinds.Recognise(in)
		if err != nil || got.Kind != want.Kind || got.Address != want.Address {
			t.Errorf("%q gave %+v, %v: want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "@example_client", "/ethereum", "@vitalik.eth", "https://x.com/not-a-handle!", "ftp://example.org/feed", "https://user@example.org/feed", "https://github.com/ethereum", "github.com/ethereum/pm/issues", "https://github.com/ethereum/go-ethereum", "https://github.com/ethereum/go-ethereum/releases.atom", "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678", "geth", "Ethereum protocol upgrades", "search:"} {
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

		case "/forum":
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Forum</title><link rel="alternate" type="application/rss+xml" href="/latest.rss"></head><body></body></html>`))
		case "/latest.rss":
			_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Latest topics</title></channel></rss>`))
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
		// A forum's page that names its feed of topics is the forum,
		// read as one, not as its feed.
		"/forum": {Kind: store.KindForum, Address: s.URL},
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
	// A check for robots in place of a feed says what it is, its kind
	// and its title, so a feed the browser shows and the app is refused
	// is told from a site with none, issue 114.
	robots := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Access   Denied</title></head><body>You don't have permission</body></html>`))
	}))
	defer robots.Close()
	c.Transport = robots.Client().Transport
	_, err := kinds.Probe(context.Background(), c, robots.URL+"/rss/occ_news.xml")
	if err == nil || !strings.Contains(err.Error(), `It sent the app text/html, titled "Access Denied".`) {
		t.Errorf("a check for robots gave %v, want what it sent", err)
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
		{store.Source{Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"}, "github.com/ethereum/pm/issues"},
		// A feed is its link, its feed's ending too: two feeds of one site
		// are two rows, as Tim found adding etherworld.co's on 17 December
		// 2026.
		{store.Source{Kind: store.KindFeed, Address: "https://blog.ethereum.org/en/feed.xml"}, "blog.ethereum.org/en/feed.xml"},
		{store.Source{Kind: store.KindFeed, Address: "https://etherworld.co/latest/rss/"}, "etherworld.co/latest/rss/"},
		{store.Source{Kind: store.KindFeed, Address: "https://etherworld.co/rss/"}, "etherworld.co/rss/"},
		{store.Source{Kind: store.KindForum, Address: "https://ethresear.ch"}, "ethresear.ch"},
		{store.Source{Kind: store.KindSite, Address: "https://www.ethereuminstitutional.org/insights"}, "www.ethereuminstitutional.org/insights"},
		{store.Source{Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"}, "farcaster.xyz/~/channel/ethereum"},
		{store.Source{Kind: store.KindX, Address: "https://x.com/example_client"}, "x.com/example_client"},
		{store.Source{Kind: store.KindFeed, Address: "https://a.org/f", Name: "EF blog"}, "EF blog"},
	} {
		if got := kinds.Title(c.src); got != c.want {
			t.Errorf("%+v is %q, want %q", c.src, got, c.want)
		}
	}
}

// Tim, 18 December 2026: the link a source's name shows is the link it
// opens, for every kind named by a link. A feed showed its feed and
// opened its site, a forum or a site dropped part of what it opened.
func TestANameThatIsALinkOpensThatLink(t *testing.T) {
	addresses := []string{
		"https://etherworld.co/rss/", "https://blog.ethereum.org/en/feed.xml", "https://radar.securityalliance.org/rss/",
		"https://ethresear.ch", "https://ethereum-magicians.org/c/eips/5", "https://forum.example.org/latest.json",
		"https://www.ethereuminstitutional.org/insights", "https://layerzero.network/blog",
		"https://x.com/dannyryan", "https://farcaster.xyz/~/channel/ethereum", "https://farcaster.xyz/vitalik.eth",
	}
	named := 0
	for kind, k := range kinds {
		if k.Title != nil {
			continue
		}
		for _, a := range addresses {
			src := store.Source{Kind: kind, Address: a}
			page := kinds.Page(src)
			if page == "" {
				continue
			}
			named++
			if got := kinds.Title(src); "https://"+got != page {
				t.Errorf("%s %s is named %q and opens %q", kind, a, got, page)
			}
		}
	}
	if named < len(addresses) {
		t.Errorf("only %d names checked, want every address at least once", named)
	}
}

// Each source's name in Sources opens its page on the web: the account,
// the channel, the feed itself, the forum, and nothing for a search.
func TestEachSourceHasItsPageOnTheWeb(t *testing.T) {
	for _, c := range []struct {
		src  store.Source
		want string
	}{
		{store.Source{Kind: store.KindX, Address: "https://x.com/example_client"}, "https://x.com/example_client"},
		{store.Source{Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"}, "https://farcaster.xyz/~/channel/ethereum"},
		{store.Source{Kind: store.KindFarcaster, Address: "https://farcaster.xyz/vitalik.eth"}, "https://farcaster.xyz/vitalik.eth"},
		{store.Source{Kind: store.KindFeed, Address: "https://blog.ethereum.org/en/feed.xml"}, "https://blog.ethereum.org/en/feed.xml"},
		{store.Source{Kind: store.KindFeed, Address: "https://etherworld.co/rss/"}, "https://etherworld.co/rss/"},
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
// typed, by its kind's Recognise or, for one it leaves to asking, by its
// Probe, and one removed does not come back.
func TestTheStartingSourcesAreAddedOnce(t *testing.T) {
	for _, src := range Starting {
		if kinds[src.Kind].Recognise == nil {
			continue
		}
		got, err := kinds.Recognise(src.Address)
		// A forum is known only by its feeds' addresses, and its own
		// address is found by asking it, as Sources does.
		if err == nil && got.Kind == "" && got.Address == src.Address && kinds[src.Kind].Probe != nil {
			continue
		}
		if err != nil || got.Kind != src.Kind || got.Address != src.Address {
			t.Errorf("%s is recognised as %+v, %v", src.Address, got, err)
		}
	}
	st, _ := open(t)
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
		t.Fatal(err)
	}
	err := st.Update(func(d *store.Data) error {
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
		if len(d.Sources) != len(Starting)+len(data.Starting())+len(events.Starting())+len(Picked)+bookmarks-1 || d.Sources[0].Address != Starting[1].Address || !d.Sources[0].Added.Equal(at) || d.Sources[0].State != store.Active {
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
	st, _ := open(t)
	at := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	old := "https://api.llama.fi/v2/historicalChainTvl/Ethereum"
	err := st.Update(func(d *store.Data) error {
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
		if len(d.Sources) != len(data.Starting())+len(events.Starting())+len(Picked)+bookmarks+1 || d.Sources[0].State != store.Removed {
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
			picked := slices.ContainsFunc(Picked, func(f store.Source) bool { return f.Kind == src.Kind && f.Address == src.Address })
			if src.Kind != store.KindData && src.Kind != store.KindEvents && src.Kind != store.KindBookmarks && !picked || src.State != store.Active || !src.Added.Equal(at) {
				t.Errorf("%+v", src)
			}
		}
		if hacks != 1 {
			t.Errorf("DefiLlama's hacks were added %d times", hacks)
		}
	})
}

// The repositories a folder read until 27 December 2026 leave Sources as
// the app opens, in every state, and no collection reads one. An older
// build, whose GitHub reader knows them, has each back as it was, but the
// one Tim removed himself, and going to and fro changes nothing more.
func TestTheRepositoriesOnGitHubLeaveSources(t *testing.T) {
	st, _ := open(t)
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	was := map[string]store.SourceState{
		"https://github.com/ethereum/go-ethereum": store.Active, "https://github.com/ethereum/EthLib": store.Probation,
		"https://github.com/new/repo": store.Suggested, "https://github.com/slow/repo": store.Paused, "https://github.com/tim/removed": store.Removed,
	}
	err := st.Update(func(d *store.Data) error {
		d.Started = true
		for _, a := range slices.Sorted(maps.Keys(was)) {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindGitHub, Address: a, State: was[a], Cursor: "read to here"})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	older := Readers(http.DefaultClient)
	gh := older[store.KindGitHub]
	gh.Knows = nil
	older[store.KindGitHub] = gh
	for range 2 {
		if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
			t.Fatal(err)
		}
		st.Read(func(d *store.Data) {
			for _, s := range d.Sources {
				if s.Kind == store.KindGitHub && (s.State != store.Removed || s.Due()) {
					t.Errorf("%s is %s, want it off Sources", s.Address, s.State)
				}
			}
		})
		if err := AddStarting(st, older, at); err != nil {
			t.Fatal(err)
		}
		st.Read(func(d *store.Data) {
			for _, s := range d.Sources {
				if s.Kind == store.KindGitHub && (s.State != was[s.Address] || s.Cursor != "read to here") {
					t.Errorf("back on an older build %s is %s with the cursor %q, want it as it was", s.Address, s.State, s.Cursor)
				}
			}
		})
	}
}

// A source of a kind that reads no source is left alone by a collection,
// like a repository a folder still lists.
func TestAKindWithNoReaderIsNotRead(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindGitHub, "https://github.com/ethereum/go-ethereum")
	res, err := (&Collector{Store: st, Keys: keyring{}, Kinds: Kinds{store.KindGitHub: kinds[store.KindGitHub]}}).Collect(context.Background(), nil)
	if err != nil || res.Sources != 0 || res.Failed != 0 {
		t.Errorf("read %+v, %v, want no source read", res, err)
	}
}

// A starting source a newer build added, which an older build removed
// for not knowing its address, comes back as it was once a build knows
// it again: update to a pull request, back to main and to the pull
// request again, issue 241. One Tim removed himself stays removed.
func TestAStartingSourceAnOlderBuildRemovedComesBack(t *testing.T) {
	st, _ := open(t)
	const tim, gap = "https://data.example/tim", "https://data.example/gap"
	knowing := func(addresses ...string) Kinds {
		var starting []store.Source
		for _, a := range addresses {
			starting = append(starting, store.Source{Kind: store.KindData, Address: a})
		}
		return Kinds{store.KindData: {Name: "Data", Starting: starting, Knows: func(a string) bool { return slices.Contains(addresses, a) }}}
	}
	newer, older := knowing(tim, gap), knowing(tim)
	if err := st.Update(func(d *store.Data) error { d.Started = true; return nil }); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	if err := AddStarting(st, newer, at); err != nil {
		t.Fatal(err)
	}
	err := st.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			if s.Address == gap {
				s.Cursor = "kept"
				continue
			}
			if _, err := d.RemoveSource(s.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	states := func() map[string]store.Source {
		out := map[string]store.Source{}
		st.Read(func(d *store.Data) {
			for _, s := range d.Sources {
				out[s.Address] = *s
			}
		})
		return out
	}
	if err := AddStarting(st, older, at); err != nil {
		t.Fatal(err)
	}
	if got := states(); len(got) != 2 || got[gap].State != store.Removed {
		t.Fatalf("on the older build the sources are %+v, want the one it does not know removed", got)
	}
	if err := AddStarting(st, newer, at); err != nil {
		t.Fatal(err)
	}
	got := states()
	if len(got) != 2 || got[gap].State != store.Active || got[gap].Cursor != "kept" {
		t.Errorf("back on the newer build the source is %+v, want it active as it was", got[gap])
	}
	if got[tim].State != store.Removed {
		t.Errorf("the source Tim removed is %+v, want it removed still", got[tim])
	}

	// Removed again by the older build, it stays removed on the newer
	// one while a source at its address is listed: Tim added it again
	// meanwhile, and it is read once. That one stands first, so the
	// pass that removes a second source at one address never reaches
	// the one that came back.
	if err := AddStarting(st, older, at); err != nil {
		t.Fatal(err)
	}
	err = st.Update(func(d *store.Data) error {
		d.Sources = append([]*store.Source{{ID: d.NewID(), Kind: store.KindData, Address: gap, State: store.Active}}, d.Sources...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddStarting(st, newer, at); err != nil {
		t.Fatal(err)
	}
	listed := 0
	st.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.Address == gap && s.State != store.Removed {
				listed++
			}
		}
	})
	if listed != 1 {
		t.Errorf("the source is listed %d times, want once", listed)
	}
}

// A folder an older build kept X accounts and Farcaster accounts and
// channels in, as @name and /channel, has them as their links once the
// app opens, every state of them, with what was read of them kept, so
// Sources shows and finds each by its link, and adding the link again
// finds the one there. A search's words and a link stay as they were.
// An
// account an older build added a second time, as @name beside its link,
// is read once, by the one added first.
func TestAnAccountKeptAsAnHandleBecomesItsLink(t *testing.T) {
	st, _ := open(t)
	at := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	err := st.Update(func(d *store.Data) error {
		d.Started = true
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "@EthEconomicZone", State: store.Active, Cursor: `{"user":"7"}`},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "@gone", State: store.Removed, Was: store.Probation},
			&store.Source{ID: d.NewID(), Kind: store.KindFarcaster, Address: "/ethereum", State: store.Active},
			&store.Source{ID: d.NewID(), Kind: store.KindFarcaster, Address: "@vitalik.eth", State: store.Suggested},
			&store.Source{ID: d.NewID(), Kind: store.KindExa, Address: "tweets: blob fees", State: store.Active},
			&store.Source{ID: d.NewID(), Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues", State: store.Active},
			&store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "https://found.example.org/feed.xml", State: store.Suggested},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "@etheconomiczone", State: store.Suggested})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddStarting(st, Readers(http.DefaultClient), at); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://x.com/EthEconomicZone",
		"https://x.com/gone",
		"https://farcaster.xyz/~/channel/ethereum",
		"https://farcaster.xyz/vitalik.eth",
		"tweets: blob fees",
		"https://github.com/ethereum/pm/issues",
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) < len(want) {
			t.Fatalf("the sources are %+v", d.Sources)
		}
		for i, w := range want {
			if d.Sources[i].Address != w {
				t.Errorf("source %d is at %q, want %q", i, d.Sources[i].Address, w)
			}
		}
		if s := d.Sources[0]; s.State != store.Active || s.Cursor != `{"user":"7"}` {
			t.Errorf("the account lost what was read of it: %+v", s)
		}
		if s := d.Sources[1]; s.State != store.Removed || s.Was != store.Probation {
			t.Errorf("the removed account is %+v", s)
		}
		if s := d.Sources[7]; s.Address != "https://x.com/etheconomiczone" || s.State != store.Removed || s.Was != store.Suggested {
			t.Errorf("the account added again is %+v, want it removed, as the one added first is read", s)
		}
	})
	if _, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/etheconomiczone", store.Active, at); !errors.Is(err, ErrThere) {
		t.Errorf("the account's link added again: %v", err)
	}
}

// A source is added once: the same kind at the same address again, in
// other letters too, is refused and names the one there.
// A forum an older build kept as its feed of posts, which gave every
// reply as news, report of 18 December 2026, is the forum once the app
// opens, in the state it was in, and read from its start as one. One
// kept twice, as its feed and as the forum, is read once.
func TestAForumKeptAsItsFeedBecomesTheForum(t *testing.T) {
	t.Parallel()
	st, _ := open(t)
	err := st.Update(func(d *store.Data) error {
		d.Started = true
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "https://research.lido.fi/posts.rss", State: store.Active, Cursor: `{"etag":"a"}`},
			&store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "https://gov.optimism.io/posts.rss", State: store.Probation},
			&store.Source{ID: d.NewID(), Kind: store.KindForum, Address: "https://gov.optimism.io", State: store.Active},
			&store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: "https://blog.lido.fi/rss/", State: store.Active, Cursor: `{"etag":"b"}`})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddStarting(st, Readers(http.DefaultClient), start); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		want := []store.Source{
			{Kind: store.KindForum, Address: "https://research.lido.fi", State: store.Active},
			{Kind: store.KindForum, Address: "https://gov.optimism.io", State: store.Active},
			{Kind: store.KindForum, Address: "https://gov.optimism.io", State: store.Removed},
			{Kind: store.KindFeed, Address: "https://blog.lido.fi/rss/", State: store.Active, Cursor: `{"etag":"b"}`},
		}
		for i, w := range want {
			s := d.Sources[i]
			if s.Kind != w.Kind || s.Address != w.Address || s.Cursor != w.Cursor {
				t.Errorf("source %d is %s at %q with cursor %q, want %s at %q with %q", i, s.Kind, s.Address, s.Cursor, w.Kind, w.Address, w.Cursor)
			}
		}
		if d.Sources[0].State != store.Active {
			t.Errorf("Lido's forum is %s, want it active as its feed was", d.Sources[0].State)
		}
		if live := d.Sources[1].State != store.Removed; live == (d.Sources[2].State != store.Removed) {
			t.Errorf("Optimism's forum is kept as %s and %s, want it read once", d.Sources[1].State, d.Sources[2].State)
		}
	})
}

func TestASourceIsAddedOnce(t *testing.T) {
	st, _ := open(t)
	src, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/Example_Client", store.Active, start)
	if err != nil || src.ID == 0 || src.State != store.Active || !src.Added.Equal(start) {
		t.Fatalf("added %+v, %v", src, err)
	}
	if _, _, err := kinds.Add(context.Background(), nil, st, "https://twitter.com/example_client", store.Active, start); !errors.Is(err, ErrThere) || !strings.Contains(err.Error(), "x.com/Example_Client") {
		t.Fatalf("added twice: %v", err)
	}
	if _, _, err := kinds.Add(context.Background(), nil, st, "geth", store.Active, start); !errors.Is(err, ErrNotASource) {
		t.Fatalf("words alone: %v", err)
	}
}

// A source removed and added again comes back as it was, with its
// cursor, rather than a second time.
func TestASourceRemovedAndAddedAgainComesBack(t *testing.T) {
	st, _ := open(t)
	src, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/a", store.Active, start)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Update(func(d *store.Data) error {
		d.Source(src.ID).Cursor = `{"user":"1"}`
		_, err := d.RemoveSource(src.ID)
		return err
	})
	back, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/a", store.Active, start.Add(time.Hour))
	if err != nil || back.ID != src.ID || back.State != store.Active || back.Cursor != `{"user":"1"}` || !back.Added.Equal(start) {
		t.Fatalf("added again: %+v, %v", back, err)
	}
	st.Read(func(d *store.Data) {
		if len(d.Sources) != 1 {
			t.Fatalf("the sources are %+v", d.Sources)
		}
	})
}

// A link added as a wire is one from now, however the app knew it: new,
// suggested, or removed as a source, and one listed already is refused.
func TestASourceIsAddedAsAWire(t *testing.T) {
	st, _ := open(t)
	_ = st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/Talked", State: store.Suggested, Why: "Named by a wire"},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/gone", State: store.Removed, Was: store.Active, Cursor: `{"user":"1"}`},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/read", State: store.Active})
		return nil
	})
	later := start.Add(time.Hour)
	for _, typed := range []string{"https://x.com/new", "https://x.com/talked", "https://x.com/gone"} {
		src, _, err := kinds.Add(context.Background(), nil, st, typed, store.Wire, later)
		if err != nil || src.State != store.Wire || !src.Since.Equal(later) || src.Why != "" {
			t.Errorf("%s added as a wire: %+v, %v", typed, src, err)
		}
	}
	if _, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/read", store.Wire, later); err == nil || err.Error() != "x.com/read is on Sources already, where the link mark on its row makes it a wire" {
		t.Errorf("a source read already, added as a wire: %v", err)
	}
	st.Read(func(d *store.Data) {
		var states []store.SourceState
		for _, s := range d.Sources {
			states = append(states, s.State)
		}
		if !slices.Equal(states, []store.SourceState{store.Wire, store.Wire, store.Active, store.Wire}) || d.Sources[1].Cursor == "" {
			t.Errorf("the sources are %v", states)
		}
	})
}

// A wire removed and added again as a source is one, so its row shows on
// the tab it was added on.
func TestAWireRemovedAndAddedAsASourceIsOne(t *testing.T) {
	st, _ := open(t)
	src, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/a", store.Wire, start)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Update(func(d *store.Data) error {
		_, err := d.RemoveSource(src.ID)
		return err
	})
	back, _, err := kinds.Add(context.Background(), nil, st, "https://x.com/a", store.Active, start.Add(time.Hour))
	if err != nil || back.ID != src.ID || back.State != store.Active {
		t.Fatalf("a wire removed and added as a source: %+v, %v", back, err)
	}
}

// A page that lists a site's articles is read itself, though its foot
// links to the feed of the whole site: the user gave the page.
func TestAListOfArticlesIsNotReplacedByTheSitesFeed(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/research":
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Research</title></head><body>
<a href="/research/one">What a rollup costs in blobs</a>
<a href="/research/two">How validators leave the queue</a>
<a href="/research/three">Why proofs of a block shrink</a>
<a href="/feed">RSS</a></body></html>`))
		case "/feed":
			_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>All</title></channel></rss>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	got, err := Readers(srv.Client()).Probe(context.Background(), srv.Client(), srv.URL+"/research")
	if err != nil || got.Kind != store.KindSite || got.Address != srv.URL+"/research" {
		t.Errorf("the page gave %+v, %v, want itself", got, err)
	}
}

// A source the app suggested, typed in by hand, is taken in as active,
// and so is one it suggested that was removed since, rather than refused
// or brought back as a suggestion.
func TestASuggestedSourceTypedInIsTakenIn(t *testing.T) {
	st, _ := open(t)
	_ = st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources,
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/Talked", State: store.Suggested, Why: "Named 3 times this week by accounts you follow"},
			&store.Source{ID: d.NewID(), Kind: store.KindX, Address: "https://x.com/gone", State: store.Removed, Was: store.Suggested, Why: "Posted in a story of the brief of 9 December"})
		return nil
	})
	later := start.Add(time.Hour)
	for _, typed := range []string{"https://x.com/talked", "x.com/gone"} {
		src, was, err := kinds.Add(context.Background(), nil, st, typed, store.Active, later)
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

// Bookmarks that were not read are told on Today with why: a sign-in Tim
// has to renew, and one X no longer takes. Read, or with X never
// connected, nothing is told, and neither is any other source that
// failed, which says so in its row on Sources.
func TestOnlyPicksThatWereNotReadAreTold(t *testing.T) {
	for name, c := range map[string]struct {
		kind             store.SourceKind
		skipped, failure string
		want             string
	}{
		"to be connected again": {store.KindBookmarks, "Press Connect once more", "", "Your bookmarks on X were not read. Press Connect once more"},
		"refused by X":          {store.KindBookmarks, "", "X did not take the sign-in", "Your bookmarks on X were not read. X did not take the sign-in"},
		"never connected":       {store.KindBookmarks, x.NotConnected.Error(), "", ""},
		"read":                  {store.KindBookmarks, "", "", ""},
		"an account on X":       {store.KindX, "", "X did not take the key", ""},
	} {
		o := Outcome{Kind: c.kind, Address: x.BookmarksPage, Collection: store.Collection{Skipped: c.skipped, Error: c.failure}}
		if got := kinds.UnreadPicks(o); got != c.want {
			t.Errorf("%s: told %q, want %q", name, got, c.want)
		}
	}
}
