package stories

import (
	"fmt"
	"slices"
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
		it.At = day.Add(time.Duration(i) * time.Second)
		items = append(items, it)
	}
	br := &store.Brief{Items: items}
	for b.Loop() {
		Plan(br, nil, nil)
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

// A wire's item, a news wire's, makes no story and ties none: here it
// links the page A links and names the EIP C names, and A and C still
// make two stories, with the wire's item in neither. A brief with only
// a wire's item left has nothing to group.
func TestAWiresItemMakesNoStoryAndTiesNone(t *testing.T) {
	t.Parallel()
	a := item("a", "https://a.example/1", "", "One", "https://blog.example/fork")
	w := item("w", "https://wire.example/2", "", "Retold on EIP-7928", "https://blog.example/fork")
	w.Wire = true
	c := item("c", "https://c.example/3", "", "Three on EIP-7928", "")
	for i, it := range []*store.Item{&a, &w, &c} {
		it.At = day.Add(time.Duration(i) * time.Minute)
	}
	br := &store.Brief{Items: []store.Item{a, w, c}}
	planned(br, nil)
	if len(br.Stories) != 2 || !slices.Equal(br.Stories[0].Items, []string{"a"}) || !slices.Equal(br.Stories[1].Items, []string{"c"}) {
		t.Errorf("stories %+v, want a and c apart and w in none", br.Stories)
	}
	if hasLoose(br) {
		t.Error("the wire's item counts as one to group")
	}

	// Nor by its words, nor by its meaning: here it shares the rare
	// words of A and of C, and near says it means the same as both.
	a2 := item("a", "https://a.example/1", "", "Pectra blob fees doubled overnight on mainnet")
	w2 := item("w", "https://wire.example/2", "", "Pectra blob fees doubled overnight on mainnet as Fusaka testnets stall on Holesky")
	w2.Wire = true
	c2 := item("c", "https://c.example/3", "", "Fusaka testnets stall on Holesky after a client bug")
	for i, it := range []*store.Item{&a2, &w2, &c2} {
		it.At = day.Add(time.Duration(i) * time.Minute)
	}
	br = &store.Brief{Items: []store.Item{a2, w2, c2}}
	g := Plan(br, nil, func(i, j int) bool { return i == 1 || j == 1 })
	Apply(br, g.Joinings)
	if len(br.Stories) != 2 || !slices.Equal(br.Stories[0].Items, []string{"a"}) || !slices.Equal(br.Stories[1].Items, []string{"c"}) {
		t.Errorf("stories %+v, want a and c apart, not tied through the wire's words or meaning", br.Stories)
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
