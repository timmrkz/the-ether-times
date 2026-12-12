package store

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// SearchWay is how a search of Find sources came to be, as the Searches
// tab of Sources names it.
type SearchWay string

// The ways a search comes to be, see internal/discover.
const (
	// SearchStory asks where a story started, with the story's words.
	SearchStory SearchWay = "story"
	// SearchLike asks for sites like a free source the app reads.
	SearchLike SearchWay = "like"
	// SearchYours is a search the user added on Searches.
	SearchYours SearchWay = "yours"
)

// MaxSearchWords is how long a search the user adds may be, in runes,
// the longest Exa is asked, exa.MaxQuery.
const MaxSearchWords = 500

// Search is one search Find sources asks Exa, kept so the Searches tab
// shows it with what it found, see internal/discover and
// docs/decisions/2026-12-12-an-engine-for-primary-sources.md. When it was
// last asked is Data.Looked's, under "origin " and its key, its one home.
type Search struct {
	// Key names it: a story's id, "like " and the kind and address of the
	// source it looks for sites like, or "yours " and an id.
	Key   string    `json:"key"`
	Words string    `json:"words"`
	Way   SearchWay `json:"way"`
	// From is what it was made from: a story's headline, or the name of
	// the source it looks for sites like. Empty for one of the user's.
	From  string    `json:"from,omitempty"`
	Added time.Time `json:"added"`
	// Pages is how many pages Exa gave it the last time it was asked,
	// and Failed why that asking failed, empty when it did not.
	Pages  int    `json:"pages,omitempty"`
	Failed string `json:"failed,omitempty"`
	// Paused leaves it out of the runs until it is resumed, and Removed
	// takes one of the user's away, until it is put back.
	Paused  bool `json:"paused,omitempty"`
	Removed bool `json:"removed,omitempty"`
}

// ErrSearchExists is a search the user adds that they have already.
var ErrSearchExists = errors.New("that search is there already")

// Search is the search of key, nil when there is none.
func (d *Data) Search(key string) *Search {
	for _, s := range d.Searches {
		if s.Key == key {
			return s
		}
	}
	return nil
}

// Asked keeps what asking s gave: its words, what it was made from, the
// pages Exa gave and why it failed. A search kept already keeps when it
// was added and whether it is paused.
func (d *Data) Asked(s Search, now time.Time) {
	if had := d.Search(s.Key); had != nil {
		had.Words, had.From, had.Pages, had.Failed = s.Words, s.From, s.Pages, s.Failed
		return
	}
	s.Added = now
	d.Searches = append(d.Searches, &s)
}

// AddSearch adds a search of the user's, of words as typed, which the
// next run asks, see internal/discover.
func (d *Data) AddSearch(words string, now time.Time) (Search, error) {
	words = strings.Join(strings.Fields(words), " ")
	switch {
	case words == "":
		return Search{}, errors.New("a search takes some words, like release notes of Ethereum consensus clients")
	case utf8.RuneCountInString(words) > MaxSearchWords:
		return Search{}, fmt.Errorf("a search is at most %d characters", MaxSearchWords)
	}
	for _, s := range d.Searches {
		if !s.Removed && s.Way == SearchYours && strings.EqualFold(s.Words, words) {
			return Search{}, ErrSearchExists
		}
	}
	s := &Search{Key: fmt.Sprintf("yours %d", d.NewID()), Words: words, Way: SearchYours, Added: now}
	d.Searches = append(d.Searches, s)
	return *s, nil
}

// PauseSearch pauses s, or resumes it, and gives it as it was before. A
// search the runs have not asked yet is kept from now on, so a pause
// holds for a story the next run would ask.
func (d *Data) PauseSearch(s Search, paused bool, now time.Time) (Search, error) {
	had := d.Search(s.Key)
	if had == nil {
		if s.Way == SearchYours || s.Words == "" {
			return Search{}, fmt.Errorf("there is no search %q to pause", s.Key)
		}
		s.Added = now
		had = &s
		d.Searches = append(d.Searches, had)
	}
	if had.Removed {
		return Search{}, fmt.Errorf("there is no search %q to pause", s.Key)
	}
	before := *had
	had.Paused = paused
	return before, nil
}

// RemoveSearch takes a search of the user's away, and gives it as it
// was. The runs made the others, and Pause is what leaves them out.
func (d *Data) RemoveSearch(key string) (Search, error) {
	s := d.Search(key)
	if s == nil || s.Removed || s.Way != SearchYours {
		return Search{}, fmt.Errorf("there is no search of yours %q to remove", key)
	}
	before := *s
	s.Removed = true
	return before, nil
}

// PutBackSearch brings a removed search of the user's back as it was.
func (d *Data) PutBackSearch(key string) (Search, error) {
	s := d.Search(key)
	if s == nil || !s.Removed {
		return Search{}, fmt.Errorf("there is no search %q to put back", key)
	}
	s.Removed = false
	return *s, nil
}

// ForgetSearches lets go of the searches the runs made that no longer
// count: those not paused whose asking Looked no longer holds, so the
// list is a month of searches, as Looked is. One that failed stays, to
// say why until it is asked again, but not past before. The user's
// stay.
func (d *Data) ForgetSearches(before time.Time) {
	d.Searches = slices.DeleteFunc(d.Searches, func(s *Search) bool {
		_, asked := d.Looked["origin "+s.Key]
		return s.Way != SearchYours && !s.Paused && !asked && (s.Failed == "" || s.Added.Before(before))
	})
}

// SearchYield is what a search found: how many sources it suggested,
// and how many of those the user added.
type SearchYield struct {
	Found, Added int
}

// SearchYields is what each search found, by its key, from the sources
// that name it, Source.Search.
func (d *Data) SearchYields() map[string]SearchYield {
	out := map[string]SearchYield{}
	for _, src := range d.Sources {
		if src.Search == "" {
			continue
		}
		y := out[src.Search]
		y.Found++
		if src.Taken() {
			y.Added++
		}
		out[src.Search] = y
	}
	return out
}

// Taken says the user added the source: it is read, or was, or they
// removed it after it was read, not a suggestion they removed.
func (s Source) Taken() bool {
	switch s.State {
	case Suggested:
		return false
	case Removed:
		return s.Was != Suggested && s.Was != ""
	}
	return true
}
