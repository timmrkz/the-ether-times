package discover

import (
	"context"
	"embed"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

//go:embed testdata
var testdata embed.FS

var now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// site is a client's blog that names its feed in its head, and is no
// forum, recorded in testdata, with how often it was asked. Its client
// takes every host under example.com to it, where one that starts with
// forum- is a forum with one topic.
func site(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	page, err := testdata.ReadFile("testdata/post.html")
	if err != nil {
		t.Fatal(err)
	}
	feed, err := testdata.ReadFile("testdata/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/posts/"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(page)
		case strings.HasPrefix(r.Host, "forum-") && r.URL.Path == "/latest.json":
			_, _ = fmt.Fprintf(w, `{"topic_list":{"topics":[{"id":7,"title":"Blobs in our node","slug":"blobs","created_at":%q}]}}`, now.Add(-2*time.Hour).Format(time.RFC3339))
		case r.URL.Path == "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write(feed)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

type sourcesHad struct {
	followed, forum, dismissed, quiet int64
}

// fixture is a store with the sources the app reads, a brief that went
// out yesterday with two stories, one of them pulled in from Left out,
// and today's brief with the posts of a followed account.
func fixture(t *testing.T, blog string) (*store.Store, sourcesHad) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	var had sourcesHad
	err = st.Update(func(d *store.Data) error {
		add := func(kind store.SourceKind, address string, state store.SourceState, since time.Time) int64 {
			s := &store.Source{ID: d.NewID(), Kind: kind, Address: address, State: state, Added: since, Since: since}
			d.Sources = append(d.Sources, s)
			return s.ID
		}
		had.followed = add(store.KindX, "https://x.com/followed", store.Active, now.Add(-10*24*time.Hour))
		had.forum = add(store.KindForum, "https://ethresear.ch", store.Active, now.Add(-90*24*time.Hour))
		add(store.KindExa, "tweets: blob streaming", store.Active, now.Add(-90*24*time.Hour))
		add(store.KindGitHub, "https://github.com/ethereum/EIPs/pulls", store.Removed, now.Add(-90*24*time.Hour))
		had.dismissed = add(store.KindForum, "https://forum-dismissed.example.com", store.Removed, now.Add(-20*24*time.Hour))
		had.quiet = add(store.KindFeed, "https://quiet.example.org/feed.xml", store.Probation, now.Add(-31*24*time.Hour))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	yesterday := now.Add(-24 * time.Hour)
	sent, err := st.NewBrief(yesterday, yesterday.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	exa := int64(3)
	err = st.UpdateBrief(sent.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			// A post Exa's tweet search found, by an account nobody follows.
			{ID: "x1", Source: exa, URL: "https://x.com/NewVoice/status/1866", At: yesterday, Kind: "post",
				Links: []string{blog + "/posts/blob-streaming", "https://forum-dismissed.example.com/latest.rss"}},
			// A forum topic that links the same blog, and another forum.
			{ID: "f1", Source: had.forum, URL: "https://ethresear.ch/t/blob-streaming/1", At: yesterday, Kind: "topic",
				Links: []string{blog + "/posts/why-streaming", "https://forum-newclient.example.com/latest.rss", "https://ethresear.ch/t/other/2"}},
			// A story the brief left out, whose links point at nothing.
			{ID: "f2", Source: had.forum, URL: "https://ethresear.ch/t/unpicked/3", At: yesterday, Kind: "topic",
				Links: []string{"https://forum-unpicked.example.com/latest.rss"}},
			// A merged EIP an older build read. Nothing on GitHub is
			// suggested.
			{ID: "e1", Source: 4, URL: "https://github.com/ethereum/EIPs/pull/9000", At: yesterday, Kind: "issue",
				Links: []string{"https://github.com/ethereum/EIPs/blob/master/EIPS/eip-9000.md"}},
		}
		b.Stories = []store.Story{
			{ID: "s1", Items: []string{"x1"}, Headline: "Streaming blobs", State: store.StateBrief, Score: 4},
			{ID: "s2", Items: []string{"f1", "e1"}},
			{ID: "s3", Items: []string{"f2"}, State: store.StateBrief, Score: 4},
		}
		b.Order = []string{"s1", "s2"}
		b.Link = "https://kit.example/brief/1"
		b.Step = store.StepSent
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	today, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(today.ID, func(b *store.Brief) error {
		post := func(id, text string, links ...string) store.Item {
			return store.Item{ID: id, Source: had.followed, URL: "https://x.com/followed/status/" + id, At: now.Add(-time.Hour), Text: text, Links: links, Kind: "post"}
		}
		b.Items = []store.Item{
			post("1", "Great thread by @Talked on blobs, and @twice agrees. Mail me at me@example.org"),
			post("2", "@talked again, with @Twice"),
			// A quote is a link to the post quoted.
			post("3", "This.", "https://x.com/talked/status/99"),
			post("4", "I said this myself, @followed"),
			// A mention a fortnight old is no longer this week's.
			{ID: "5", Source: had.followed, URL: "https://x.com/followed/status/5", At: now.Add(-8 * 24 * time.Hour), Text: "@twice", Kind: "post"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, had
}

func suggested(st *store.Store) map[string]store.Source {
	out := map[string]store.Source{}
	st.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.State == store.Suggested {
				out[string(s.Kind)+" "+strings.ToLower(s.Address)] = *s
			}
		}
	})
	return out
}

// The spec's Done when of batch 4: "Accepted stories from fixtures
// suggest the expected feed and account." Two stories of a brief that
// went out link to a client's blog, one of them pulled in from Left out,
// so its feed is found in the page's head, and a forum linked from one is
// suggested. What was linked from a story left out of
// the brief, removed by hand, or read already, is not. The author of a
// post Exa found in a story is an account on X the story points at, so
// it is suggested, unread, since X costs money to read, but not one the
// followed accounts only named this week.
func TestAcceptedStoriesSuggestTheExpectedFeedForumAndAccount(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	var told []Progress
	res, err := f.Find(context.Background(), func(p Progress) { told = append(told, p) })
	if err != nil {
		t.Fatal(err)
	}
	got := suggested(st)
	want := map[string]string{
		// One post of one story links to the blog, which is not sure
		// enough to say the story started there.
		"feed " + strings.ToLower(srv.URL) + "/feed.xml": "Linked from 2 stories in briefs",
		"forum https://forum-newclient.example.com":      "Linked from a story in a brief",
		"x https://x.com/newvoice":                       "Posted in a story of the brief of 9 December",
	}
	if len(got) != len(want) {
		t.Errorf("suggested %d sources, want %d: %v", len(got), len(want), keys(got))
	}
	for key, why := range want {
		s, ok := got[key]
		if !ok {
			t.Errorf("%s was not suggested, got %v", key, keys(got))
			continue
		}
		if s.Why != why {
			t.Errorf("%s: why %q, want %q", key, s.Why, why)
		}
		if s.By != ByBriefs {
			t.Errorf("%s: found by %q, want %q", key, s.By, ByBriefs)
		}
		if !s.Added.Equal(now) || !s.Since.Equal(now) || s.ID == 0 || s.Due() {
			t.Errorf("%s: %+v, want suggested now, with an ID, and not read", key, s)
		}
	}
	if res.Asked != 1 || res.Unread != 0 || len(res.Suggested) != 3 {
		t.Errorf("result %+v, want one site asked and three suggested", res)
	}
	if !slices.Contains(told, Progress{Step: StepSites, Done: 1, Total: 1}) || told[len(told)-1] != (Progress{Step: StepRead, Done: 3, Total: 3}) {
		t.Errorf("told %v, want the one site asked, then the three found read", told)
	}
	if x := got["x https://x.com/newvoice"]; x.Newest != nil {
		t.Errorf("the account on X was read before it was suggested: %+v", x.Newest)
	}
	// Each is read once before it is suggested, and shows its newest
	// item.
	feed := got["feed "+strings.ToLower(srv.URL)+"/feed.xml"]
	if feed.Newest == nil || feed.Newest.Title != "Our node ships blob streaming" || !feed.Newest.At.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the feed's newest is %+v", feed.Newest)
	}
	if forum := got["forum https://forum-newclient.example.com"]; forum.Newest == nil || forum.Newest.Title != "Blobs in our node" {
		t.Errorf("the forum's newest is %+v", forum.Newest)
	}
}

// A second run suggests nothing again, and asks no site it asked within
// the month, however often the stories still link to it.
func TestASecondRunSuggestsNothingTwiceAndAsksNoSiteAgain(t *testing.T) {
	t.Parallel()
	srv, asked := site(t)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	first := asked.Load()
	if first == 0 {
		t.Fatal("the first run asked the site nothing")
	}
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Suggested) != 0 || res.Asked != 0 || asked.Load() != first {
		t.Errorf("second run %+v asked the site %d more times, want nothing", res, asked.Load()-first)
	}
}

// A suggested source removed by hand is never suggested again, since the
// removed source stays in the list.
func TestARemovedSuggestionIsNotSuggestedAgain(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	err := st.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			if s.State == store.Suggested && s.Address == "https://forum-newclient.example.com" {
				_, err := d.RemoveSource(s.ID)
				return err
			}
		}
		t.Fatal("the forum was not suggested")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Looked forgotten, so the run does everything again.
	_ = st.Update(func(d *store.Data) error { d.Looked = nil; return nil })
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Suggested) != 0 {
		t.Errorf("suggested %v again", res.Suggested)
	}
}

// Age moves the sources on by their yield: the feed on probation for 31
// days, in no brief, is retired.
func TestAgeRetiresWhatReachedNoBrief(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, had := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	// Nineteen briefs and the fixture's one went out since the quiet feed
	// went on probation, a month ago, and none had a story of it.
	for n := 2; n <= 20; n++ {
		to := now.Add(-time.Duration(n) * 24 * time.Hour)
		b, err := st.NewBrief(to, to.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	moved, err := f.Age()
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 1 || moved[0].After.ID != had.quiet || moved[0].After.State != store.Retired {
		t.Errorf("moved %+v, want the quiet feed retired", moved)
	}
}

// Age reads the stories the judge scored: a feed on probation whose 20
// stories since it was added were not Ethereum becomes a wire after one
// collection, without waiting out its probation.
func TestAgeMakesAFeedOfWeakStoriesAWire(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	// A home the app added by itself, of a maker's own site, is retired
	// rather than read as a wire, and a regulator, most of whose news is not
	// about crypto, stays as it is.
	var wire, home, regulator int64
	if err := st.Update(func(d *store.Data) error {
		wire, home, regulator = d.NewID(), d.NewID(), d.NewID()
		d.Sources = append(d.Sources,
			&store.Source{ID: wire, Kind: store.KindFeed, Address: "https://wire.example.org/feed.xml", State: store.Probation, Added: now.Add(-48 * time.Hour), Since: now.Add(-48 * time.Hour)},
			&store.Source{ID: home, Kind: store.KindFeed, Address: "https://maker.example.org/feed.xml", State: store.Probation, By: ByField, Added: now.Add(-48 * time.Hour), Since: now.Add(-48 * time.Hour)},
			&store.Source{ID: regulator, Kind: store.KindFeed, Address: "https://www.sec.gov/news/pressreleases.rss", State: store.Active, Added: now.Add(-48 * time.Hour), Since: now.Add(-48 * time.Hour)})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b, err := st.NewBrief(now.Add(-time.Hour), now.Add(-25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for i := range store.WeakStories {
			for _, src := range []int64{wire, home, regulator} {
				id := fmt.Sprintf("%d-%d", src, i)
				b.Items = append(b.Items, store.Item{ID: id, Source: src, At: now.Add(-2 * time.Hour), Title: "Bitcoin moves"})
				b.Stories = append(b.Stories, store.Story{ID: "s-" + id, Items: []string{id}, Elsewhere: true})
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	moved, err := f.Age()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(moved, func(m store.Moved) bool { return m.After.ID == wire && m.After.State == store.Wire }) {
		t.Errorf("moved %+v, want the feed a wire", moved)
	}
	if !slices.ContainsFunc(moved, func(m store.Moved) bool { return m.After.ID == home && m.After.State == store.Retired }) {
		t.Errorf("moved %+v, want the home the app added retired", moved)
	}
	if slices.ContainsFunc(moved, func(m store.Moved) bool { return m.After.ID == regulator }) {
		t.Errorf("moved %+v, want the regulator left as it is", moved)
	}
}

// A site the app could not read is asked again only next month, and a
// stopped run asks no site.
func TestASiteThatCannotBeReadIsNotAskedAtEveryCollection(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The forum the briefs link to is a source, read by its address.
		if !strings.HasPrefix(r.Host, "forum-") {
			asked.Add(1)
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	res, err := f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 1 || res.Unread != 1 {
		t.Errorf("result %+v, want one site asked that could not be read", res)
	}
	if _, ok := suggested(st)["feed "+srv.URL+"/feed.xml"]; ok {
		t.Error("a site that could not be read was suggested")
	}
	n := asked.Load()
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if asked.Load() != n {
		t.Errorf("asked %d more times the same month", asked.Load()-n)
	}

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	st2, _ := fixture(t, srv.URL)
	f2 := &Finder{Model: fitting(), Store: st2, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	n = asked.Load()
	if res, err := f2.Find(stopped, nil); err != nil || res.Asked != 0 || asked.Load() != n {
		t.Errorf("a stopped run %+v, %v asked %d times", res, err, asked.Load()-n)
	}
}

// A run stopped while it asks a site leaves the site not asked, so the
// next run asks it, rather than every kind skipping it for a month.
func TestASiteAskedWhenTheRunStopsIsAskedNextTime(t *testing.T) {
	t.Parallel()
	stopped, stop := context.WithCancel(context.Background())
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 1 {
			// The stop comes while the first probe waits for its answer.
			stop()
			<-r.Context().Done()
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	st, _ := fixture(t, srv.URL)
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	res, err := f.Find(stopped, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Asked != 0 {
		t.Errorf("a stopped run counts %d sites asked, want none", res.Asked)
	}
	st.Read(func(d *store.Data) {
		if len(d.Looked) != 0 {
			t.Errorf("the sites asked are %v, want none after a stop", d.Looked)
		}
	})
	n := asked.Load()
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if asked.Load() == n {
		t.Error("the next run did not ask the site the stopped one left")
	}
}

// A story the user pulled in from Left out was missed, so what it links
// to counts twice: one link from it is as much as two from stories the
// judge proposed, and a site's feed is asked on it alone.
func TestAMissedStoryCountsDouble(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Items: []store.Item{
			{ID: "1", URL: "https://ethresear.ch/t/missed/1", At: day, Links: []string{"https://missed.example/posts/a", "https://forum.missed.org/latest.rss"}},
			{ID: "2", URL: "https://ethresear.ch/t/picked/2", At: day, Links: []string{"https://picked.example/posts/b", "https://forum.picked.org/latest.rss"}},
		},
		Stories: []store.Story{
			{ID: "missed", Items: []string{"1"}},
			{ID: "picked", Items: []string{"2"}, State: store.StateBrief, Score: 4},
		},
		Order: []string{"missed", "picked"},
		Step:  store.StepSent,
		Link:  "https://kit.example/brief/1",
	}
	have := []store.Source{{ID: 1, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active}}
	found := Candidates(collect.Readers(nil), have, []store.Brief{b}, nil, now)
	weights := map[string]int{}
	for _, site := range found.Sites {
		weights[site.Site] = site.Weight
	}
	for _, c := range found.Sources {
		weights[c.Source.Address] = c.Weight
	}
	for name, want := range map[string]int{"missed.example": 2, "picked.example": 1, "https://forum.missed.org": 2, "https://forum.picked.org": 1} {
		if weights[name] != want {
			t.Errorf("%s weighs %d, want %d, all %v", name, weights[name], want, weights)
		}
	}
}

// An account on X is suggested once the user bookmarked two of its
// posts, in no brief yet or in one, as he asked on 22 December 2026. One
// post is not enough, not even in a story of a brief that went out, with
// a link to its own picture. An account he removed is not suggested
// again, and nothing is while he paused his bookmarks.
func TestAnAccountIsSuggestedOnceTwoOfItsPostsAreBookmarked(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Items: []store.Item{{ID: "1", Source: 1, URL: "https://x.com/Once/status/1", At: day, Links: []string{"https://x.com/Once/status/1/photo/1", "https://forum.linked.org/latest.rss"}}},
		// A story pulled in from Left out, whose links count double.
		Stories: []store.Story{{ID: "s", Items: []string{"1"}}},
		Order:   []string{"s"},
		Step:    store.StepSent,
		Link:    "https://kit.example/brief/1",
	}
	marks := store.Source{ID: 1, Kind: store.KindBookmarks, Address: "https://x.com/i/bookmarks", State: store.Active, Cursor: `{"user":"42","authors":{
		"7":{"handle":"Once"},"8":{"handle":"Twice"},"9":{"handle":"Gone"}},"posts":{"7":["1"],"8":["2","3"],"9":["4","5"]}}`}
	have := []store.Source{marks, {ID: 2, Kind: store.KindX, Address: "https://x.com/gone", State: store.Removed}}
	found := Candidates(collect.Readers(nil), have, []store.Brief{b}, nil, now)
	got := map[string]store.Source{}
	for _, c := range found.Sources {
		got[string(c.Source.Kind)+" "+c.Source.Address] = c.Source
	}
	twice, ok := got["x https://x.com/Twice"]
	if _, linked := got["forum https://forum.linked.org"]; !ok || !linked || len(got) != 2 {
		t.Fatalf("found %v, want the account bookmarked twice and the forum linked", keys(got))
	}
	if twice.Why != "You bookmarked 2 of its posts" || twice.By != ByPicks {
		t.Errorf("the account is suggested by %q, %q", twice.By, twice.Why)
	}
	have[0].State = store.Paused
	for _, c := range Candidates(collect.Readers(nil), have, nil, nil, now).Sources {
		t.Errorf("with the bookmarks paused, %s is suggested", c.Source.Address)
	}
}

// The batch after a Collect reads two of the sources found, and X has
// room for one account more. The one the user bookmarked twice takes
// both, before what the stories point at more.
func TestAnAccountBookmarkedTwiceIsSuggestedAfterTheNextCollect(t *testing.T) {
	t.Parallel()
	srv, _ := site(t)
	st, _ := fixture(t, srv.URL)
	err := st.Update(func(d *store.Data) error {
		d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindBookmarks, Address: "https://x.com/i/bookmarks", State: store.Active, Added: now, Since: now,
			Cursor: `{"user":"42","authors":{"8":{"handle":"Twice"}},"posts":{"8":["2","3"]}}`})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(srv.Client()), Client: srv.Client()}
	if _, err := f.AfterCollect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got := suggested(st)
	if s, ok := got["x https://x.com/twice"]; !ok || s.By != ByPicks || len(got) != 2 {
		t.Errorf("suggested %v, want the account bookmarked twice and one more", keys(got))
	}
	if _, ok := got["x https://x.com/newvoice"]; ok {
		t.Error("the room X's budget has went to another account too")
	}
}

func keys(m map[string]store.Source) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// BenchmarkCandidates is the work a run does after each collection
// besides asking sites: the briefs of the last month read, 22 of them
// that went out with 600 items and 10 stories each, and what they point
// at worked out.
func BenchmarkCandidates(b *testing.B) {
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("A post about blobs, @someone and @other said so. ", 20)
	for day := range 22 {
		at := now.Add(-time.Duration(day+1) * 24 * time.Hour)
		br, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			b.Fatal(err)
		}
		err = st.UpdateBrief(br.ID, func(br *store.Brief) error {
			for i := range 600 {
				id := br.ID + "-" + strconv.Itoa(i)
				br.Items = append(br.Items, store.Item{ID: id, Source: int64(i%40 + 1), URL: "https://x.com/acct" + strconv.Itoa(i%300) + "/status/" + strconv.Itoa(i),
					At: at, Text: text, Kind: "post", Links: []string{"https://blog" + strconv.Itoa(i%50) + ".example.org/p/" + strconv.Itoa(i), "https://github.com/o/r" + strconv.Itoa(i%30)}})
			}
			for i := range 10 {
				st := store.Story{ID: br.ID + "-s" + strconv.Itoa(i), Items: []string{br.ID + "-" + strconv.Itoa(i*3), br.ID + "-" + strconv.Itoa(i*3+1)}}
				br.Stories = append(br.Stories, st)
				br.Order = append(br.Order, st.ID)
			}
			br.Link, br.Step = "https://kit.example/b", store.StepSent
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	var have []store.Source
	for i := range 40 {
		have = append(have, store.Source{ID: int64(i + 1), Kind: store.KindX, Address: "https://x.com/acct" + strconv.Itoa(i), State: store.Active})
	}
	f := &Finder{Model: fitting(), Store: st, Kinds: collect.Readers(http.DefaultClient)}
	b.ResetTimer()
	for b.Loop() {
		briefs, err := f.briefs(now)
		if err != nil || len(briefs) != 22 {
			b.Fatalf("%d briefs, %v", len(briefs), err)
		}
		if found := Candidates(f.Kinds, have, briefs, nil, now); len(found.Sources) == 0 {
			b.Fatal("found nothing")
		}
	}
}

// In a story of several items, the first, the one that told it first,
// is nearest to where it started: what it links to counts double, and
// what a later item that retold it links to once.
func TestTheFirstItemOfAStoryCountsDouble(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Items: []store.Item{
			{ID: "later", URL: "https://ethresear.ch/t/retold/2", At: day, Links: []string{"https://retold.example/posts/b"}},
			{ID: "first", URL: "https://ethresear.ch/t/told/1", At: day.Add(-6 * time.Hour), Links: []string{"https://told.example/posts/a"}},
		},
		Stories: []store.Story{{ID: "s", Items: []string{"later", "first"}, State: store.StateBrief, Score: 4}},
		Order:   []string{"s"},
		Step:    store.StepSent,
		Link:    "https://kit.example/brief/1",
	}
	have := []store.Source{{ID: 1, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active}}
	weights := map[string]int{}
	for _, site := range Candidates(collect.Readers(nil), have, []store.Brief{b}, nil, now).Sites {
		weights[site.Site] = site.Weight
	}
	if weights["told.example"] != 2 || weights["retold.example"] != 1 {
		t.Errorf("weights %v, want told.example 2 and retold.example 1", weights)
	}
}

// The items of a wire, a news wire, told by its source, point at what they link to in any
// brief of the last month, sent or not, 1 for each item: a site two of
// them link to is a trail, one that one links to is not, and a
// forum needs the same two. A repository on GitHub is none. A reteller two link to is a wire
// linking a wire, and no trail. Each says it was linked from wires.
func TestAWiresItemsPointAtWhatTheyLinkTo(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	wire := func(id, link string) store.Item {
		return store.Item{ID: id, Source: 2, URL: "https://wire.example/" + id, At: day, Links: []string{link, "https://wire.example/more"}}
	}
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Items: []store.Item{
			wire("1", "https://client.example/blog/v2"),
			wire("2", "https://client.example/blog/v2-notes"),
			wire("3", "https://aside.example/post"),
			wire("4", "https://forum.client.example/latest.rss"),
			wire("5", "https://forum.client.example/posts.rss"),
			wire("6", "https://forum.lone.example/latest.rss"),
			wire("9", "https://github.com/client/node"),
			wire("10", "https://github.com/client/node/pull/12"),
			wire("7", "https://www.coindesk.com/markets/a"),
			wire("8", "https://coindesk.com/markets/b"),
		},
	}
	have := []store.Source{{ID: 2, Kind: store.KindFeed, Address: "https://wire.example/feed", State: store.Wire}}
	found := Candidates(collect.Readers(nil), have, []store.Brief{b}, sources.Retellers, now)
	whys := map[string]string{}
	for _, site := range found.Sites {
		whys[site.Site] = site.why()
	}
	for _, c := range found.Sources {
		whys[c.Source.Address] = c.Source.Why
	}
	want := map[string]string{
		"client.example":               "Linked from 2 wire items",
		"https://forum.client.example": "Linked from 2 wire items",
	}
	if !maps.Equal(whys, want) {
		t.Errorf("found %v, want %v", whys, want)
	}
}

// A cast's own page is on Neynar's explorer, where the app links every
// cast since issue #48, and so is a cast it quotes. Neither is a site to
// read: a cast comes from the Farcaster account or channel the app reads.
func TestACastsPageIsNoSiteToRead(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	it := store.Item{
		ID: "c", Source: 3, URL: "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678", At: day,
		Links: []string{"https://explorer.neynar.com/0x99aabbccddeeff00112233445566778899aabbcc", "https://client.example/blog/v2"},
	}
	st := store.Story{ID: "s", Items: []string{"c"}, Score: 4}
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Step: store.StepSent, Items: []store.Item{it}, Stories: []store.Story{st}, Order: []string{"s"},
	}
	have := []store.Source{{ID: 3, Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum", State: store.Active}}
	found := Candidates(collect.Readers(nil), have, []store.Brief{b}, sources.Retellers, now)
	var got []string
	for _, site := range found.Sites {
		got = append(got, site.Site)
	}
	if !slices.Equal(got, []string{"client.example"}) {
		t.Errorf("found sites %v, want only client.example", got)
	}
}

// A wire's item in a story of a brief that went out is counted once,
// with the story, not again as a wire's: what it links to stands as
// linked from 1 story, at the story's weight.
func TestAWiresItemInASentStoryCountsOnce(t *testing.T) {
	t.Parallel()
	day := now.Add(-24 * time.Hour)
	it := store.Item{ID: "w", Source: 2, URL: "https://wire.example/w", At: day, Links: []string{"https://client.example/blog/v2"}}
	st := store.Story{ID: "s", Items: []string{"w"}, Score: 4}
	b := store.Brief{
		ID: day.In(store.Berlin).Format("2006-01-02"), Window: store.Window{From: day.Add(-24 * time.Hour), To: day},
		Step: store.StepSent, Items: []store.Item{it}, Stories: []store.Story{st}, Order: []string{"s"},
	}
	have := []store.Source{{ID: 2, Kind: store.KindFeed, Address: "https://wire.example/feed", State: store.Wire}}
	found := Candidates(collect.Readers(nil), have, []store.Brief{b}, sources.Retellers, now)
	got := map[string][2]int{}
	for _, site := range found.Sites {
		got[site.Site] = [2]int{site.Stories, site.Wires}
	}
	if got["client.example"] != [2]int{1, 0} {
		t.Errorf("found %v, want client.example linked from 1 story and no wire item", got)
	}
}
