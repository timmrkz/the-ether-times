package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// pages follows every link on github.com, counts what it was asked, and
// fails or panics for the links it is told to.
type pages struct {
	mu    sync.Mutex
	asked map[string]int
	keys  []string
	fail  map[string]bool
	panic map[string]bool
}

func (p *pages) Follows(link string) bool { return strings.HasPrefix(link, "https://github.com/") }

func (p *pages) Follow(_ context.Context, link, key string) (store.Linked, error) {
	p.mu.Lock()
	if p.asked == nil {
		p.asked = map[string]int{}
	}
	p.asked[link]++
	p.keys = append(p.keys, key)
	p.mu.Unlock()
	switch {
	case p.panic[link]:
		panic("a follower's fault")
	case p.fail[link]:
		return store.Linked{}, errors.New("GitHub answered 403")
	}
	return store.Linked{URL: "ignored", Title: "title of " + link, Text: "README of " + link}, nil
}

func (p *pages) times(link string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.asked[link]
}

// post is an item of a post that is only a link, with the card its
// source sent beside the link.
func post(id, link string) store.Item {
	return store.Item{ID: id, At: start.Add(-time.Hour), URL: "https://x.com/a/status/" + id, Text: "https://t.co/" + id,
		Links: []string{link}, Linked: []store.Linked{{URL: link, Title: "the card of " + link}}, Kind: "post"}
}

// posts is a source whose posts its address names, links separated by
// commas, each post linking to one.
func posts() reader {
	return func(_ context.Context, req sources.Request) (sources.Result, error) {
		var out []store.Item
		for i, link := range strings.Split(req.Source.Address, ",") {
			out = append(out, post(fmt.Sprintf("%s-%d", req.Source.Address, i), link))
		}
		return sources.Result{Items: out}, nil
	}
}

func following(st *store.Store, p *pages, parallel int) *Collector {
	return &Collector{Store: st, Keys: keyring{keys.GitHub: "gh-token"}, Parallel: parallel, Kinds: map[store.SourceKind]Kind{
		store.KindX:      {Reader: posts()},
		store.KindGitHub: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) { return sources.Result{}, nil }), Key: keys.GitHub, Follow: p},
	}}
}

func TestANewItemsLinkIsReadInPlaceOfWhatItsSourceSaid(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindX, "https://github.com/a/b,https://example.org/post")
	p := &pages{}
	res, err := following(st, p, 1).Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, st, res.Brief)
	byID := map[string]store.Item{}
	for _, it := range got {
		byID[it.URL] = it
	}
	repo := byID["https://x.com/a/status/https://github.com/a/b,https://example.org/post-0"]
	want := store.Linked{URL: "https://github.com/a/b", Title: "title of https://github.com/a/b", Text: "README of https://github.com/a/b", Followed: true}
	if len(repo.Linked) != 1 || repo.Linked[0] != want {
		t.Errorf("linked %+v: want what the follower read, in place of the card", repo.Linked)
	}
	other := byID["https://x.com/a/status/https://github.com/a/b,https://example.org/post-1"]
	if len(other.Linked) != 1 || other.Linked[0].Followed || other.Linked[0].Title != "the card of https://example.org/post" {
		t.Errorf("a link no kind follows keeps its card: %+v", other.Linked)
	}
	if res.Followed != 1 || p.keys[0] != "gh-token" {
		t.Errorf("%+v with keys %v: want one link read with the GitHub key", res, p.keys)
	}
}

// Ten posts of one day share a repository: it is read once, from
// sources read side by side, and not again in a later collection.
func TestALinkIsReadOncePerBrief(t *testing.T) {
	st, c := open(t)
	var addresses []string
	for i := range 10 {
		addresses = append(addresses, fmt.Sprintf("https://github.com/a/b,https://github.com/a/s%d", i))
	}
	add(t, st, store.KindX, addresses...)
	p := &pages{}
	col := following(st, p, 4)
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := p.times("https://github.com/a/b"); n != 1 {
		t.Errorf("the shared link was read %d times, want once", n)
	}
	for _, it := range items(t, st, res.Brief) {
		if len(it.Linked) != 1 || !it.Linked[0].Followed {
			t.Errorf("item %s has %+v", it.ID, it.Linked)
		}
	}
	if res.Followed != 11 {
		t.Errorf("followed %d, want the shared link and the ten others", res.Followed)
	}

	// A new post of the same day with the shared link takes what the
	// brief has.
	add(t, st, store.KindX, "https://github.com/a/b")
	c.move(time.Hour)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := p.times("https://github.com/a/b"); n != 1 {
		t.Errorf("the shared link was read %d times after a second collection, want once", n)
	}
}

func TestACollectionReadsAtMostFollowMostLinks(t *testing.T) {
	st, _ := open(t)
	var links []string
	for i := range FollowMost + 10 {
		links = append(links, fmt.Sprintf("https://github.com/a/r%d", i))
	}
	add(t, st, store.KindX, strings.Join(links, ","))
	p := &pages{}
	res, err := following(st, p, 1).Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, l := range links {
		asked += p.times(l)
	}
	if asked != FollowMost || res.Followed != FollowMost || res.Found != len(links) {
		t.Errorf("asked %d, %+v: want %d links read and every post kept", asked, res, FollowMost)
	}
}

func TestAnItemReadsAtMostThreeOfItsLinks(t *testing.T) {
	st, _ := open(t)
	reads := reader(func(context.Context, sources.Request) (sources.Result, error) {
		it := post("many", "https://github.com/a/0")
		it.Links = []string{"https://github.com/a/0", "https://github.com/a/1", "https://example.org", "https://github.com/a/2", "https://github.com/a/3"}
		return sources.Result{Items: []store.Item{it}}, nil
	})
	add(t, st, store.KindFeed, "f")
	p := &pages{}
	col := following(st, p, 1)
	col.Kinds[store.KindFeed] = Kind{Reader: reads}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if p.times("https://github.com/a/2") != 1 || p.times("https://github.com/a/3") != 0 {
		t.Errorf("asked %v: want the first three links a kind follows", p.asked)
	}
}

// A link that fails, or a follower that panics, leaves the item as its
// source gave it, and its source is not failed for it.
func TestALinkThatCannotBeReadIsNoFailure(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindX, "https://github.com/a/broken,https://github.com/a/faulty,https://github.com/a/fine")
	p := &pages{fail: map[string]bool{"https://github.com/a/broken": true}, panic: map[string]bool{"https://github.com/a/faulty": true}}
	res, err := following(st, p, 1).Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 3 || res.Failed != 0 || res.Followed != 1 {
		t.Errorf("%+v: want all three posts, no failure, one link read", res)
	}
	if h := source(st, ids[0]).Health; len(h) != 1 || h[0].Error != "" {
		t.Errorf("health %+v", h)
	}
	for _, it := range items(t, st, res.Brief) {
		if strings.Contains(it.Links[0], "fine") != it.Linked[0].Followed {
			t.Errorf("%s has %+v", it.Links[0], it.Linked)
		}
	}
}

func TestASeenItemsLinksAreNotReadAgain(t *testing.T) {
	st, c := open(t)
	add(t, st, store.KindX, "https://github.com/a/b")
	p := &pages{}
	col := following(st, p, 1)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// The brief no longer holds what was followed, the way a brief's
	// file from before this change does not: the item is seen all the
	// same, and its link is not read.
	c.move(time.Hour)
	b, _ := stories.Current(st)
	_ = st.UpdateBrief(b, func(b *store.Brief) error {
		for i := range b.Items {
			b.Items[i].Linked = nil
		}
		return nil
	})
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := p.times("https://github.com/a/b"); n != 1 {
		t.Errorf("read %d times, want once", n)
	}
}

// The user's report on 11 December 2026: a post that was only a link to
// a repository was judged on its few words, never the README. Here the
// post is collected, its link read by the GitHub kind from GitHub's API,
// and the judge's question holds the README.
func TestALinkOnlyPostReachesTheJudgeWithItsREADME(t *testing.T) {
	gh := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/example/zk-wallet":
			_, _ = w.Write([]byte(`{"full_name":"example/zk-wallet","description":"A smart wallet that signs with passkeys"}`))
		case "/repos/example/zk-wallet/readme":
			_, _ = w.Write([]byte("# zk-wallet\n\n[![CI](https://x/badge.svg)](https://x)\n\nIt turns any account into a smart wallet with **EIP-7702**, for one transaction at a time.\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gh.Close)
	client := sources.Client()
	client.Transport = gh.Client().Transport

	st, _ := open(t)
	add(t, st, store.KindX, "https://github.com/example/zk-wallet")
	col := &Collector{Store: st, Keys: keyring{}, Parallel: 1, Kinds: map[store.SourceKind]Kind{
		store.KindX:      {Reader: posts()},
		store.KindGitHub: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) { return sources.Result{}, nil }), Key: keys.GitHub, Follow: github.Reader{Client: client, API: gh.URL}},
	}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.Brief(res.Brief)
	if err != nil {
		t.Fatal(err)
	}
	it := b.Items[0]
	byID := map[string]store.Item{it.ID: it}
	ask := stories.JudgeAsk(store.Story{ID: "s", Items: []string{it.ID}}, "brief", "", "", start, byID, nil)
	for _, want := range []string{
		"The page it links to: example/zk-wallet: A smart wallet that signs with passkeys.",
		"It turns any account into a smart wallet with EIP-7702, for one transaction at a time.",
	} {
		if !strings.Contains(ask.User, want) {
			t.Errorf("the judge reads\n%s\nwithout %q", ask.User, want)
		}
	}
	if strings.Contains(ask.User, "the card of") || strings.Contains(ask.User, "badge") {
		t.Errorf("the judge reads the card or the badges:\n%s", ask.User)
	}
}
