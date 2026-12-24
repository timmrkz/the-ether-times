package discover

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// story is a kept story of the items given, in a brief of 9 December
// that went out.
func story(headline string, items ...store.Item) keptStory {
	k := keptStory{brief: "2026-12-09", out: true, story: &store.Story{ID: headline, Headline: headline}, items: map[string]store.Item{}}
	for _, it := range items {
		k.story.Items = append(k.story.Items, it.ID)
		k.items[it.ID] = it
		if k.first.ID == "" || it.At.Before(k.first.At) {
			k.first = it
		}
	}
	return k
}

// Where a story started is the page most of its posts are or point at.
// Of pages as many point at, a post the app read itself comes first,
// then the earliest. A page where news is retold is never the start, but
// for a post on X, which is one post however its link is written, and
// named by its account when any link names it. A post that links to a
// page that is not one points nearer the start than itself. The pages
// are named so their order is never what decides.
func TestAStoryStartedWhereMostOfItsPostsPoint(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	tweet := func(id string, at time.Time, links ...string) store.Item {
		return store.Item{ID: id, Source: 1, URL: "https://x.com/someone/status/" + id, At: at, Links: links, Kind: "post"}
	}
	for _, c := range []struct {
		name  string
		story keptStory
		want  string
		cites int
	}{
		{"most pointed at", story("a",
			tweet("1", at, "https://z-blog.org/v2", "https://www.coindesk.com/v2"),
			tweet("2", at, "https://z-blog.org/v2"),
			tweet("3", at.Add(-time.Hour), "https://a-other.org/notes")), "https://z-blog.org/v2", 2},
		{"a post read itself before what it links", story("b",
			store.Item{ID: "f", Source: 2, URL: "https://z-forum.org/t/idea/1", At: at, Links: []string{"https://a-repo.org/pull/1"}, Kind: "topic"}),
			"https://z-forum.org/t/idea/1", 1},
		{"the earliest of as many", story("c",
			tweet("1", at, "https://a-late.org/p"),
			tweet("2", at.Add(-time.Hour), "https://z-early.org/p")), "https://z-early.org/p", 1},
		{"one post linking a page twice counts once", story("d",
			tweet("1", at, "https://a-twice.org/p", "https://a-twice.org/p"),
			tweet("2", at, "https://z-once.org/p"),
			tweet("3", at, "https://z-once.org/p")), "https://z-once.org/p", 2},
		{"only retold", story("e", store.Item{ID: "1", Source: 1, URL: "https://cointelegraph.com/a", At: at, Links: []string{"https://www.coindesk.com/a"}}), "", 0},
		{"a cast read itself is retold", story("m",
			store.Item{ID: "1", Source: 2, URL: "https://explorer.neynar.com/0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678", At: at, Kind: "cast"}), "", 0},
		{"a post that quotes another", story("f", tweet("1", at, "https://x.com/other/status/9", "https://cointelegraph.com/a")), "https://x.com/other/status/9", 1},
		{"a post that links nowhere else", story("k", tweet("1", at, "https://x.com/someone/status/1/photo/1", "https://cointelegraph.com/a")), "https://x.com/someone/status/1", 1},
		{"a post's picture is no start", story("l",
			store.Item{ID: "1", Source: 2, URL: "https://x.com/read/status/1", At: at.Add(-time.Hour), Links: []string{"https://x.com/read/status/1/photo/1", "https://z-forum.org/t/1"}},
			store.Item{ID: "2", Source: 2, URL: "https://z-forum.org/t/1", At: at}), "https://z-forum.org/t/1", 2},
		{"a post however its link is written", story("g",
			tweet("1", at, "https://x.com/i/status/9"),
			tweet("2", at, "https://twitter.com/Other/status/9?s=20", "https://x.com/Other/status/9/photo/1"),
			tweet("3", at, "https://a-blog.org/p")), "https://x.com/Other/status/9", 2},
		{"a post's account named by none", story("h",
			tweet("1", at, "https://x.com/i/status/9"),
			tweet("2", at, "https://x.com/i/web/status/9")), "https://x.com/i/status/9", 2},
		{"a post that links a page out", story("i",
			store.Item{ID: "1", Source: 2, URL: "https://x.com/read/status/1", At: at, Links: []string{"https://z-blog.org/p"}},
			tweet("2", at.Add(-time.Hour), "https://x.com/elsewhere/status/7")), "https://x.com/elsewhere/status/7", 1},
		{"a post read itself", story("j",
			store.Item{ID: "1", Source: 2, URL: "https://x.com/read/status/1", At: at, Links: []string{"https://x.com/read/status/1/photo/1"}},
			tweet("2", at.Add(-time.Hour), "https://x.com/i/status/5"),
			tweet("3", at, "https://x.com/read/status/1")), "https://x.com/read/status/1", 2},
	} {
		got, ok := originOf(c.story, func(id int64) bool { return id == 2 }, kinds{collect.Readers(http.DefaultClient)}.poster(), sources.Retellers, map[string]bool{})
		if ok != (c.want != "") || got.link != c.want || got.cites != c.cites {
			t.Errorf("%s: started at %q cited %d (%v), want %q cited %d", c.name, got.link, got.cites, ok, c.want, c.cites)
		}
	}
}

// A story the app read first-hand counts as started at a source it
// reads: one of its items is the start, read by a source the app reads,
// an account on X too, whose post that links nowhere else is the news
// itself. A page of a site it reads that it did not read itself does
// not count, so a source added later never changes what it read then,
// and an item a paid search found is anybody's page, not one it reads.
// A start it does not read is asked once, or suggested when its kind
// knows it, with the story as why, weighed by how many posts point at
// it: a post on X suggests its account when a link names it. A source
// the app has in any state is not suggested again. One link of one post
// is not sure enough to keep Exa from asking, and the stories still
// Queued are not counted, only those chosen.
func TestTheStoriesThatStartedAtASourceReadAreCounted(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	k := kinds{collect.Readers(http.DefaultClient)}
	have := []store.Source{
		{ID: 1, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active},
		{ID: 2, Kind: store.KindFeed, Address: "https://blog.read.org/feed.xml", State: store.Probation},
		{ID: 3, Kind: store.KindExa, Address: "search: blobs", State: store.Active},
		{ID: 4, Kind: store.KindFeed, Address: "https://blog.suggested.org/feed.xml", State: store.Suggested},
		{ID: 5, Kind: store.KindX, Address: "https://x.com/someone", State: store.Active},
	}
	post := func(id string, links ...string) store.Item {
		return store.Item{ID: id, Source: 5, URL: "https://x.com/someone/status/" + id, At: at, Links: links}
	}
	queued := story("Queued", store.Item{ID: "u", Source: 1, URL: "https://ethresear.ch/t/u/1", At: at})
	queued.out = false
	traced := k.trace([]keptStory{
		story("Read itself", store.Item{ID: "own", Source: 1, URL: "https://ethresear.ch/t/x/1", At: at}),
		story("Read on the blog", post("1", "https://blog.read.org/posts/x"), store.Item{ID: "b", Source: 2, URL: "https://blog.read.org/posts/x", At: at}),
		story("On a blog read, not read then", post("2", "https://blog.read.org/posts/y"), post("3", "https://blog.read.org/posts/y")),
		story("Found by a search", store.Item{ID: "exa", Source: 3, URL: "https://newteam.dev/blog/launch", At: at}, post("4", "https://newteam.dev/blog/launch")),
		story("Elsewhere", post("5", "https://new.example.org/posts/x"), post("6", "https://new.example.org/posts/x")),
		story("In a new repository", post("7", "https://github.com/new/repo/releases/tag/v1"), post("8", "https://github.com/new/repo/releases/tag/v1")),
		story("At a site suggested already", post("9", "https://blog.suggested.org/posts/x"), post("10", "https://blog.suggested.org/posts/x")),
		story("One link of one post", post("11", "https://etherscan.io/tx/0x1")),
		story("Retold", post("13", "https://www.coindesk.com/a"), post("14", "https://coindesk.com/b")),
		story("Unknown", post("12")),
		story("Started on X", post("20", "https://x.com/i/status/77"), post("21", "https://x.com/NewDev/status/77/photo/1")),
		story("A post no link names", post("22", "https://x.com/i/status/78"), post("23", "https://x.com/i/web/status/78")),
		queued,
	}, have, sources.Retellers)
	// A post's own address on X is not a link left out, and a story
	// whose two posts link to a site left out counts once.
	if !maps.Equal(traced.Left, map[string]int{"coindesk.com": 1}) {
		t.Errorf("left out %v, want the one story that linked to CoinDesk", traced.Left)
	}
	if traced.Stories != 11 || traced.Yours != 4 {
		t.Errorf("traced %d, %d of them read first-hand, want 11 and 4", traced.Stories, traced.Yours)
	}
	if !traced.ids["Unknown"] || !traced.ids["Retold"] || !traced.ids["A post no link names"] || traced.ids["One link of one post"] || !traced.ids["Elsewhere"] || !traced.ids["Queued"] {
		t.Errorf("stories sure %v, want all but One link of one post", traced.ids)
	}
	var sites []string
	for _, s := range traced.Sites {
		sites = append(sites, s.Site)
		if s.By != ByBriefs || s.Weight != 2 {
			t.Errorf("site %+v, want found in briefs, weighing its two posts", s)
		}
	}
	if !slices.Equal(sites, []string{"newteam.dev", "new.example.org"}) {
		t.Errorf("sites to ask %q, want the search's find and the new site", sites)
	}
	if why := traced.Sites[1].Why; why != "“Elsewhere” started here, in the brief of 9 December, 2 of its posts point here" {
		t.Errorf("why %q", why)
	}
	if len(traced.Sources) != 2 || traced.Sources[0].Source.Address != "https://github.com/new/repo" || traced.Sources[0].Weight != 2 {
		t.Fatalf("sources %+v", traced.Sources)
	}
	if x := traced.Sources[1]; x.Source.Kind != store.KindX || x.Source.Address != "https://x.com/NewDev" || x.Weight != 2 ||
		x.Source.Why != "“Started on X” started here, in the brief of 9 December, 2 of its posts point here" {
		t.Errorf("account %+v, want the one a post's link named, weighing the two that point at it", x)
	}
}

// A link in the user's note on a story they kept is their word that it
// is where to read such news: a story of their own, written from its
// note, or any other. It is suggested, or its site asked, on that word
// alone, found in your notes. A note is no start, so Exa is still asked
// where the story started. A page that retells news and a source the
// app has are not suggested from a note, but a post or the page of an
// account on X suggests the account like any other link, and a story counts
// once for a site: two links of its note there, or the start its posts
// already point at, however written, weigh it once. The why says the
// story, or its day before it has a headline, and never what the note
// says.
func TestTheLinksOfANoteArePossibleSources(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	k := kinds{collect.Readers(http.DefaultClient)}
	have := []store.Source{{ID: 1, Kind: store.KindFeed, Address: "https://blog.read.org/feed.xml", State: store.Active}}
	own := keptStory{brief: "2026-12-13", story: &store.Story{ID: store.OwnPrefix + "1",
		Note: "Secret plans. Staking moves https://research.newteam.dev/p/0x02 and https://github.com/newteam/staking/pull/7 " +
			"https://research.newteam.dev/p/0x01 " +
			"https://x.com/donnoh/status/1 https://x.com/NewDev https://blog.read.org/posts/z (see https://www.coindesk.com/a)."}, items: map[string]store.Item{}}
	collected := story("Collected", post(at, "1", "http://started.example.org/a"), post(at, "2", "http://started.example.org/a"))
	collected.story.Note = "Same as https://started.example.org/b, more at https://research.newteam.dev/q"
	// A post beside what the story tells is no start of it.
	aside := post(at, "3", "http://aside.example.org/a")
	collected.items[aside.ID] = aside
	collected.story.Items, collected.story.Beside = append(collected.story.Items, aside.ID), []string{aside.ID}
	traced := k.trace([]keptStory{own, collected}, have, sources.Retellers)

	if len(traced.Sources) != 3 || traced.Sources[0].Source.Address != "https://github.com/newteam/staking" ||
		traced.Sources[0].Source.By != ByNote || traced.Sources[0].Weight != k.enough() {
		t.Fatalf("sources %+v, want the repository, found in the note, weighing enough", traced.Sources)
	}
	if x, page := traced.Sources[1].Source, traced.Sources[2].Source; x.Address != "https://x.com/donnoh" || x.By != ByNote || page.Address != "https://x.com/NewDev" || page.By != ByNote {
		t.Errorf("accounts %+v and %+v, want those of the note's post and page on X, found in the note", x, page)
	}
	sites := map[string]Site{}
	for _, s := range traced.Sites {
		sites[s.Site] = s
	}
	if len(sites) != 2 {
		t.Errorf("sites %+v, want the note's new site and the posts' start", traced.Sites)
	}
	noted := sites["research.newteam.dev"]
	if noted.By != ByNote || noted.Weight != 2*k.enough() || noted.Stories != 2 || noted.Link != "https://research.newteam.dev/p/0x02" {
		t.Errorf("noted site %+v, want found in notes, from both stories", noted)
	}
	if noted.Why != "Your note on a story of 13 December links here" {
		t.Errorf("why %q", noted.Why)
	}
	if started := sites["started.example.org"]; started.Weight != 2 || started.By != ByBriefs {
		t.Errorf("start %+v, want only its two posts, not the note's link again", started)
	}
	for _, s := range append(slices.Clone(traced.Sites), Site{Why: traced.Sources[0].Source.Why}) {
		if strings.Contains(s.Why, "Secret") || strings.Contains(s.Why, "Same as") {
			t.Errorf("why %q says what the note says", s.Why)
		}
	}
	if traced.ids[own.story.ID] || !traced.ids["Collected"] {
		t.Errorf("stories not asked of Exa %v, want only the one its posts tell", traced.ids)
	}
	if traced.Stories != 1 || traced.Yours != 0 {
		t.Errorf("traced %d, yours %d: a note is no start the posts show", traced.Stories, traced.Yours)
	}
	if got := notedIn("2026-12-09", "Collected"); got != "Your note on “Collected” links here" {
		t.Errorf("why %q", got)
	}
}

// post is a post on X at at linking to links.
func post(at time.Time, id string, links ...string) store.Item {
	return store.Item{ID: id, Source: 9, URL: "https://x.com/someone/status/" + id, At: at, Links: links}
}

// The sites the stories started at join those the briefs' links point
// at by weight, so a site linked from many stories is asked before one
// a story started at with fewer posts. A site both count adds the
// weights and says the story.
func TestStartsJoinTheBriefsSitesByWeight(t *testing.T) {
	t.Parallel()
	traced := Traced{Sites: []Site{{Site: "start.org", Weight: 2, Why: "started"}, {Site: "both.org", Weight: 2, Why: "started too", By: ByNote}}}
	got := traced.merge([]Site{{Site: "linked.org", Weight: 5}, {Site: "both.org", Weight: 2}, {Site: "once.org", Weight: 1}})
	var order []string
	for _, s := range got {
		order = append(order, s.Site)
	}
	if !slices.Equal(order, []string{"linked.org", "both.org", "start.org", "once.org"}) || got[1].Weight != 4 || got[1].Why != "started too" || got[1].By != ByNote {
		t.Errorf("sites %+v", got)
	}
}

// BenchmarkTrace traces a month of stories the user kept, see month.
func BenchmarkTrace(b *testing.B) {
	k, have, stories := month()
	b.ReportAllocs()
	for b.Loop() {
		k.trace(stories, have, sources.Retellers)
	}
}

// BenchmarkTraceWithNotes is BenchmarkTrace with a note of two links on
// one story of each brief, and one story of the user's own with such a
// note in each.
func BenchmarkTraceWithNotes(b *testing.B) {
	k, have, stories := month()
	for i := range stories {
		if i%20 == 0 {
			stories[i].story.Note = fmt.Sprintf("Seen at https://team%d.dev/post and https://github.com/team%d/repo/pull/1", i, i)
		}
	}
	for d := range 30 {
		own := keptStory{brief: "2026-12-09", story: &store.Story{ID: fmt.Sprintf("%s%d", store.OwnPrefix, d),
			Note: fmt.Sprintf("Mine https://own%d.dev/a and https://github.com/own%d/repo", d, d)}, items: map[string]store.Item{}}
		stories = append(stories, own)
	}
	b.ReportAllocs()
	for b.Loop() {
		k.trace(stories, have, sources.Retellers)
	}
}

// month is a month of stories the user kept: 30 briefs of 20 stories,
// each of 5 posts with 3 links, against 60 sources.
func month() (kinds, []store.Source, []keptStory) {
	k := kinds{collect.Readers(http.DefaultClient)}
	var have []store.Source
	for i := range 60 {
		have = append(have, store.Source{Kind: store.KindFeed, Address: fmt.Sprintf("https://blog%d.org/feed.xml", i), State: store.Active})
	}
	var stories []keptStory
	for s := range 30 * 20 {
		var items []store.Item
		for p := range 5 {
			items = append(items, store.Item{ID: fmt.Sprintf("%d-%d", s, p), URL: fmt.Sprintf("https://x.com/a/status/%d%d", s, p), At: now,
				Links: []string{fmt.Sprintf("https://blog%d.org/p/%d", s%90, s), fmt.Sprintf("https://github.com/o%d/r/pull/%d", p, s), "https://www.coindesk.com/a"}})
		}
		stories = append(stories, story(fmt.Sprint(s), items...))
	}
	return k, have, stories
}

// The pages research found facts on for kept stories point at sources,
// one point a story: a repository, a forum, a specification, a dashboard
// or a blog, never news retold nor an earlier brief. A site research
// found facts on for two stories weighs two.
func TestThePagesResearchFoundFactsOnArePossibleSources(t *testing.T) {
	t.Parallel()
	k := kinds{collect.Readers(http.DefaultClient)}
	a := story("Staking moves")
	a.story.Research = &store.Research{Facts: []store.Fact{
		{ID: 1, Page: "https://research.newteam.dev/p/1", Kind: "forum"},
		{ID: 2, Page: "https://research.newteam.dev/p/3", Kind: "forum"},
		{ID: 3, Page: "https://github.com/newteam/staking/pull/7", Kind: "repository"},
		{ID: 4, Page: "https://www.coindesk.com/a", Kind: "news"},
		{ID: 5, Page: "brief:2026-12-08/s", Kind: "earlier brief"},
		// Other news beside the story says nothing of where it starts.
		{ID: 6, Page: "https://github.com/otherteam/fund/pull/1", Kind: "repository", Bridge: "Its fund holds what Newteam stakes."},
	}}
	b := story("Staking moved")
	b.story.Research = &store.Research{Facts: []store.Fact{{ID: 1, Page: "https://research.newteam.dev/p/2", Kind: "forum"}}}
	traced := k.trace([]keptStory{a, b}, nil, sources.Retellers)

	sites := map[string]Site{}
	for _, s := range traced.Sites {
		sites[s.Site] = s
	}
	found := sites["research.newteam.dev"]
	if found.By != ByResearch || found.Weight != 2 || found.Stories != 2 {
		t.Errorf("site %+v, want found by research, a point from each story", found)
	}
	if found.Why != "Research on “Staking moves” found facts here" {
		t.Errorf("why %q", found.Why)
	}
	if _, ok := sites["coindesk.com"]; ok {
		t.Error("news retold was suggested")
	}
	if len(traced.Sources) != 1 || traced.Sources[0].Source.Address != "https://github.com/newteam/staking" || traced.Sources[0].Source.By != ByResearch || traced.Sources[0].Weight != 1 {
		t.Errorf("sources %+v, want the repository research found a fact in, one point", traced.Sources)
	}
}

// A site research read in vain for three kept stories is never
// suggested, however often their posts point at it.
func TestASiteResearchFoundNothingOnForThreeStoriesIsNotSuggested(t *testing.T) {
	t.Parallel()
	k := kinds{collect.Readers(http.DefaultClient)}
	at := now.Add(-time.Hour)
	var kept []keptStory
	for i := range 3 {
		s := story(fmt.Sprintf("Story %d", i), post(at, fmt.Sprintf("a%d", i), "https://empty.example.org/a"), post(at, fmt.Sprintf("b%d", i), "https://empty.example.org/a"))
		s.story.Research = &store.Research{Trail: []store.Read{{Link: fmt.Sprintf("https://empty.example.org/p/%d", i), Dead: true}}}
		kept = append(kept, s)
	}
	traced := k.trace(kept[:2], nil, sources.Retellers)
	if !slices.ContainsFunc(traced.Sites, func(s Site) bool { return s.Site == "empty.example.org" }) {
		t.Fatalf("after two stories the site is not asked: %+v", traced.Sites)
	}
	traced = k.trace(kept, nil, sources.Retellers)
	if slices.ContainsFunc(traced.Sites, func(s Site) bool { return s.Site == "empty.example.org" }) {
		t.Errorf("after three stories read in vain the site is still asked: %+v", traced.Sites)
	}
}

// A page research could not read says nothing of its site, and pages of
// three repositories read in vain leave every other repository on GitHub
// as a possible source.
func TestOnlyWhatResearchReadInVainCountsAgainstASite(t *testing.T) {
	t.Parallel()
	var kept []keptStory
	at := now.Add(-time.Hour)
	for i := range 3 {
		s := story(fmt.Sprintf("Story %d", i), post(at, fmt.Sprintf("a%d", i), "https://broken.example.org/a"))
		s.story.Research = &store.Research{Trail: []store.Read{
			{Link: fmt.Sprintf("https://broken.example.org/p/%d", i), Failed: "status 503"},
			{Link: fmt.Sprintf("https://github.com/owner%d/repo/issues/1", i), Dead: true},
			{Link: fmt.Sprintf("https://github.com/same/repo/pull/%d", i), Dead: true},
		}}
		kept = append(kept, s)
	}
	dead := deadSites(kept)
	for _, site := range []string{"broken.example.org", "github.com", "github.com/owner0/repo"} {
		if dead[site] {
			t.Errorf("%s counts as dead, %v", site, dead)
		}
	}
	if !dead["github.com/same/repo"] {
		t.Errorf("a repository read in vain for three stories is not dead: %v", dead)
	}
}
