package discover

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// taken is a brief that went out with ss in it, each told by one item of
// the source beside it.
func taken(id string, at time.Time, ss map[string]int64, order ...string) store.Brief {
	b := store.Brief{ID: id, Window: store.Window{From: at.Add(-24 * time.Hour), To: at}, Order: order, Link: "https://kit.example/" + id, Step: store.StepSent}
	for _, s := range order {
		b.Stories = append(b.Stories, store.Story{ID: s, Items: []string{s}, Headline: "News of " + s, State: store.StateBrief})
		b.Items = append(b.Items, store.Item{ID: s, Source: ss[s], URL: "https://example.org/" + s, At: at.Add(-time.Hour), Kind: "article", Title: "News of " + s})
	}
	return b
}

func searchesOf(ask []asking) []string {
	var out []string
	for _, a := range ask {
		out = append(out, a.story)
	}
	return out
}

// The wider searches are written from the stories the user took in, each
// once, those of a source a search found first, so a search that worked
// leads to the next, then the newest brief's. A wire a search found is no
// such source, since it retells what others made. A story they rejected, one
// the app put in today's brief by itself, one told from a dashboard's
// numbers and one whose search they paused write none, and a source that
// gave them no story writes none, as each of 43 did on 22 December 2026.
func TestTheWiderSearchesAreWrittenFromTheStoriesTakenIn(t *testing.T) {
	const forum, found, silent, dashboard, wire = 1, 2, 3, 4, 5
	have := []store.Source{
		{ID: forum, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active},
		{ID: found, Kind: store.KindFeed, Address: "https://found.example.org/feed.xml", State: store.Active, Search: store.LikeKey("older")},
		{ID: silent, Kind: store.KindForum, Address: "https://silent.example.org", State: store.Active},
		{ID: dashboard, Kind: store.KindData, Address: "https://defillama.com", State: store.Active},
		{ID: wire, Kind: store.KindFeed, Address: "https://wire.example.org/feed.xml", State: store.Wire, Search: "found-it"},
	}
	of := map[string]int64{"old": wire, "from-find": found, "new": forum, "asked": forum, "paused": forum, "numbers": dashboard}
	earlier := taken("2026-12-08", now.Add(-48*time.Hour), of, "old", "from-find")
	yesterday := taken("2026-12-09", now.Add(-24*time.Hour), of, "new", "asked", "paused", "numbers")
	yesterday.Items[3].Kind = "finding"
	yesterday.Stories = append(yesterday.Stories, store.Story{ID: "rejected", Items: []string{"new"}, State: store.StateReject})
	today := taken("2026-12-10", now, map[string]int64{"by-the-app": silent, "done": forum}, "by-the-app", "done")
	today.Link, today.Step, today.Stories[1].State = "", "", store.StateAccept

	ks := kept([]store.Brief{earlier, yesterday, today}, now)
	looked := map[string]time.Time{originKey(store.LikeKey("asked")): now}
	paused := map[string]bool{store.LikeKey("paused"): true}
	got := searchesOf(likeAsk(ks, have, nil, looked, paused, now, MaxOrigins))
	want := []string{"like from-find", "like done", "like new", "like old"}
	if !slices.Equal(got, want) {
		t.Errorf("the wider searches are %q, want %q", got, want)
	}
	if got := searchesOf(likeAsk(ks, have, nil, looked, paused, now, 1)); !slices.Equal(got, want[:1]) {
		t.Errorf("with room for one it asks %q, want %q", got, want[:1])
	}
}

// A wider search is worth the stories the user took in from the sources
// it found, not how many it found: after 20 briefs one that brought them
// stories is asked again, the best first, and one that brought none is
// dropped, though they added its source. A story a wire retells counts
// for nothing. A search whose source is still suggested or on probation
// stays: that trial began after the search was asked. So does one written
// for a source, as builds before 23 December 2026 did, where the others
// of those go at once.
func TestASearchIsWorthTheStoriesItsSourcesGave(t *testing.T) {
	asked := now.Add(-25 * 24 * time.Hour)
	const oldTrial, oldNothing, oldWire = "like feed\x00https://a.example.org", "like feed\x00https://b.example.org", "like feed\x00https://c.example.org"
	have := []store.Source{
		{ID: 1, State: store.Active, Search: "like good"},
		{ID: 2, State: store.Probation, Search: "like best"},
		{ID: 3, State: store.Active, Search: "like added"},
		{ID: 4, State: store.Wire, Search: "like wire"},
		{ID: 5, State: store.Probation, Search: "like probation"},
		{ID: 6, State: store.Suggested, Search: "like suggested"},
		{ID: 7, State: store.Removed, Was: store.Suggested, Search: "like removed"},
		{ID: 8, State: store.Probation, Search: oldTrial},
		{ID: 9, State: store.Wire, Search: oldWire},
		{ID: 10, State: store.Active},
	}
	brief := taken("2026-12-09", now.Add(-24*time.Hour), map[string]int64{"a": 1, "b": 2, "c": 2, "d": 4, "e": 4, "f": 4, "g": 9, "h": 10}, "a", "b", "c", "d", "e", "f", "g", "h")
	score := worths(have, yieldOf(kept([]store.Brief{brief}, now)))
	var searches []store.Search
	looked := map[string]time.Time{}
	for _, key := range []string{"like good", "like best", "like added", "like wire", "like probation", "like suggested", "like removed", "like nothing", oldTrial, oldNothing, oldWire} {
		searches = append(searches, store.Search{Key: key, Way: store.SearchLike, Opening: "Opening of " + key})
		looked[originKey(key)] = asked
	}
	var sent []time.Time
	for i := range store.ProbationBriefs {
		sent = append(sent, asked.Add(time.Duration(i+1)*24*time.Hour))
	}
	at := func(sent []time.Time) (strong, gone []string) {
		for _, s := range searches {
			if weak(s.Key, looked, sent, score) {
				gone = append(gone, s.Key)
			}
		}
		return searchesOf(strongAsk(searches, nil, looked, sent, score, now, MaxOrigins)), gone
	}
	strong, gone := at(sent[1:])
	if len(strong) != 0 || !slices.Equal(gone, []string{oldNothing, oldWire}) {
		t.Errorf("after 19 briefs it asks %q and drops %q, want each search written from a story to have its 20 briefs", strong, gone)
	}
	strong, gone = at(sent)
	if !slices.Equal(strong, []string{"like best", "like good"}) {
		t.Errorf("after 20 briefs it asks %q again, want the two that brought stories, the best first", strong)
	}
	if want := []string{"like added", "like wire", "like removed", "like nothing", oldNothing, oldWire}; !slices.Equal(gone, want) {
		t.Errorf("it drops %q, want %q", gone, want)
	}
	if got := strongAsk(searches, nil, looked, sent, score, now, 1); len(got) != 1 || got[0].words != "Opening of like best" || got[0].opening != nil {
		t.Errorf("the strong search asks %+v, want the words Exa was asked, with nothing to write", got)
	}
}

// A story whose own search the model wrote an opening for is asked with
// that, so the model writes it once.
func TestAStorysWiderSearchTakesTheOpeningItHas(t *testing.T) {
	brief := taken("2026-12-09", now.Add(-24*time.Hour), map[string]int64{"a": 1, "b": 1}, "a", "b")
	searches := []store.Search{{Key: "a", Way: store.SearchStory, Opening: "We found a flaw."}}
	got := likeAsk(kept([]store.Brief{brief}, now), nil, searches, nil, nil, now, MaxOrigins)
	if len(got) != 2 {
		t.Fatalf("it asks %q, want both stories", searchesOf(got))
	}
	for _, a := range got {
		if has := a.story == store.LikeKey("a"); has != (a.opening == nil) || has != (a.search().Opening == "We found a flaw.") {
			t.Errorf("%s asks %q with %v to write, want the opening the story has", a.story, a.words, a.opening)
		}
	}
}

// A search for sites like others spends none of its three places on a
// source the app has, nor on a page on GitHub: the sites Exa gives after
// those take them.
func TestASourceTheAppHasTakesNoPlaceOfAWiderSearch(t *testing.T) {
	t.Parallel()
	const words = "Release notes of Ethereum consensus clients"
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := judging(t, e, &modelStandIn{openings: map[string]string{}, firstHand: true, origin: true})
	at := now.Add(-2 * 24 * time.Hour)
	if err := st.Update(func(d *store.Data) error {
		for _, k := range []string{"s1", "sy0", "sy1", "like s1"} {
			d.Looked[originKey(k)] = now
		}
		for _, a := range []string{"https://a.example.org/feed.xml", "https://b.example.org/feed.xml"} {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: a, State: store.Active})
		}
		_, err := d.AddSearch(words, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.answers[words] = []sources.Origin{{Link: "https://a.example.org/1", At: at}, {Link: "https://b.example.org/1", At: at}, {Link: "https://github.com/a/b/releases/tag/v1", At: at}, {Link: "https://forum-one.example.com/latest.rss", At: at}, {Link: "https://forum-two.example.com/latest.rss", At: at}, {Link: "https://forum-maker.example.com/latest.rss", At: at}}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := suggested(st)["forum https://forum-maker.example.com"]; !strings.HasPrefix(got.Search, "yours ") {
		t.Errorf("suggested %+v, want the forum after the two the app has and the page on GitHub", suggested(st))
	}
}

// A run writes a search from a story they took in, which Searches lists
// with the story and what Exa was asked, keeps no word of the story in
// the settings, and suggests what it found as like that story. The
// searches a build before 23 December 2026 wrote for each source go, with
// when they were asked, and a story's is not asked twice.
func TestARunWritesASearchFromAStoryAndDropsThoseWrittenForSources(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{openings: map[string]string{"x.com, a post": "We are streaming blobs to every node."}, firstHand: true, origin: true}
	f, st, blog := judging(t, e, m)
	const old = "like forum\x00https://ethresear.ch"
	if err := st.Update(func(d *store.Data) error {
		delete(d.Looked, originKey(store.LikeKey("s1")))
		d.Looked[originKey("sy0")], d.Looked[originKey("sy1")] = now, now
		d.Looked[originKey(old)] = now
		d.Searches = append(d.Searches, &store.Search{Key: old, Way: store.SearchLike, From: "ethresear.ch", Opening: "We found a flaw.", Added: now})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.answers["We are streaming blobs to every node."] = []sources.Origin{{Link: blog + "/posts/one", At: now.Add(-2 * 24 * time.Hour)}}
	list, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(list.Rows, func(r Row) bool { return r.Key == "like s1" }); i < 0 || !list.Rows[i].Next || list.Rows[i].From != "Streaming blobs" {
		t.Errorf("Searches lists %+v, want the search written from the story next", list.Rows)
	}
	for range 2 {
		if _, err := f.Find(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(e.asked, []string{"We are streaming blobs to every node."}) {
		t.Errorf("two runs asked %q, want the story's wider search once", e.asked)
	}
	got := keptSearches(st)
	if s := got["like s1"]; s.Way != store.SearchLike || s.Opening != "We are streaming blobs to every node." || s.Words != "" || s.From != "" {
		t.Errorf("the search is kept as %+v, want what Exa was asked and no word of the story", s)
	}
	if _, ok := got[old]; ok {
		t.Error("the search written for a source is still kept")
	}
	st.Read(func(d *store.Data) {
		if _, ok := d.Looked[originKey(old)]; ok {
			t.Error("when the search written for a source was asked is still kept")
		}
	})
	src := suggested(st)["feed "+blog+"/feed.xml"]
	if src.Search != "like s1" || src.Why != "Like “Streaming blobs”, which you took in" {
		t.Errorf("suggested %+v, want the blog as like the story", src)
	}
}
