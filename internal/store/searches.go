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
// page names it.
type SearchWay string

// The ways a search comes to be, see internal/discover.
const (
	// SearchStory asks where a story started, with the story's words.
	SearchStory SearchWay = "story"
	// SearchLike asks for the makers of such news as a story the user
	// took in, see
	// docs/decisions/2026-12-23-searches-that-learn-from-the-brief.md.
	SearchLike SearchWay = "like"
	// SearchYours is a search the user added on Searches.
	SearchYours SearchWay = "yours"
	// SearchBuilt is a search the app comes with, on a subject the user
	// asked the briefs to follow, see internal/discover's BuiltIn. It is
	// kept here once asked, paused or removed.
	SearchBuilt SearchWay = "built"
	// SearchHome asks for the own site of whoever made two or more of
	// the stories searched, its Maker, see
	// docs/decisions/2026-12-14-the-homes-of-those-who-make-the-news.md.
	SearchHome SearchWay = "home"
	// SearchGap asks for a page that answers a question research on a
	// story could not, its Words, From the story's headline. Research
	// asks it itself, one a story and one for its note, see
	// internal/discover's Seek, and the runs of Find sources never do.
	SearchGap SearchWay = "gap"
)

// MaxSearchWords is how long a search the user adds may be, in runes,
// the longest Exa is asked, exa.MaxQuery.
const MaxSearchWords = 500

// Search is one search Find sources asks Exa, kept so the Searches page
// shows it with what it found, see internal/discover and
// docs/decisions/2026-12-12-an-engine-for-primary-sources.md. When it was
// last asked is Data.Looked's, under LookedKey, its one home.
type Search struct {
	// Key names it: a story's id, "like " and the id of the story it was
	// written from, "yours " and an id, or "gap ", a story's id and a
	// fingerprint of the question.
	Key string `json:"key"`
	// Words are what the search is made of, and From what it was made
	// from. A story's search and a wider one keep neither: they are the
	// story's words, which its brief keeps, for as long as it keeps them,
	// so Searches reads them there. With the language model there, Exa is asked Opening in
	// place of Words. A gap's search keeps neither either: the question
	// and the headline are the story's research's, see SearchGap.
	Words string `json:"words,omitempty"`
	// Opening is what Exa was asked the last time, when the model wrote
	// it from Words, the opening of the page that would have told the
	// news first, empty when Exa was asked Words, see
	// docs/decisions/2026-12-13-the-model-in-find-sources.md. Searches
	// shows it as what was asked. For a gap it is its question in the words
	// of a search, see docs/decisions/2026-12-25-where-research-asks.md. It goes with the search, a month after
	// it was last asked, and a gap's after OpenDays.
	Opening string `json:"opening,omitempty"`
	// Maker is who the model said made the story a story's search asks
	// about, a name and no words of the story, or whose site a maker's
	// search asks for, empty when no model named one.
	Maker string    `json:"maker,omitempty"`
	Way   SearchWay `json:"way"`
	From  string    `json:"from,omitempty"`
	Added time.Time `json:"added"`
	// Pages is how many pages Exa gave it the last time it was asked,
	// and Failed why that asking failed, empty when it did not.
	Pages  int    `json:"pages,omitempty"`
	Failed string `json:"failed,omitempty"`
	// Links are the pages a gap's search found closest to its question,
	// the closest first, which the research that asked reads, or the next
	// one when it ended before, see internal/discover's Seek. Every other
	// search keeps none.
	Links []string `json:"links,omitempty"`
	// Data says a gap's question asks for a number over time, by the
	// model that wrote its Opening, a chart rather than a page: data the
	// app has no source of, which Searches lists as wanted.
	Data bool `json:"data,omitempty"`
	// Note says a gap's question is one the user's note asked: a story has
	// one search for those beside its own, however the note is worded
	// again, see internal/discover's Seek.
	Note bool `json:"note,omitempty"`
	// Answered says the question of a gap's search was answered by a page
	// it found, and Told that a draft told the answer. Micros is what the
	// search cost, in millionths of a dollar. The numbers on Searches are
	// counted from these, see Data.OpenAsked.
	Answered bool  `json:"answered,omitempty"`
	Told     bool  `json:"told,omitempty"`
	Micros   int64 `json:"micros,omitempty"`
	// Paused leaves it out of the runs until it is resumed, and Removed
	// takes one of the user's away, until it is put back.
	Paused  bool  `json:"paused,omitempty"`
	Removed bool  `json:"removed,omitempty"`
	Newer   Newer `json:",embed"`
}

// LookedKey is how Data.Looked names when the search of key was last
// asked, the one spelling of it.
func LookedKey(key string) string { return "origin " + key }

// LikeKey is the key of the wider search written from story, see
// Search.Key, the one spelling of it.
func LikeKey(story string) string { return "like " + story }

// Readdress gives s the kind and the address it is at now, see
// collect.AddStarting. A source of another kind is read from its start,
// since what was read of it, its cursor, was its old kind's.
func (s *Source) Readdress(kind SourceKind, address string) {
	if kind != s.Kind {
		s.Cursor = ""
	}
	s.Kind, s.Address = kind, address
}

// kept is s as the store keeps it: a search made from a story, without
// the story's words, see Search.
func (s Search) kept() Search {
	if s.Way == SearchStory || s.Way == SearchGap || s.Way == SearchLike {
		s.Words, s.From = "", ""
	}
	return s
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

// Asked keeps what asking s gave: the pages Exa gave and why it failed,
// with its words unless it is a story's. A search kept already keeps
// when it was added and whether it is paused.
func (d *Data) Asked(s Search, now time.Time) {
	s = s.kept()
	if had := d.Search(s.Key); had != nil {
		had.Words, had.From, had.Opening, had.Maker, had.Pages, had.Failed = s.Words, s.From, s.Opening, s.Maker, s.Pages, s.Failed
		had.Links, had.Data, had.Note = s.Links, s.Data, s.Note
		had.Micros += s.Micros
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

// PauseSearch pauses s, or resumes it, and gives it as it was before and
// as it is. A search the runs have not asked yet is kept from now on, so
// a pause holds for a story the next run would ask.
func (d *Data) PauseSearch(s Search, paused bool, now time.Time) (before, after Search, err error) {
	had := d.Search(s.Key)
	if had == nil {
		if s.Way == SearchYours || s.Way == "" {
			return Search{}, Search{}, fmt.Errorf("there is no search %q to pause", s.Key)
		}
		s = s.kept()
		s.Added = now
		had = &s
		d.Searches = append(d.Searches, had)
	}
	if had.Removed {
		return Search{}, Search{}, fmt.Errorf("there is no search %q to pause", s.Key)
	}
	before = *had
	had.Paused = paused
	return before, *had, nil
}

// RemoveSearch takes a search of the user's or a built-in one away, and
// gives it as it was. A built-in search not kept yet is kept from now
// on, so it stays removed. The runs made the others, and Pause is what
// leaves them out.
func (d *Data) RemoveSearch(s Search, now time.Time) (Search, error) {
	had := d.Search(s.Key)
	if had == nil && s.Way == SearchBuilt {
		s.Added = now
		had = &s
		d.Searches = append(d.Searches, had)
	}
	if had == nil || had.Removed || (had.Way != SearchYours && had.Way != SearchBuilt) {
		return Search{}, fmt.Errorf("there is no search %q to remove", s.Key)
	}
	before := *had
	had.Removed = true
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
// list is a month of searches, as Looked is, and OpenDays of open
// questions. One that failed stays, to
// say why until it is asked again, and a story's paused, while its story
// is still read, but neither past before. A wider search goes once weak
// says it had its time and brought nothing. The user's and the built-in
// ones stay, and a maker's, which is asked once, see
// internal/discover's homeAsk.
func (d *Data) ForgetSearches(before time.Time, weak func(Search) bool) {
	d.Searches = slices.DeleteFunc(d.Searches, func(s *Search) bool {
		if s.Way == SearchYours || s.Way == SearchBuilt || s.Way == SearchHome {
			return false
		}
		if s.Way == SearchLike && weak(*s) {
			return true
		}
		_, asked := d.Looked[LookedKey(s.Key)]
		switch {
		case asked:
			return false
		case s.Paused || s.Failed != "":
			return s.Added.Before(before)
		}
		return true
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

// Exclusions are the user's changes to the sites the searches and a
// story's own links leave out: sites they added, and sites of the
// built-in list they let in again, so a site the built-in list gains in
// a later version still reaches them, see sources.Retellers.
type Exclusions struct {
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Newer   Newer    `json:",embed"`
}

// Leave is the sites left out: the built-in ones, defaults, but those
// the user removed, then those they added.
func (e Exclusions) Leave(defaults []string) []string {
	out := make([]string, 0, len(defaults)+len(e.Added))
	for _, s := range defaults {
		if !slices.Contains(e.Removed, s) {
			out = append(out, s)
		}
	}
	return append(out, e.Added...)
}

// AddExcluded leaves site out too. A site of defaults the user removed
// goes back to its place.
func (d *Data) AddExcluded(site string, defaults []string) error {
	if slices.Contains(d.Excluded.Leave(defaults), site) {
		return fmt.Errorf("%s is left out already", site)
	}
	if i := slices.Index(d.Excluded.Removed, site); i >= 0 {
		d.Excluded.Removed = slices.Delete(d.Excluded.Removed, i, i+1)
		return nil
	}
	d.Excluded.Added = append(d.Excluded.Added, site)
	return nil
}

// RemoveExcluded lets site in again, and gives where it stood among the
// sites the user added, -1 for a site of defaults, for PutBackExcluded.
func (d *Data) RemoveExcluded(site string, defaults []string) (int, error) {
	if i := slices.Index(d.Excluded.Added, site); i >= 0 {
		d.Excluded.Added = slices.Delete(d.Excluded.Added, i, i+1)
		return i, nil
	}
	if !slices.Contains(defaults, site) || slices.Contains(d.Excluded.Removed, site) {
		return 0, fmt.Errorf("%s is not left out", site)
	}
	d.Excluded.Removed = append(d.Excluded.Removed, site)
	return -1, nil
}

// PutBackExcluded leaves site out again where it stood, at, as
// RemoveExcluded gave it.
func (d *Data) PutBackExcluded(site string, at int, defaults []string) error {
	if at < 0 {
		return d.AddExcluded(site, defaults)
	}
	if slices.Contains(d.Excluded.Leave(defaults), site) {
		return fmt.Errorf("%s is left out already", site)
	}
	d.Excluded.Added = slices.Insert(d.Excluded.Added, min(at, len(d.Excluded.Added)), site)
	return nil
}
