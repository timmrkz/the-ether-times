package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/discover"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// searchesApp is the app in memory, its Searches page worked out by Find
// sources as in the app, with a client that reaches nothing.
func searchesApp() *EtherTimes {
	s := sourcesApp()
	s.searches = (&discover.Finder{Store: s.store.data, Kinds: s.kinds, Client: &http.Client{Transport: nowhere{}}}).Searches
	return s
}

// rowKeys is the keys of the rows, in their order.
func rowKeys(page SearchesPage) []string {
	var out []string
	for _, r := range page.Searches {
		out = append(out, r.Key)
	}
	return out
}

// The tab shows each search as Find sources lists it, with when it was
// last asked, none before the first time, and the counts over the list.
func TestSearchesShowWhatFindSourcesLists(t *testing.T) {
	s := sourcesApp()
	asked := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	s.searches = func() (discover.Listed, error) {
		return discover.Listed{
			Rows: []discover.Row{
				{Search: istore.Search{Key: "s9", Words: "New client", Way: istore.SearchStory, From: "New client"}, Next: true},
				{Search: istore.Search{Key: "s1", Words: "Older", Way: istore.SearchStory, Pages: 4, Failed: "Exa said 429"}, Asked: asked, Found: 2, Added: 1},
				{Search: istore.Search{Key: "gap s1 0", Words: "Who runs it?", Way: istore.SearchGap, From: "Older", Answered: true}, Asked: asked.Add(12 * time.Hour)},
			},
			All: 2, Added: 1,
			Excluded: []discover.Excluded{{Site: "x.com", Left: 7}},
		}, nil
	}
	page, err := s.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rowKeys(page), []string{"s9", "s1", "gap s1 0"}) {
		t.Fatalf("rows %q, want them as listed", rowKeys(page))
	}
	next, older := page.Searches[0], page.Searches[1]
	if !next.Next || next.Asked != nil || next.From != "New client" || next.Way != "story" {
		t.Errorf("the next run's row is %+v", next)
	}
	if older.Next || older.Asked == nil || !older.Asked.Equal(asked) || older.Pages != 4 || older.Failed != "Exa said 429" || older.Found != 2 || older.Added != 1 {
		t.Errorf("an asked row is %+v", older)
	}
	if q := page.Searches[2]; q.Day != "2026-12-12" || !q.Answered || q.Told || older.Day != "" {
		t.Errorf("a question searched for at 2 in the night in Berlin is %+v, beside %+v", q, older)
	}
	if page.All != 2 || page.Added != 1 || page.Paused != 0 || len(page.Excluded) != 1 || page.Excluded[0] != (ExcludedSite{Site: "x.com", Left: 7}) {
		t.Errorf("the page is %+v", page)
	}
}

// A search the next run would ask is paused as the tab lists it: kept
// from then on without the story's words, and resumed. Each act is
// logged.
func TestASearchTheNextRunAsksIsPaused(t *testing.T) {
	s := sourcesApp()
	s.searches = func() (discover.Listed, error) {
		return discover.Listed{Rows: []discover.Row{{Search: istore.Search{Key: "s9", Words: "New client", Way: istore.SearchStory, From: "New client", Opening: "We ship a new client.", Maker: "Newclient"}, Next: true}}}, nil
	}
	if err := s.PauseSearch("s9", true); err != nil {
		t.Fatal(err)
	}
	var kept *istore.Search
	s.store.data.Read(func(d *istore.Data) {
		if x := d.Search("s9"); x != nil {
			c := *x
			kept = &c
		}
	})
	if kept == nil || !kept.Paused || kept.Way != istore.SearchStory || kept.Words != "" {
		t.Fatalf("kept %+v, want the story's search paused, without its words", kept)
	}
	if err := s.PauseSearch("s9", false); err != nil {
		t.Fatal(err)
	}
	if err := s.PauseSearch("nothing", true); err == nil {
		t.Error("a search that is nowhere was paused")
	}
	decisions, err := s.store.data.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 2 || decisions[0].Act != istore.ActSearch || decisions[0].Before == nil || decisions[0].After == nil {
		t.Errorf("the log says %+v", decisions)
	}
	// The log holds what the user acted on, never what the model wrote
	// of a story, its opening or its maker.
	for _, d := range decisions {
		if line := string(d.Before) + string(d.After); strings.Contains(line, "new client") || strings.Contains(line, "Newclient") || !strings.Contains(line, `"s9"`) {
			t.Errorf("the log holds %s", line)
		}
	}
}

// A search the user types is added and the next run asks it first, the
// same words again are refused, and removed and put back, the putting
// back is logged as the undo of the removal.
func TestASearchOfYoursIsAddedRemovedAndPutBack(t *testing.T) {
	s := searchesApp()
	r, err := s.AddSearch("release notes of Ethereum consensus clients")
	if err != nil || r.Way != "yours" {
		t.Fatalf("added %+v, %v", r, err)
	}
	if _, err := s.AddSearch("Release notes of Ethereum  consensus clients"); err == nil {
		t.Error("the same search was added twice")
	}
	page, err := s.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Searches) == 0 || page.Searches[0].Key != r.Key || !page.Searches[0].Next {
		t.Fatalf("rows %+v, want the search of yours first, asked next", page.Searches)
	}
	if err := s.RemoveSearch(r.Key); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Searches()
	if slices.Contains(rowKeys(page), r.Key) {
		t.Errorf("a removed search shows: %q", rowKeys(page))
	}
	if err := s.PutBackSearch(r.Key); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Searches()
	if !slices.Contains(rowKeys(page), r.Key) {
		t.Errorf("rows %q, want the search put back", rowKeys(page))
	}
	decisions, _ := s.store.data.Decisions().All()
	if n := len(decisions); n != 3 || decisions[2].Act != istore.ActUndo || decisions[2].Undoes != decisions[1].Seq {
		t.Errorf("the log says %+v, want the add, the removal and its undo", decisions)
	}
}

// The sites left out are the built-in ones and the user's: a site the
// user adds is left out, one removed is let in, and put back it stands
// where it stood, the putting back logged as the undo of the removal.
func TestTheSitesLeftOutAreKeptAsTheUserChangesThem(t *testing.T) {
	s := searchesApp()
	left := func() []string {
		page, err := s.Searches()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range page.Excluded {
			out = append(out, e.Site)
		}
		return out
	}
	if !slices.Equal(left(), sources.Retellers) {
		t.Fatalf("left out %q, want the built-in sites", left())
	}
	for _, typed := range []string{"https://www.Mirror.xyz/post", "paragraph.com"} {
		if _, err := s.AddExcluded(typed); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
	}
	for _, typed := range []string{"mirror.xyz", "not a site"} {
		if _, err := s.AddExcluded(typed); err == nil {
			t.Errorf("%q was added", typed)
		}
	}
	want := slices.Clone(left())
	at, err := s.RemoveExcluded("mirror.xyz")
	if err != nil || at != 0 {
		t.Fatalf("removed at %d, %v, want where it stood among the user's", at, err)
	}
	if slices.Contains(left(), "mirror.xyz") {
		t.Error("a site let in is still left out")
	}
	if err := s.PutBackExcluded("mirror.xyz", at); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(left(), want) {
		t.Errorf("left out %q, want %q, the site back where it stood", left(), want)
	}
	builtIn, err := s.RemoveExcluded("x.com")
	if err != nil || builtIn != -1 {
		t.Fatalf("removed a built-in site at %d, %v", builtIn, err)
	}
	if sources.Retellers[0] != "x.com" {
		t.Error("removing a site changed the built-in list itself")
	}
	decisions, _ := s.store.data.Decisions().All()
	if len(decisions) != 5 || decisions[0].Act != istore.ActExcluded || string(decisions[0].After) != `"mirror.xyz"` ||
		string(decisions[2].Before) != `"mirror.xyz"` || decisions[3].Undoes != decisions[2].Seq || string(decisions[4].Before) != `"x.com"` {
		t.Errorf("the log says %+v", decisions)
	}
}
