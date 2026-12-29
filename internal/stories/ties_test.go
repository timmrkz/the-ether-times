package stories

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// planned groups the items of br and gives the stories, each by its
// items' IDs.
func planned(br *store.Brief, named map[string]bool) Grouping {
	g := Plan(br, named, nil)
	Apply(br, g.Joinings)
	for _, j := range g.Joins {
		Join(br, j.Into, j.Story, named)
	}
	return g
}

// A chain of ties makes one story however long it is: A links a page B
// links, B names an EIP C names, and C links a repository D links. E
// is tied to nothing.
func TestAStoryIsEveryItemAChainOfTiesReaches(t *testing.T) {
	t.Parallel()
	a := item("a", "https://a.example/1", "", "One", "https://blog.example/fork")
	b := item("b", "https://b.example/2", "", "Two on EIP-7928", "https://blog.example/fork")
	c := item("c", "https://c.example/3", "", "Three on EIP-7928", "https://github.com/ethereum/go-ethereum/commit/1")
	d := item("d", "https://d.example/4", "", "Four", "https://github.com/ethereum/go-ethereum/releases/tag/v1")
	e := item("e", "https://e.example/5", "", "Five", "")
	for i, it := range []*store.Item{&a, &b, &c, &d, &e} {
		it.At = day.Add(time.Duration(i) * time.Minute)
	}
	br := &store.Brief{Items: []store.Item{a, b, c, d, e}}
	planned(br, nil)
	if len(br.Stories) != 2 || len(br.Stories[0].Items) != 4 || br.Stories[1].Items[0] != "e" {
		t.Errorf("stories %+v, want a to d one story and e one of its own", br.Stories)
	}
}

// Grouping the same items again changes nothing: a story already holds
// every item its ties reach.
func TestGroupingTheSameItemsAgainChangesNothing(t *testing.T) {
	t.Parallel()
	a := item("a", "https://a.example/1", "", "One", "https://blog.example/fork")
	b := item("b", "https://b.example/2", "", "Two on EIP-7928", "https://blog.example/fork")
	c := item("c", "https://c.example/3", "", "Three on EIP-7928", "https://forum.example/t/fork-day/1")
	d := item("d", "https://d.example/4", "", "Four", "https://forum.example/t/fork-day/1")
	e := item("e", "https://e.example/5", "", "Five", "https://d.example/4")
	for i, it := range []*store.Item{&a, &b, &c, &d, &e} {
		it.At = day.Add(time.Duration(i) * time.Minute)
	}
	br := &store.Brief{Items: []store.Item{e, d, c, b, a}}
	planned(br, nil)
	want := fmt.Sprint(br.Stories)
	// The brief's order of its stories is no matter either.
	slices.Reverse(br.Stories)
	for run := range 3 {
		if g := planned(br, nil); len(g.Joins) > 0 || len(g.Joinings) > 0 {
			t.Fatalf("run %d grouped again: %+v", run+2, g)
		}
	}
	slices.Reverse(br.Stories)
	if got := fmt.Sprint(br.Stories); got != want {
		t.Errorf("stories %s, want %s", got, want)
	}
}

// Pull requests and issues of one repository are no tie: ethereum/EIPs
// holds every EIP, about unrelated things. A release and a commit of one
// repository are.
func TestPullRequestsOfOneRepositoryAreNoTie(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		tied bool
	}{
		{"https://github.com/ethereum/EIPs/pull/1", "https://github.com/ethereum/EIPs/pull/2", false},
		{"https://github.com/ethereum/pm/issues/1", "https://github.com/ethereum/pm/issues/2", false},
		{"https://github.com/ethereum/go-ethereum/releases/tag/v1", "https://github.com/ethereum/go-ethereum/commit/abc", true},
	} {
		br := &store.Brief{Items: []store.Item{item("a", c.a, "", "One"), item("b", c.b, "", "Two")}}
		planned(br, nil)
		if tied := len(br.Stories) == 1; tied != c.tied {
			t.Errorf("%s and %s: tied %t, want %t", c.a, c.b, tied, c.tied)
		}
	}
}

// A key that many of the day's items share ties none of them.
func TestAKeyMostItemsShareTiesNothing(t *testing.T) {
	t.Parallel()
	var items []store.Item
	for i := range 20 {
		items = append(items, item(fmt.Sprint(i), fmt.Sprintf("https://site%d.example/post", i), "",
			fmt.Sprintf("Story number %d of the day", i), "https://etherscan.io/tx/0xabc"))
	}
	br := &store.Brief{Items: items}
	planned(br, nil)
	if len(br.Stories) != 20 {
		t.Errorf("%d stories, want each item its own: a link 20 items share is no tie", len(br.Stories))
	}
}

// Two stories a tie reaches are joined when Tim touched at most one of
// them, and the one he touched keeps its ID. Two he both touched stay
// apart, and a new item tied to both joins the first.
func TestStoriesATieReachesAreJoinedUnlessTimTouchedBoth(t *testing.T) {
	t.Parallel()
	page := "https://blog.example/fork"
	a := item("a", "https://a.example/1", "", "One", page)
	b := item("b", "https://b.example/2", "", "Two", page)
	for _, both := range []bool{false, true} {
		br := &store.Brief{Items: []store.Item{a, b}, Stories: []store.Story{
			{ID: "s1", Items: []string{"a"}}, {ID: "s2", Items: []string{"b"}, State: store.StateQueued}}}
		if both {
			br.Stories[0].Note = "mine"
		}
		br.Items = append(br.Items, item("c", "https://c.example/3", "", "Three", page))
		g := planned(br, nil)
		if !both {
			if len(br.Stories) != 1 || br.Stories[0].ID != "s2" || len(br.Stories[0].Items) != 3 || len(g.Joins) != 1 {
				t.Errorf("one touched: stories %+v, want s1 joined into s2 with c", br.Stories)
			}
			continue
		}
		if len(br.Stories) != 2 || len(br.Stories[0].Items) != 2 || len(br.Stories[1].Items) != 1 {
			t.Errorf("both touched: stories %+v, want both kept and c in s1", br.Stories)
		}
	}
}

// A day of 500 items, the most a collection brings, grouped from
// nothing.
func BenchmarkPlan(b *testing.B) {
	var items []store.Item
	for i := range 500 {
		it := item(fmt.Sprint(i), fmt.Sprintf("https://site%d.example/post/%d", i%40, i), "",
			fmt.Sprintf("Client team %d ships release %d of the node with faster sync, lower memory and a fix for peers %d", i%30, i, i%7),
			fmt.Sprintf("https://github.com/team%d/client/releases/tag/v%d", i%30, i%5))
		it.At, it.Source = day.Add(time.Duration(i)*time.Second), int64(i%40+1)
		items = append(items, it)
	}
	br := &store.Brief{Items: items}
	for b.Loop() {
		Plan(br, nil, nil)
	}
}

// BenchmarkPlanWithMeaning groups 500 made-up items whose points have
// the embedding model's 1,024 numbers, a few themes of them close, so
// meaning costs what it costs in the app.
func BenchmarkPlanWithMeaning(b *testing.B) {
	const n, dims = 500, 1024
	var items []store.Item
	points := make([][]float32, n)
	for i := range n {
		it := item(fmt.Sprint(i), fmt.Sprintf("https://site%d.example/post/%d", i%40, i), "", fmt.Sprintf("Post %d", i))
		it.At = day.Add(time.Duration(i) * time.Second)
		items = append(items, it)
		// Every twentieth item shares a theme: most of its weight on the
		// theme's number, the rest on its own.
		p := make([]float32, dims)
		p[i%25], p[25+i%(dims-25)] = 0.85, 0.53
		points[i] = p
	}
	br := &store.Brief{Items: items}
	meant := func(i, j int) float32 { return Dot(points[i], points[j]) }
	for b.Loop() {
		Plan(br, nil, meant)
	}
}

// Two stories Tim split apart are never grouped again, though their
// items are tied: a new item tied to both joins the first, and a story
// tied to the second alone joins the second, not the first through it.
func TestStoriesKeptApartAreNeverGroupedAgain(t *testing.T) {
	t.Parallel()
	page, other := "https://blog.example/fork", "https://blog.example/other"
	a := item("a", "https://a.example/1", "", "One", page)
	b := item("b", "https://b.example/2", "", "Two", page, other)
	u := item("u", "https://u.example/3", "", "Three", other)
	c := item("c", "https://c.example/4", "", "Four", page)
	c.At = day.Add(time.Minute)
	br := &store.Brief{Items: []store.Item{a, b, u, c}, Stories: []store.Story{
		{ID: "s1", Items: []string{"a"}, Apart: []string{"s2"}},
		{ID: "s2", Items: []string{"b"}, Apart: []string{"s1"}},
		{ID: "s3", Items: []string{"u"}}}}
	planned(br, nil)
	got := map[string][]string{}
	for _, s := range br.Stories {
		got[s.ID] = s.Items
	}
	if len(br.Stories) != 2 || len(got["s1"]) != 2 || got["s1"][1] != "c" || len(got["s2"]) != 2 || got["s2"][1] != "u" {
		t.Errorf("stories %v, want s1 with c and s2 with u, apart", got)
	}
	if Join(br, "s1", "s2", nil) {
		t.Error("a story kept apart was joined")
	}
}

// An item tied to a story's later item joins that story, as the same
// news reported again does: the report of a call ties to the call's
// third item, not to its first.
func TestAnItemTiedToAStorysLaterItemJoinsIt(t *testing.T) {
	t.Parallel()
	a := item("a", "https://a.example/1", "", "One", "")
	b := item("b", "https://b.example/2", "", "Two", "")
	c := item("c", "https://c.example/3", "", "Three", "https://forum.example/t/call/1")
	d := item("d", "https://d.example/4", "", "Four", "https://forum.example/t/call/1")
	for i, it := range []*store.Item{&a, &b, &c, &d} {
		it.At = day.Add(time.Duration(i) * time.Minute)
	}
	br := &store.Brief{Items: []store.Item{a, b, c, d}, Stories: []store.Story{{ID: "s", Items: []string{"a", "b", "c"}}}}
	planned(br, nil)
	if len(br.Stories) != 1 || !slices.Equal(br.Stories[0].Items, []string{"a", "b", "c", "d"}) {
		t.Errorf("stories %+v, want d in the story with c", br.Stories)
	}
}

// An article that links more than three pages is a roundup, a week's
// news in one post: the stories it names stay apart, as on Tim's feed
// of a weekly, and one that links a few pages still joins by them.
func TestARoundupTiesByNoneOfItsLinks(t *testing.T) {
	t.Parallel()
	pages := []string{"https://github.com/ethereum/go-ethereum/releases/tag/v1.17.0", "https://github.com/sigp/lighthouse/releases/tag/v8.0.0", "https://blog.lido.fi/v3", "https://ethresear.ch/t/fees/1"}
	weekly := item("weekly", "https://weekly.example/393", "", "This week", pages...)
	weekly.Kind = "article"
	items := []store.Item{weekly}
	for i, p := range pages {
		items = append(items, item(fmt.Sprint("own", i), fmt.Sprintf("https://x.example/%d", i), "", fmt.Sprint("Post ", i), p))
	}
	for i := range items {
		items[i].At = day.Add(time.Duration(i) * time.Minute)
	}
	br := &store.Brief{Items: items}
	planned(br, nil)
	if len(br.Stories) != 5 {
		t.Errorf("%d stories, want the weekly and its four stories apart", len(br.Stories))
	}
	few := item("few", "https://blog.example/a", "", "A release", pages[:2]...)
	few.Kind = "article"
	if !grouped(t, few, item("other", "https://x.example/9", "", "Other", pages[0])) {
		t.Error("an article of two links did not join a post linking one of them")
	}
}

// The entries of a list are apart: a tracker's feed gives each update as
// a place on its one page of updates, and tied by that page the choice
// of Izar's headliner stood hidden in a story on slashing on 22 December
// 2026. An entry joins what links that very entry, and what links the
// whole list is about none of them. One article read from two sources,
// whatever place on it each links, stays one story, and so do the replies
// of a forum's topic, which are places on its page.
func TestTheEntriesOfAListAreApart(t *testing.T) {
	t.Parallel()
	from := func(source int64, it store.Item) store.Item {
		it.Source = source
		return it
	}
	const list, article = "https://tracker.example/updates/", "https://blog.example/fees"
	slashing := from(1, item("slashing", list+"#pr-12919", "", "Slashing blocks are invalid"))
	headliner := from(1, item("headliner", list+"#call-194", "", "The headliner is chosen"))
	for _, c := range []struct {
		name  string
		items []store.Item
		want  string
	}{
		{"two entries", []store.Item{slashing, headliner}, "[[slashing] [headliner]]"},
		{"a post on one entry", []store.Item{slashing, headliner,
			from(2, item("post", "https://x.example/1", "", "Big day", list+"#call-194"))}, "[[slashing] [headliner post]]"},
		{"a post on the list", []store.Item{slashing, headliner,
			from(2, item("post", "https://x.example/1", "", "Follow this", list))}, "[[slashing] [headliner] [post]]"},
		{"an article from two sources", []store.Item{
			from(1, item("own", article+"#more", "", "Fees fall")),
			from(2, item("copy", article+"#comments", "", "Read this"))}, "[[own copy]]"},
		{"two replies of a topic", []store.Item{
			from(1, item("reply", "https://forum.example/t/grant/12#post_17", "", "I agree")),
			from(1, item("answer", "https://forum.example/t/grant/12#post_18", "", "So do we"))}, "[[reply answer]]"},
	} {
		for i := range c.items {
			c.items[i].At = day.Add(time.Duration(i) * time.Minute)
		}
		br := &store.Brief{Items: c.items}
		planned(br, nil)
		var got [][]string
		for _, s := range br.Stories {
			got = append(got, s.Items)
		}
		if fmt.Sprint(got) != c.want {
			t.Errorf("%s: stories %v, want %s", c.name, got, c.want)
		}
	}
}

// A theme ties a story to the items near its first item, and goes no
// further: Circle's deadline, then a Solana vote near the deadline's
// second report, then Bitcoin news near that vote, were one story of 147
// items on Tim's Mac, issue 331. The same holds for a story kept from an
// earlier Collect: a new item of its theme near only its later items
// starts a story of its own. The same news retold, at sameNews or more,
// still chains, as a key does.
func TestAThemeTiesToAStorysFirstItemAndTheSameNewsChains(t *testing.T) {
	t.Parallel()
	ids := []string{"circle", "again", "solana", "bitcoin"}
	var items []store.Item
	for i, id := range ids {
		it := item(id, "https://"+id+".example/1", "", id)
		it.At = day.Add(time.Duration(i) * time.Minute)
		items = append(items, it)
	}
	// Each item near the next, and nothing else near.
	inLine := func(at float32) func(i, j int) float32 {
		return func(i, j int) float32 {
			if i-j == 1 || j-i == 1 {
				return at
			}
			return 0
		}
	}
	stories := func(br *store.Brief) map[string]int {
		got := map[string]int{}
		for k, s := range br.Stories {
			for _, id := range s.Items {
				got[id] = k
			}
		}
		return got
	}
	br := &store.Brief{Items: items}
	Apply(br, Plan(br, nil, inLine(meaningTie)).Joinings)
	if got := stories(br); got["circle"] != got["again"] || got["solana"] == got["circle"] || got["solana"] != got["bitcoin"] {
		t.Errorf("a theme in a line made %+v, want circle with again, and solana with bitcoin apart from them", br.Stories)
	}

	// A story kept from before, of circle and again, and a new item of
	// its theme near again alone.
	br = &store.Brief{Items: items[:3], Stories: []store.Story{{ID: "s", Items: []string{"circle", "again"}}}}
	Apply(br, Plan(br, nil, inLine(meaningTie)).Joinings)
	if len(br.Stories) != 2 || len(br.Stories[0].Items) != 2 {
		t.Errorf("a kept story took %+v, want solana in a story of its own", br.Stories)
	}

	// The same news retold, in a line, the last far from the first.
	br = &store.Brief{Items: items}
	Apply(br, Plan(br, nil, inLine(sameNews)).Joinings)
	if len(br.Stories) != 1 {
		t.Errorf("the same news in a line made %+v, want one story", br.Stories)
	}
}

// The cosines kept are the ones asked, each pair asked once, in either
// order.
func TestEachPairsMeaningIsAskedOnce(t *testing.T) {
	t.Parallel()
	const n = 7
	asked := map[[2]int]int{}
	kept := cosines(n, func(i, j int) float32 {
		asked[[2]int{i, j}]++
		return float32(i*10 + j)
	})
	for i := range n {
		for j := range n {
			want := float32(min(i, j)*10 + max(i, j))
			if i == j {
				want = 1
			}
			if got := kept(i, j); got != want {
				t.Errorf("%d and %d: %v, want %v", i, j, got, want)
			}
		}
	}
	if len(asked) != n*(n-1)/2 {
		t.Errorf("asked about %d pairs, want %d", len(asked), n*(n-1)/2)
	}
	for p, k := range asked {
		if k != 1 || p[0] >= p[1] {
			t.Errorf("asked about %v %d times", p, k)
		}
	}
}

// A story whose first item is store.FreshDays days older than the
// brief's day takes no new item, by any tie to any of its items, and
// joins no story: the new news starts a story of its own, as Tim asked
// on 21 December 2026, issue 368, a story of his own too. A day
// younger, it still takes it.
func TestAStoryFiveDaysOldTakesNoNewItems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		story string
		days  int
		takes bool
	}{
		{"three days old", "s", store.FreshDays, false},
		{"two days old", "s", store.FreshDays - 1, true},
		{"Tim's own", store.OwnPrefix + "s", store.FreshDays, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			old := item("old", "https://old.example/1", "", "One")
			old.At = day.AddDate(0, 0, -tc.days)
			later := item("later", "https://later.example/2", "", "Two", "https://forum.example/t/call/1")
			later.At = day.Add(-time.Hour)
			fresh := item("fresh", "https://fresh.example/3", "", "Three", "https://forum.example/t/call/1")
			// An item older than the story, read only now, reaches it by a
			// link and starts its cluster first.
			early := item("early", "https://early.example/5", "", "Five", "https://forum.example/t/call/2")
			early.At = old.At.Add(-time.Hour)
			late2 := item("late2", "https://later.example/6", "", "Six", "https://forum.example/t/call/2")
			late2.At = day.Add(-time.Hour)
			other := item("other", "https://other.example/4", "", "Four", "https://forum.example/t/call/1")
			other.At = day.Add(time.Minute)
			br := &store.Brief{
				Window: store.Window{From: day.Add(-24 * time.Hour), To: day.Add(time.Hour)},
				Items:  []store.Item{old, later, fresh, other, early, late2},
				// A second story ties to it too, and is never joined into it.
				Stories: []store.Story{{ID: tc.story, Items: []string{"old", "later", "late2"}}, {ID: "t", Items: []string{"other"}}},
			}
			planned(br, nil)
			took := slices.Contains(br.Stories[0].Items, "fresh")
			if took != tc.takes || slices.Contains(br.Stories[0].Items, "early") != tc.takes {
				t.Errorf("stories %+v, want fresh taken %v", br.Stories, tc.takes)
			}
			if !tc.takes && (len(br.Stories) != 3 || !slices.Equal(br.Stories[1].Items, []string{"other", "fresh"})) {
				t.Errorf("stories %+v, want fresh with other in a story apart from the old one", br.Stories)
			}
		})
	}
}

// The words a source ends every post with tie none of its posts: three
// posts of one site on three pieces of news, each with the same
// disclaimer, are three stories, as crypto-economy.com's were not on 21
// December 2026, issue 394. Two posts of the site on the same news
// still tie by the news's own words, and so does a post of it from
// another site.
func TestTheWordsASourceRepeatsTieNothing(t *testing.T) {
	t.Parallel()
	const disclaimer = " Disclaimer: this flash news is provided for information only and does not constitute investment advice or a recommendation, readers are encouraged to verify every factual claim independently before acting."
	news := []string{
		"Dogecoin bridge drained of four million dollars after a signer key leaked overnight.",
		"Bitcoin developers weigh freezing coins exposed to quantum computers in a new proposal.",
		"Stablecoin issuer pauses minting on three chains while auditors review reserves.",
	}
	var items []store.Item
	for i, text := range news {
		it := item(fmt.Sprintf("p%d", i), fmt.Sprintf("https://flash.example/%d", i), "", text+disclaimer)
		it.Source, it.At = 7, day.Add(time.Duration(i)*time.Minute)
		items = append(items, it)
	}
	other := item("q", "https://other.example/1", "", "Dogecoin bridge drained: four million dollars gone after a leaked signer key.")
	other.Source, other.At = 8, day.Add(time.Hour)

	br := &store.Brief{Items: append(slices.Clone(items), other)}
	planned(br, nil)
	if len(br.Stories) != 3 {
		t.Errorf("stories %+v, want the three posts apart and the other site's with the bridge's", br.Stories)
	}
	for _, s := range br.Stories {
		if slices.Contains(s.Items, "q") && !slices.Contains(s.Items, "p0") {
			t.Errorf("the other site's post is in %+v, want it with the bridge's", s)
		}
	}

	again := item("p3", "https://flash.example/3", "", "Dogecoin bridge: four million dollars drained, the leaked signer key was a deployer's."+disclaimer)
	again.Source, again.At = 7, day.Add(2*time.Hour)
	br = &store.Brief{Items: []store.Item{items[0], items[1], again}}
	planned(br, nil)
	if len(br.Stories) != 2 || !slices.Contains(br.Stories[0].Items, "p3") {
		t.Errorf("stories %+v, want the two posts on the bridge together and the quantum one apart", br.Stories)
	}
}

// A theme takes items in no story, and joins no two stories: one item
// of a story near another story's first item is no reason to join the
// two, issue 394. An item in no story near that first item still joins
// it.
func TestAThemeJoinsNoTwoStories(t *testing.T) {
	t.Parallel()
	var items []store.Item
	for i, id := range []string{"tac", "tac2", "doge", "doge2", "loose"} {
		it := item(id, "https://"+id+".example/1", "", id)
		it.At = day.Add(time.Duration(i) * time.Minute)
		items = append(items, it)
	}
	near := map[[2]int]bool{{0, 3}: true, {0, 4}: true}
	meant := func(i, j int) float32 {
		if near[[2]int{min(i, j), max(i, j)}] {
			return meaningTie + 0.01
		}
		return 0
	}
	br := &store.Brief{Items: items, Stories: []store.Story{
		{ID: "tac", Items: []string{"tac", "tac2"}}, {ID: "doge", Items: []string{"doge", "doge2"}}}}
	g := Plan(br, nil, meant)
	if len(g.Joins) != 0 {
		t.Errorf("joins %+v, want none", g.Joins)
	}
	if len(g.Joinings) != 1 || g.Joinings[0] != (Joining{Item: "loose", Story: "tac"}) {
		t.Errorf("joinings %+v, want loose in tac", g.Joinings)
	}
}

// A theme takes no item a chain reaches, and an item it takes chains
// nothing further: the brief of 21 December 2026 at 16:10, issue 394,
// with the cosines the log named and no words in common. The Dogecoin
// story's first item came 0.71 near basecamp's new article on TAC's
// bridge, which is the same news as TAC's other articles, and so TAC's
// story joined Dogecoin's. Now the article goes to TAC and the two
// stories stay apart.
func TestAThemeTakesNoItemAChainReaches(t *testing.T) {
	t.Parallel()
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	list := []struct{ id, at string }{
		{"doge-basecamp", "2026-12-21T01:52:26Z"}, {"tac-x", "2026-12-21T03:06:12Z"},
		{"tac-mempool", "2026-12-21T10:25:52Z"}, {"doge-mempool", "2026-12-21T10:25:52Z"},
		{"tac-basecamp", "2026-12-21T12:05:08Z"}, {"doge-economy", "2026-12-21T13:06:30Z"},
		{"tac-guardian", "2026-12-21T14:45:03Z"}, {"tac-mempool2", "2026-12-21T15:02:29Z"}, {"tac-mempool3", "2026-12-21T15:02:29Z"},
	}
	var items []store.Item
	idx := map[string]int{}
	for i, l := range list {
		it := item(l.id, "https://"+l.id+".example/1", "", l.id)
		it.At = at(l.at)
		items = append(items, it)
		idx[l.id] = i
	}
	pairs := map[[2]string]float32{
		{"tac-guardian", "tac-basecamp"}: 0.87, {"tac-mempool3", "tac-basecamp"}: 0.87, {"tac-mempool3", "tac-guardian"}: 0.87,
		{"doge-basecamp", "doge-economy"}: 0.87, {"doge-basecamp", "doge-mempool"}: 0.86, {"tac-mempool2", "tac-guardian"}: 0.86,
		{"doge-mempool", "doge-economy"}: 0.84, {"tac-mempool2", "tac-basecamp"}: 0.83, {"tac-x", "tac-mempool3"}: 0.83,
		{"tac-mempool", "tac-guardian"}: 0.81, {"tac-x", "tac-mempool"}: 0.81, {"tac-mempool", "tac-mempool3"}: 0.81,
		{"tac-mempool", "tac-basecamp"}: 0.80, {"tac-x", "tac-guardian"}: 0.80, {"tac-x", "tac-basecamp"}: 0.77,
		{"tac-mempool", "tac-mempool2"}: 0.75, {"tac-x", "tac-mempool2"}: 0.72, {"doge-basecamp", "tac-basecamp"}: 0.71,
	}
	cos := map[[2]int]float32{}
	for p, v := range pairs {
		a, b := idx[p[0]], idx[p[1]]
		cos[[2]int{min(a, b), max(a, b)}] = v
	}
	meant := func(i, j int) float32 { return cos[[2]int{min(i, j), max(i, j)}] }
	br := &store.Brief{Items: items, Stories: []store.Story{
		{ID: "tac", Items: []string{"tac-x", "tac-mempool"}},
		{ID: "doge", Items: []string{"doge-basecamp", "doge-mempool"}}}}
	g := Plan(br, nil, meant)
	if len(g.Joins) != 0 {
		t.Errorf("the Dogecoin and TAC stories join: %+v", g.Joins)
	}
	for _, j := range g.Joinings {
		if j.Story != map[bool]string{true: "tac", false: "doge"}[strings.HasPrefix(j.Item, "tac")] {
			t.Errorf("%s went to %s", j.Item, j.Story)
		}
	}
}

// One post like two events, a digest that names both, joins neither to the
// other: two groups are one story only where enough of their posts are alike. A
// post with no words of its own, an arrow and a link, counts for neither side.
// 29 December 2026 made one story of 19 posts on three events that way.
func TestOnePostLikeTwoEventsJoinsThemNot(t *testing.T) {
	t.Parallel()
	posts := []struct{ id, title string }{
		{"pause1", "Slashing halts for attesters across every validator client in January"},
		{"pause2", "Operators must update nodes before penalties stop working automatically"},
		{"pause3", "Consensus software release suspends punishment of conflicting votes"},
		{"digest", "Morning roundup covers governance forums, client teams and treasury votes"},
		{"keys1", "Staking protocol drafts migration toward signatures quantum computers cannot forge"},
		{"keys2", "Contributors outline two contracts registering replacement validator credentials"},
		{"keys3", "Proposal schedules hash based credentials ahead of another hard fork"},
		{"arrow", "👇"},
	}
	like := map[string]bool{"pause1 pause2": true, "pause2 pause3": true, "pause1 pause3": true, "pause3 digest": true, "pause2 digest": true,
		"digest keys1": true, "keys1 keys2": true, "keys2 keys3": true, "keys1 keys3": true}
	br := &store.Brief{}
	for i, p := range posts {
		it := item(p.id, "https://"+p.id+".example/post", "", p.title, "")
		it.At = day.Add(time.Duration(i) * time.Minute)
		if p.id == "arrow" {
			it.Links = []string{"https://pause1.example/post"}
		}
		br.Items = append(br.Items, it)
	}
	meant := func(i, j int) float32 {
		a, b := br.Items[i].ID, br.Items[j].ID
		if like[a+" "+b] || like[b+" "+a] {
			return sameNews
		}
		return 0
	}
	for range 2 {
		g := Plan(br, nil, meant)
		Apply(br, g.Joinings)
		if len(g.Joins) > 0 {
			t.Fatalf("joined %+v, want the two events kept apart", g.Joins)
		}
	}
	if len(br.Stories) != 2 || len(br.Stories[0].Items) != 5 || len(br.Stories[1].Items) != 3 {
		t.Errorf("stories %+v, want the pause with the digest and the arrow, and the keys alone", br.Stories)
	}
}
