package discover

import (
	"context"
	"slices"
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
// leads to the next, then the newest brief's. A story they rejected, one
// the app put in today's brief by itself, one told from a dashboard's
// numbers and one whose search they paused write none, and a source that
// gave them no story writes none, as each of 43 did on 22 December 2026.
func TestTheWiderSearchesAreWrittenFromTheStoriesTakenIn(t *testing.T) {
	const forum, found, silent, dashboard = 1, 2, 3, 4
	have := []store.Source{
		{ID: forum, Kind: store.KindForum, Address: "https://ethresear.ch", State: store.Active},
		{ID: found, Kind: store.KindFeed, Address: "https://found.example.org/feed.xml", State: store.Active, Search: store.LikeKey("older")},
		{ID: silent, Kind: store.KindForum, Address: "https://silent.example.org", State: store.Active},
		{ID: dashboard, Kind: store.KindData, Address: "https://defillama.com", State: store.Active},
	}
	of := map[string]int64{"old": forum, "from-find": found, "new": forum, "asked": forum, "paused": forum, "numbers": dashboard}
	earlier := taken("2026-12-08", now.Add(-48*time.Hour), of, "old", "from-find")
	yesterday := taken("2026-12-09", now.Add(-24*time.Hour), of, "new", "asked", "paused", "numbers")
	yesterday.Items[3].Kind = "finding"
	yesterday.Stories = append(yesterday.Stories, store.Story{ID: "rejected", Items: []string{"new"}, State: store.StateReject})
	today := taken("2026-12-10", now, map[string]int64{"by-the-app": silent, "done": forum}, "by-the-app", "done")
	today.Link, today.Step, today.Stories[1].State = "", "", store.StateAccept

	ks := kept([]store.Brief{earlier, yesterday, today}, now)
	looked := map[string]time.Time{originKey(store.LikeKey("asked")): now}
	paused := map[string]bool{store.LikeKey("paused"): true}
	got := searchesOf(likeAsk(ks, have, looked, paused, now, MaxOrigins))
	want := []string{"like from-find", "like done", "like new", "like old"}
	if !slices.Equal(got, want) {
		t.Errorf("the wider searches are %q, want %q", got, want)
	}
	if got := searchesOf(likeAsk(ks, have, looked, paused, now, 1)); !slices.Equal(got, want[:1]) {
		t.Errorf("with room for one it asks %q, want %q", got, want[:1])
	}
}

// A search of the app's is worth the stories the user took in from the
// sources it found, not how many it found: after 20 briefs one that
// brought them stories is asked again, the best first, and one that
// brought none, its source added or not, is dropped, a built-in one too.
func TestASearchIsWorthTheStoriesItsSourcesGave(t *testing.T) {
	asked := now.Add(-25 * 24 * time.Hour)
	have := []store.Source{
		{ID: 1, State: store.Active, Search: "like good"},
		{ID: 2, State: store.Wire, Search: "like best"},
		{ID: 3, State: store.Active, Search: "like added"},
		{ID: 4, State: store.Removed, Was: store.Suggested, Search: "built weak"},
		{ID: 5, State: store.Active, Search: "built strong"},
	}
	brief := taken("2026-12-09", now.Add(-24*time.Hour), map[string]int64{"a": 1, "b": 2, "c": 2, "d": 5}, "a", "b", "c", "d")
	score := scores(have, yieldOf(kept([]store.Brief{brief}, now)))
	var searches []store.Search
	looked := map[string]time.Time{}
	for _, key := range []string{"like good", "like best", "like added", "like nothing"} {
		searches = append(searches, store.Search{Key: key, Way: store.SearchLike, Opening: "Opening of " + key})
		looked[originKey(key)] = asked
	}
	builtIn := []store.Search{{Key: "built weak", Way: store.SearchBuilt}, {Key: "built strong", Way: store.SearchBuilt}, {Key: "built new", Way: store.SearchBuilt}}
	looked[originKey("built weak")], looked[originKey("built strong")] = asked, asked
	var sent []time.Time
	for i := range store.ProbationBriefs {
		sent = append(sent, asked.Add(time.Duration(i+1)*24*time.Hour))
	}
	at := func(sent []time.Time) (strong, built, gone []string) {
		for _, s := range searches {
			if weak(s.Key, looked, sent, score) {
				gone = append(gone, s.Key)
			}
		}
		return searchesOf(strongAsk(searches, nil, looked, sent, score, now, MaxOrigins)), searchesOf(builtAsk(builtIn, nil, looked, sent, score, now, MaxOrigins)), gone
	}
	strong, built, gone := at(sent[1:])
	if len(strong)+len(gone) != 0 || !slices.Equal(built, []string{"built new"}) {
		t.Errorf("after 19 briefs it asks %q and %q and drops %q, want each search to have its 20 briefs", strong, built, gone)
	}
	strong, built, gone = at(sent)
	if !slices.Equal(strong, []string{"like best", "like good"}) {
		t.Errorf("after 20 briefs it asks %q again, want the two that brought stories, the best first", strong)
	}
	if !slices.Equal(built, []string{"built strong", "built new"}) {
		t.Errorf("of the built-in searches it asks %q, want the one that brought a story and the one never asked", built)
	}
	if !slices.Equal(gone, []string{"like added", "like nothing"}) {
		t.Errorf("it drops %q, want the two that brought no story", gone)
	}
	if got := strongAsk(searches, nil, looked, sent, score, now, 1); len(got) != 1 || got[0].words != "Opening of like best" || got[0].opening != nil {
		t.Errorf("the strong search asks %+v, want the words Exa was asked, with nothing to write", got)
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
