package store

import (
	"errors"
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
	if _, err := d.RemoveSearch(s.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PauseSearch(*d.Search(s.Key), true, now); err == nil {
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

// Only the user's searches are removed: the runs made the others, and
// Pause is what leaves them out. A search the runs have not asked yet
// is kept once it is paused, and one of the user's must be there.
func TestOnlyTheUsersSearchesAreRemoved(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	d := &Data{}
	if _, err := d.RemoveSearch("s1"); err == nil {
		t.Error("a search that is not there was removed")
	}
	before, err := d.PauseSearch(Search{Key: "s1", Words: "Blob streaming", Way: SearchStory}, true, now)
	if err != nil || before.Paused {
		t.Fatalf("paused %+v, %v", before, err)
	}
	if s := d.Search("s1"); s == nil || !s.Paused || s.Words != "Blob streaming" || !s.Added.Equal(now) {
		t.Errorf("kept %+v", s)
	}
	if _, err := d.RemoveSearch("s1"); err == nil {
		t.Error("a search the runs made was removed")
	}
	if _, err := d.PauseSearch(Search{Key: "yours 9", Words: "w", Way: SearchYours}, true, now); err == nil {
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
