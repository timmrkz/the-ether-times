package store

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// A search the user adds is the words as typed, spaces made one, and
// asks again only what is new: the same words twice are refused, but
// not once the first was removed.
func TestASearchTheUserAddsIsTheirWords(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	d := &Data{}
	s, err := d.AddSearch("  release notes of  Ethereum clients ", now)
	if err != nil || s.Words != "release notes of Ethereum clients" || s.Way != SearchYours || !strings.HasPrefix(s.Key, "yours ") {
		t.Fatalf("added %+v, %v", s, err)
	}
	if _, err := d.AddSearch("Release notes of Ethereum clients", now); !errors.Is(err, ErrSearchExists) {
		t.Errorf("the same words again: %v", err)
	}
	for _, words := range []string{"", "   ", strings.Repeat("a", MaxSearchWords+1)} {
		if _, err := d.AddSearch(words, now); err == nil {
			t.Errorf("%q was added", words)
		}
	}
	if _, err := d.RemoveSearch(Search{Key: s.Key}, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.PauseSearch(*d.Search(s.Key), true, now); err == nil {
		t.Error("a removed search was paused")
	}
	again, err := d.AddSearch(s.Words, now)
	if err != nil || again.Key == s.Key {
		t.Errorf("added again as %+v, %v, want a search of its own", again, err)
	}
	if _, err := d.PutBackSearch(s.Key); err != nil || d.Search(s.Key).Removed {
		t.Errorf("put back: %v", err)
	}
}

// Only the user's searches and the built-in ones are removed: the runs
// made the others, and Pause is what leaves them out. A search the runs
// have not asked yet is kept once it is paused, a built-in one once it
// is removed too, and one of the user's must be there.
func TestOnlyTheUsersAndTheBuiltInSearchesAreRemoved(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	d := &Data{}
	if _, err := d.RemoveSearch(Search{Key: "s1"}, now); err == nil {
		t.Error("a search that is not there was removed")
	}
	before, after, err := d.PauseSearch(Search{Key: "s1", Words: "Blob streaming", From: "Blob streaming", Way: SearchStory}, true, now)
	if err != nil || before.Paused || !after.Paused {
		t.Fatalf("paused %+v to %+v, %v", before, after, err)
	}
	// A story's words stay in its brief.
	if s := d.Search("s1"); s == nil || !s.Paused || s.Words != "" || s.From != "" || !s.Added.Equal(now) {
		t.Errorf("kept %+v", s)
	}
	if _, err := d.RemoveSearch(Search{Key: "s1", Way: SearchStory}, now); err == nil {
		t.Error("a search the runs made was removed")
	}
	built := Search{Key: "built prop-amms", Words: "prop AMMs", Way: SearchBuilt, From: "Prop AMMs"}
	if _, err := d.RemoveSearch(built, now); err != nil {
		t.Fatal(err)
	}
	if s := d.Search(built.Key); s == nil || !s.Removed || s.Words != "prop AMMs" || !s.Added.Equal(now) {
		t.Errorf("kept %+v, want the built-in search removed", s)
	}
	if _, err := d.PutBackSearch(built.Key); err != nil || d.Search(built.Key).Removed {
		t.Errorf("put back: %v", err)
	}
	if _, _, err := d.PauseSearch(Search{Key: "yours 9", Words: "w", Way: SearchYours}, true, now); err == nil {
		t.Error("a search of the user's that is not there was paused")
	}
}

// What a search found counts the sources that name it, and of those the
// ones the user added: read now or once, not a suggestion they removed.
func TestASearchCountsTheSourcesItFoundAndTheOnesAdded(t *testing.T) {
	d := &Data{Sources: []*Source{
		{Search: "s1", State: Suggested},
		{Search: "s1", State: Probation},
		{Search: "s1", State: Removed, Was: Suggested},
		{Search: "s1", State: Removed, Was: Active},
		{Search: "s2", State: Retired},
		{State: Active},
	}}
	got := d.SearchYields()
	if got["s1"] != (SearchYield{Found: 4, Added: 2}) || got["s2"] != (SearchYield{Found: 1, Added: 1}) || len(got) != 2 {
		t.Errorf("yields %+v", got)
	}
}

// The sites left out are the built-in ones but those the user let in,
// then those they added, so a site the built-in list gains later still
// reaches them. One let in and put back stands where it stood.
func TestTheSitesLeftOutAreTheUsersChangesOverTheBuiltInOnes(t *testing.T) {
	defaults := []string{"x.com", "coindesk.com"}
	d := &Data{}
	if err := d.AddExcluded("mirror.xyz", defaults); err != nil {
		t.Fatal(err)
	}
	if err := d.AddExcluded("paragraph.com", defaults); err != nil {
		t.Fatal(err)
	}
	if err := d.AddExcluded("x.com", defaults); err == nil {
		t.Error("a site left out already was added")
	}
	at, err := d.RemoveExcluded("x.com", defaults)
	if err != nil || at != -1 {
		t.Fatalf("removed at %d, %v", at, err)
	}
	mirror, err := d.RemoveExcluded("mirror.xyz", defaults)
	if err != nil || mirror != 0 {
		t.Fatalf("removed at %d, %v", mirror, err)
	}
	if got := d.Excluded.Leave(append(defaults, "decrypt.co")); !slices.Equal(got, []string{"coindesk.com", "decrypt.co", "paragraph.com"}) {
		t.Errorf("left out %q, want the built-in ones but X, one the built-in list gained, and the user's", got)
	}
	if _, err := d.RemoveExcluded("nowhere.org", defaults); err == nil {
		t.Error("a site not left out was removed")
	}
	if err := d.PutBackExcluded("mirror.xyz", mirror, defaults); err != nil {
		t.Fatal(err)
	}
	if err := d.PutBackExcluded("x.com", at, defaults); err != nil {
		t.Fatal(err)
	}
	if got := d.Excluded.Leave(defaults); !slices.Equal(got, []string{"x.com", "coindesk.com", "mirror.xyz", "paragraph.com"}) {
		t.Errorf("left out %q, want each back where it stood", got)
	}
}

// The comparison counts each search's suggestions by what the user did
// with them: added, still read or removed after it was, removed as a
// suggestion, or waiting. A source both searches found counts in both,
// and before the comparison ran there is nothing to count.
func TestTheComparisonCountsWhatTheUserAddedOfEachSearch(t *testing.T) {
	d := &Data{Sources: []*Source{
		{ID: 1, State: Probation, Compared: CompareModel},
		{ID: 2, State: Removed, Was: Suggested, Compared: CompareModel},
		{ID: 3, State: Suggested, Compared: CompareBoth},
		{ID: 4, State: Removed, Was: Probation, Compared: CompareHeadline},
		{ID: 5, State: Removed, Was: Suggested, Compared: CompareHeadline},
		{ID: 6, State: Active},
	}}
	if c := d.Comparison(); c != nil {
		t.Errorf("before it ran the comparison stands %+v", c)
	}
	d.Compared = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	got := d.Comparison()
	want := Comparison{Model: Compared{Found: 3, Added: 1, Removed: 1}, Headline: Compared{Found: 3, Added: 1, Removed: 1}}
	if got == nil || *got != want {
		t.Errorf("the comparison stands %+v, want %+v", got, want)
	}
}

// A maker's search stays, paused or not, as the user's own do, since it
// waits in briefs and not in days.
func TestAMakersSearchIsNotForgotten(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	d := &Data{Searches: []*Search{{Key: "home gattaca", Way: SearchHome, Maker: "Gattaca", Paused: true, Added: now.AddDate(0, -3, 0)}}}
	d.ForgetSearches(now.AddDate(0, -1, 0), func(Search) bool { return false })
	if len(d.Searches) != 1 {
		t.Errorf("a maker's paused search was forgotten: %+v", d.Searches)
	}
}
