package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/trace/tracetest"
	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// pages follows every link on github.com, counts what it was asked, and
// fails, panics or answers that GitHub's limit is spent for the links it
// is told to. With hold set, a read says it started on started and
// waits until hold is closed.
type pages struct {
	mu      sync.Mutex
	asked   map[string]int
	keys    []string
	fail    map[string]bool
	panic   map[string]bool
	limited map[string]bool
	hold    chan struct{}
	started chan struct{}
	// took is called for each read, so a test's clock moves by it.
	took func()
}

// startedChan is where a held read says it started.
func (p *pages) startedChan() chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started == nil {
		p.started = make(chan struct{}, 1)
	}
	return p.started
}

func (p *pages) Follows(link string) bool { return strings.HasPrefix(link, "https://github.com/") }

func (p *pages) Follow(ctx context.Context, link, key string) (store.Linked, error) {
	p.mu.Lock()
	if p.asked == nil {
		p.asked = map[string]int{}
	}
	p.asked[link]++
	p.keys = append(p.keys, key)
	hold := p.hold
	if p.took != nil {
		p.took()
	}
	p.mu.Unlock()
	if hold != nil {
		p.startedChan() <- struct{}{}
		select {
		case <-hold:
		case <-ctx.Done():
			return store.Linked{}, ctx.Err()
		}
	}
	switch {
	case p.limited[link]:
		return store.Linked{}, fmt.Errorf("api.github.com: %w", sources.ErrLimited)
	case p.panic[link]:
		panic("a follower's fault")
	case p.fail[link]:
		return store.Linked{}, errors.New("GitHub answered 403")
	}
	return store.Linked{URL: "ignored", Title: "title of " + link, Text: "README of " + link, Uncut: "README of " + link + ", to its end"}, nil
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
		store.KindGitHub: {Key: keys.GitHub, Follow: p},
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
	if len(repo.Linked) != 1 || !reflect.DeepEqual(repo.Linked[0], want) {
		t.Errorf("linked %+v: want what the follower read, in place of the card", repo.Linked)
	}
	other := byID["https://x.com/a/status/https://github.com/a/b,https://example.org/post-1"]
	if len(other.Linked) != 1 || other.Linked[0].Followed || other.Linked[0].Title != "the card of https://example.org/post" {
		t.Errorf("a link no kind follows keeps its card: %+v", other.Linked)
	}
	if res.Followed != (Following{Read: 1, Unknown: 1}) || p.keys[0] != "gh-token" {
		t.Errorf("%+v with keys %v: want one link read with the GitHub key, and one no kind follows", res, p.keys)
	}
}

// regulator reads the pages of cftc.gov the way page.Reader does, and says of
// each its description and then what it says. One it is told to fails.
type regulator struct {
	asked []string
	says  map[string]string
}

func (*regulator) Follows(link string) bool { return strings.HasPrefix(link, "https://") }

func (r *regulator) Follow(_ context.Context, link, _ string) (store.Linked, error) {
	r.asked = append(r.asked, link)
	if r.says[link] == "" {
		return store.Linked{}, fmt.Errorf("www.cftc.gov: %w, 403 Forbidden", sources.ErrStatus)
	}
	return store.Linked{Text: r.says[link], Whole: r.says[link]}, nil
}

// The CFTC's feeds give titles alone. Its approval of an exchange built on a
// blockchain, on 16 November 2026, had one that named nothing of it, and its
// page says it in the first sentence. The remarks to the makers of beer come
// to crypto far down, and are not about it. A page that cannot be read leaves
// the title. A page that is about crypto and says so further down, as the
// CFTC's account of its year does, gives the item those lines too, whether its
// feed gave it a text or not. No page is read for an item whose text names
// crypto, for one of anybody else or for one seen before.
func TestARegulatorsTitleGetsTheFirstLinesOfItsPage(t *testing.T) {
	st, c := open(t)
	const cftc = "https://www.cftc.gov/PressRoom/SpeechesTestimony/"
	said := func(id, link, text string) store.Item {
		return store.Item{ID: id, At: start.Add(-time.Hour), URL: link, Title: "Statement " + id, Text: text, Kind: "article"}
	}
	add(t, st, store.KindFeed, cftc+"rss")
	long := strings.Repeat("Thank you to the makers of beer. ", 20)
	p := &regulator{says: map[string]string{
		cftc + "market":          "The CFTC approved the applications of a firm utilizing blockchain-based architecture. A blockchain settles, and a blockchain clears.",
		cftc + "beer":            "Good morning. " + long + "Now to stablecoins.",
		cftc + "told":            "What the page says.",
		cftc + "year":            "A year of work. " + long + "\n## Rules for tokenized collateral\nThey came first. Then came stablecoins, and the first bitcoin perpetual.",
		cftc + "rule":            long + "It opens the way for tokenized stocks. Trading on a blockchain, and settling in stablecoins, was held up by it. " + long,
		"https://wire.example/1": "What a wire says.",
	}}
	col := &Collector{Store: st, Keys: keyring{}, Parallel: 1, Page: p, Kinds: map[store.SourceKind]Kind{
		store.KindFeed: {Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
			return sources.Result{Items: []store.Item{
				said("market", cftc+"market", ""), said("beer", cftc+"beer", ""), said("refused", cftc+"refused", ""),
				said("told", cftc+"told", "What the feed says."), said("year", cftc+"year", ""), said("rule", cftc+"rule", "The price rule ends."),
				said("named", cftc+"named", "A rule for stablecoins."), said("wire", "https://wire.example/1", ""),
			}}, nil
		})},
	}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]store.Item{}
	for _, it := range items(t, st, res.Brief) {
		got[it.ID] = it
	}
	if !stories.CryptoWords(got["market"]) || stories.CryptoWords(got["beer"]) {
		t.Errorf("the exchange says %q and the beer %q, want the first alone to name crypto", got["market"].Text, got["beer"].Text)
	}
	if n := len([]rune(got["beer"].Text)); n != ledeMost {
		t.Errorf("the beer has %d letters, want %d", n, ledeMost)
	}
	if got["refused"].Text != "" || got["told"].Text != "What the feed says." || got["wire"].Text != "" {
		t.Errorf("refused %q, told %q, wire %q: want each as its feed gave it", got["refused"].Text, got["told"].Text, got["wire"].Text)
	}
	if y := got["year"].Text; !strings.HasPrefix(y, "A year of work. ") || !strings.HasSuffix(y, "\n\nRules for tokenized collateral\n\nThey came first. Then came stablecoins, and the first bitcoin perpetual.") {
		t.Errorf("the year says %q, want its first lines and where it comes to crypto", y)
	}
	if r := got["rule"].Text; !strings.HasPrefix(r, "The price rule ends.\n\nIt opens the way for tokenized stocks. Trading on a blockchain") || len(r) != len("The price rule ends.\n\n")+ledeMost {
		t.Errorf("the rule says %q, want what its feed said and %d letters from where its page comes to crypto", r, ledeMost)
	}
	if m := got["market"].Text; strings.Contains(m, "\n") {
		t.Errorf("the exchange says %q, want its first lines alone, which name crypto", m)
	}
	c.move(time.Hour)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{cftc + "market", cftc + "beer", cftc + "refused", cftc + "told", cftc + "year", cftc + "rule"}; !slices.Equal(p.asked, want) {
		t.Errorf("asked %q, want each page of an item that names no crypto once: %q", p.asked, want)
	}
}

// The kinds read with one key share its limit. With none each has its own, so
// a regulator that does not answer in time costs X's links nothing.
func TestALimitIsSharedByTheKey(t *testing.T) {
	t.Parallel()
	if a, b := (Kind{Name: "Page"}).api(), (Kind{Name: "X", Key: keys.X, FollowsFree: true}).api(); a == b {
		t.Errorf("both share the limit of %q", a)
	}
	if a, b := (Kind{Name: "GitHub", Key: keys.GitHub}).api(), (Kind{Name: "GitHub issues", Key: keys.GitHub}).api(); a != b {
		t.Errorf("two kinds with one key have the limits of %q and %q", a, b)
	}
}

// Ten posts of one day share a repository: it is read once, from
// sources read side by side, and not again in a later collection.
// A wire's items retell and link many pages, so their links are not
// read, and leave what a collection reads to the sources that tell first.
func TestAWiresLinksAreNotRead(t *testing.T) {
	st, _ := open(t)
	ids := add(t, st, store.KindX, "https://github.com/a/wire", "https://github.com/a/told")
	if err := st.Update(func(d *store.Data) error {
		d.Source(ids[0]).State = store.Wire
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := &pages{}
	if _, err := following(st, p, 1).Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if p.times("https://github.com/a/wire") != 0 || p.times("https://github.com/a/told") != 1 {
		t.Errorf("asked %v, want only the link of the source that is no wire", p.asked)
	}
}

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
	if res.Followed.Read != 11 {
		t.Errorf("followed %+v, want the shared link and the ten others read", res.Followed)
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
	for _, c := range []struct {
		name string
		keys keyring
		most int
	}{
		{"with the GitHub key", keyring{keys.GitHub: "gh-token"}, FollowMost},
		{"without it", keyring{}, FollowWithoutKey},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, _ := open(t)
			var links []string
			for i := range c.most + 10 {
				links = append(links, fmt.Sprintf("https://github.com/a/r%d", i))
			}
			add(t, st, store.KindX, strings.Join(links, ","))
			p := &pages{}
			col := following(st, p, 1)
			col.Keys = c.keys
			res, err := col.Collect(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			asked := 0
			for _, l := range links {
				asked += p.times(l)
			}
			if asked != c.most || res.Followed != (Following{Read: c.most, Left: 10}) || res.Found != len(links) {
				t.Errorf("asked %d, %+v: want %d links read, 10 left, and every post kept", asked, res, c.most)
			}
		})
	}
}

// GitHub's limit spent for the hour: the link it refused for that and
// those not yet asked are left for the next collection, since GitHub
// would refuse each of them too.
func TestTheAPIsLimitSpentLeavesTheRest(t *testing.T) {
	st, _ := open(t)
	add(t, st, store.KindX, "https://github.com/a/1,https://github.com/a/limited,https://github.com/a/3,https://github.com/a/4")
	p := &pages{limited: map[string]bool{"https://github.com/a/limited": true}}
	res, err := following(st, p, 1).Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Followed != (Following{Read: 1, Left: 3}) || p.times("https://github.com/a/3") != 0 {
		t.Errorf("%+v, asked %v", res.Followed, p.asked)
	}
}

// quoted reads posts on X, and fails with refusal for the post "9".
type quoted struct {
	mu      sync.Mutex
	asked   []string
	refusal error
}

func (*quoted) Follows(link string) bool { return strings.HasPrefix(link, "https://x.com/") }

func (q *quoted) Follow(ctx context.Context, link, key string) (store.Linked, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ends := ctx.Deadline(); !ends {
		key += " without an end"
	}
	q.asked = append(q.asked, link+key)
	if strings.HasSuffix(link, "/9") {
		return store.Linked{}, q.refusal
	}
	return store.Linked{Title: "A post by MetaMask", Text: "Money Account is live."}, nil
}

// "RWAs are thriving on Arbitrum", a post of December 2026, says so of the
// post it quotes, which the judge never read. The quoted post is read with
// no key and the post's own picture is not. X out of its limit, or hanging,
// is asked no more in this collection, and costs the links to GitHub nothing.
func TestAPostIsReadWithThePostItQuotes(t *testing.T) {
	for name, refusal := range map[string]error{"the limit spent": sources.ErrLimited, "no answer in time": context.DeadlineExceeded} {
		t.Run(name, func(t *testing.T) { quotedPost(t, refusal) })
	}
}

func quotedPost(t *testing.T, refusal error) {
	t.Helper()
	st, _ := open(t)
	add(t, st, store.KindX, "https://x.com/ethereumJoseph")
	links := [][]string{
		{"https://x.com/a/status/1/photo/1", "https://x.com/MetaMask/status/7"},
		{"https://x.com/b/status/9", "https://x.com/b/status/10", "https://github.com/a/b"},
	}
	q, p := &quoted{refusal: refusal}, &pages{}
	col := following(st, p, 1)
	col.Keys = keyring{keys.GitHub: "gh-token", keys.X: "x-key"}
	col.Kinds[store.KindX] = Kind{Post: x.Post, Follow: q, FollowsFree: true, Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
		var out []store.Item
		for i, l := range links {
			it := post(fmt.Sprint(i+1), l[0])
			it.Links, it.Linked = l, nil
			out = append(out, it)
		}
		return sources.Result{Items: out}, nil
	})}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items(t, st, res.Brief) {
		if strings.HasSuffix(it.URL, "/1") && (len(it.Linked) != 1 || it.Linked[0].Text != "Money Account is live." || !it.Linked[0].Followed) {
			t.Errorf("the post's links lead to %+v: want the post it quotes alone", it.Linked)
		}
	}
	if want := []string{"https://x.com/MetaMask/status/7", "https://x.com/b/status/9"}; !slices.Equal(q.asked, want) {
		t.Errorf("X was asked for %q, want %q", q.asked, want)
	}
	if res.Followed != (Following{Read: 2, Left: 2}) || p.times("https://github.com/a/b") != 1 {
		t.Errorf("%+v: want the quoted post and GitHub's page read, and X's other two left", res.Followed)
	}
}

// Two sources read side by side link to the same page. The second to
// reach it waits for the first one's read, and both items get the page,
// read once. Then a stop while one waits leaves its item as it was.
func TestASecondAskerWaitsForTheFirstRead(t *testing.T) {
	st, _ := open(t)
	b, err := st.OpenBrief(start)
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	p := &pages{hold: release}
	col := following(st, p, 2)
	f := newFollower(col, b)
	waits := make(chan string, 1)
	f.waiting = func(link string) { waits <- link }
	never := func(string) bool { return false }

	link := "https://github.com/a/shared"
	first := []store.Item{post("1", link)}
	second := []store.Item{post("2", link)}
	firstDone := make(chan struct{})
	go func() {
		f.follow(context.Background(), first, never)
		close(firstDone)
	}()
	<-p.startedChan()
	secondDone := make(chan struct{})
	go func() {
		f.follow(context.Background(), second, never)
		close(secondDone)
	}()
	if got := <-waits; got != link {
		t.Fatalf("waited for %s", got)
	}
	close(release)
	<-firstDone
	<-secondDone
	for _, it := range [][]store.Item{first, second} {
		if len(it[0].Linked) != 1 || !it[0].Linked[0].Followed {
			t.Errorf("item %s has %+v, want the page", it[0].ID, it[0].Linked)
		}
	}
	if p.times(link) != 1 {
		t.Errorf("read %d times, want once", p.times(link))
	}

	// A stop while waiting.
	held := make(chan struct{})
	p.mu.Lock()
	p.hold = held
	p.mu.Unlock()
	other := "https://github.com/a/other"
	thirdDone := make(chan struct{})
	go func() {
		f.follow(context.Background(), []store.Item{post("3", other)}, never)
		close(thirdDone)
	}()
	<-p.startedChan()
	ctx, stop := context.WithCancel(context.Background())
	stopped := []store.Item{post("4", other)}
	done := make(chan struct{})
	go func() {
		f.follow(ctx, stopped, never)
		close(done)
	}()
	<-waits
	stop()
	<-done
	if len(stopped[0].Linked) != 1 || stopped[0].Linked[0].Followed || !slices.Equal(stopped[0].Later, []string{other}) {
		t.Errorf("an item whose wait was stopped has %+v and waits for %v, want only its card and its link for later", stopped[0].Linked, stopped[0].Later)
	}
	close(held)
	<-thirdDone
}

// waitingFor is the links each item of the brief still waits for, by
// its link.
func waitingFor(t *testing.T, st *store.Store, brief string) []string {
	t.Helper()
	var out []string
	for _, it := range items(t, st, brief) {
		out = append(out, it.Later...)
	}
	return out
}

// Links past the most a collection follows are read by the next, before
// those of its new items and the newest item's first, within the same
// most, issue 404. One that cannot be read then is not asked again.
func TestALinkLeftOverIsReadFirstByTheNextCollection(t *testing.T) {
	st, c := open(t)
	links := make([]string, FollowWithoutKey+3)
	for i := range links {
		links[i] = fmt.Sprintf("https://github.com/a/r%d", i)
	}
	var got []store.Item
	for i, l := range links {
		it := post(fmt.Sprint(i), l)
		it.At = start.Add(-time.Hour + time.Duration(i)*time.Minute)
		got = append(got, it)
	}
	ids := add(t, st, store.KindX, "https://x.com/a")
	p := &pages{}
	col := following(st, p, 1)
	col.Keys = keyring{}
	col.Kinds[store.KindX] = Kind{Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Items: got}, nil
	})}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := links[FollowWithoutKey:]; res.Followed.Left != 3 || !reflect.DeepEqual(waitingFor(t, st, res.Brief), want) {
		t.Fatalf("%+v, waiting for %v: want %v left", res.Followed, waitingFor(t, st, res.Brief), want)
	}

	// The next collection has time for two of the three, a link a second,
	// and the newest cannot be read.
	if err := st.Update(func(d *store.Data) error {
		for range 3 {
			d.Source(ids[0]).Collected(store.Collection{At: start, Took: 2 * time.Second})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.fail = map[string]bool{links[FollowWithoutKey+2]: true}
	p.took = func() { c.move(time.Second) }
	p.mu.Unlock()
	got = nil
	if res, err = col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if want := (Following{Read: 1, Late: 1, Unread: 1, Left: 1}); res.Followed != want {
		t.Errorf("the next collection followed %+v, want %+v", res.Followed, want)
	}
	if want := links[FollowWithoutKey : FollowWithoutKey+1]; !reflect.DeepEqual(waitingFor(t, st, res.Brief), want) {
		t.Errorf("waiting for %v, want the oldest, %v", waitingFor(t, st, res.Brief), want)
	}
	for _, it := range items(t, st, res.Brief) {
		followed := len(it.Linked) == 1 && it.Linked[0].Followed
		if want := it.Links[0] != links[FollowWithoutKey] && it.Links[0] != links[FollowWithoutKey+2]; followed != want {
			t.Errorf("%s was followed: %v, want %v, linked %+v", it.Links[0], followed, want, it.Linked)
		}
	}

	// The last one, and nothing after it, though no source has time.
	if res, err = col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if res.Followed != (Following{Read: 1, Late: 1}) || len(waitingFor(t, st, res.Brief)) != 0 {
		t.Errorf("then %+v, waiting for %v", res.Followed, waitingFor(t, st, res.Brief))
	}
	if n := p.times(links[FollowWithoutKey+2]); n != 1 {
		t.Errorf("the link that cannot be read was asked %d times, want once", n)
	}
	if res, err = col.Collect(context.Background(), nil); err != nil || res.Followed != (Following{}) {
		t.Errorf("with none left over, %+v, %v", res.Followed, err)
	}
}

// leftOver is a brief that waits for the page of each of links, and the
// collector that reads them with a source of its own, whose usual time
// gives them room.
func leftOver(t *testing.T, st *store.Store, p *pages, links ...string) (*Collector, string) {
	t.Helper()
	b, err := st.OpenBrief(start)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for i, l := range links {
			it := post(fmt.Sprintf("late-%d", i), l)
			it.Later = []string{l}
			b.Items = append(b.Items, it)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id := add(t, st, store.KindX, "https://x.com/a")[0]
	if err := st.Update(func(d *store.Data) error {
		for range 3 {
			d.Source(id).Collected(store.Collection{At: start, Took: time.Minute})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	col := following(st, p, 1)
	col.Kinds[store.KindX] = Kind{Reader: reader(func(context.Context, sources.Request) (sources.Result, error) { return sources.Result{}, nil })}
	return col, b.ID
}

// The new items' links take none of the reads kept for the links left
// over, however many there are of them and whichever is asked first:
// without a key a collection reads 8, and 3 wait. What those did not
// need goes to the new.
func TestNewLinksTakeNoneOfTheReadsOfThoseLeftOver(t *testing.T) {
	st, _ := open(t)
	p := &pages{}
	col, id := leftOver(t, st, p, "https://github.com/a/late1", "https://github.com/a/late2", "https://github.com/a/late3")
	col.Keys = keyring{}
	b, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	f := newFollower(col, b)
	never := func(string) bool { return false }
	var fresh []store.Item
	for i := range FollowWithoutKey {
		fresh = append(fresh, post(fmt.Sprint(i), fmt.Sprintf("https://github.com/a/new%d", i)))
	}
	f.follow(context.Background(), fresh, never)
	if want := (Following{Read: FollowWithoutKey - 3, Left: 3}); f.following() != want {
		t.Errorf("the new items' links: %+v, want %+v", f.following(), want)
	}
	// The room has time for one of the three.
	f.followLate(context.Background(), b.Items, sources.NewRoom(0, st.Now), 1)
	if want := (Following{Read: FollowWithoutKey - 2, Late: 1, Left: 5}); f.following() != want {
		t.Errorf("then those left over: %+v, want %+v", f.following(), want)
	}
	f.follow(context.Background(), []store.Item{post("9", "https://github.com/a/new9")}, never)
	if n := p.times("https://github.com/a/new9"); n != 1 {
		t.Errorf("a new link was read %d times with 2 reads left, want once", n)
	}
}

// Stop while a link left over is read leaves it and those after it for
// the next collection, and none is said to be unreadable.
func TestAStopKeepsTheLinksLeftOver(t *testing.T) {
	st, _ := open(t)
	p := &pages{hold: make(chan struct{})}
	links := []string{"https://github.com/a/1", "https://github.com/a/2"}
	col, id := leftOver(t, st, p, links...)
	timed, spans := tracetest.On(context.Background(), st.Now)
	ctx, stop := context.WithCancel(timed)
	defer stop()
	go func() {
		<-p.startedChan()
		stop()
	}()
	res, err := col.Collect(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := spans.Tree(), "follow the links left over stopped links=2\n  follow a link stopped\n"; !strings.Contains(got, want) {
		t.Errorf("the spans are\n%s\nwant among them\n%s", got, want)
	}
	if got := waitingFor(t, st, id); res.Followed != (Following{Left: 2}) || !slices.Equal(got, links) || p.times(links[1]) != 0 {
		t.Errorf("a stop followed %+v and leaves %v, want both links left", res.Followed, got)
	}
}

// A brief that goes out while a link left over is read stays as it went
// out, and the collection fails for nothing.
func TestABriefThatGoesOutKeepsItsItemsAsTheyWere(t *testing.T) {
	st, _ := open(t)
	p := &pages{hold: make(chan struct{})}
	col, id := leftOver(t, st, p, "https://github.com/a/1")
	sent := make(chan error, 1)
	go func() {
		<-p.startedChan()
		sent <- st.UpdateBrief(id, func(b *store.Brief) error { b.Step = store.StepSent; return nil })
		close(p.hold)
	}()
	res, err := col.Collect(context.Background(), nil)
	if e := <-sent; e != nil || err != nil {
		t.Fatal(e, err)
	}
	it := items(t, st, id)[0]
	if res.Followed.Late != 1 || len(it.Later) != 1 || len(it.Linked) != 1 || it.Linked[0].Followed {
		t.Errorf("followed %+v, and the brief that went out has %+v, waiting for %v", res.Followed, it.Linked, it.Later)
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
	if res.Found != 3 || res.Failed != 0 || res.Followed != (Following{Read: 1, Unread: 2}) {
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
		store.KindGitHub: {Key: keys.GitHub, Follow: github.Reader{Client: client, API: gh.URL}},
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
	ask := stories.JudgeAsk(store.Story{ID: "s", Items: []string{it.ID}}, "brief", "", nil, start, byID, nil)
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

// knows is a follower that fails while it is asked whether it follows a
// link with a word in it.
type knows struct {
	*pages
	not string
}

func (k knows) Follows(link string) bool {
	if strings.Contains(link, k.not) {
		panic("a follower's fault")
	}
	return k.pages.Follows(link)
}

// A link that brings out a fault as the app asks who follows it costs
// neither its source nor any other link anything, a link left over before
// neither, and the app's log hears of each.
func TestAFaultOverOneLinkCostsThatLinkAlone(t *testing.T) {
	st, _ := open(t)
	p := &pages{}
	col, _ := leftOver(t, st, p, "https://github.com/a/faulty", "https://github.com/a/fine")
	col.Kinds[store.KindFeed] = Kind{Reader: posts()}
	github := col.Kinds[store.KindGitHub]
	github.Follow = knows{p, "faulty"}
	col.Kinds[store.KindGitHub] = github
	id := add(t, st, store.KindFeed, "https://github.com/b/faulty,https://github.com/b/fine")[0]
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 2 || res.Failed != 0 || res.Followed.Read != 2 || res.Followed.Late != 1 {
		t.Errorf("found %d, %d failed, followed %+v, want both posts, no failure and both fine links read", res.Found, res.Failed, res.Followed)
	}
	if h := source(st, id).Health; len(h) != 1 || h[0].Error != "" {
		t.Errorf("its source has %+v, want no failure", h)
	}
	if len(res.Faults) != 2 || res.Faults[0].Fault.String() != "a follower's fault" || !strings.Contains(res.Faults[0].Fault.Stack, "Follows") {
		t.Errorf("the log hears of %+v, want both faults with where they were", res.Faults)
	}
}

// noTexts is a disk that takes no whole texts while it is told so.
type noTexts struct {
	afero.Fs
	full *bool
}

func (d noTexts) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if *d.full && path.Base(name) == store.TextsFile && flag&os.O_WRONLY != 0 {
		return nil, errors.New("no space left on device")
	}
	return d.Fs.OpenFile(name, flag, perm)
}

// What a Collect reads is kept whole, a post and what its link leads to, beside
// the brief, which has no more of it than before. Where the whole text cannot be
// written the post is not taken for read, and comes with the next Collect.
func TestWhatACollectReadsIsKeptWhole(t *testing.T) {
	full := true
	c := &clock{at: start}
	st, err := store.Open(noTexts{afero.NewMemMapFs(), &full}, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://github.com/a/repo"
	add(t, st, store.KindX, link)
	col := following(st, &pages{}, 1)
	read := posts()
	col.Kinds[store.KindX] = Kind{Reader: reader(func(ctx context.Context, req sources.Request) (sources.Result, error) {
		res, err := read(ctx, req)
		for i := range res.Items {
			res.Items[i].Uncut = res.Items[i].Text + " and all the rest"
		}
		return res, err
	})}
	first, err := col.Collect(context.Background(), nil)
	if err == nil || len(items(t, st, first.Brief)) != 0 {
		t.Fatalf("a Collect that could not keep the text gave %v and %d items", err, len(items(t, st, first.Brief)))
	}
	full = false
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	its := items(t, st, res.Brief)
	if len(its) != 1 || strings.Contains(its[0].Text, "the rest") || its[0].Linked[0].Text != "README of "+link {
		t.Fatalf("the brief has %+v", its)
	}
	texts, err := st.Texts(res.Brief)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{}
	for _, x := range texts {
		said[x.Kind+" "+x.Of] = x.Text
	}
	want := map[string]string{"post " + its[0].ID: its[0].Text + " and all the rest", "page " + link: "README of " + link + ", to its end"}
	for of, text := range want {
		if said[of] != text {
			t.Errorf("of %s %q is kept, want %q", of, said[of], text)
		}
	}
}
