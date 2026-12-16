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
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// trailPage is a page of a trail: its title, and the links of its
// article.
type trailPage struct {
	title string
	links []string
}

// trailSite serves pages on hosts under example.com, which the test
// server's client sends to it, and keeps which it was asked for.
func trailSite(t *testing.T, pages map[string]trailPage) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		link := "https://" + r.Host + r.URL.Path
		mu.Lock()
		asked = append(asked, link)
		mu.Unlock()
		p, ok := pages[link]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var body strings.Builder
		for _, l := range p.links {
			fmt.Fprintf(&body, `<p>As <a href="%s">reported here</a>, the news moved on.</p>`, l)
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<html><head><title>%s</title></head><body><article><h1>%s</h1>%s</article></body></html>", p.title, p.title, body.String())
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// trailFinder is a finder whose briefs hold one item of the wire, with
// links, and whose model reads each page by its address.
func trailFinder(t *testing.T, srv *httptest.Server, links []string, verdicts map[string]stories.Verdict) (*Finder, []store.Brief, []store.Source, *modelStandIn) {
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
		b.Items = []store.Item{
			{ID: "wired", Source: 1, At: now.Add(-time.Hour), URL: "https://wire.example.com/usd1", Title: "USD1 is fully backed, the regulator says", Links: links},
			{ID: "own", Source: 2, At: now.Add(-time.Hour), URL: "https://team.example.com/post", Title: "Not a wire's", Links: links},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m := &modelStandIn{verdicts: verdicts, firstHand: true}
	f := &Finder{Store: st, Client: srv.Client(), Kinds: collect.Readers(srv.Client()), Model: func() stories.Model { return m.ask }}
	briefs, err := f.briefs(now)
	if err != nil {
		t.Fatal(err)
	}
	have := []store.Source{{ID: 1, State: store.Wire, Name: "mempoolbrief.com"}, {ID: 2, State: store.Active}}
	return f, briefs, have, m
}

// A wire's item links to a page that retold its news, which links to
// another that retold it, which links to where it started, as the
// user's trail of 16 December 2026 went from mempoolbrief.com through
// cryptonews.net and bsc.news to the Senate's page of the hearing. A
// run follows the links the same way, the model reading each page, and
// gives the site where the news started, to ask at once. A page of
// other news ends its trail, a home page or a picture is no citation,
// and a page read is not read again on the trail. A trail followed to
// its end is not followed again within the month.
func TestAWiresTrailIsFollowedToWhereItsNewsStarted(t *testing.T) {
	t.Parallel()
	const (
		retold  = "https://retold.example.com/news/usd1"
		again   = "https://again.example.com/news/usd1-backed"
		senate  = "https://senate.example.com/hearings/oversight"
		other   = "https://other.example.com/markets/today"
		beyond  = "https://beyond.example.com/never/read"
		home    = "https://retold.example.com/"
		picture = "https://images.example.com/usd1.png"
	)
	srv, asked := trailSite(t, map[string]trailPage{
		retold: {"USD1 depegs, then the regulator speaks", []string{again, other}},
		again:  {"The regulator says USD1 is fully backed", []string{senate, retold}},
		senate: {"Oversight of prudential regulators", nil},
		other:  {"Markets today", []string{beyond}},
		beyond: {"Never read", nil},
	})
	f, briefs, have, m := trailFinder(t, srv, []string{home, picture, retold}, map[string]stories.Verdict{
		retold: stories.Retelling, again: stories.Retelling, senate: stories.Origin, other: stories.Unrelated,
	})
	probed := map[string]time.Time{}
	var res Result
	model := f.model()
	got := f.trails(context.Background(), &model, briefs, have, nil, nil, probed, now, &res, nil)
	if want := []string{retold, again, other, senate}; !slices.Equal(asked(), want) {
		t.Fatalf("read %v, want the trail %v and nothing past other news", asked(), want)
	}
	if res.TrailPages != 4 {
		t.Fatalf("counted %d pages, want 4", res.TrailPages)
	}
	if len(got.Sites) != 1 || got.Sites[0].Site != "senate.example.com" || got.Sites[0].Link != senate || got.Sites[0].By != ByWires {
		t.Fatalf("found %+v, want the Senate's site, found behind the wire", got.Sites)
	}
	if why := got.Sites[0].Why; !strings.Contains(why, "mempoolbrief.com") {
		t.Fatalf("why %q, want the wire named", why)
	}
	if !(kinds{f.Kinds}).dueSite(got.Sites[0], nil, now) {
		t.Fatal("the site where the news started is not asked at once")
	}
	// The model was asked of each page with the item's own title, as
	// the news it looks for.
	for _, a := range m.asked {
		if !strings.HasPrefix(a, "page ") {
			t.Fatalf("asked %q, want pages only", a)
		}
	}
	if !probed[trailKey("https://wire.example.com/usd1")].Equal(now) || !probed[pageKey(senate)].Equal(now) {
		t.Fatalf("noted %v, want the trail and its pages", probed)
	}
	if _, ok := probed[trailKey("https://team.example.com/post")]; ok {
		t.Fatal("followed the links of an item that is no wire's")
	}
	before := len(asked())
	again2 := f.trails(context.Background(), &model, briefs, have, nil, probed, map[string]time.Time{}, now, &Result{}, nil)
	if len(asked()) != before || len(again2.Sites) != 0 {
		t.Fatalf("followed the trail again within the month: %v", asked()[before:])
	}
}

// A trail goes at most trailSteps links from the wire's item, and a run
// reads at most MaxTrailPages pages: an item whose trail the run's
// pages cut short is followed again by the next run.
func TestATrailStopsAfterItsStepsAndTheRunsPages(t *testing.T) {
	t.Parallel()
	pages := map[string]trailPage{}
	verdicts := map[string]stories.Verdict{}
	var chain []string
	for i := range trailSteps + 2 {
		chain = append(chain, fmt.Sprintf("https://hop%d.example.com/news", i))
	}
	for i, l := range chain {
		var next []string
		if i+1 < len(chain) {
			next = []string{chain[i+1]}
		}
		pages[l] = trailPage{fmt.Sprintf("A page that retold the news, hop %d", i), next}
		verdicts[l] = stories.Retelling
	}
	srv, asked := trailSite(t, pages)
	f, briefs, have, _ := trailFinder(t, srv, chain[:1], verdicts)
	probed := map[string]time.Time{}
	model := f.model()
	f.trails(context.Background(), &model, briefs, have, nil, nil, probed, now, &Result{}, nil)
	if got := asked(); !slices.Equal(got, chain[:trailSteps]) {
		t.Fatalf("read %v, want the first %d steps", got, trailSteps)
	}

	// Wires with more items than the run has pages: the items past it
	// keep their trail for the next run.
	srv2, asked2 := trailSite(t, map[string]trailPage{})
	f2, _, _, _ := trailFinder(t, srv2, nil, nil)
	var items []store.Item
	for i := range MaxTrailPages + 2 {
		items = append(items, store.Item{ID: fmt.Sprint(i), Source: 1, At: now.Add(-time.Duration(i) * time.Minute), URL: fmt.Sprintf("https://wire.example.com/%d", i), Title: "News", Links: []string{fmt.Sprintf("https://gone%d.example.com/page", i)}})
	}
	briefs2 := []store.Brief{{ID: "b", Window: store.Window{From: now.Add(-24 * time.Hour), To: now}, Items: items}}
	probed2 := map[string]time.Time{}
	model2 := f2.model()
	var res Result
	f2.trails(context.Background(), &model2, briefs2, have, nil, nil, probed2, now, &res, nil)
	if len(asked2()) != MaxTrailPages || res.TrailPages != MaxTrailPages {
		t.Fatalf("read %d pages, counted %d, want %d", len(asked2()), res.TrailPages, MaxTrailPages)
	}
	// The newest first: the item past the run's pages is followed next time.
	if _, ok := probed2[trailKey(fmt.Sprintf("https://wire.example.com/%d", MaxTrailPages))]; ok {
		t.Fatal("noted a trail the run did not follow")
	}
	if _, ok := probed2[trailKey("https://wire.example.com/0")]; !ok {
		t.Fatal("did not note the newest item's trail")
	}
}
