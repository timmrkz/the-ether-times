package discover

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"ethertimes/internal/collect"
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
// then the earliest. A page where news is retold, X and Farcaster too,
// is never the start, so posts there with no other link tell none.
func TestAStoryStartedWhereMostOfItsPostsPoint(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	tweet := func(id string, at time.Time, links ...string) store.Item {
		return store.Item{ID: id, URL: "https://x.com/someone/status/" + id, At: at, Links: links, Kind: "post"}
	}
	for _, c := range []struct {
		name  string
		story keptStory
		want  string
		cites int
	}{
		{"most pointed at", story("a",
			tweet("1", at, "https://blog.client.org/v2", "https://www.coindesk.com/v2"),
			tweet("2", at.Add(-time.Hour), "https://blog.client.org/v2"),
			tweet("3", at, "https://other.org/notes")), "https://blog.client.org/v2", 2},
		{"a post read itself before what it links", story("b",
			store.Item{ID: "f", URL: "https://ethresear.ch/t/idea/1", At: at, Links: []string{"https://github.com/a/b/pull/1"}, Kind: "topic"}),
			"https://ethresear.ch/t/idea/1", 1},
		{"the earliest of as many", story("c",
			tweet("1", at, "https://late.org/p"),
			tweet("2", at.Add(-time.Hour), "https://early.org/p")), "https://early.org/p", 1},
		{"one post linking a page twice counts once", story("d",
			tweet("1", at, "https://twice.org/p", "https://twice.org/p"),
			tweet("2", at, "https://once.org/p"),
			tweet("3", at, "https://once.org/p")), "https://once.org/p", 2},
		{"only retold", story("e", tweet("1", at, "https://x.com/other/status/9", "https://cointelegraph.com/a")), "", 0},
	} {
		got, ok := originOf(c.story)
		if ok != (c.want != "") || got.link != c.want || got.cites != c.cites {
			t.Errorf("%s: started at %q cited %d (%v), want %q cited %d", c.name, got.link, got.cites, ok, c.want, c.cites)
		}
	}
}

// A story the app read first-hand counts as started at a source it
// reads: a post it read, a page of a site whose feed or forum it reads,
// a repository it reads. A start it does not read is asked once like a
// site Exa found, or suggested when its kind knows it, with the story
// as why. A source the app has in any state is not suggested again.
// The stories whose start is known are not asked of Exa.
func TestTheStoriesThatStartedAtASourceReadAreCounted(t *testing.T) {
	t.Parallel()
	at := now.Add(-time.Hour)
	k := kinds{collect.Readers(http.DefaultClient)}
	have := []store.Source{
		{Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active},
		{Kind: store.KindFeed, Address: "https://blog.read.org/feed.xml", State: store.Probation},
		{Kind: store.KindGitHub, Address: "https://github.com/read/repo", State: store.Active},
		{Kind: store.KindFeed, Address: "https://blog.suggested.org/feed.xml", State: store.Suggested},
	}
	post := func(id string, links ...string) store.Item {
		return store.Item{ID: id, URL: "https://x.com/someone/status/" + id, At: at, Links: links}
	}
	traced := k.trace([]keptStory{
		story("Read itself", store.Item{ID: "own", URL: "https://some.org/post", At: at}),
		story("On the forum", post("1", "https://ethresear.ch/t/x/1")),
		story("On the blog", post("2", "https://blog.read.org/posts/x")),
		story("In the repository", post("3", "https://github.com/read/repo/releases/tag/v1")),
		story("Elsewhere", post("4", "https://new.example.org/posts/x"), post("5", "https://new.example.org/posts/x")),
		story("In a new repository", post("6", "https://github.com/new/repo/releases/tag/v1")),
		story("At a site suggested already", post("7", "https://blog.suggested.org/posts/x")),
		story("Unknown", post("8")),
	}, have)
	if traced.Stories != 7 || traced.Yours != 4 {
		t.Errorf("traced %d, %d of them at sources read, want 7 and 4", traced.Stories, traced.Yours)
	}
	if traced.ids["Unknown"] || !traced.ids["Elsewhere"] {
		t.Errorf("stories known %v, want all but Unknown", traced.ids)
	}
	if len(traced.Elsewhere) != 1 || traced.Elsewhere[0].Site != "new.example.org" || traced.Elsewhere[0].By != ByBriefs ||
		traced.Elsewhere[0].Why != "“Elsewhere” started here, in the brief of 9 December, 2 of its posts point here" {
		t.Errorf("sites to ask %+v", traced.Elsewhere)
	}
	if len(traced.Sources) != 1 || traced.Sources[0].Source.Address != "https://github.com/new/repo" || traced.Sources[0].Source.Why != "“In a new repository” started here, in the brief of 9 December" {
		t.Errorf("sources %+v", traced.Sources)
	}
}

// BenchmarkTrace traces a month of stories the user kept: 30 briefs of
// 20 stories, each of 5 posts with 3 links, against 60 sources.
func BenchmarkTrace(b *testing.B) {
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
	b.ReportAllocs()
	for b.Loop() {
		k.trace(stories, have)
	}
}
