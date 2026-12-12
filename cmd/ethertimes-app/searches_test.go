package main

import (
	"slices"
	"testing"
	"time"

	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// searchesApp is the app in memory, whose next run asks next.
func searchesApp(next ...istore.Search) *EtherTimes {
	s := sourcesApp()
	s.nextSearches = func() ([]istore.Search, error) { return slices.Clone(next), nil }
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

// Searches lists what the next run asks first, in its order, then the
// searches asked by when, the newest first, then the paused, and counts
// them, with what each found and how many of those the user added.
func TestSearchesAreInTheOrderTheNextRunTakesThem(t *testing.T) {
	s := searchesApp(istore.Search{Key: "s9", Words: "New client", Way: istore.SearchStory, From: "New client"})
	now := s.store.data.Now()
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Looked = map[string]time.Time{"origin s1": now.Add(-2 * time.Hour), "origin s2": now.Add(-time.Hour)}
		d.Asked(istore.Search{Key: "s1", Words: "Older", Way: istore.SearchStory, Pages: 4}, now)
		d.Asked(istore.Search{Key: "s2", Words: "Newer", Way: istore.SearchStory}, now)
		d.Asked(istore.Search{Key: "s3", Words: "Paused", Way: istore.SearchStory}, now)
		d.Search("s3").Paused = true
		d.Sources = append(d.Sources, &istore.Source{ID: 1, Search: "s1", State: istore.Probation}, &istore.Source{ID: 2, Search: "s1", State: istore.Suggested})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rowKeys(page), []string{"s9", "s2", "s1", "s3"}) {
		t.Errorf("rows %q, want the next run's, then the newest asked, then the paused", rowKeys(page))
	}
	next, older := page.Searches[0], page.Searches[2]
	if !next.Next || next.Asked != nil || next.From != "New client" {
		t.Errorf("the next run's row is %+v", next)
	}
	if older.Next || older.Asked == nil || older.Pages != 4 || older.Found != 2 || older.Added != 1 {
		t.Errorf("an asked row is %+v", older)
	}
	if page.All != 4 || page.Added != 1 || page.Paused != 1 {
		t.Errorf("counted %d, %d added, %d paused", page.All, page.Added, page.Paused)
	}
}

// A search the next run would ask is paused, kept from then on and out
// of the next run, and resumed it is asked again. Each act is logged.
func TestASearchTheNextRunAsksIsPaused(t *testing.T) {
	s := searchesApp(istore.Search{Key: "s9", Words: "New client", Way: istore.SearchStory, From: "New client"})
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
	if kept == nil || !kept.Paused || kept.Words != "New client" {
		t.Fatalf("kept %+v, want the story's search paused", kept)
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
}

// A search the user types is added, shows among the searches, is
// removed and put back, and the same words again are refused.
func TestASearchOfYoursIsAddedRemovedAndPutBack(t *testing.T) {
	s := searchesApp()
	r, err := s.AddSearch("release notes of Ethereum consensus clients")
	if err != nil || r.Way != "yours" {
		t.Fatalf("added %+v, %v", r, err)
	}
	if _, err := s.AddSearch("Release notes of Ethereum consensus clients"); err == nil {
		t.Error("the same search was added twice")
	}
	if err := s.RemoveSearch(r.Key); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Searches()
	if len(page.Searches) != 0 {
		t.Errorf("a removed search shows: %+v", page.Searches)
	}
	if err := s.PutBackSearch(r.Key); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Searches()
	if !slices.Equal(rowKeys(page), []string{r.Key}) {
		t.Errorf("rows %q, want the search put back", rowKeys(page))
	}
}

// The sites left out are the retellers until the user changes them, then
// theirs, each with what the last run left out for it.
func TestTheSitesLeftOutAreKeptAsTheUserChangesThem(t *testing.T) {
	s := searchesApp()
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Found = &istore.FindEnd{Left: map[string]int{"x.com": 7}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Searches()
	if len(page.Excluded) != len(sources.Retellers) || page.Excluded[0] != (ExcludedSite{Site: "x.com", Left: 7}) {
		t.Fatalf("left out %+v, want the retellers with what the run left out", page.Excluded[:2])
	}
	site, err := s.AddExcluded("https://www.Mirror.xyz/post")
	if err != nil || site != "mirror.xyz" {
		t.Fatalf("added %q, %v", site, err)
	}
	for _, typed := range []string{"mirror.xyz", "not a site"} {
		if _, err := s.AddExcluded(typed); err == nil {
			t.Errorf("%q was added", typed)
		}
	}
	if err := s.RemoveExcluded("x.com"); err != nil {
		t.Fatal(err)
	}
	var kept []string
	s.store.data.Read(func(d *istore.Data) { kept = slices.Clone(d.Excluded) })
	if len(kept) != len(sources.Retellers) || kept[len(kept)-1] != "mirror.xyz" || slices.Contains(kept, "x.com") {
		t.Errorf("kept %q, want the retellers but X, and mirror.xyz", kept)
	}
	if sources.Retellers[0] != "x.com" {
		t.Error("removing a site changed the retellers themselves")
	}
	decisions, _ := s.store.data.Decisions().All()
	if len(decisions) != 2 || decisions[0].Act != istore.ActExcluded || string(decisions[0].After) != `"mirror.xyz"` || string(decisions[1].Before) != `"x.com"` {
		t.Errorf("the log says %+v", decisions)
	}
}
