package discover

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// trailLink is a link of a trail's page with the words it stands in.
type trailLink struct {
	link, words string
}

// trailPage is a page of a trail: its title, and the links of its
// article.
type trailPage struct {
	title string
	links []trailLink
}

// trailSite serves pages on hosts under example.com, which the test
// server's client sends to it, and keeps which it was asked for. Whole
// are answers served as they are, a front page or a feed.
func trailSite(t *testing.T, pages map[string]trailPage, whole ...map[string]string) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		link := "https://" + r.Host + r.URL.Path
		mu.Lock()
		asked = append(asked, link)
		mu.Unlock()
		for _, answers := range whole {
			if body, ok := answers[link]; ok {
				fmt.Fprint(w, body)
				return
			}
		}
		p, ok := pages[link]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var body strings.Builder
		for _, l := range p.links {
			fmt.Fprintf(&body, `<p>Meanwhile, <a href="%s">%s</a>, and more.</p>`, l.link, l.words)
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<html><head><title>%s</title></head><body><article><h1>%s</h1><p>%s</p>%s</article></body></html>", p.title, p.title, strings.Repeat("The stablecoin moved this week. ", 8), body.String())
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// trailFinder is a finder whose briefs hold items of the wire, in one
// story the judge read as news of Ethereum, and an item of a source that
// is no wire, and whose model reads each page by its address.
func trailFinder(t *testing.T, srv *httptest.Server, items []store.Item, m *modelStandIn) (*Finder, []store.Brief, []store.Source) {
	t.Helper()
	story := store.Story{ID: "wired", Judged: "judged", Score: 3}
	for _, it := range items {
		story.Items = append(story.Items, it.ID)
	}
	return trailFinderOf(t, srv, items, []store.Story{story}, m)
}

// trailFinderOf is trailFinder with the brief's stories as given.
func trailFinderOf(t *testing.T, srv *httptest.Server, items []store.Item, grouped []store.Story, m *modelStandIn) (*Finder, []store.Brief, []store.Source) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.NewBrief(now, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = append(items, store.Item{ID: "own", Source: 2, At: now.Add(-time.Hour), URL: "https://team.example.com/post", Title: "Not a wire's"})
		b.Stories = append(grouped, store.Story{ID: "own", Items: []string{"own"}, Judged: "judged", Score: 3})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f := &Finder{Store: st, Client: srv.Client(), Kinds: collect.Readers(srv.Client()), Model: func() stories.Model { return m.ask }}
	briefs, err := f.briefs(now)
	if err != nil {
		t.Fatal(err)
	}
	have := []store.Source{{ID: 1, State: store.Wire, Name: "mempoolbrief.com"}, {ID: 2, State: store.Active}}
	return f, briefs, have
}

// A wire's page cites a page that retold its news, among an
// advertisement and a related story, which cites another that retold
// it, which cites where it started, as the user's trail of 16 December
// 2026 went from mempoolbrief.com through cryptonews.net and bsc.news to
// the Senate's page of the hearing. A run follows the trail the same
// way: the model reads each page and names the links it cites, and only
// those are followed. Every site on the way is suggested and asked at
// once, as the user asked on 16 December 2026, each saying how it was
// reached. A page of other news ends its branch, and so does one on GitHub,
// unread and not suggested. A trail followed to its end is not followed
// again within the month.
func TestAWiresTrailIsFollowedToWhereItsNewsStarted(t *testing.T) {
	t.Parallel()
	const (
		wire    = "https://wire.example.com/usd1"
		retold  = "https://retold.example.com/news/usd1"
		again   = "https://again.example.com/news/usd1-backed"
		senate  = "https://senate.example.com/hearings/oversight"
		other   = "https://other.example.com/markets/today"
		beyond  = "https://beyond.example.com/never/read"
		ad      = "https://ads.example.com/buy/now"
		related = "https://related.example.com/stories/other"
		code    = "https://github.com/client/node/releases/tag/v2"
	)
	srv, asked := trailSite(t, map[string]trailPage{
		wire:   {"USD1 is fully backed, the regulator says", []trailLink{{ad, "Buy tokens now"}, {related, "read our other story"}, {retold, "as cryptonews reported"}}},
		retold: {"USD1 depegs, then the regulator speaks", []trailLink{{again, "bsc.news said"}, {other, "markets moved today"}}},
		again:  {"The regulator says USD1 is fully backed", []trailLink{{senate, "at the hearing on Tuesday"}, {code, "in its release"}, {retold, "as cryptonews reported"}}},
		senate: {"Oversight of prudential regulators", nil},
		other:  {"Markets today, all of them", []trailLink{{beyond, "never read past other news"}}},
	})
	m := &modelStandIn{
		verdicts: map[string]stories.Verdict{senate: stories.Origin, other: stories.Unrelated},
		picks: map[string][]string{
			wire: {"cryptonews"}, retold: {"bsc.news", "markets"}, again: {"hearing", "release"}, other: {"never read"},
		},
	}
	f, briefs, have := trailFinder(t, srv, []store.Item{{ID: "wired", Source: 1, At: now.Add(-time.Hour), URL: wire, Title: "USD1 is fully backed"}}, m)
	probed := map[string]time.Time{}
	var res Result
	model := f.model()
	got := f.trails(context.Background(), &model, briefs, have, nil, nil, probed, now, MaxTrailPages, &res, nil)
	if want := []string{wire, retold, again, other, senate}; !slices.Equal(asked(), want) {
		t.Fatalf("read %v, want the trail %v, nothing it does not cite and nothing past other news", asked(), want)
	}
	if res.TrailPages != 5 {
		t.Fatalf("counted %d pages, want 5", res.TrailPages)
	}
	// Each page read is kept for the log: how far from the wire, how
	// many links the model was given, and which it named.
	if w := res.Trail[0]; w.Link != wire || w.Step != 0 || w.Offered != 3 || !slices.Equal(w.Cited, []string{retold}) {
		t.Fatalf("the wire's page kept as %+v", w)
	}
	if s := res.Trail[4]; s.Link != senate || s.Step != 3 || s.Verdict != stories.Origin || s.Offered != 0 {
		t.Fatalf("the Senate's page kept as %+v", s)
	}
	// Every site on the trail is suggested, with how it was reached:
	// the pages that retold the news as wires of their own, the Senate
	// as where it started. The page of other news is not.
	type found struct{ site, link, why string }
	var sites []found
	for _, s := range got.Sites {
		if s.By != ByWires {
			t.Fatalf("%s found by %q, want behind the wire", s.Site, s.By)
		}
		sites = append(sites, found{s.Site, s.Link, s.Why})
	}
	want := []found{
		{"retold.example.com", retold, "Cited by your wire mempoolbrief.com, telling the same story"},
		{"again.example.com", again, "Cited by retold.example.com, telling a story your wire mempoolbrief.com told"},
		{"senate.example.com", senate, "Where a story your wire mempoolbrief.com told started, cited by again.example.com"},
	}
	if !slices.Equal(sites, want) {
		t.Fatalf("found %+v, want %+v", sites, want)
	}
	if len(got.Sources) != 0 {
		t.Fatalf("found %+v, want nothing on GitHub", got.Sources)
	}
	for _, s := range got.Sites {
		if !(kinds{f.Kinds}).dueSite(s, nil, nil) {
			t.Fatalf("%s found on the trail is not asked at once", s.Site)
		}
	}
	if !probed[trailKey(wire)].Equal(now) || !probed[pageKey(senate)].Equal(now) {
		t.Fatalf("noted %v, want the trail and its pages", probed)
	}
	if _, ok := probed[trailKey("https://team.example.com/post")]; ok {
		t.Fatal("followed the trail of an item that is no wire's")
	}
	before := len(asked())
	again2 := f.trails(context.Background(), &model, briefs, have, nil, probed, map[string]time.Time{}, now, MaxTrailPages, &Result{}, nil)
	if len(asked()) != before || len(again2.Sites) != 0 {
		t.Fatalf("followed the trail again within the month: %v", asked()[before:])
	}
}

// Find sources follows only Ethereum's news, as Tim asked on 19 December
// 2026, when a run suggested x.com/toly, x.com/BitGo and x.com/WrappedBTC
// from wire pages about Solana and wrapped Bitcoin. An item of a story the
// judge held to be news of another chain, of one set aside as not about
// crypto, or of one the judge has not read is not followed. A page whose
// news the model says is of another chain, the wire's own page too, ends
// its branch: the account on X it cites is not suggested, as an account
// on X is suggested unread.
func TestOnlyEthereumsNewsIsFollowed(t *testing.T) {
	t.Parallel()
	const (
		solana  = "https://wire.example.com/solana-q1-goal"
		chainOf = "https://wire.example.com/other-chain"
		aside   = "https://wire.example.com/football"
		unread  = "https://wire.example.com/not-judged"
		eth     = "https://wire.example.com/fusaka"
		team    = "https://team.example.com/fusaka-date"
	)
	srv, asked := trailSite(t, map[string]trailPage{
		solana: {"Yakovenko says Solana's Q1 goal is reachable", []trailLink{{"https://x.com/toly/status/1", "the co-founder posted"}}},
		eth:    {"The fork has a date", []trailLink{{team, "the team said"}}},
		team:   {"Fusaka's date", nil},
	})
	at := now.Add(-time.Hour)
	items := []store.Item{
		{ID: "solana", Source: 1, At: at, URL: solana, Title: "Solana's Q1 goal"},
		{ID: "chain", Source: 1, At: at, URL: chainOf, Title: "A lender on Solana"},
		{ID: "aside", Source: 1, At: at, URL: aside, Title: "The cup final"},
		{ID: "unread", Source: 1, At: at, URL: unread, Title: "Not judged yet"},
		{ID: "eth", Source: 1, At: at, URL: eth, Title: "The fork has a date"},
	}
	m := &modelStandIn{
		verdicts: map[string]stories.Verdict{team: stories.Origin},
		picks:    map[string][]string{solana: {"posted"}, eth: {"team"}},
		chains:   map[string]string{solana: "Solana"},
	}
	f, briefs, have := trailFinderOf(t, srv, items, []store.Story{
		// Grouping put the Solana item with Ethereum's news, as it put
		// Tim's under a story of Circle's deadline.
		{ID: "news", Items: []string{"solana", "eth"}, Judged: "judged", Score: 4},
		// Queued, so it is one of the stories kept, as Tim's was.
		{ID: "chain", Items: []string{"chain"}, Judged: "judged", Elsewhere: true, State: store.StateQueued},
		// Judged, so only its mark keeps it out.
		{ID: "aside", Items: []string{"aside"}, Judged: "judged", Aside: true},
		{ID: "unread", Items: []string{"unread"}},
	}, m)
	model := f.model()
	var res Result
	got := f.trails(context.Background(), &model, briefs, have, nil, nil, map[string]time.Time{}, now, MaxTrailPages, &res, nil)
	read := asked()
	slices.Sort(read)
	if want := []string{team, eth, solana}; !slices.Equal(read, want) {
		t.Fatalf("read %v, want only the pages of the story about Ethereum, %v", read, want)
	}
	for _, s := range got.Sources {
		if strings.Contains(s.Source.Address, "toly") {
			t.Fatalf("suggested %s, cited by news of Solana", s.Source.Address)
		}
	}
	var sites []string
	for _, s := range got.Sites {
		sites = append(sites, s.Site)
	}
	if !slices.Equal(sites, []string{"team.example.com"}) {
		t.Fatalf("suggested %v, want the team where Ethereum's news started", sites)
	}
	for _, p := range res.Trail {
		if p.Elsewhere != (p.Link == solana) {
			t.Fatalf("kept %+v, want only Solana's page as news of another chain", p)
		}
	}
}

// A trail goes at most trailSteps links from the wire item's page, and a
// run reads at most MaxTrailPages pages: an item whose trail the run's
// pages cut short is followed again by the next run.
func TestATrailStopsAfterItsStepsAndTheRunsPages(t *testing.T) {
	t.Parallel()
	pages := map[string]trailPage{}
	picks := map[string][]string{}
	var chain []string
	for i := range trailSteps + 3 {
		chain = append(chain, fmt.Sprintf("https://hop%d.example.com/news", i))
	}
	for i, l := range chain {
		var next []trailLink
		if i+1 < len(chain) {
			next = []trailLink{{chain[i+1], "the next hop said"}}
		}
		pages[l] = trailPage{fmt.Sprintf("A page that retold the news, hop %d", i), next}
		picks[l] = []string{"next hop"}
	}
	srv, asked := trailSite(t, pages)
	f, briefs, have := trailFinder(t, srv, []store.Item{{ID: "wired", Source: 1, At: now.Add(-time.Hour), URL: chain[0], Title: "News"}}, &modelStandIn{picks: picks})
	model := f.model()
	f.trails(context.Background(), &model, briefs, have, nil, nil, map[string]time.Time{}, now, MaxTrailPages, &Result{}, nil)
	if got := asked(); !slices.Equal(got, chain[:trailSteps+1]) {
		t.Fatalf("read %v, want the wire's page and %d steps", got, trailSteps)
	}

	// Wires with more items than the run has pages: the items past it
	// keep their trail for the next run, the newest first.
	srv2, asked2 := trailSite(t, map[string]trailPage{})
	var items []store.Item
	for i := range MaxTrailPages + 2 {
		items = append(items, store.Item{ID: fmt.Sprint(i), Source: 1, At: now.Add(-time.Duration(i) * time.Minute), URL: fmt.Sprintf("https://wire.example.com/%d", i), Title: "News"})
	}
	f2, briefs2, _ := trailFinder(t, srv2, items, &modelStandIn{})
	probed := map[string]time.Time{}
	model2 := f2.model()
	var res Result
	f2.trails(context.Background(), &model2, briefs2, have, nil, nil, probed, now, MaxTrailPages, &res, nil)
	if len(asked2()) != MaxTrailPages || res.TrailPages != MaxTrailPages {
		t.Fatalf("read %d pages, counted %d, want %d", len(asked2()), res.TrailPages, MaxTrailPages)
	}
	if _, ok := probed[trailKey(fmt.Sprintf("https://wire.example.com/%d", MaxTrailPages))]; ok {
		t.Fatal("noted a trail the run did not follow")
	}
	if _, ok := probed[trailKey("https://wire.example.com/0")]; !ok {
		t.Fatal("did not note the newest item's trail")
	}
}

// The model picks from a wire page's links that lead off its site, as
// https, once each, with what the page says around each, but the buttons
// that share the page, home pages and pictures.
func TestAWirePagesLinksToPickFrom(t *testing.T) {
	t.Parallel()
	html, err := testdata.ReadFile("testdata/wire.html")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(html)
	}))
	t.Cleanup(srv.Close)
	_, all, err := page.Reader{Client: srv.Client()}.Cites(context.Background(), srv.URL+"/told")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range citable(srv.URL+"/told", all) {
		got = append(got, c.Link)
	}
	want := []string{"https://blog.client.example/fork-date", "https://github.com/client/node/releases/tag/v2.0.0", "https://insecure.example/page"}
	if !slices.Equal(got, want) {
		t.Fatalf("links %v, want %v", got, want)
	}
	if said := citable(srv.URL+"/told", all)[0].Said; !strings.HasSuffix(said, "set the date for the fork in [a post of its own]") {
		t.Fatalf("said %q, want the words around the link", said)
	}
}

// A page on a wire's trail told the news, which does not make its site a
// source: the site is asked at its front page too, and suggested only when
// it has a feed whose posts are news. The user's report of 23 December 2026
// had one page of a project's documentation, the notice that it winds
// down, suggested as a source.
func TestASiteOnAWiresTrailIsASourceOnlyWhenItPublishesNews(t *testing.T) {
	t.Parallel()
	const (
		wire  = "https://wire.example.com/winddown"
		found = "https://found.example.com/news/winddown"
		front = "https://found.example.com/"
		feed  = "https://found.example.com/feed.xml"
	)
	plain := "<!doctype html><html><head><title>Home</title></head><body><p>Welcome.</p></body></html>"
	names := `<!doctype html><html><head><title>Home</title><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head><body></body></html>`
	var posts strings.Builder
	for i := range 3 {
		at := now.Add(-time.Duration(i+1) * time.Hour).Format(time.RFC1123Z)
		fmt.Fprintf(&posts, "<item><title>The foundation opens its grant round %d</title><link>https://found.example.com/news/%d</link><pubDate>%s</pubDate></item>", i, i, at)
	}
	rss := `<?xml version="1.0"?><rss version="2.0"><channel><title>Found</title>` + posts.String() + `</channel></rss>`
	for _, c := range []struct {
		name    string
		site    map[string]string
		notNews bool
		failed  string
	}{
		{"no feed behind it", map[string]string{front: plain}, false, NoPosts},
		{"a front page that does not answer", nil, false, NotRead},
		{"a feed of news", map[string]string{front: names, feed: rss}, false, ""},
		{"a feed of documentation", map[string]string{front: names, feed: rss}, true, "news"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			srv, _ := trailSite(t, map[string]trailPage{
				wire:  {title: "The rollup winds down, its team says", links: []trailLink{{found, "in a notice on Tuesday"}}},
				found: {title: "Mainnet winddown notice"},
			}, c.site)
			m := &modelStandIn{verdicts: map[string]stories.Verdict{found: stories.Origin}, picks: map[string][]string{wire: {"notice"}}, notNews: c.notNews}
			f, _, _ := trailFinder(t, srv, []store.Item{{ID: "wired", Source: 1, At: now.Add(-time.Hour), URL: wire, Title: "The rollup winds down"}}, m)
			if err := f.Store.Update(func(d *store.Data) error {
				d.Sources = append(d.Sources,
					&store.Source{ID: 1, Kind: store.KindFeed, Address: "https://wire.example.com/feed.xml", Name: "mempoolbrief.com", State: store.Wire, Added: now, Since: now},
					&store.Source{ID: 2, Kind: store.KindFeed, Address: "https://team.example.com/feed.xml", State: store.Active, Added: now, Since: now})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			res, err := f.Find(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			got := suggested(f.Store)
			if c.failed == "" {
				s, ok := got["feed "+feed]
				if !ok || len(got) != 1 || s.By != ByWires || s.Why != "Where a story your wire mempoolbrief.com told started" {
					t.Errorf("suggested %+v, left out %+v, want the site's feed", got, res.LeftOut)
				}
				return
			}
			if len(got) != 0 {
				t.Errorf("suggested %v, want nothing", keys(got))
			}
			if len(res.LeftOut) != 1 || !slices.Equal(res.LeftOut[0].Failed, []string{c.failed}) {
				t.Errorf("left out %+v, want the site, for %q", res.LeftOut, c.failed)
			}
		})
	}
}
